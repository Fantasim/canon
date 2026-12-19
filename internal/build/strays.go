package build

import (
	"cmp"
	"context"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/wire"
)

// strayDir is a directory an emit of the selected packages writes into, with the emit whose
// out entry a finding there points at.
type strayDir struct {
	abs, display string
	at           source.Span
	pkg          string
}

// marker is what a generated file's marker names: a package, or a runtime (CODEGEN.md §2.4).
type marker struct {
	name    string
	runtime bool
}

// stray is a marked file no emit of the build writes, with its directory and its marker.
type stray struct {
	d          strayDir
	abs, shown string
	m          marker
}

// strays is E8029 under --check, else W8030, for each marked file of the selected packages' emit directories that no emit of the project writes, never deleted (CODEGEN.md §2.4 "Stray generated files", DECISIONS 356).
func (r *run) strays(ctx context.Context, opt BuildOptions, outputs []*output) error {
	written := r.unrun(opt.Targets)
	for _, o := range outputs {
		if !o.remove {
			written[strings.ToLower(o.Abs)] = true
		}
	}
	var found []stray
	for _, d := range r.strayDirs(opt) {
		got, err := r.straysIn(d, written)
		if err != nil {
			return err
		}
		found = append(found, got...)
	}
	found, err := r.unclaimed(ctx, found)
	for _, s := range found {
		b := diag.W8030.At(s.d.at, s.shown, s.m.name)
		if opt.Check {
			b = diag.E8029.At(s.d.at, s.shown, s.m.name)
		}
		b.Report(r.bags[s.d.pkg])
	}
	return err
}

// strayDirs are the directories the emits of the selected packages write into, each once, in emit order.
func (r *run) strayDirs(opt BuildOptions) []strayDir {
	var all []strayDir
	for _, p := range r.ir {
		for _, e := range p.Emits {
			all = append(all, r.emitStrayDirs(p, e, opt.OnlyRoot)...)
		}
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(all, func(d strayDir) bool {
		key := strings.ToLower(d.abs)
		again := seen[key]
		seen[key] = true
		return again
	})
}

// emitStrayDirs are the directories e writes into: its out, a file-mode out's directory, Go's
// <out>/rt; none under an absent root, and under a consumer root only for --only-root of it.
func (r *run) emitStrayDirs(p *ir.Package, e *ir.Emit, only string) []strayDir {
	at, ok := r.outPath(e)
	if e.Dir == "" || !ok {
		return nil
	}
	display, abs := strings.TrimSuffix(at.Display, pathSep), at.Abs
	if e.FileName != "" {
		display, abs = path.Dir(display), project.DirOf(abs)
	}
	if r.absentAt(abs) != "" || r.consumerOf(display) != only {
		return nil
	}
	dirs := []strayDir{{abs: abs, display: display, at: r.emitSpan(p, e), pkg: p.Name}}
	if e.Target == ir.TargetGo {
		dirs = append(dirs, strayDir{abs: project.Join(abs, ir.GoRT), display: path.Join(display, ir.GoRT), at: dirs[0].at, pkg: p.Name})
	}
	return dirs
}

// straysIn are the marked files of d no emit of the build writes, in name order; written holds
// the files the build's emits write.
func (r *run) straysIn(d strayDir, written map[string]bool) ([]stray, error) {
	entries, err := r.p.fs.ReadDir(d.abs)
	switch {
	case cannotExist(err):
		return nil, nil
	case err != nil:
		return nil, DisplayError(d.display, err)
	}
	var out []stray
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return cmp.Compare(a.Name(), b.Name()) })
	for _, e := range entries {
		abs := project.Join(d.abs, e.Name())
		if !e.Type().IsRegular() || hidden(e.Name()) || written[strings.ToLower(abs)] {
			continue
		}
		m, ok, err := r.markerOf(abs)
		shown := path.Join(d.display, e.Name())
		switch {
		case err != nil:
			return nil, DisplayError(shown, err)
		case ok && r.flagged(m):
			out = append(out, stray{d: d, abs: abs, shown: shown, m: m})
		}
	}
	return out, nil
}

// flagged reports a marker a stray file is reported for: a selected package's, or one naming no
// package of the project, a runtime's whether or not the build writes into its directory (DECISIONS 569).
func (r *run) flagged(m marker) bool {
	if m.runtime {
		return true
	}
	return r.selects(m.name) || !r.inProject(m.name)
}

// inProject reports a package of the project, selected or not.
func (r *run) inProject(pkg string) bool {
	return project.UnitIndex(r.s.units, pkg) >= 0
}

// markerOf is what the generated-file marker of the file abs names: the package of a code
// marker's directory or of a $schema's qualified type, or a runtime; false for a file with none.
func (r *run) markerOf(abs string) (marker, bool, error) {
	if path.Ext(abs) == ir.JSONExt {
		data, err := r.p.fs.ReadFile(abs)
		if err != nil {
			return marker{}, false, ignoreGone(err)
		}
		schema, ok := jsonSchema(data, wire.SchemaPattern)
		return schemaMarker(schema), ok, nil
	}
	if path.Ext(abs) == types.BinaryDataExt {
		return r.binMarker(abs)
	}
	head, err := r.readHead(abs)
	if err != nil {
		return marker{}, false, ignoreGone(err)
	}
	m, ok := lineMarker(firstLine(head), path.Base(abs))
	return m, ok, nil
}

// lineMarker is the marker a file named base carries on its first line: a code marker's directory or a runtime; the # form of SH-05 only on a file named as SH-02 names a bash or env output, so a canon.outputs is never a stray (CODEGEN.md §2.4).
func lineMarker(line []byte, base string) (marker, bool) {
	if m := markerDir.FindSubmatch(line); m != nil {
		return marker{name: dotted(string(m[1]))}, true
	}
	if m := markerRuntime.FindSubmatch(line); m != nil {
		return marker{name: string(m[1]), runtime: true}, true
	}
	if m := markerShell.FindSubmatch(line); m != nil && shellName(base) {
		return marker{name: dotted(string(m[1]))}, true
	}
	return marker{}, false
}

// markerShellPattern is shgen.MarkerFormat as a pattern: its directory any text, the rest literal (SH-05).
func markerShellPattern() string {
	head, tail, _ := strings.Cut(strings.TrimSuffix(shgen.MarkerFormat, lineEnd), fmtDirVerb)
	return "^" + regexp.QuoteMeta(head) + "(.+)" + regexp.QuoteMeta(tail) + "$"
}

// shellName reports a visible name of SH-02's forms: at least one character before .sh or .env, none a dot first; .env and .env.<word> are hidden, so never scanned.
func shellName(base string) bool {
	return !hidden(base) && check.ShellOutName(base)
}

// ignoreGone is err, nil when the file is gone meanwhile: it is no stray then.
func ignoreGone(err error) error {
	if cannotExist(err) {
		return nil
	}
	return err
}

// binMarker is the marker of the binary data file abs: read whole through FS.ReadFile, of which binwire.Marker examines at most MarkerBytes (BINARY.md §9); it names the identifier's package.
func (r *run) binMarker(abs string) (marker, bool, error) {
	data, err := r.p.fs.ReadFile(abs)
	if err != nil {
		return marker{}, false, ignoreGone(err)
	}
	schema, ok := binwire.Marker(data)
	return schemaMarker(schema), ok, nil
}

// schemaMarker is the marker of a data file whose schema identifier is schema: its qualified type's package.
func schemaMarker(schema string) marker {
	typ, _, _ := strings.Cut(schema, schemaTypeSep)
	return marker{name: typ[:max(strings.LastIndex(typ, qnameSep), 0)]}
}
