package golden

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/build"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// The C drivers over a built project (ADR-0030 §7.8, CT-02): the same drivers and reference as TestCValues, the generated files and objects being the project's own.
const (
	cProjectFlag   = "crun.project"
	cProjectUsage  = "a built project directory (its project.canon inside): TestCValuesProject runs the C driver of each package with a baked emit c against binwire.DumpValue (data emits are left out)"
	cObjectsFlag   = "crun.objects"
	cObjectsUsage  = "the directory of the objects of every .gen.c of -" + cProjectFlag + ", linked with each driver"
	cInclude       = "-I"
	cObjectGlob    = "*.o"
	cFixture       = "testdata/crun/project.txtar"
	cFixtureEdited = "2654435769"
	cFixtureWrong  = "2654435768"
	cRowFmt        = "crun %s %d values %d bytes"
	cTotalFmt      = "crun %d packages compared, %d of types mode with no value, %d data emits left to TestRealBinaryVerdicts"
	cLineFmt       = "line %d is\n%s\nwant\n%s"
	cLineShown     = 400
	cNegZeros      = "own.zeros\n{f8000000000000000 f0000000000000000 f80000000 }\n"
)

// cZeroes maps a driver's negative zeros to positive ones: DumpValue writes -0.0 as +0.0 (DECISIONS 765).
var cZeroes = strings.NewReplacer("f8000000000000000 ", "f0000000000000000 ", "f80000000 ", "f00000000 ")

var (
	cProject = flag.String(cProjectFlag, "", cProjectUsage)
	cObjects = flag.String(cObjectsFlag, "", cObjectsUsage)
)

// cBuilt is a package of a built project with a baked emit c, and the directory the build wrote it in.
type cBuilt struct {
	cPackage
	dir string
}

// builtCPackages are the packages of the built project at dir with a baked emit c, in the project's order, how many emits c are of types mode, which hold no value to read, and how many of data mode, whose files TestRealBinaryVerdicts reads.
func builtCPackages(t *testing.T, dir string) ([]cBuilt, int, int) {
	t.Helper()
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := layoutOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, _, err := readProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	at, typed, data := roundTripper{layout: layout}, 0, 0
	var out []cBuilt
	for _, pkg := range a.IR() {
		for _, e := range pkg.Emits {
			switch {
			case e.Target != ir.TargetC:
			case e.Mode == ir.ModeData:
				data++
			case e.Mode != ir.ModeBaked:
				typed++
			default:
				c := cBuilt{dir: filepath.FromSlash(at.placed(t, e).Abs)}
				c.view, c.e, c.stem = ir.CopyOf(proj, pkg, e), e, pkg.Name[strings.LastIndex(pkg.Name, ".")+1:]
				out = append(out, c)
			}
		}
	}
	return out, typed, data
}

// dump is what c's driver prints, compiled on row against the header the build wrote and linked with objs.
func (c cBuilt) dump(t *testing.T, row cc.Row, objs []string) string {
	t.Helper()
	drv, err := cgen.DriverSource(c.view, c.e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("DriverSource wrote %d files: %v", len(drv), err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string][]byte{drv[0].Path: drv[0].Content})
	args := append([]string{cc.Object(t, dir, row, drv[0].Path, cInclude, c.dir)}, objs...)
	prog := filepath.Join(dir, cProgram)
	if out, err := exec.Command(row.Compiler, append(args, cLinkOut, prog)...).CombinedOutput(); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	var stderr bytes.Buffer
	run := exec.Command(prog)
	run.Stderr = &stderr
	out, err := run.Output()
	if err != nil {
		t.Errorf("run: %v\n%s", err, stderr.String())
	}
	return string(out)
}

// dumpDiff is the first line where got and want differ, each cut around the difference; "" for equal texts.
func dumpDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl == wl && i < min(len(g), len(w)) {
			continue
		}
		at := 0
		for at < min(len(gl), len(wl)) && gl[at] == wl[at] {
			at++
		}
		return fmt.Sprintf(cLineFmt, i+1, around(gl, at), around(wl, at))
	}
	return ""
}

