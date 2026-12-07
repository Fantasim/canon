package build

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// BuildOptions select what a build emits (API.md §13.1).
type BuildOptions struct {
	Packages []string    // selectors (API.md R1); none selects every package
	Targets  []ir.Target // emit only these (CLI.md §3.4 --target); none emits every target
	Adopt    []string    // display paths of unmarked C++ headers the build may take over (API.md B2)
	Check    bool        // write nothing; report what would change as stale (CLI.md §3.4 --check)
	OnlyRoot string      // a consumer root: write only the outputs under it, nothing of the project (CLI.md §3.4 --only-root, DECISIONS 343)
}

// Status is what a build does with one output file (API.md §13.1).
type Status uint8

// Output is one file an emit produces (CLI.md §3.4).
type Output struct {
	Path    string // display path (WIRE.md §2.3)
	Abs     string // the file on disk, --root overrides applied
	Target  ir.Target
	Package string
	Status  Status
	Content []byte
	SHA256  string // lowercase hex SHA-256 of Content; empty for a removal (D-OUTSHA)
}

// Lock is the canon.lock of one selected package after the build (LOCK.md §5).
type Lock struct {
	Package   string
	Path, Abs string
	Status    Status
	Lines     []string // the lines added or rewritten, in canonical order
	Content   []byte
}

// BuildResult is a build's findings, outputs by Path, locks, and Check mode's verdict (API.md §13.1).
type BuildResult struct {
	Result
	Outputs  []Output
	Locks    []Lock
	Stale    bool
	Manifest []byte // the build manifest of this build (WIRE.md §10)
}

// Build runs every phase, then writes under the package writer locks, all or nothing (a crash
// between renames can leave a mix); a source changed meanwhile is a *StaleError, after one more
// run unless a workspace's snapshot retries it refreshed (DECISIONS 352).
func (p *Project) Build(ctx context.Context, opt BuildOptions) (*BuildResult, error) {
	out, err := p.buildOnce(ctx, opt)
	if _, viewed := p.fs.(freshViewer); errors.Is(err, ErrStale) && !viewed {
		return p.buildOnce(ctx, opt)
	}
	return out, err
}

// buildOnce is one run of Build: a snapshot read, analyzed, emitted and written.
func (p *Project) buildOnce(ctx context.Context, opt BuildOptions) (*BuildResult, error) {
	r, err := p.prepare(ctx, opt.Packages)
	if err != nil {
		return nil, err
	}
	if err := r.validOnly(opt); err != nil {
		return nil, err
	}
	if r.locking(opt) {
		r.writes().named = r.namedByLoads(r.p.fs)
	}
	if err := r.analyze(ctx); err != nil {
		return nil, err
	}
	out, err := r.build(ctx, opt)
	if err != nil {
		return nil, err
	}
	out.Manifest = r.manifest(r.inputs(), commandBuild, opt.Targets)
	return out, nil
}

// build is Build's emit, placement and write, once the run is analyzed, under the writer locks of a build that writes (CLI.md §3.4, DECISIONS 352).
func (r *run) build(ctx context.Context, opt BuildOptions) (*BuildResult, error) {
	added, err := r.layerErrors(ctx) // an inactive layer's error blocks the build as any (DECISIONS 469)
	if err != nil {
		return nil, err
	}
	out := &BuildResult{Result: *r.result()}
	failed := out.Summary.Errors + added
	if failed > 0 && opt.OnlyRoot != "" { // a project that does not check gives its consumers nothing (DECISIONS 343)
		res, err := r.checked(ctx)
		if err != nil {
			return nil, err
		}
		out.Result = *res
		return out, nil
	}
	release, err := r.lockWriters(ctx, opt)
	if err != nil {
		return nil, err
	}
	out, err = r.locked(ctx, opt, out, failed)
	if rerr := release(); rerr != nil && err == nil {
		return nil, rerr
	}
	return out, err
}

