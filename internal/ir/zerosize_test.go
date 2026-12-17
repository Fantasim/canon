package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// zeroCase is a type and whether it is zero-size.
type zeroCase struct {
	name string
	t    *ir.TypeRef
	want bool
}

// BINARY.md §4.7, §4.13 (BIN-08, BIN-14), DECISIONS 694: a record or case type is zero-size when each of its non-input fields and each of its stored results, a lookup's cells included, is non-optional, not Bool and of a zero-size type; a lookup with a ref or an integer parameter writes its count and so is a size, one of enums and Bools only with no cell counts as none; a record with no field is one; nothing else is.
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
	stored := withFns("S", &ir.ExportFn{Name: "total", Kind: ir.FnPrecomputed, Result: ir.TypeRef{Kind: types.Int}})
	toM := withFns("SM", &ir.ExportFn{Name: "m", Kind: ir.FnPrecomputed, Result: *m})
	toOptM := withFns("SO", &ir.ExportFn{Name: "maybe", Kind: ir.FnPrecomputed, Result: ir.TypeRef{Kind: types.Optional, Elem: m}})
	toBool := withFns("SB", &ir.ExportFn{Name: "on", Kind: ir.FnPrecomputed, Result: ir.TypeRef{Kind: types.Bool}})
	flag, kind := []*ir.Param{{Name: "on", Type: ir.TypeRef{Kind: types.Bool}}}, &ir.Param{Name: "k", Type: ir.TypeRef{Kind: types.Enum}}
	ref, n := &ir.Param{Name: "t", Type: ir.TypeRef{Kind: types.Ref}}, &ir.Param{Name: "n", Type: ir.TypeRef{Kind: types.Int}}
	cells, keys, none := [][]value.Value{{&value.Bool{}, &value.Bool{V: true}}}, []value.Value{&value.Str{V: "gold"}}, []value.Value{}
	lookupM := withFns("LM", &ir.ExportFn{Name: "at", Kind: ir.FnLookup, Params: flag, Result: *m, Domains: cells})
	lookupInt := withFns("LI", &ir.ExportFn{Name: "count", Kind: ir.FnLookup, Params: flag, Result: ir.TypeRef{Kind: types.Int}, Domains: cells})
	noCell := withFns("LN", &ir.ExportFn{Name: "none", Kind: ir.FnLookup, Params: []*ir.Param{kind}, Result: ir.TypeRef{Kind: types.Int}, Domains: [][]value.Value{none}})
	refFull := withFns("RF", &ir.ExportFn{Name: "of", Kind: ir.FnLookup, Params: []*ir.Param{ref}, Result: *m, Domains: [][]value.Value{keys}})
	refEmpty := withFns("RE", &ir.ExportFn{Name: "ofNone", Kind: ir.FnLookup, Params: []*ir.Param{ref}, Result: *m, Domains: [][]value.Value{none}})
	intParam := withFns("IP", &ir.ExportFn{Name: "nth", Kind: ir.FnLookup, Params: []*ir.Param{n}, Result: *m, Domains: [][]value.Value{{&value.Int{V: 1}}}})
	mixed := withFns("MX", &ir.ExportFn{Name: "pair", Kind: ir.FnLookup, Params: []*ir.Param{kind, ref}, Result: *m, Domains: [][]value.Value{none, keys}})
	selfFn := zeroRecord("SS")
	selfFn.Named.(*ir.Record).Methods = []*ir.ExportFn{{Name: "me", Kind: ir.FnPrecomputed, Result: *selfFn}}
	selfFnInt := zeroRecord("ST")
	selfFnInt.Named.(*ir.Record).Methods = []*ir.ExportFn{{Name: "again", Kind: ir.FnPrecomputed, Result: *selfFnInt}, {Name: "n", Kind: ir.FnPrecomputed, Result: ir.TypeRef{Kind: types.Int}}}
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
		{"a stored Int result", stored, false},
		{"a stored result of M (DECISIONS 694)", toM, true},
		{"a stored M?", toOptM, false},
		{"a stored Bool", toBool, false},
		{"a lookup whose cells are M", lookupM, true},
		{"a lookup whose cells are Int", lookupInt, false},
		{"a lookup of an enum with no cell", noCell, true},
		{"a lookup of a ref into a full table, cells M (§4.12: its count)", refFull, false},
		{"a lookup of a ref into an empty table, cells M", refEmpty, false},
		{"a lookup of an integer, cells M", intParam, false},
		{"a lookup of an enum with no member and a ref", mixed, false},
		{"a stored result of its own record terminates", selfFn, true},
		{"a stored result of its own record beside a stored Int terminates", selfFnInt, false},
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

// withFns is a record type with no field and the export fns fns.
func withFns(name string, fns ...*ir.ExportFn) *ir.TypeRef {
	t := zeroRecord(name)
	t.Named.(*ir.Record).Methods = fns
	return t
}

// zeroRecord is a record type of fields.
func zeroRecord(name string, fields ...*ir.Field) *ir.TypeRef {
	return &ir.TypeRef{Kind: types.Record, Named: &ir.Record{Pkg: "z", Name: name, Fields: fields}}
}
