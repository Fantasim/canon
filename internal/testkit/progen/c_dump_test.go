package progen_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	suiteCDump      = "cdump"
	shortCDump      = 3
	cRecDepth       = 3
	cRecFan         = 2
	cRecNodeCases   = 3
	cNone           = "none"
	cTempPattern    = "progen-c-*"
	cLayoutTest     = "TestLayoutReadBackProjects"
	cLayoutPackage  = modulePrefix + "internal/gen/c/layout"
	cLayoutFlag     = "-clayout.projects="
	cLayoutSaid     = "values read back from the given projects"
	cStandardSuffix = "-std=c99"
	cNegZero64      = "f8000000000000000 "
	cNegZero32      = "f80000000 "
	cZero64         = "f0000000000000000 "
	cZero32         = "f00000000 "
	cZerosDump      = ".rec.zeros\n[" + cNegZero64 + cZero64 + "]\n"
	cSourceSuffix   = ".gen.c"
	cBinRuntime     = "canon_c_bin.c"
	cHollowName     = ".hollow"
	cHeldName       = ".held"
	cTrapsArg       = "traps"
	cPastProbe      = " parampast "
	cTrapFlag       = "-DCANON_C_TRAP()=exit(3)"
	cTrapInclude    = "stdlib.h"
	cTrapStatus     = 3
)

// cbuilt is a program of the C suite: its project on disk, built for emit c alone.
type cbuilt struct {
	p *bprog
	b *bbuilt
}

// CODEGEN.md §8a.11 CT-02, CT-12 over generated programs (ADR-0030 §7.3, owed 11): each compiles clean, its drivers print DumpValue, clayout reads it back.
func TestCDump(t *testing.T) {
	rows := c99Rows(t)
	for i := range rows {
		rows[i].Flags = append(slices.Clone(rows[i].Flags), "-include", cTrapInclude, cTrapFlag)
	}
	from, to := cases(shortCDump)
	var dirs []string
	var built []cbuilt
	for i := from; i < to; i++ {
		p := genCProgram(caseSeed(suiteCDump, i), i)
		dir := writeCProgram(t, p)
		b, err := buildCProgram(dir)
		if err != nil {
			t.Fatalf("%s case %d seed %d: %v\n%s", suiteCDump, i, p.seed, err, clip(cSources(p)))
		}
		dirs, built = append(dirs, dir), append(built, cbuilt{p, b})
	}
	t.Run("programs", func(t *testing.T) {
		for k, x := range built {
			t.Run(x.p.name, func(t *testing.T) {
				t.Parallel()
				announce(suiteCDump, t.Name(), x.p.i, x.p.seed)
				cDumpCase(t, x, rows[k%len(rows)])
			})
		}
	})
	t.Run("layout", func(t *testing.T) {
		t.Parallel()
		cReadBack(t, dirs)
	})
}

// c99Rows are gcc's and clang's C99 rows.
func c99Rows(t *testing.T) []cc.Row {
	t.Helper()
	rows := slices.DeleteFunc(cc.StandardRows(t), func(r cc.Row) bool { return !strings.HasSuffix(r.Name, cStandardSuffix) })
	if len(rows) == 0 {
		t.Fatal("no C99 row")
	}
	return rows
}

// writeCProgram writes program p in a directory the test removes.
func writeCProgram(t *testing.T, p *bprog) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range p.files { //canon:unordered each file alone
		if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// buildCProgram builds the project at dir for emit c, as buildBin does for the readers' targets.
func buildCProgram(dir string) (*bbuilt, error) {
	return buildTargets(dir, nil, nil, []ir.Target{ir.TargetC})
}

// cSources are p's sources, for a failure.
func cSources(p *bprog) string {
	return p.files[p.name+"/"+p.name+canonExt] + p.files[p.name+"/rec/rec"+canonExt] + p.files[p.name+"/hollow/hollow"+canonExt] +
		p.files[p.name+"/held/held"+canonExt] + p.files[p.name+"/filed/filed"+canonExt]
}

// cDumpCase compiles every C output of x with row, and per package with values links its baked emit's driver and compares what it
// prints with binwire.DumpValue.
func cDumpCase(t *testing.T, x cbuilt, row cc.Row) {
	t.Helper()
	dir := t.TempDir()
	var objs []string
	for _, name := range cOutputs(x.b) {
		if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(name)), x.b.out[name]); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range cOutputs(x.b) {
		if strings.HasSuffix(name, cSourceSuffix) || path.Base(name) == cBinRuntime { // the one data emit's runtime
			objs = append(objs, cc.Object(t, dir, row, name))
		}
	}
	driven := 0
	for _, p := range x.b.pkgs {
		for _, e := range p.Emits {
			if e.Target != ir.TargetC || e.Mode != ir.ModeBaked || len(p.Values) == 0 {
				continue
			}
			cDriven(t, cTree{x, dir, row, objs}, ir.CopyOf(x.b.proj, p, e), e)
			driven++
		}
	}
	if driven == 0 {
		t.Errorf("%s: no package with values has an emit c", x.p.name)
	}
}

