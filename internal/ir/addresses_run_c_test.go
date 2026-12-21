package ir_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	addressesCSrc     = "probe_c.txt"
	addressesCProbe   = "probe.c"
	addressesCProject = "c.txtar"
	addressesCOut     = "gen/ca"
	addressesCStd     = "-std=c99"
	addressesCOpt     = "-O2"
	addressesCInc     = "-I"
	addressesCBin     = "probe_c"
	addressesCGenC    = "ca.gen.c"
	addressesCOutFlg  = "-o"
	// addressesCChecks pins the checks the C probe holds, so that deleting one from its source fails the test.
	addressesCChecks = 7
)

// TestCAddresses is CODEGEN.md §8a.10 CT-04 and DECISIONS 401 for C: in baked C, for one row of a coded table `Find(key)`, `At(i)`, `Get(id)` and `FindBy<F>` give equal handles, a keyed list's `Find` gives `At`'s handle, and a string's `ptr` is equal across calls (CS-10, CS-14, CS-07); built with gcc and clang at C99.
func TestCAddresses(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := addressesCBuild(t, filepath.Join(addressesDir, addressesCProject))
	addressesCopy(t, addressesCSrc, filepath.Join(dir, addressesCProbe))
	want := addressesWant(t, addressesCSrc, addressesCChecks)
	rows := 0
	for _, row := range cc.StandardRows(t) {
		if !strings.HasSuffix(row.Name, addressesCStd) {
			continue
		}
		rows++
		if got := addressesCRun(t, dir, row); got != want {
			t.Errorf("%s got:\n%s\nwant:\n%s", row.Name, got, want)
		}
	}
	if rows == 0 {
		t.Fatal("no C99 row")
	}
}

// addressesCRun builds the probe and the generated .gen.c of dir on row, runs the program and returns what it prints.
func addressesCRun(t *testing.T, dir string, row cc.Row) string {
	t.Helper()
	inc := []string{addressesCInc + addressesCOut}
	objs := []string{cc.Object(t, dir, row, addressesCProbe, append(inc, addressesCOpt)...)}
	objs = append(objs, cc.Object(t, dir, row, filepath.Join(addressesCOut, addressesCGenC), append(inc, addressesCOpt)...))
	bin := filepath.Join(dir, addressesCBin+filepath.Base(row.Compiler))
	if out, err := exec.Command(row.Compiler, append(objs, addressesCOutFlg, bin)...).CombinedOutput(); err != nil {
		t.Fatalf("link %s: %v\n%s", row.Name, err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatalf("run %s: %v", row.Name, err)
	}
	return string(out)
}

// addressesCBuild writes the project of the archive at path in a temp dir, analyzes it with no error, runs the C generator on each package's emit c (the build has no C target yet) and writes its files under the dir's addressesCOut.
func addressesCBuild(t *testing.T, path string) string {
	t.Helper()
	dir := writeCase(t, path)
	proj, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := proj.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res := a.Result(); res.Summary.Errors > 0 {
		t.Fatalf("findings:\n%s", renderFindings(t, res.Findings))
	}
	out := filepath.Join(dir, filepath.FromSlash(addressesCOut))
	if err := os.MkdirAll(out, e2eDirMode); err != nil {
		t.Fatal(err)
	}
	for _, p := range a.IR() {
		addressesCWrite(t, out, p)
	}
	return dir
}

// addressesCWrite runs the C generator on each of p's emit c and writes its files under out.
func addressesCWrite(t *testing.T, out string, p *ir.Package) {
	t.Helper()
	for _, e := range p.Emits {
		if e.Target != ir.TargetC {
			continue
		}
		files, err := cgen.Generate(p, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(out, f.Path), f.Content, e2eFileMode); err != nil {
				t.Fatal(err)
			}
		}
	}
}
