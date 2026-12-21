package clayout_test

import (
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// wantBranches are the dependent positions of the dependent fixture, whether each has a branch column.
var wantBranches = []struct {
	segment, path string
	column        bool
}{
	{"objs", "p", false},
	{"objs", "q", false},
	{"objs.ps", "", true},
	{"objs.ss", "", true},
	{"rewards", "param", true},
}

// CODEGEN.md §8a.2 CL-03: a branch column exactly where the row does not hold the discriminant; the values read back.
func TestLayoutBranches(t *testing.T) {
	pkgs := fixtureIR(t, dependentDir)
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "d" })
	if i < 0 {
		t.Fatal("no package d")
	}
	if n, err := readBack(t, pkgs[i]); err != nil || n == 0 {
		t.Fatalf("%d values read back: %v", n, err)
	}
	lay, err := clayout.Layout(pkgs[i])
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wantBranches {
		if got := hasColumn(lay, w.segment, w.path, clayout.RoleBranch); got != w.column {
			t.Errorf("%s %q: branch column %v, want %v", w.segment, w.path, got, w.column)
		}
	}
}

// hasColumn reports a column of role at path in the segment at position of some value of lay.
func hasColumn(lay *clayout.Package, position, path string, role clayout.Role) bool {
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			if s.Position == position && slices.ContainsFunc(s.Columns, func(c *clayout.Column) bool { return c.Path == path && c.Role == role }) {
				return true
			}
		}
	}
	return false
}

// wantUnions are the dependent fixture's literal-union columns, each cell its wire string or none.
var wantUnions = []struct {
	path, cells string
}{
	{"ev", "e_b any any"},
	{"tc", "2_tasks 3_tasks none"},
	{"er", "e_b ea none"},
	{"pk", "any yes any"},
}

// CODEGEN.md §8a.2 CL-04: a literal union is held by its wire string, as C++ baked writes it; a colliding one reads as the literal.
func TestLayoutUnions(t *testing.T) {
	pkgs := fixtureIR(t, dependentDir)
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "d" })
	if i < 0 {
		t.Fatal("no package d")
	}
	lay, err := clayout.Layout(pkgs[i])
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wantUnions {
		if got := columnText(t, lay, "objs", w.path, clayout.RoleValue); got != w.cells {
			t.Errorf("%s: %q, want %q", w.path, got, w.cells)
		}
	}
}
