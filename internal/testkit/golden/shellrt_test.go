package golden

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/types"
)

// The shell round trip (ADR-0029 §5.4, GOLDEN-SHRUN): real shells read each golden, and the reference of SHELL.md §4 judges them.
const (
	shellFixtureProject  = "testdata/shellrt/project.txtar"
	shellFixtureExpected = "testdata/shellrt/expected"
	shellFixtureName     = "fixture"
	procsName            = "GOMAXPROCS=%d"
	scratchBash          = "scratch.sh"
	scratchEnv           = "scratch.env"
	declareMark          = "declare -g"
	docRows              = "rows"
	docValue             = "value"
	shellExt             = ".sh"
	envExt               = ".env"
	bashLogFmt           = "bash %s (%s)"
	sourcedFmt           = "sourced by %s: %s"
	diffFmt              = "%s: %s, want %s"
	notDefinedFmt        = "%s: not defined"
	extraFmt             = "%s: defined, not in SHELL.md's names"
	orderFmt             = "the lines are not in SH-07's order"
	envCollectionFmt     = "%s: a collection in an env file (SH-13)"
	nodeFmt              = "util.parseEnv: %s: %s, want %s"
	nodeCountFmt         = "util.parseEnv read %d variables, ReadEnv %d"
	toolFmt              = "%s: %s"
	noEmitFmt            = "%s: no emit json golden of the let %s, listed in MANIFEST (SH-04)"
	notListedFmt         = "%s: the shell file is not listed in MANIFEST"
	notBuiltFmt          = "%s: written by the build but not listed in MANIFEST"
	nothingBuiltFmt      = "the build wrote no output"
	notSameFmt           = "%s: the build differs from its golden (DOCTRINE §5)"
	shortLen             = 60
)

var (
	// shellFixtureSelectors are the packages of the fixture project.
	shellFixtureSelectors = []string{"demo", "demo.flat"}
	// shellTargets are the targets a shell example's goldens come from.
	shellTargets = []canon.Target{canon.TargetBash, canon.TargetEnv, canon.TargetJSON}
	// shellProcs are the GOMAXPROCS values every output is built under (IMPLEMENTATION-PLAN §7.5).
	shellProcs = []int{1, 8}
)

// shellFile is one bash or env file a package's emit writes.
type shellFile struct {
	pkg             *ir.Package
	e               *ir.Emit
	display, golden string
	letTypes        map[string]types.Type // the declared type of each public let of pkg, which its value's type may not say (none)
}

// isShellGolden is whether a MANIFEST golden is named as SH-02 names a bash or an env file.
func isShellGolden(golden string) bool {
	base := path.Base(golden)
	return strings.HasSuffix(base, shellExt) || strings.HasSuffix(base, envExt) || strings.HasPrefix(base, envExt)
}

// shellFiles are the bash and env files of the selected packages' emits, each listed in MANIFEST.
func (r roundTripper) shellFiles(t *testing.T) []shellFile {
	t.Helper()
	a, err := r.p.Analyze(context.Background(), r.selectors)
	if err != nil {
		t.Fatal(err)
	}
	selected := a.Selected()
	var files []shellFile
	for _, pkg := range a.IR() {
		if !slices.Contains(selected, pkg.Name) {
			continue
		}
		for _, e := range pkg.Emits {
			if e.Target != ir.TargetBash && e.Target != ir.TargetEnv {
				continue
			}
			at, ok := r.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, ""))
			if !ok || !slices.ContainsFunc(r.entries, func(m manifestEntry) bool { return m.display == at.Display }) {
				t.Fatalf(notListedFmt, e.Out)
			}
			files = append(files, shellFile{pkg, e, at.Display, manifestGolden(at.Display), letTypes(a.Program(), pkg.Name)})
		}
	}
	return files
}

