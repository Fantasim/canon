package cppgen_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	shapesPkg   = "demo.shapes"
	shapesWidth = 3 // the elements of each level of a sample literal: 12 or more across two levels, past bulkMinElems
	bulkMin     = 8 // cppgen's bulkMinElems (DECISIONS 392)
)

// shapes are the named types the agreement rows nest: Tone stays closed, Shade is opened, P is a record.
type shapes struct {
	tone, shade, point ir.TypeRef
	pointT             *types.RecordType
}

func newShapes() shapes {
	names := []string{"a", "a", "b", "b", "c", "c"}
	tone := &ir.Enum{Pkg: shapesPkg, Name: "Tone", Members: members(names, nil)}
	shade := &ir.Enum{Pkg: shapesPkg, Name: "Shade", Members: members(names, nil)}
	point := &ir.Record{Pkg: shapesPkg, Name: "P", Fields: []*ir.Field{field("a", "a", "", tInt)}}
	return shapes{
		tone: ir.TypeRef{Kind: types.Enum, Named: tone}, shade: ir.TypeRef{Kind: types.Enum, Named: shade},
		point: ir.TypeRef{Kind: types.Record, Named: point}, pointT: bulkTypeOf(shapesPkg, "P", point),
	}
}

// sample is a literal of type t, shapesWidth elements or entries at each level, distinct keys.
func (s shapes) sample(t ir.TypeRef) value.Value {
	switch t.Kind {
	case types.List:
		out := &value.List{}
		for range shapesWidth {
			out.Elems = append(out.Elems, s.sample(*t.Elem))
		}
		return out
	case types.Map, types.DepMap:
		out := &value.Map{}
		for i := range shapesWidth {
			out.Keys, out.Vals = append(out.Keys, s.key(*t.Key, i)), append(out.Vals, s.sample(*t.Elem))
		}
		return out
	case types.Optional:
		return s.sample(*t.Elem)
	case types.Enum:
		return member(1)
	case types.Record:
		return &value.Record{T: s.pointT, Fields: []value.Value{num(1)}}
	}
	return num(1)
}

// key is the i-th key of a map keyed by t.
func (s shapes) key(t ir.TypeRef, i int) value.Value {
	switch t.Kind {
	case types.Enum:
		return member(i)
	case types.String:
		return str(fmt.Sprintf("k%d", i))
	}
	return num(int64(i))
}

// shapesPackage is demo.shapes with one constant X of type t holding v, in a types emit opening Shade.
func shapesPackage(s shapes, t ir.TypeRef, v value.Value) (*ir.Package, *ir.Emit) {
	e := &ir.Emit{Target: ir.TargetCpp, Dir: "out/shapes", Mode: ir.ModeTypes, Namespace: "demo::shapes", Open: []string{"Shade"}}
	p := &ir.Package{
		Name: shapesPkg, Dir: "demo/shapes", Types: []ir.Type{s.tone.Named, s.shade.Named, s.point.Named},
		Consts: []*ir.Const{{Name: "X", Type: t, V: v}}, Emits: []*ir.Emit{e},
	}
	return p, e
}

// writesNumbered reports whether gen/cpp writes X through numbered arrays, a detail::kXElems1, and
// its error when it writes nothing at all.
func writesNumbered(p *ir.Package, e *ir.Emit) (bool, error) {
	files, err := cppgen.Generate(p, e)
	for _, f := range files {
		if bytes.Contains(f.Content, []byte("kXElems1[")) {
			return true, err
		}
	}
	return false, err
}

// shapeRow is a constant type, whether ir's NestedArrays takes it, and whether gen/cpp writes numbered arrays for its sample.
type shapeRow struct {
	name          string
	t             ir.TypeRef
	judged, wrote bool
	refused       bool        // gen/cpp writes no constant holding a record: E8019 RecordConstant refuses it first (CODEGEN.md §5.1)
	v             value.Value // nil: the sample
}