// cOutputs are b's outputs by path, in name order.
func cOutputs(b *bbuilt) []string {
	var out []string
	for name := range b.out { //canon:unordered sorted below
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// cTree is a program's C outputs written under dir and compiled with row into objs.
type cTree struct {
	x    cbuilt
	dir  string
	row  cc.Row
	objs []string
}

// cDriven builds view's driver beside its header, runs it and compares its output.
func cDriven(t *testing.T, tr cTree, view *ir.Package, e *ir.Emit) {
	t.Helper()
	x, dir, row, objs := tr.x, tr.dir, tr.row, tr.objs
	drv, err := cgen.DriverSource(view, e)
	if err != nil {
		t.Fatalf("%s: DriverSource: %v\n%s", view.Name, err, clip(cSources(x.p)))
	}
	last := view.Name[strings.LastIndex(view.Name, ".")+1:]
	i := slices.IndexFunc(cOutputs(x.b), func(n string) bool { return path.Base(n) == last+cSourceSuffix && strings.HasPrefix(n, e.Dir+"/") })
	if i < 0 {
		t.Fatalf("%s: no %s%s under %s", view.Name, last, cSourceSuffix, e.Dir)
	}
	src := path.Join(path.Dir(cOutputs(x.b)[i]), drv[0].Path)
	if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(src)), drv[0].Content); err != nil {
		t.Fatal(err)
	}
	obj := cc.Object(t, dir, row, src)
	prog := filepath.Join(dir, "drv_"+strings.ReplaceAll(view.Name, ".", "_")+"_"+strconv.Itoa(len(objs)))
	if out, err := command(dir, os.Environ(), binDriverTimeout, row.Compiler, append(append([]string{obj}, objs...), outputFlag, prog)...); err != nil {
		t.Fatalf("%s: link: %v\n%s", view.Name, err, clip(string(out)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), binDriverLimit)
	defer cancel()
	got, err := exec.CommandContext(ctx, prog).Output()
	if err != nil {
		t.Errorf("%s seed %d: the driver: %v\n%s\n%s", view.Name, x.p.seed, err, clip(string(got)), clip(cSources(x.p)))
		return
	}
	if strings.HasSuffix(view.Name, ".rec") && !strings.Contains(string(got), cZerosDump) {
		t.Errorf("%s seed %d: C does not keep the sign of -0.0 (CT-01: floats bit for bit)", view.Name, x.p.seed)
	}
	// DumpValue is the node of the value's bytes, where -0.0 is written +0.0 (BINARY.md §4.1); C bakes the value.
	bytes := strings.NewReplacer(cNegZero64, cZero64, cNegZero32, cZero32).Replace(string(got))
	if want := cWant(t, view, e); bytes != want {
		t.Errorf("%s seed %d: the C driver differs from DumpValue: %s\n%s", view.Name, x.p.seed, cFirstDiff(bytes, want), clip(cSources(x.p)))
	}
	if strings.HasSuffix(view.Name, cHollowName) || strings.HasSuffix(view.Name, cHeldName) {
		cTraps(t, prog, view.Name)
	}
}

// cTraps runs every probe driver prog of package name lists, each a process of its own that must stop at the trap cTrapFlag gives it, which no crash handler takes a second to read as it does an abort; one passes each function of codes a value past their type (CT-14; DECISIONS 781 (1)).
func cTraps(t *testing.T, prog, name string) {
	t.Helper()
	list, err := exec.Command(prog, cTrapsArg).Output()
	if err != nil || !strings.Contains(string(list), cPastProbe) {
		t.Fatalf("%s: traps: %v\n%s", name, err, list)
	}
	for line := range strings.Lines(string(list)) {
		at, _, _ := strings.Cut(line, " ")
		var exit *exec.ExitError
		if err := exec.Command(prog, at).Run(); !errors.As(err, &exit) || exit.ExitCode() != cTrapStatus {
			t.Errorf("%s: probe %s did not trap: %v", name, strings.TrimSpace(line), err)
		}
	}
}

// cWant is what view's driver prints: per value e selects, its name line and binwire.DumpValue's dump.
func cWant(t *testing.T, view *ir.Package, e *ir.Emit) string {
	t.Helper()
	m, failed := ir.DataMethods(view)
	var b strings.Builder
	for _, v := range view.Values {
		if e.Values != nil && !slices.Contains(e.Values, v.Name) {
			continue
		}
		dump := binwire.DumpValue(view, &v.Type, v.V, m)
		if dump == "" {
			t.Errorf("%s.%s: DumpValue is \"\": no oracle", view.Name, v.Name)
		}
		fmt.Fprintf(&b, "== %s.%s\n%s\n", view.Name, v.Name, dump)
	}
	if err := failed(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// cFirstDiff is the first line where got and want differ.
func cFirstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return fmt.Sprintf("line %d is %q, want %q", i+1, g[i], w[i])
		}
	}
	return fmt.Sprintf("%d lines, want %d", len(g), len(w))
}

// cReadBack runs clayout's read-back over the projects at dirs (CT-12): its reader is that package's test code.
func cReadBack(t *testing.T, dirs []string) {
	t.Helper()
	fixture.TestInputs(t, cLayoutPackage)
	out, err := command(".", os.Environ(), binDriverTimeout, goTool, "test", "-count=1", "-v", "-run", "^"+cLayoutTest+"$", cLayoutPackage, cLayoutFlag+strings.Join(dirs, ","))
	if err != nil || !strings.Contains(string(out), cLayoutSaid) {
		t.Errorf("clayout's read-back: %v\n%s", err, clip(string(out)))
	}
}
