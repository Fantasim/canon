package benchkit

import (
	"errors"
	"go/build"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// boundFixture is a table of four rows holding one column of every kind CM-02 counts.
func boundFixture() (*ir.Package, *ir.Emit) {
	enum := &ir.Enum{Pkg: "p", Name: "E", Members: []*ir.EnumMember{{Name: "p", Wire: "p"}, {Name: "q", Wire: "q"}}}
	inner := &ir.Record{Pkg: "p", Name: "In", Fields: []*ir.Field{{Name: "v", Type: ir.TypeRef{Kind: types.Int}, Optional: true}}}
	dep := &ir.Dependent{Pkg: "p", Name: "D", Branches: []*ir.Branch{{Name: "a", Type: ir.TypeRef{Kind: types.Enum, Named: enum}}}}
	field := func(name string, kind types.Kind, optional bool) *ir.Field {
		return &ir.Field{Name: name, Type: ir.TypeRef{Kind: kind}, Optional: optional}
	}
	rec := &ir.Record{Pkg: "p", Name: "R", Fields: []*ir.Field{
		field("n", types.Int, false), field("o", types.Int, true), field("f", types.Float, false), field("g", types.Float, false), field("s", types.String, false),
		{Name: "l", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Enum, Named: enum}}},
		{Name: "in", Type: ir.TypeRef{Kind: types.Record, Named: inner}, Optional: true},
		{Name: "d", Type: ir.TypeRef{Kind: types.TypeApp, Named: dep}, Optional: true},
	}}
	member := func(i int) value.Value {
		return &value.Member{Enum: &types.EnumType{Pkg: "p", Name: "E"}, Index: i}
	}
	none := &value.None{}
	strs := []string{"x", "x", "yy", ""}
	lists := [][]value.Value{{member(0), member(1)}, {}, {member(0)}, {member(1)}}
	table := &value.Table{}
	for i, key := range []string{"a", "b", "c", "d"} {
		o, in, d := value.Value(none), value.Value(none), value.Value(none)
		if i == 0 {
			o = &value.Int{V: 5}
		}
		if i%2 == 0 {
			in = &value.Record{Fields: []value.Value{&value.Int{V: int64(7 + i)}}}
			d = member(1)
		}
		table.Entries = append(table.Entries, &value.Record{
			Ident: &value.Identity{Key: value.Key{S: key}},
			Fields: []value.Value{
				&value.Int{V: int64(i + 1)}, o, &value.Float{V: 0.5}, &value.Float{V: 0.1}, &value.Str{V: strs[i]},
				&value.List{Elems: lists[i]}, in, d,
			},
		})
	}
	v := &ir.Value{Name: "t", Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: rec}}, V: table}
	return &ir.Package{Name: "p", Types: []ir.Type{enum, inner, rec, dep}, Values: []*ir.Value{v}}, &ir.Emit{Target: ir.TargetC}
}

// IMPLEMENTATION-PLAN.md §7.6 CM-02: the bound of a four-row table, each term counted by hand.
func TestLowerBound(t *testing.T) {
	p, e := boundFixture()
	got, err := LowerBound(p, e)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"string bytes": 9, // a b c d p q x yy, once each
		"t id.key":     1, // offsets 0..3 in 2 bits, one length
		"E.name":       1, "E.wire": 1,
		"t.n": 1, "t.f": 16, "t.g": 32, // 0.5 is binary32, 0.1 is not
		"t.o (presence)": 1,
		"t.s":            3, // offsets 0..7 in 3 bits, lengths 0..2 in 2
		"t.l (ends)":     2, "t.l.elem": 1,
		"t.in": 1, "t.in.v": 1, "t.in.v (presence)": 1,
		// t.d.a is constant and its presence equals t.in.v's: nothing.
	}
	sum := 0
	for _, part := range got.Parts {
		if want[part.Name] != part.Bytes {
			t.Errorf("CM-02 %s: %d bytes, want %d", part.Name, part.Bytes, want[part.Name])
		}
		sum += part.Bytes
		delete(want, part.Name)
	}
	if len(want) > 0 || sum != got.Bytes {
		t.Errorf("CM-02: missing parts %v; %d summed, %d total", want, sum, got.Bytes)
	}
}

// IMPLEMENTATION-PLAN.md §7.6 CM-02: a shape the bound cannot count is refused, never counted short.
func TestLowerBoundRefuses(t *testing.T) {
	p, e := boundFixture()
	p.Types = append(p.Types, &ir.Variant{Pkg: "p", Name: "V"})
	if _, err := LowerBound(p, e); !errors.Is(err, errBound) {
		t.Errorf("a variant: %v", err)
	}
}

// IMPLEMENTATION-PLAN.md §7.6 CM-02: the bound is computed apart from the generator: the package's own code imports nothing under internal/gen.
func TestLowerBoundImportsNoGenerator(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range pkg.Imports {
		if strings.Contains(path, "/internal/gen/") {
			t.Errorf("benchkit imports %s", path)
		}
	}
}