// locked is build's work under the locks: the sources read again, then the emit, the stray
// files, the placement and the write.
func (r *run) locked(ctx context.Context, opt BuildOptions, out *BuildResult, failed int) (*BuildResult, error) {
	if err := r.unmoved(opt); err != nil {
		return nil, err
	}
	outputs, err := r.emit(ctx, opt, failed > 0)
	if err = interrupted(ctx, err); err != nil {
		return nil, err
	}
	if failed == 0 {
		if err := r.strays(ctx, opt, outputs); err != nil {
			return nil, err
		}
	}
	if outputs, err = r.place(outputs, opt); err != nil {
		return nil, err
	}
	res, err := r.checked(ctx)
	if err != nil {
		return nil, err
	}
	if out.Result = *res; out.Summary.Errors > failed {
		return out, nil
	}
	var locks []*lockOut
	if failed == 0 && len(r.p.opt.Layers) == 0 {
		if locks, err = r.updateLocks(); err != nil {
			return nil, err
		}
	}
	if opt.OnlyRoot != "" {
		return r.commitRoot(ctx, opt, out, outputs, locks)
	}
	if err := r.commit(opt.Check, out, outputs, locks); err != nil {
		return nil, err
	}
	r.sweepDead(opt, outputs)
	return out, nil
}

// output is an Output with the location of the emit that writes it, for its findings.
type output struct {
	Output
	at       source.Span
	old      []byte // the file's content before the build
	existed  bool
	listing  bool   // a package's canon.outputs (CODEGEN.md §2.9)
	remove   bool   // a file the build deletes, written nowhere: a legacy `.canon-text`, a text file the package no longer writes (CODEGEN.md §2.9)
	under    string // the optional root absent on this machine it goes under: skipped (CODEGEN.md §2.4)
	consumer string // the consumer root it lies under: a plain build never writes it (DECISIONS 343)
	respell  string // the same file on disk under another spelling its package listed, which takes this one (DECISIONS 357)
}

// hash is the SHA-256 of o's content, computed on first use and kept (D-OUTSHA).
func (o *output) hash() string {
	if o.SHA256 == "" {
		o.SHA256 = sumHex(o.Content)
	}
	return o.SHA256
}

// emit runs the generator of every emit (each copy in list order, CODEGEN.md §2.8) of the selected packages whose target opt selects, in package then source order, always on p narrowed by ir.CopyOf; after an error, only the views run.
func (r *run) emit(ctx context.Context, opt BuildOptions, failed bool) ([]*output, error) {
	var out []*output
	for _, p := range r.ir {
		for _, e := range p.Emits {
			if skipped(e, opt.Targets, failed) || r.writes().dirCased[e] {
				continue
			}
			cp := ir.CopyOf(r.s.proj, p, e)
			r.crossRoots(cp, e)
			placed, err := r.emitOne(ctx, cp, e)
			if err != nil {
				return nil, err
			}
			out = append(out, placed...)
		}
	}
	out = append(out, r.listings(out, opt, failed)...)
	if failed || len(opt.Targets) > 0 && !slices.Contains(opt.Targets, ir.TargetText) {
		return out, nil
	}
	stale, err := r.staleListings()
	if err != nil {
		return nil, err
	}
	files, err := r.staleFiles(opt, out)
	return append(append(out, files...), stale...), err
}

// skipped reports an emit the build does not run: a target not selected, a code or data
// target after an error, or an output stage E could not place (its finding is reported).
func skipped(e *ir.Emit, targets []ir.Target, failed bool) bool {
	return len(targets) > 0 && !slices.Contains(targets, e.Target) || failed && e.Target != ir.TargetView || e.Dir == ""
}

// emitOne generates one emit and places its files; a view runs even after errors (API.md B1).
func (r *run) emitOne(ctx context.Context, p *ir.Package, e *ir.Emit) ([]*output, error) {
	var files []ir.File
	var err error
	if e.Target == ir.TargetView {
		files, err = r.viewFiles(ctx, p, e)
	} else if err = complete(p); err == nil {
		files, err = r.generate(p, e)
	}
	if err != nil {
		return nil, r.fileSizeFound(p, e, err)
	}
	return r.outputs(p, e, files)
}

// complete refuses a package whose values or constants stage E left without a value: a
// generator never sees one, since a missing value follows an error that stops emission.
func complete(p *ir.Package) error {
	for _, v := range p.Values {
		if v.V == nil {
			return internal(fmt.Errorf(fmtNoValue, p.Name, v.Name))
		}
	}
	for _, c := range p.Consts {
		if c.V == nil {
			return internal(fmt.Errorf(fmtNoValue, p.Name, c.Name))
		}
	}
	return nil
}

// generate runs e's generator once per run: stage E's checks (DECISIONS 341, 355) and the write
// share what it gave.
func (r *run) generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	w := r.writes()
	if g, ok := w.generated[e]; ok {
		return g.files, g.err
	}
	files, err := r.generateOnce(p, e)
	w.generated[e] = generation{files: files, err: err}
	return files, err
}

