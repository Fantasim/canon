package binwire_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A record value is one row: its bit area (the Bool), then its Int as a svarint, in a chunk after the head.
func Example() {
	on := &types.Field{Name: "on", WirePath: []string{"on"}, Type: types.BoolType}
	x := &types.Field{Name: "x", Index: 1, WirePath: []string{"x"}, Type: types.IntType}
	point := &types.RecordType{Pkg: "demo", Name: "Point", Fields: []*types.Field{on, x}}
	rec := &ir.Record{Pkg: "demo", Name: "Point", Fields: []*ir.Field{
		{Name: "on", WirePath: []string{"on"}, Type: ir.TypeRef{Kind: types.Bool}},
		{Name: "x", WirePath: []string{"x"}, Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}},
	}}
	v := &ir.Value{Name: "origin", Schema: "demo.Point@00000000", Type: ir.TypeRef{Kind: types.Record, Named: rec},
		V: &value.Record{T: point, Fields: []value.Value{&value.Bool{V: true}, &value.Int{V: -3, T: types.IntType}}}}
	b, err := binwire.Encode(&binwire.Input{Pkg: &ir.Package{Name: "demo"}, Value: v})
	fmt.Printf("%d bytes, %v\nrow: % x\n", len(b), err, b[len(b)-8:])
	// Output:
	// 72 bytes, <nil>
	// row: 02 00 00 00 01 05 00 00
}