// letTypes is the declared type of each let of the package path in prog.
func letTypes(prog *check.Program, path string) map[string]types.Type {
	out := map[string]types.Type{}
	for _, p := range prog.Packages {
		if p.Path != path {
			continue
		}
		for _, o := range p.Decls {
			if o.Kind() == check.ObjLet {
				out[o.Name()] = o.Type()
			}
		}
	}
	return out
}

// selection is the lets and the consts a bash or env emit writes (SH-04): every public const, then every public let, or the names of values in its order.
func selection(p *ir.Package, e *ir.Emit) (lets []*ir.Value, consts []string) {
	if e.Values == nil {
		for _, c := range p.Consts {
			consts = append(consts, c.Name)
		}
		return p.Values, consts
	}
	for _, name := range e.Values {
		if i := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == name }); i >= 0 {
			lets = append(lets, p.Values[i])
			continue
		}
		consts = append(consts, name)
	}
	return lets, consts
}

// shellRef is the reference of one shell file: the names it must define, and the const names it may define besides.
type shellRef struct {
	f      shellFile
	vars   *shellVars
	consts []string
}

// reference is the reference of f: each selected let's emit json golden read with the let's type, then SHELL.md §4 applied (ADR-0029 §5.4).
func (r roundTripper) reference(t *testing.T, f shellFile) shellRef {
	t.Helper()
	lets, consts := selection(f.pkg, f.e)
	dec := newDecoder(t)
	var decls []refDecl
	for _, v := range lets {
		typ := f.letTypes[v.Name]
		decls = append(decls, refDecl{v.Name, typ, dec.value(typ, r.letJSON(t, f.pkg, v.Name), wireCtx{})})
	}
	ref := shellRef{f: f, vars: referenceVars(t, decls, f.e.Prefix)}
	for _, c := range consts {
		ref.consts = append(ref.consts, f.e.Prefix+upperSnake(c))
	}
	return ref
}

// letJSON is the value of the let's first emit json golden that MANIFEST lists: the document's rows, else its value.
func (r roundTripper) letJSON(t *testing.T, pkg *ir.Package, let string) *jnode {
	t.Helper()
	mates, err := r.jsonGoldens(pkg, let)
	if err != nil {
		t.Fatal(err)
	}
	for _, mate := range mates {
		if !slices.ContainsFunc(r.entries, func(e manifestEntry) bool { return e.golden == mate }) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.expected, filepath.FromSlash(mate)))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := parseJSON(data)
		if err != nil {
			t.Fatalf(toolFmt, mate, err)
		}
		if rows := doc.get(docRows); rows != nil {
			return rows
		}
		return doc.get(docValue)
	}
	t.Fatalf(noEmitFmt, pkg.Name, let)
	return nil
}

// isConst is whether name is one a selected const writes: its name, or below it.
func (s shellRef) isConst(name string) bool {
	return slices.ContainsFunc(s.consts, func(base string) bool { return name == base || strings.HasPrefix(name, base+nameSep) })
}

// shortText is s quoted, cut to shortLen bytes, with its length when cut.
func shortText(s string) string {
	if len(s) > shortLen {
		return strconv.Quote(s[:shortLen]) + "... (" + strconv.Itoa(len(s)) + " bytes)"
	}
	return strconv.Quote(s)
}

// describe is v printed with its bytes quoted.
func describe(v shell.Var) string {
	if v.Kind == shell.KindScalar {
		return "scalar " + shortText(v.Value)
	}
	var b strings.Builder
	b.WriteString("array")
	for _, e := range v.Elems {
		b.WriteString(" [" + shortText(e.Key) + "]=" + shortText(e.Value))
	}
	return b.String()
}

