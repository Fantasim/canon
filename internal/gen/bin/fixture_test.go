package bingen_test

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	pkgName    = "demo"
	rowCount   = 7000
	labelWidth = 12
)

var intType = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}

// pointRecord is `Point { on: Bool, x: Int, label: String }`.
func pointRecord() (*types.RecordType, *ir.Record) {
	on := &types.Field{Name: "on", WirePath: []string{"on"}, Type: types.BoolType}
	x := &types.Field{Name: "x", Index: 1, WirePath: []string{"x"}, Type: types.IntType}
	label := &types.Field{Name: "label", Index: 2, WirePath: []string{"label"}, Type: types.StringType}
	t := &types.RecordType{Pkg: pkgName, Name: "Point", Fields: []*types.Field{on, x, label}}
	r := &ir.Record{Pkg: pkgName, Name: "Point", Fields: []*ir.Field{
		{Name: "on", WirePath: []string{"on"}, Type: ir.TypeRef{Kind: types.Bool}},
		{Name: "x", WirePath: []string{"x"}, Type: intType},
		{Name: "label", WirePath: []string{"label"}, Type: ir.TypeRef{Kind: types.String}},
	}}
	return t, r
}

func point(t *types.RecordType, on bool, x int64, label string) *value.Record {
	return &value.Record{T: t, Fields: []value.Value{&value.Bool{V: on}, &value.Int{V: x, T: types.IntType}, &value.Str{V: label, T: types.StringType}}}
}

// recordValue is the value `name`: one Point.
func recordValue(name string) *ir.Value {
	t, r := pointRecord()
	return withSchema(&ir.Value{Name: name, Type: ir.TypeRef{Kind: types.Record, Named: r}, V: point(t, true, -3, "a")})
}

// listValue is the value `name`: n Points.
func listValue(name string, n int) *ir.Value {
	t, r := pointRecord()
	elems := make([]value.Value, n)
	for i := range elems {
		elems[i] = point(t, i%2 == 0, int64(i), "label-"+string(rune('a'+i%labelWidth)))
	}
	elem := ir.TypeRef{Kind: types.Record, Named: r}
	return withSchema(&ir.Value{Name: name, Type: ir.TypeRef{Kind: types.List, Elem: &elem}, V: &value.List{T: &types.ListType{Elem: t}, Elems: elems}})
}

// intValue is the value `name`: one Int.
func intValue(name string, n int64) *ir.Value {
	return withSchema(&ir.Value{Name: name, Type: intType, V: &value.Int{V: n, T: types.IntType}})
}

// withSchema gives v its Value.Schema.
func withSchema(v *ir.Value) *ir.Value {
	s, err := ir.Schema(pkgName, v.Name, &v.Type, nil)
	if err != nil {
		panic(err)
	}
	v.Schema = s
	return v
}

// storedFn is a package fn with a precomputed result.
func storedFn() *ir.ExportFn {
	return &ir.ExportFn{Name: "answer", Kind: ir.FnPrecomputed, Result: intType, Value: &value.Int{V: 42, T: types.IntType}}
}

func binEmit(values ...string) *ir.Emit {
	return &ir.Emit{Target: ir.TargetBin, Out: "data/", Dir: "data", Values: values}
}

// schemaWith is v's Value.Schema when fns are covered too.
func schemaWith(v *ir.Value, fns []*ir.ExportFn) string {
	s, err := ir.Schema(pkgName, v.Name, &v.Type, fns)
	if err != nil {
		panic(err)
	}
	return s
}
