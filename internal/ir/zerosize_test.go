package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// zeroCase is a type and whether it is zero-size.
type zeroCase struct {
	name string
	t    *ir.TypeRef
	want bool
}

// BINARY.md §4.7, §4.13 (BIN-08, BIN-14): a record or case type is zero-size when it has no stored function and each of its non-input fields is non-optional, not Bool and of a zero-size type; a record with no field is one; nothing else is.
func TestZeroSize(t *testing.T) {
	for _, c := range zeroCases() {
		if got := ir.ZeroSize(c.t); got != c.want {
			t.Errorf("%s: ZeroSize = %v, want %v", c.name, got, c.want)
		}
	}
}

// zeroCases are the types TestZeroSize judges.
func zeroCases() []zeroCase {
	m := zeroRecord("M")
	held := func(name string, f *ir.Field) *ir.TypeRef { return zeroRecord(name, f) }
	stored := zeroRecord("S")
	stored.Named.(*ir.Record).Methods = []*ir.ExportFn{{Name: "total", Kind: ir.FnPrecomputed, Result: ir.TypeRef{Kind: types.Int}}}
	translated := zeroRecord("T")
	translated.Named.(*ir.Record).Methods = []*ir.ExportFn{{Name: "twice", Kind: ir.FnTranslated, Result: ir.TypeRef{Kind: types.Int}}}
	self := zeroRecord("R")
	self.Named.(*ir.Record).Fields = []*ir.Field{{Name: "r", Type: *self}}
	selfInt := zeroRecord("Q")
	selfInt.Named.(*ir.Record).Fields = []*ir.Field{{Name: "q", Type: *selfInt}, {Name: "n", Type: ir.TypeRef{Kind: types.Int}}}
	empty, full := &ir.Case{Name: "empty"}, &ir.Case{Name: "full", Fields: []*ir.Field{{Name: "on", Type: ir.TypeRef{Kind: types.Bool}}}}
	variant := &ir.Variant{Pkg: "z", Name: "V", Cases: []*ir.Case{empty, full}}
	return []zeroCase{
		{"record M {}", m, true},
		{"record N { m: M }", held("N", &ir.Field{Name: "m", Type: *m}), true},
		{"a Bool field", held("B", &ir.Field{Name: "b", Type: ir.TypeRef{Kind: types.Bool}}), false},
		{"an optional M", held("O", &ir.Field{Name: "m", Type: *m, Optional: true}), false},
		{"a list of M", held("L", &ir.Field{Name: "ms", Type: ir.TypeRef{Kind: types.List, Elem: m}}), false},
		{"an Int field", held("I", &ir.Field{Name: "n", Type: ir.TypeRef{Kind: types.Int}}), false},
		{"an input Bool only", held("P", &ir.Field{Name: "b", Type: ir.TypeRef{Kind: types.Bool}, Input: &types.Input{}}), true},
		{"a stored function", stored, false},
		{"a translated function only (WIRE.md §5.11)", translated, true},
		{"record R { r: R } terminates", self, true},
		{"record Q { q: Q, n: Int } terminates", selfInt, false},
		{"case of no field", &ir.TypeRef{Kind: types.Case, Named: variant, Case: empty}, true},
		{"case with a Bool", &ir.TypeRef{Kind: types.Case, Named: variant, Case: full}, false},
		{"a variant", &ir.TypeRef{Kind: types.Variant, Named: variant}, false},
		{"Int", &ir.TypeRef{Kind: types.Int}, false},
		{"no type", nil, false},
	}
}

// zeroRecord is a record type of fields.
func zeroRecord(name string, fields ...*ir.Field) *ir.TypeRef {
	return &ir.TypeRef{Kind: types.Record, Named: &ir.Record{Pkg: "z", Name: name, Fields: fields}}
}