// diffVars is what differs between a sourced file and the reference: a name missing or extra, another kind, other bytes, other elements.
func (s shellRef) diffVars(res shell.Result) []string {
	var probs []string
	for _, name := range slices.Sorted(maps.Keys(s.vars.vars)) {
		want, got := s.vars.vars[name], res.Vars[name]
		_, ok := res.Vars[name]
		switch {
		case !ok:
			probs = append(probs, fmt.Sprintf(notDefinedFmt, name))
		case got.Kind != want.Kind || got.Value != want.Value || !slices.Equal(got.Elems, want.Elems):
			probs = append(probs, fmt.Sprintf(diffFmt, name, describe(got), describe(want)))
		}
	}
	for _, name := range res.Names {
		if _, ok := s.vars.vars[name]; !ok && !s.isConst(name) {
			probs = append(probs, fmt.Sprintf(extraFmt, name))
		}
	}
	return probs
}

// bashProblems sources data in bash, and in dash and busybox when it holds no collection (SH-21).
func (s shellRef) bashProblems(t *testing.T, tools shell.Tools, data []byte) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), scratchBash)
	writeTestFile(t, file, data)
	tl := []shell.Tool{tools.Bash}
	if !bytes.Contains(data, []byte(declareMark)) {
		tl = append(tl, tools.Dash, tools.Busybox)
	}
	var probs []string
	for _, tool := range tl {
		if !tool.Found() { // busybox, the one optional row (ADR-0029 §5.1)
			continue
		}
		t.Logf(sourcedFmt, tool.Name, s.f.golden)
		for _, p := range s.diffVars(shell.Source(t, tool, file)) {
			probs = append(probs, fmt.Sprintf(toolFmt, tool.Name, p))
		}
	}
	return probs
}

// diffEntries is what differs between the lines of an env file and the reference's, name by name, then in order.
func diffEntries(got, want []shell.Entry) []string {
	var probs []string
	gm := map[string]string{}
	for _, g := range got {
		gm[g.Name] = g.Value
	}
	wm := map[string]string{}
	for _, w := range want {
		wm[w.Name] = w.Value
		switch v, ok := gm[w.Name]; {
		case !ok:
			probs = append(probs, fmt.Sprintf(notDefinedFmt, w.Name))
		case v != w.Value:
			probs = append(probs, fmt.Sprintf(diffFmt, w.Name, shortText(v), shortText(w.Value)))
		}
	}
	for _, g := range got {
		if _, ok := wm[g.Name]; !ok {
			probs = append(probs, fmt.Sprintf(extraFmt, g.Name))
		}
	}
	if len(probs) == 0 && !slices.Equal(got, want) {
		probs = append(probs, orderFmt)
	}
	return probs
}

// envProblems reads data with the Go reader of rule B and with util.parseEnv, and compares it with the reference's scalars in order.
func (s shellRef) envProblems(t *testing.T, tools shell.Tools, data []byte) []string {
	t.Helper()
	entries, err := shell.ReadEnv(data)
	if err != nil {
		return []string{err.Error()}
	}
	var got, want []shell.Entry
	for _, e := range entries {
		if _, ok := s.vars.vars[e.Name]; ok || !s.isConst(e.Name) {
			got = append(got, e)
		}
	}
	for _, name := range s.vars.order {
		v := s.vars.vars[name]
		if v.Kind != shell.KindScalar {
			return []string{fmt.Sprintf(envCollectionFmt, name)}
		}
		want = append(want, shell.Entry{Name: name, Value: v.Value})
	}
	return append(diffEntries(got, want), s.nodeProblems(t, tools, data, entries)...)
}

// nodeProblems compares util.parseEnv's reading of data with ReadEnv's entries.
func (s shellRef) nodeProblems(t *testing.T, tools shell.Tools, data []byte, entries []shell.Entry) []string {
	t.Helper()
	parsed := shell.ParseEnv(t, tools.Node, data)[0]
	var probs []string
	if len(parsed) != len(entries) {
		probs = append(probs, fmt.Sprintf(nodeCountFmt, len(parsed), len(entries)))
	}
	for _, e := range entries {
		if v, ok := parsed[e.Name]; !ok || v != e.Value {
			probs = append(probs, fmt.Sprintf(nodeFmt, e.Name, shortText(v), shortText(e.Value)))
		}
	}
	return probs
}