func shapeRows(s shapes) []shapeRow {
	str := ir.TypeRef{Kind: types.String}
	over := func(k types.Kind, elem ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: k, Key: &str, Elem: &elem} }
	keyed := func(key, elem ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: types.Map, Key: &key, Elem: &elem} }
	ints := listOf(tInt)
	optInts := ir.TypeRef{Kind: types.Optional, Elem: &ints}
	empty := &value.List{}
	for range bulkMin {
		empty.Elems = append(empty.Elems, &value.List{})
	}
	return []shapeRow{
		{name: "[[Int]]", t: listOf(ints), judged: true, wrote: true},
		{name: "[[Int]?]", t: listOf(optInts)},
		{name: "{S:{S:Int}}", t: over(types.Map, over(types.Map, tInt)), judged: true, wrote: true},
		{name: "[{S:Int}]", t: listOf(over(types.Map, tInt)), judged: true, wrote: true},
		{name: "{S:[Int]}", t: over(types.Map, ints), judged: true, wrote: true},
		{name: "[[Int?]]", t: listOf(listOf(ir.TypeRef{Kind: types.Optional, Elem: &tInt})), judged: true, wrote: true},
		{name: "[[[Int]]]", t: listOf(listOf(ints)), judged: true, wrote: true},
		{name: "[[[Int]?]]", t: listOf(listOf(optInts))},
		{name: "[[P]]", t: listOf(listOf(s.point)), refused: true},
		{name: "[P]", t: listOf(s.point), refused: true},
		{name: "[[Int]], every inner list empty: the data refuses, the type is judged", t: listOf(ints), judged: true, v: empty},
		{name: "[[Tone]], closed", t: listOf(listOf(s.tone)), judged: true, wrote: true},
		{name: "[[Shade]], opened", t: listOf(listOf(s.shade))},
		{name: "[{Tone:Int}], a closed key", t: listOf(keyed(s.tone, tInt)), judged: true, wrote: true},
		{name: "[{Shade:Int}], an opened key", t: listOf(keyed(s.shade, tInt))},
		{name: "{Shade:[Int]}, an opened top key", t: keyed(s.shade, ints)},
		{name: "[dependent map S:Int], hand-built", t: listOf(over(types.DepMap, tInt)), judged: true, wrote: true},
	}
}

// TestNestedArraysAgree is DECISIONS 566 (D-DEFINEFAMILIES), CODEGEN.md §5.1, §7.9: the E8005 rule judges a constant's k<NAME>Elems<N> by ir's NestedArrays, the type condition gen/cpp's hoisting calls, so for each constant type the predicate and the generator's output agree: k<NAME>Elems1 is written for a long sample exactly when the type is judged, the data alone (every inner list empty) able to keep a judged type inline; a constant holding a record is written by no path (E8019 RecordConstant refuses it first), so its type is not judged either. A real constant never holds a dependent map: its value type is a type function's application, E8019 DependentConstant (DECISIONS 453); the hand-built row shows the generator would lay one out.
func TestNestedArraysAgree(t *testing.T) {
	s := newShapes()
	for _, r := range shapeRows(s) {
		v := r.v
		if v == nil {
			v = s.sample(r.t)
		}
		p, e := shapesPackage(s, r.t, v)
		if got := ir.PlanCppNames(p, e).NestedArrays(r.t); got != r.judged {
			t.Errorf("%s: NestedArrays = %v, want %v", r.name, got, r.judged)
		}
		got, err := writesNumbered(p, e)
		if refused := errors.Is(err, cppgen.ErrMalformed); refused != r.refused || err != nil && !refused {
			t.Errorf("%s: generate: %v, refused as malformed %v", r.name, err, r.refused)
		}
		if got != r.wrote {
			t.Errorf("%s: kXElems1 written = %v, want %v", r.name, got, r.wrote)
		}
	}
}