// around is the cLineShown bytes of s about at.
func around(s string, at int) string {
	from := max(0, at-cLineShown/2)
	return s[from:min(len(s), from+cLineShown)]
}

// cObjectRow is the row a project's drivers are built on, clang's C99.
func cObjectRow(t *testing.T) cc.Row {
	t.Helper()
	rows := cHosted(t)
	return rows[len(rows)-1]
}

// CODEGEN.md §8a.11 CT-01, CT-02, CONFORMANCE.md §9.2, ADR-0030 §7.8: for every package of a built project with a baked emit c, the driver, linked with the project's own C objects, dumps every value as binwire.DumpValue does. Skipped without -crun.project (make check); tools/realdata-compile.sh passes it with C_PATCH.
func TestCValuesProject(t *testing.T) {
	if *cProject == "" {
		t.Skip("no -" + cProjectFlag)
	}
	dir, err := filepath.Abs(*cProject)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := filepath.Glob(filepath.Join(*cObjects, cObjectGlob))
	if err != nil || len(objs) == 0 {
		t.Fatalf("no object in %q: %v", *cObjects, err)
	}
	pkgs, typed, data := builtCPackages(t, dir)
	if len(pkgs) == 0 {
		t.Fatalf("%s: no baked emit c (C_PATCH not applied?)", dir)
	}
	row := cObjectRow(t)
	for _, c := range pkgs {
		t.Run(c.view.Name, func(t *testing.T) {
			want := c.want(t)
			if diff := dumpDiff(cZeroes.Replace(c.dump(t, row, objs)), want); diff != "" {
				t.Error(diff)
			}
			t.Logf(cRowFmt, c.view.Name, strings.Count("\n"+want, "\n"+cBlockHead), len(want))
		})
	}
	t.Logf(cTotalFmt, len(pkgs), typed, data)
}

// ADR-0030 §7.8: the project entry reads a built project (the fixture, a package and its importer) as TestCValues reads the examples, and sees one changed value in a generated file.
func TestCValuesProjectEntry(t *testing.T) {
	row := cObjectRow(t)
	dir, p := openProject(t, cFixture)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetC}})
	if err != nil || res.Check.Summary.Errors > 0 {
		t.Fatalf("build: %v, %+v", err, res.Check.Findings)
	}
	pkgs, typed, data := builtCPackages(t, dir)
	if len(pkgs) != 2 || typed != 1 || data != 0 {
		t.Fatalf("%d baked packages, %d types ones and %d data ones, want 2, 1 and 0", len(pkgs), typed, data)
	}
	objects := func() []string {
		var objs []string
		for _, c := range pkgs {
			objs = append(objs, cc.Object(t, c.dir, row, c.stem+cSourceSuffix))
		}
		return objs
	}
	objs := objects()
	for i, c := range pkgs {
		got := c.dump(t, row, objs)
		if diff := dumpDiff(cZeroes.Replace(got), c.want(t)); diff != "" {
			t.Errorf("%s: %s", c.view.Name, diff)
		}
		if i == 0 && !strings.Contains(got, cNegZeros) {
			t.Errorf("a negative zero lost its sign (DECISIONS 765):\n%s", got)
		}
	}
	for _, suffix := range []string{cSourceSuffix, cHeaderSuffix} {
		name := filepath.Join(pkgs[0].dir, pkgs[0].stem+suffix)
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, bytes.ReplaceAll(text, []byte(cFixtureEdited), []byte(cFixtureWrong)), filePerm); err != nil {
			t.Fatal(err)
		}
	}
	if diff := dumpDiff(cZeroes.Replace(pkgs[0].dump(t, row, objects())), pkgs[0].want(t)); diff == "" {
		t.Error("an edited value reads as binwire.DumpValue says")
	}
}