// problems is what differs between data, read as the shell file of s, and the reference.
func (s shellRef) problems(t *testing.T, tools shell.Tools, data []byte) []string {
	t.Helper()
	if s.f.e.Target == ir.TargetEnv {
		return s.envProblems(t, tools, data)
	}
	return s.bashProblems(t, tools, data)
}

// shellSite is one project whose shell goldens are round-tripped: the example, or the fixture.
type shellSite struct {
	name    string
	rt      roundTripper
	rebuild func(t *testing.T) map[string][]byte // what a build of the shell and json targets writes, by display path
}

// outputsOf is every output of res by display path.
func outputsOf(t *testing.T, res *canon.BuildResult, proj string, roots map[string]string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, o := range res.Outputs {
		src, ok := resolveDisplay(o.Path, proj, roots)
		if !ok {
			t.Fatalf("%s: unknown root", o.Path)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		out[o.Path] = data
	}
	return out
}

// sameBuild builds the site under GOMAXPROCS procs and compares every output with its golden (DOCTRINE §5, IMPLEMENTATION-PLAN §7.5).
func (s shellSite) sameBuild(t *testing.T, procs int) {
	t.Helper()
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
	built := s.rebuild(t)
	if len(built) == 0 {
		t.Fatal(nothingBuiltFmt)
	}
	for _, display := range slices.Sorted(maps.Keys(built)) {
		i := slices.IndexFunc(s.rt.entries, func(e manifestEntry) bool { return e.display == display })
		if i < 0 {
			t.Errorf(notBuiltFmt, display)
			continue
		}
		want, err := os.ReadFile(filepath.Join(s.rt.expected, filepath.FromSlash(s.rt.entries[i].golden)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(built[display], want) {
			t.Errorf(notSameFmt, display)
		}
	}
}

// verify builds the site under each GOMAXPROCS, then reads each shell golden with the real tools against its reference.
func (s shellSite) verify(t *testing.T, tools shell.Tools) {
	t.Helper()
	for _, procs := range shellProcs {
		t.Run(fmt.Sprintf(procsName, procs), func(t *testing.T) { s.sameBuild(t, procs) })
	}
	for _, f := range s.rt.shellFiles(t) {
		t.Run(f.golden, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(s.rt.expected, filepath.FromSlash(f.golden)))
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range s.rt.reference(t, f).problems(t, tools, data) {
				t.Error(p)
			}
		})
	}
}

// ADR-0029 §5.4, SHELL.md SH-08 to SH-13, SH-21, SH-22: every bash and env golden is read back by real shells (bash; dash and busybox when it holds no collection), or by the readers of rule B, and every name's bytes equal those the reference gives for the emit json golden of the same let; the build is the golden under GOMAXPROCS 1 and 8.
func TestShellRoundTrip(t *testing.T) {
	tools := shell.Find(t)
	t.Logf(bashLogFmt, tools.Bash.Version, tools.Bash.Path)
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Run(shellFixtureName, func(t *testing.T) { fixtureSite(t).verify(t, tools) })
	sites := exampleSites(t, root)
	for _, s := range sites {
		t.Run(s.name, func(t *testing.T) { s.verify(t, tools) })
	}
	t.Logf("%d examples with a shell output", len(sites))
}

// ADR-0029 §5.4, DECISIONS 201: the fixture's goldens are the build's (-update rewrites them and MANIFEST), its lock included.
func TestShellFixtureGoldens(t *testing.T) {
	dir, p := openProject(t, shellFixtureProject)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: shellTargets})
	if err != nil || res.Check.Summary.Errors > 0 {
		t.Fatalf("build: %v, %+v", err, res.Check.Findings)
	}
	roots := map[string]string{genDir: filepath.Join(dir, genDir)}
	listed := compareManifest(t, shellFixtureExpected, dir, roots, res)
	checkNothingUnlisted(t, res, listed)
	checkNothingUnwritten(t, res, listed)
}
