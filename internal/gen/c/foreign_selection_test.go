package cgen_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
)

// CODEGEN.md §2.8, §8a.3 CS-04 rules 2 and 4, DECISIONS 752 (5), 756 (1): q's output from a run selecting q alone, where p is assembled with its tables alone, equals the run selecting everything byte for byte, and every stamp object it redeclares is p's header's.
func TestForeignSelection(t *testing.T) {
	const dir = "testdata/selection"
	all, alone := selectedIR(t, dir, nil), selectedIR(t, dir, []string{"q"})
	full, sel := generateNamed(t, all, "q"), generateNamed(t, alone, "q")
	if len(full) != len(sel) {
		t.Fatalf("%d files, then %d", len(full), len(sel))
	}
	for i := range full {
		if full[i].Path != sel[i].Path || string(full[i].Content) != string(sel[i].Content) {
			t.Errorf("q's %s depends on the selection", full[i].Path)
		}
	}
	owner := fileOf(t, generateNamed(t, all, "p"), ".gen.h")
	n := 0
	for _, m := range redeclared.FindAllStringSubmatch(fileOf(t, sel, ".gen.h"), -1) {
		if strings.HasPrefix(m[1], "p_") {
			n++
			if !strings.Contains(owner, m[0]+"\n") {
				t.Errorf("q redeclares %s, which p's header does not declare", m[1])
			}
		}
	}
	if n == 0 {
		t.Fatal("q redeclares no stamp of p")
	}
}

// selectedIR is stage E's IR of the project at dir for the run selecting sel (every package when nil).
func selectedIR(t *testing.T, dir string, sel []string) []*ir.Package {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := build.Open(build.OS(), filepath.ToSlash(abs), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := proj.Analyze(context.Background(), sel)
	if err != nil {
		t.Fatal(err)
	}
	if a.Result().Summary.Errors > 0 {
		t.Fatalf("%s does not check (selection %v)", dir, sel)
	}
	return a.IR()
}

// generateNamed is the output of the package of pkgs named name, under its emit c.
func generateNamed(t *testing.T, pkgs []*ir.Package, name string) []ir.File {
	t.Helper()
	p := packageNamed(t, pkgs, name)
	files, err := cgen.Generate(p, cEmit(p))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return files
}
