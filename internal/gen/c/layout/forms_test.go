package clayout_test

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// synthPackages are synthetic packages from seeded bytes, and the flags package in both of CL-10's forms.
func synthPackages() []*ir.Package {
	rng := rand.New(rand.NewPCG(3, 4))
	var out []*ir.Package
	for range 24 {
		data := make([]byte, 6000)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		out = append(out, synthPackage(data))
	}
	return append(out, flagsPackage([][]int{{0, 1}, {2}, {}}), flagsPackage([][]int{{1, 0}, {2}}), flagsPackage([][]int{{0, 1}, {0, 1}}), oneNext())
}

// oneNext is three nodes of which only the second has a next: a row-index column of one present cell.
func oneNext() *ir.Package {
	node := synthNode()
	l := &value.List{}
	for i := range 3 {
		var next value.Value = &value.None{}
		if i == 1 {
			next = &value.Record{Fields: []value.Value{&value.Int{V: 9}, &value.None{}}}
		}
		l.Elems = append(l.Elems, &value.Record{Fields: []value.Value{&value.Int{V: int64(i)}, next}})
	}
	return &ir.Package{Name: "demo", Types: []ir.Type{node}, Values: []*ir.Value{
		{Name: "nodes", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: node}}, V: l},
	}}
}

// forcings are the (form, coding) pairs of the step table's column and ends entries.
func forcings() []clayout.Read {
	var out []clayout.Read
	for _, r := range clayout.Reads() {
		if r.Elem == clayout.ElemPosition {
			continue
		}
		if !slices.ContainsFunc(out, func(x clayout.Read) bool { return x.Form == r.Form && x.Coding == r.Coding }) {
			out = append(out, clayout.Read{Form: r.Form, Coding: r.Coding})
		}
	}
	return out
}

// covers notes the (form, coding, element) of every column of lay, its id blocks' and its enums' tables.
func covers(seen map[[3]uint8]bool, lay *clayout.Package) {
	note := func(c *clayout.Column) {
		if c != nil {
			seen[[3]uint8{uint8(c.Form), uint8(c.Coding), uint8(c.Elem)}] = true
		}
	}
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			for _, c := range s.Columns {
				note(c)
			}
		}
	}
	for _, b := range lay.IDs {
		note(b.Keys)
		note(b.Codes)
		note(b.Retired)
	}
	for _, e := range lay.Enums {
		for _, c := range []*clayout.Column{e.Names, e.Wires, e.Retired, e.Codes} {
			note(c)
		}
	}
}

// CODEGEN.md §8a.11 CT-12 (CL-06-CL-10, CL-12, CL-16): every value reads back in every forced form; every entry is read.
func TestLayoutReadBackForced(t *testing.T) {
	pkgs := slices.Clip(exampleIR(t))
	pkgs = append(pkgs, fixtureIR(t, recursiveDir)...)
	pkgs = append(pkgs, fixtureIR(t, dependentDir)...)
	pkgs = append(pkgs, fixtureIR(t, cellsDir)...)
	pkgs = append(pkgs, synthPackages()...)
	seen := map[[3]uint8]bool{}
	for _, f := range forcings() {
		for _, p := range pkgs {
			readBackForced(t, p, f, seen)
		}
	}
	for _, r := range clayout.Reads() {
		if r.Elem != clayout.ElemPosition && !seen[[3]uint8{uint8(r.Form), uint8(r.Coding), uint8(r.Elem)}] {
			t.Errorf("%v/%v/%d: no column read back in it", r.Form, r.Coding, r.Elem)
		}
	}
}

// CODEGEN.md §8a.2 CL-06, CL-02 (CT-12): the identity where it holds on the indexes themselves, not row-major.
func TestLayoutIdentity(t *testing.T) {
	p := fixtureIR(t, recursiveDir)
	r := p[slices.IndexFunc(p, func(p *ir.Package) bool { return p.Name == "r" })]
	lay, err := clayout.Layout(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		segment, path string
		form          clayout.Form
		base          uint64
	}{
		{"pairs", "left", clayout.FormDense, 0},
		{"pairs", "right", clayout.FormDense, 3},
		{"forests.trees", "", clayout.FormDense, 0},
		{"long", "next", clayout.FormBitmapDense, 1},
	} {
		c := columnOf(t, lay, w.segment, w.path, clayout.RoleRow)
		if c.Coding != clayout.CodingIdentity || c.Form != w.form || c.Arrays[len(c.Arrays)-1].Base != w.base {
			t.Errorf("%s.%s: %v/%v, want %v identity from %d", w.segment, w.path, c.Form, c.Coding, w.form, w.base)
		}
	}
	rowMajor, err := clayout.LayoutRowMajor(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"left", "right"} {
		if c := columnOf(t, rowMajor, "pairs", path, clayout.RoleRow); c.Coding == clayout.CodingIdentity {
			t.Errorf("row-major pairs.%s: identity over interleaved rows", path)
		}
	}
}

// readBackForced lays p out forced into f, notes what it covers in seen, and reads every value back.
func readBackForced(t *testing.T, p *ir.Package, f clayout.Read, seen map[[3]uint8]bool) {
	t.Helper()
	lay, err := clayout.LayoutForced(p, f.Form, f.Coding)
	switch {
	case errors.Is(err, clayout.ErrKind) && slices.Contains(refusedPackages, p.Name):
		return
	case err != nil:
		t.Fatalf("%s forced %v/%v: %v", p.Name, f.Form, f.Coding, err)
	}
	covers(seen, lay)
	for _, v := range lay.Values {
		if err := sameValue(p, lay, v); err != nil {
			t.Errorf("%s.%s forced %v/%v: %v", p.Name, v.Name, f.Form, f.Coding, err)
		}
	}
	for _, v := range lay.Fns {
		fn := p.Fns[slices.IndexFunc(p.Fns, func(x *ir.ExportFn) bool { return x.Name == v.Name })]
		if err := sameAs(p, lay, v, fnValue(fn)); err != nil {
			t.Errorf("%s.%s() forced %v/%v: %v", p.Name, v.Name, f.Form, f.Coding, err)
		}
	}
}

// columnOf is the column of role at path in the segment at position of some value of lay.
func columnOf(t *testing.T, lay *clayout.Package, position, path string, role clayout.Role) *clayout.Column {
	t.Helper()
	for _, v := range append(slices.Clip(lay.Values), lay.Fns...) {
		i := slices.IndexFunc(v.Segments, func(s *clayout.Segment) bool { return s.Position == position })
		if i < 0 {
			continue
		}
		j := slices.IndexFunc(v.Segments[i].Columns, func(c *clayout.Column) bool { return c.Path == path && c.Role == role })
		if j >= 0 {
			return v.Segments[i].Columns[j]
		}
	}
	t.Fatalf("no column %s %q role %d", position, path, role)
	return nil
}
