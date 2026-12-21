package clayout_test

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

var updateRecords = flag.Bool("update", false, "rewrite testdata/records/ from the layout (CL-22)")

const recordsDir = "testdata/records"

// packageRecord is a package's layout record: its pool's size, each value's record, each id block of no
// baked value, each enum's and variant's.
func packageRecord(lay *clayout.Package) string {
	var b strings.Builder
	fmt.Fprintf(&b, "pool %d\n", len(lay.Pool.Bytes))
	for _, v := range lay.Values {
		fmt.Fprintf(&b, "value %s\n%s", v.Name, v.Record())
	}
	for _, v := range lay.Fns {
		fmt.Fprintf(&b, "fn %s\n%s", v.Name, v.Record())
	}
	for _, ids := range lay.IDs {
		if !slices.ContainsFunc(lay.Values, func(v *clayout.Value) bool { return v.IDs == ids }) {
			fmt.Fprintf(&b, "ids %s\n%s", ids.Table, ids.Record())
		}
	}
	for _, e := range lay.Enums {
		fmt.Fprintf(&b, "enum %s\n%s", e.Name, e.Record())
	}
	return b.String()
}

// CODEGEN.md §8a.2 CL-22: every example and fixture package's layout record against its golden (-update).
func TestLayoutRecord(t *testing.T) {
	pkgs := slices.Clip(exampleIR(t))
	pkgs = append(pkgs, fixtureIR(t, recursiveDir)...)
	pkgs = append(pkgs, fixtureIR(t, dependentDir)...)
	pkgs = append(pkgs, fixtureIR(t, cellsDir)...)
	pkgs = append(pkgs, lookupPackage())
	want := map[string]bool{}
	for _, p := range pkgs {
		lay, err := clayout.Layout(p)
		if errors.Is(err, clayout.ErrKind) && slices.Contains(refusedPackages, p.Name) {
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		name := p.Name + ".txt"
		want[name] = true
		checkGolden(t, filepath.Join(recordsDir, name), packageRecord(lay))
	}
	entries, err := os.ReadDir(recordsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !want[e.Name()] {
			t.Errorf("%s: a golden of no package", e.Name())
		}
	}
}

func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *updateRecords {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs (run with -update and read the diff):\n%s", path, firstDiff(got, string(want)))
	}
}

// CODEGEN.md §8a.2 CL-22 (DECISIONS 737): a direct, offset or search lookup's record line holds its base.
func TestLayoutRecordBases(t *testing.T) {
	lay, err := clayout.Layout(lookupPackage())
	if err != nil {
		t.Fatal(err)
	}
	rec := packageRecord(lay)
	for _, line := range []string{
		"unbaked##ofcode form=offset coding=for width=0 base=4 count=0",
		"items##ofcode form=search coding=for width=2 base=3 count=3",
	} {
		if !strings.Contains(rec, line+" ") {
			t.Errorf("no record line %q in:\n%s", line, rec)
		}
	}
}
