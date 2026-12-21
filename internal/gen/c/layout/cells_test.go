package clayout_test

import (
	"errors"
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
		if err := sameAs(p, lay, v, fnValue(fnOf(p, v))); err != nil {
			t.Errorf("%s: %v", v.Name, err)
		}
	}
	want := []string{"costResult", "maybeResult", "stepsResult", "originResult", "primesResult", "agesResult"}
	if !slices.Equal(names, want) {
		t.Errorf("stored fns %v, want %v", names, want)
	}
	checkCells(t, columnOf(t, lay, "costResult", "", clayout.RoleValue), false)
	checkCells(t, columnOf(t, lay, "maybeResult", "", clayout.RoleValue), true)
	for _, w := range []struct {
		name      string
		len, segs int
	}{{"stepsResult", 3, 2}, {"originResult", 1, 1}, {"primesResult", 3, 1}, {"agesResult", 2, 1}} {
		v := lay.Fns[slices.Index(names, w.name)]
		if v.Len != w.len || len(v.Segments) != w.segs {
			t.Errorf("%s: %d rows in %d segments, want %d in %d", w.name, v.Len, len(v.Segments), w.len, w.segs)
		}
	}
}

// fnOf is the IR fn a stored value holds the result of, named <Fn>Result (CS-24, CS-25).
func fnOf(p *ir.Package, v *clayout.Value) *ir.ExportFn {
	return p.Fns[slices.IndexFunc(p.Fns, func(f *ir.ExportFn) bool { return f.Name+"Result" == v.Name })]
}

// CODEGEN.md §8a.2 CL-15, CS-24 (DECISIONS 737): a scalar String result and a ref result's string key are in the pool.
func TestLayoutPoolResults(t *testing.T) {
	pkgs := fixtureIR(t, cellsDir)
	lay, err := clayout.Layout(pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "c" })])
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"the cells fixture", "gamma"} {
		at := clayout.PoolOffset(lay.Pool, s)
		if at+uint64(len(s)) > uint64(len(lay.Pool.Bytes)) || string(lay.Pool.Bytes[at:at+uint64(len(s))]) != s {
			t.Errorf("%q is not in the pool", s)
		}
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

// precomputed is a package of one precomputed fn of result t whose value is v.
func precomputed(t ir.TypeRef, v value.Value) *ir.Package {
	return &ir.Package{Name: "demo", Fns: []*ir.ExportFn{{Name: "f", Kind: ir.FnPrecomputed, Result: t, Value: v}}}
}

// CODEGEN.md §8a.2 CL-15, CS-24: a none String result adds nothing to the pool; a result of another type is refused.
func TestLayoutResultStrings(t *testing.T) {
	str := ir.TypeRef{Kind: types.String}
	lay, err := clayout.Layout(precomputed(ir.TypeRef{Kind: types.Optional, Elem: &str}, &value.None{}))
	if err != nil || string(lay.Pool.Bytes) != "\x00" {
		t.Errorf("a none String result: pool %q, %v; want the one 0 byte of an empty pool", lay.Pool.Bytes, err)
	}
	if _, err := clayout.Layout(precomputed(str, &value.Int{V: 1})); !errors.Is(err, clayout.ErrValue) {
		t.Errorf("an Int where a String result stands: %v, want %v", err, clayout.ErrValue)
	}
}
