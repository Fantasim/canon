package ir_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	addressesTSSrc  = "probe_ts.txt"
	addressesData   = "da/out/items.cbin"
	addressesDataPk = "da"
	addressesTSOut  = "js"
	addressesTSMain = "probe.mjs"
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesTSChecks = 7
)

// TestStableAddressesTS is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) compiled and run in TypeScript: for one row `find(k) === at(i) === all[i]`, in a baked table, a baked keyed list and a binary data file read through open<V> (CODEGEN.md §8.3, D-TSBINROWS), and a second lookup gives the same row.
func TestStableAddressesTS(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
	addressesBin(t, dir)
	gen := filepath.Join(dir, e2eGenRoot)
	tc := tsc.Find(t)
	want := addressesWant(t, addressesTSSrc, addressesTSChecks)
	for _, c := range tc.Compilers {
		js := filepath.Join(gen, addressesTSOut+"-"+c.Name)
		args := append([]string{c.Script, "--outDir", js}, tsc.Args(tc.Typings, "bk.ts", "ty.ts", "da.ts")...)
		runIn(t, gen, exec.Command(tc.Node, args...))
		addressesCopy(t, addressesTSSrc, filepath.Join(js, addressesTSMain))
		if err := os.WriteFile(filepath.Join(js, addressesTSPkg), []byte(addressesTSType), e2eFileMode); err != nil {
			t.Fatal(err)
		}
		run := exec.Command(tc.Node, filepath.Join(js, addressesTSMain), filepath.Join(dir, filepath.FromSlash(addressesData)))
		if got := strings.Join(refRunOutput(t, gen, "", run), "\n") + "\n"; got != want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", c.Name, got, want)
		}
	}
}

// addressesBin writes the binary data file of package da's values beside its JSON, as gen/bin writes it: the project emits no bin of its own.
func addressesBin(t *testing.T, dir string) {
	t.Helper()
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pkgs := a.IR()
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == addressesDataPk })
	if i < 0 {
		t.Fatalf("no package %s", addressesDataPk)
	}
	files, err := bingen.Generate(pkgs[i], &ir.Emit{Target: ir.TargetBin})
	if err != nil || len(files) != 1 {
		t.Fatalf("%v, %d files", err, len(files))
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(addressesData)), files[0].Content, e2eFileMode); err != nil {
		t.Fatal(err)
	}
}
