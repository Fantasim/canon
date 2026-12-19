package golden

import (
	"context"
	"flag"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// The shell round trip over a built project (ADR-0029 §5.5, REALDATA-SH): the same reference and readers as TestShellRoundTrip, the goldens being the project's own outputs.
const (
	projectFlag     = "shellrt.project"
	projectUsage    = "a built project directory (its project.canon inside): TestShellRoundTripProject reads its bash and env outputs against their emit json twins"
	projectName     = "project"
	noShellFileFmt  = "%s: the project writes no bash or env file (SH_PATCH not applied?)"
	notBuiltPathFmt = "%s: %s is not written (the project is not built)"
	sameGoldenFmt   = "%s and %s would be one golden, %s"
	fixtureEdited   = "APP_SERVICE_PORT=8080"
	fixtureWrong    = "APP_SERVICE_PORT=8081"
	fixtureShell    = "gen/demo.sh"
)

var shellrtProject = flag.String(projectFlag, "", projectUsage)

// The refusals of the entry, a json twin that is not written (the reference's noEmitFmt) and a shell file the build did not write (notBuiltPathFmt), are t.Fatal paths a passing test cannot reach without a broken build; the reviewer checked both by hand (REALDATA-SH review).

// linkOutputs is the entries of the bash, env and emit json files the project's emits write, each linked under r.expected as MANIFEST names it, so the round trip reads a built project as it reads an example (it has no MANIFEST).
func (r roundTripper) linkOutputs(t *testing.T) []manifestEntry {
	t.Helper()
	a, err := r.p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	var entries []manifestEntry
	for _, pkg := range a.IR() {
		for _, e := range pkg.Emits {
			entries = r.linkEmit(t, seen, entries, pkg, e)
		}
	}
	return entries
}

// linkEmit is entries with the files one bash, env or emit json links.
func (r roundTripper) linkEmit(t *testing.T, seen map[string]string, entries []manifestEntry, pkg *ir.Package, e *ir.Emit) []manifestEntry {
	t.Helper()
	switch e.Target {
	case ir.TargetBash, ir.TargetEnv:
		at := r.placed(t, e)
		return r.link(t, seen, entries, at.Display, at.Abs, true)
	case ir.TargetJSON:
		values, err := ir.EmitValues(pkg, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range values {
			display, err := r.emitDisplay(e, v.Name, ir.JSONExt)
			if err != nil {
				t.Fatal(err)
			}
			entries = r.link(t, seen, entries, display, r.jsonAbs(t, e, v.Name), false)
		}
	}
	return entries
}

// placed is where the layout puts the file or directory e writes.
func (r roundTripper) placed(t *testing.T, e *ir.Emit) project.Path {
	t.Helper()
	at, ok := r.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, ""))
	if !ok {
		t.Fatal(e.Out)
	}
	return at
}

// jsonAbs is the file on disk an emit json writes value v at: its out entry in file mode, the value's file under it otherwise.
func (r roundTripper) jsonAbs(t *testing.T, e *ir.Emit, v string) string {
	t.Helper()
	at := r.placed(t, e)
	if check.JSONFile(e.Out) {
		return at.Abs
	}
	return path.Join(at.Abs, v+ir.JSONExt)
}

// link adds the file abs, shown as display, to entries with a symbolic link to it under r.expected; a json file that was not written is left out, a shell file that was not is fatal.
func (r roundTripper) link(t *testing.T, seen map[string]string, entries []manifestEntry, display, abs string, must bool) []manifestEntry {
	t.Helper()
	if _, err := os.Stat(filepath.FromSlash(abs)); err != nil {
		if must {
			t.Fatalf(notBuiltPathFmt, display, abs)
		}
		return entries
	}
	golden := manifestGolden(display)
	if prev, dup := seen[golden]; dup {
		if prev != display {
			t.Fatalf(sameGoldenFmt, prev, display, golden)
		}
		return entries
	}
	seen[golden] = display
	at := filepath.Join(r.expected, filepath.FromSlash(golden))
	if err := os.MkdirAll(filepath.Dir(at), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.FromSlash(abs), at); err != nil {
		t.Fatal(err)
	}
	return append(entries, manifestEntry{display, golden})
}

// projectSite opens the built project at dir for the round trip: its shell outputs, its json twins linked as goldens.
func projectSite(t *testing.T, dir string) shellSite {
	t.Helper()
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := layoutOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt := roundTripper{p: p, layout: layout, expected: t.TempDir()}
	rt.entries = rt.linkOutputs(t)
	return shellSite{name: projectName, rt: rt}
}

// ADR-0029 §5.5, §5.4, SHELL.md SH-08 to SH-13, SH-21, SH-22: every bash and env file a built project's emits write is read by the real shells and readers and compared with the reference of its emit json twins. Skipped without -shellrt.project (make check); tools/realdata-compile.sh passes it.
func TestShellRoundTripProject(t *testing.T) {
	if *shellrtProject == "" {
		t.Skip("no -" + projectFlag)
	}
	dir, err := filepath.Abs(*shellrtProject)
	if err != nil {
		t.Fatal(err)
	}
	tools := shell.Find(t)
	site := projectSite(t, dir)
	files := site.rt.shellFiles(t)
	if len(files) == 0 {
		t.Fatalf(noShellFileFmt, dir)
	}
	site.verifyFiles(t, tools, files)
}

// builtFixture is the fixture project built into a temporary directory, as a built project is, and the build's result.
func builtFixture(t *testing.T) (string, *canon.BuildResult) {
	t.Helper()
	dir, p := openProject(t, shellFixtureProject)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: shellTargets})
	if err != nil || res.Check.Summary.Errors > 0 {
		t.Fatalf("build: %v, %+v", err, res.Check.Findings)
	}
	return dir, res
}

// ADR-0029 §5.5: the project entry reads a built project (the fixture) as the example round trip does, and fails on an edited output.
func TestShellRoundTripProjectEntry(t *testing.T) {
	tools := shell.Find(t)
	dir, _ := builtFixture(t)
	site := projectSite(t, dir)
	files := site.rt.shellFiles(t)
	if len(files) == 0 {
		t.Fatalf(noShellFileFmt, dir)
	}
	site.verifyFiles(t, tools, files)
	path := filepath.Join(dir, filepath.FromSlash(fixtureShell))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), fixtureEdited) {
		t.Fatalf("%s: no %q to edit", fixtureShell, fixtureEdited)
	}
	edited := []byte(strings.Replace(string(data), fixtureEdited, fixtureWrong, 1))
	for _, f := range files {
		if f.display != fixtureShell {
			continue
		}
		if probs := site.rt.reference(t, f).problems(t, tools, edited); len(probs) == 0 {
			t.Errorf("%s: an edited output reads as its emit json twin says", f.display)
		}
	}
}