// generateOnce runs e's generator: its target's, or textFiles for a text emit (CODEGEN.md §2.9); a target with no generator yet writes no file.
func (r *run) generateOnce(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	gen := generators[e.Target]
	if e.Target == ir.TargetText {
		gen = r.textFiles
	}
	if gen == nil {
		return nil, nil
	}
	files, err := gen(p, e)
	if err != nil {
		return nil, fmt.Errorf(fmtEmit, p.Name, e.Out, err)
	}
	return files, nil
}

// outputs places an emit's files: its out resolved from the directory of the file holding it (WIRE.md §2.2).
func (r *run) outputs(p *ir.Package, e *ir.Emit, files []ir.File) ([]*output, error) {
	at, ok := r.s.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, p.Name))
	if !ok {
		return nil, internal(fmt.Errorf(fmtUnplaced, p.Name, e.Out))
	}
	display, abs := strings.TrimSuffix(at.Display, pathSep), at.Abs
	if e.FileName != "" {
		display, abs = path.Dir(display), project.DirOf(abs)
	}
	span, under, consumer := r.emitSpan(p, e), r.absentAt(abs), r.consumerOf(display)
	out := make([]*output, len(files))
	for i, f := range files {
		out[i] = &output{at: span, under: under, consumer: consumer, Output: Output{
			Path: path.Join(display, f.Path), Abs: project.Join(abs, f.Path), Target: e.Target, Package: p.Name, Content: f.Content,
		}}
	}
	return out, nil
}

// emitSpan locates the writing copy's out entry of e, walking p's emit declarations of its target in source order, each consuming its own entries as stage E enumerates them (CODEGEN.md §2.4).
func (r *run) emitSpan(p *ir.Package, e *ir.Emit) source.Span {
	i := slices.IndexFunc(r.cps, func(cp *check.Package) bool { return cp.Path == p.Name })
	if i < 0 {
		return source.Span{}
	}
	k := copyIndex(p, e)
	for _, f := range r.cps[i].Files {
		for _, d := range f.Decls {
			ed, ok := d.(*syntax.EmitDecl)
			if !ok || f.FileKind != syntax.FileSource || ed.Target == nil || ed.Target.Name != targetWords[e.Target] || ed.Options == nil || r.prog.Info.RefusedEmits[ed] {
				continue
			}
			n := r.outEntries(p, ed)
			if k < n {
				return f.Span(outOption(ed, k))
			}
			k -= n
		}
	}
	return source.Span{}
}

// outEntries is the number of copies stage E makes of an emit declaration: one per out entry, at least one.
func (r *run) outEntries(p *ir.Package, ed *syntax.EmitDecl) int {
	value := check.EmitOption(ed, check.OptOut)
	if value == nil {
		return 1
	}
	return max(1, len(check.OutTexts(r.s.proj, p.Name, ed.Target.Name, value)))
}

// copyIndex is the position of e among p's emits of its target in list order (CODEGEN.md §2.1).
func copyIndex(p *ir.Package, e *ir.Emit) int {
	n := 0
	for _, o := range p.Emits {
		if o == e {
			break
		}
		if o.Target == e.Target {
			n++
		}
	}
	return n
}

// outOption is the value of an emit's out option, entry k of a list, or the emit itself when it
// has none.
func outOption(ed *syntax.EmitDecl, k int) syntax.Node {
	value := check.EmitOption(ed, check.OptOut)
	if value == nil {
		return ed
	}
	if list, isList := value.(*syntax.ListLit); isList && k < len(list.Elems) {
		return list.Elems[k]
	}
	return value
}

// updateLocks is the lock of every selected package after a build without error (LOCK.md §5).
func (r *run) updateLocks() ([]*lockOut, error) {
	var out []*lockOut
	for _, st := range r.locks {
		l, err := st.update()
		if err != nil {
			return nil, err
		}
		if l != nil {
			out = append(out, &lockOut{Lock: *l, old: st.raw})
		}
	}
	return out, nil
}

// sortOutputs orders outputs by the bytes of their display path (API.md §13.1).
func sortOutputs(outputs []Output) {
	slices.SortFunc(outputs, func(a, b Output) int { return cmp.Compare(a.Path, b.Path) })
}
