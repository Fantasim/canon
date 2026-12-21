package clayout_test

import (
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const cellsDir = "testdata/cells"

// fnValue is a package fn as the value it is stored as (CL-19): a lookup's cells as a list of its result, a
// precomputed result as itself.
func fnValue(fn *ir.ExportFn) *ir.Value {
	if fn.Table == nil {
		return &ir.Value{Name: fn.Name, Type: fn.Result, V: fn.Value}
	}
	return &ir.Value{Name: fn.Name, Type: ir.TypeRef{Kind: types.List, Elem: &fn.Result}, V: &value.List{Elems: fn.Table.Cells}}
}

// CODEGEN.md §8a.2 CL-19, CL-01: cells one column in domain order, present unless optional; composite results a value.
func TestLayoutCells(t *testing.T) {
	pkgs := fixtureIR(t, cellsDir)
	p := pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "c" })]
	if n, err := readBack(t, p); err != nil || n != 1 {
		t.Fatalf("%d values read back: %v", n, err)
	}
	lay, err := clayout.Layout(p)
	if err != nil {
		t.Fatal(err)
	}
	checkCells(t, columnOf(t, lay, "items.price()", "", clayout.RoleValue), false)
	checkCells(t, columnOf(t, lay, "items.bonus()", "", clayout.RoleValue), true)
	var names []string
	for _, v := range lay.Fns {
		names = append(names, v.Name)
		fn := p.Fns[slices.IndexFunc(p.Fns, func(f *ir.ExportFn) bool { return f.Name == v.Name })]
		if err := sameAs(p, lay, v, fnValue(fn)); err != nil {
			t.Errorf("%s: %v", v.Name, err)
		}
	}
	if !slices.Equal(names, []string{"cost", "maybe", "steps"}) {
		t.Errorf("lookups laid out: %v", names)
	}
	checkCells(t, columnOf(t, lay, "cost", "", clayout.RoleValue), false)
	checkCells(t, columnOf(t, lay, "maybe", "", clayout.RoleValue), true)
	if len(lay.Fns[2].Segments) != 2 {
		t.Errorf("steps: %d segments, want its cells and their elements", len(lay.Fns[2].Segments))
	}
}

// checkCells checks a cells column: some cell absent exactly when the result is optional, and no presence
// bitmap or sentinel where every cell is present.
func checkCells(t *testing.T, c *clayout.Column, optional bool) {
	t.Helper()
	absent := false
	for r := range columnRows(c) {
		present, _, _ := cellAt(c, r)
		absent = absent || !present
	}
	sparse := c.Form == clayout.FormSentinel || c.Form == clayout.FormBitmapDense || c.Form == clayout.FormBitmapRank || c.Form == clayout.FormBitmapConstant
	if absent != optional || sparse != optional {
		t.Errorf("%s: form %v, a cell absent %v; want optional %v", c.Arrays[0].Name, c.Form, absent, optional)
	}
}
