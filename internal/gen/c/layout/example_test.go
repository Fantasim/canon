package clayout_test

import (
	"fmt"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A list of strings: one segment of three rows, its strings suffix-shared in the pool (CL-15), each cell an
// offset and a length (CL-16 a), packed at the width their span needs.
func ExampleLayout() {
	names := []value.Value{&value.Str{V: "red"}, &value.Str{V: "bored"}, &value.Str{V: "ed"}}
	p := &ir.Package{Name: "demo", Values: []*ir.Value{{
		Name: "names",
		Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.String}},
		V:    &value.List{Elems: names},
	}}}
	lay, err := clayout.Layout(p, clayout.LengthColumn)
	if err != nil {
		fmt.Println(err)
		return
	}
	s := lay.Values[0].Segments[0]
	fmt.Printf("pool %q, %s: %d rows", lay.Pool.Bytes, s.Position, s.Rows)
	for _, a := range s.Columns[0].Arrays {
		fmt.Printf(", %s %d bits from %d (%d B)", a.Name, a.Width, a.Base, a.Size())
	}
	fmt.Println()
	// Output: pool "bored", names: 3 rows, names##0#codes 2 bits from 0 (4 B), names##0#lengths 2 bits from 2 (4 B)
}
