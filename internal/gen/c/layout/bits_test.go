package clayout_test

import (
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// denseCodes is a dense column of codes from 0 laid out alone: its codes array.
func denseCodes(t *testing.T, codes []uint64) *clayout.Array {
	t.Helper()
	cc := clayout.ColumnCase{Kind: clayout.CellCode, Elem: clayout.ElemCode, NoDict: true, Codes: codes}
	for range codes {
		cc.Present = append(cc.Present, true)
	}
	c, _ := clayout.Choose(cc)
	if c.Form != clayout.FormDense || c.Coding != clayout.CodingFOR || len(c.Arrays) != 1 {
		t.Fatalf("%v: form %v coding %v", codes, c.Form, c.Coding)
	}
	for r, want := range codes {
		if _, got, _ := cellAt(c, r); got != want {
			t.Fatalf("width %d row %d: read %d, want %d", c.Arrays[0].Width, r, got, want)
		}
	}
	return c.Arrays[0]
}

// CODEGEN.md §8a.2 CL-05, CL-11 (CT-06): least significant bit first; 3 bytes of tail to 25 bits, 7 to 57, words past.
func TestCBitsOrder(t *testing.T) {
	a := denseCodes(t, []uint64{5, 2, 7, 0})
	if !slices.Equal(a.Bytes, []byte{0xd5, 0x01, 0, 0, 0}) {
		t.Errorf("width 3: % x, want d5 01 and a 3-byte tail", a.Bytes)
	}
	for _, c := range []struct{ width, bytes, words int }{
		{1, 1 + 3, 0}, {25, 7 + 3, 0}, {26, 7 + 7, 0}, {57, 15 + 7, 0}, {58, 0, 2},
	} {
		a := denseCodes(t, []uint64{0, 1<<c.width - 1})
		if a.Width != c.width || len(a.Bytes) != c.bytes || len(a.Words) != c.words || a.Size() != max(c.bytes, 8*c.words) {
			t.Errorf("width %d: %d bits, %d bytes, %d words (%d B); want %d bytes, %d words", c.width, a.Width, len(a.Bytes), len(a.Words), a.Size(), c.bytes, c.words)
		}
	}
	t.Run("mask", testBitsMask)
}

// flagEnum is a @codes enum whose codes are single bits.
var flagEnum = &ir.Enum{Pkg: "demo", Name: "Flag", Codes: &ir.TypeRef{Kind: types.Int, Bits: 32}, Members: []*ir.EnumMember{
	{Name: "a", Wire: "a", Code: 1}, {Name: "b", Wire: "b", Index: 1, Code: 2}, {Name: "c", Wire: "c", Index: 2, Code: 8},
}}

// flagEnum8 is a signed 8-bit @codes enum whose last member is the sign bit.
var flagEnum8 = &ir.Enum{Pkg: "demo", Name: "Flag8", Codes: &ir.TypeRef{Kind: types.Int, Bits: 8, Signed: true}, Members: []*ir.EnumMember{
	{Name: "a", Wire: "a", Code: 1}, {Name: "b", Wire: "b", Index: 1, Code: 64}, {Name: "c", Wire: "c", Index: 2, Code: -128},
}}

// flagsPackage is a list of records, each a @json(bits) list of flags in the given member orders.
func flagsPackage(lists [][]int) *ir.Package { return flagsOf(flagEnum, lists) }

// flagsOf is flagsPackage over the flags of en.
func flagsOf(flagEnum *ir.Enum, lists [][]int) *ir.Package {
	rec := &ir.Record{Pkg: "demo", Name: "R", Fields: []*ir.Field{{
		Name: "flags", Enc: types.EncBits, Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Enum, Named: flagEnum}},
	}}}
	rows := &value.List{}
	for _, l := range lists {
		fl := &value.List{}
		for _, m := range l {
			fl.Elems = append(fl.Elems, &value.Member{Index: m})
		}
		rows.Elems = append(rows.Elems, &value.Record{Fields: []value.Value{fl}})
	}
	return &ir.Package{Name: "demo", Types: []ir.Type{flagEnum, rec}, Values: []*ir.Value{
		{Name: "v", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: rec}}, V: rows},
	}}
}

// CODEGEN.md §8a.2 CL-10 (CT-06): a mask only where every row ascends; else the list, in its source order.
func testBitsMask(t *testing.T) {
	var ascending, unordered [][]int
	for i := range 40 {
		ascending = append(ascending, [][]int{{0, 1}, {0, 2}, {1, 2}, {0, 1, 2}}[i%4])
		unordered = append(unordered, [][]int{{0, 1}, {0, 2}, {1, 2}, {0, 1, 2}}[i%4])
	}
	unordered[7] = []int{2, 0}
	for _, c := range []struct {
		name  string
		lists [][]int
		mask  bool
		enum  *ir.Enum
	}{
		{"ascending", ascending, true, flagEnum}, {"one row out of order", unordered, false, flagEnum},
		{"a signed 8-bit enum's sign bit, ascending unsigned", ascending, true, flagEnum8},
	} {
		p := flagsOf(c.enum, c.lists)
		if n, err := readBack(t, p); err != nil || n != 1 {
			t.Fatalf("%s: %d values read back: %v", c.name, n, err)
		}
		lay, err := clayout.Layout(p)
		if err != nil {
			t.Fatal(err)
		}
		v := lay.Values[0]
		mask := hasColumn(lay, "v", "flags", clayout.RoleMask)
		if mask != c.mask || mask == hasColumn(lay, "v", "flags", clayout.RoleEnds) || mask != (len(v.Segments) == 1) {
			t.Errorf("%s: mask %v, ends %v, %d segments; want mask %v", c.name, mask, hasColumn(lay, "v", "flags", clayout.RoleEnds), len(v.Segments), c.mask)
		}
	}
}
