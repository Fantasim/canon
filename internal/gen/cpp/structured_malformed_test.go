package cppgen_test

import (
	"errors"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// IMPLEMENTATION-PLAN §4.5 (DECISIONS 525-527): a structured node of a shape the IR never gives stops the generator with ErrMalformed, never written: `??` whose fallback is optional while its value is never none, an index of no list, an unwrap or none of no optional, a record literal of no record, a list loop over no list.
func TestStructuredMalformedIR(t *testing.T) {
	optInt := ir.TypeRef{Kind: types.Optional, Elem: &tInt}
	cases := []struct {
		name string
		x    ir.PExpr
	}{
		{"optional fallback", &ir.Coalesce{T: tInt, X: &ir.ParamRef{T: optInt}, Y: &ir.Wrap{T: optInt, X: lit(tInt, num(1))}}},
		{"index of no list", &ir.Index{T: tInt, X: &ir.ParamRef{T: tInt}, I: lit(tInt, num(0))}},
		{"none of no optional", &ir.NoneLit{T: tInt}},
		{"wrap into no optional", &ir.Wrap{T: tInt, X: lit(tInt, num(1))}},
		{"record of no record", &ir.RecordLit{T: tInt}},
		{"let without a body", &ir.Let{T: tInt, Name: "opt1", Value: lit(tInt, num(1))}},
		{"coalesce of no optional", &ir.Coalesce{T: tInt, X: &ir.ParamRef{T: tInt}, Y: lit(tInt, num(1))}},
	}
	for _, c := range cases {
		p := pipeline()
		fn := p.Types[0].(*ir.Record).Methods[1]
		fn.Body = &ir.Block{T: tInt, Stmts: []ir.Stmt{ret(c.x)}}
		if _, err := cppgen.Generate(p, p.Emits[1]); !errors.Is(err, cppgen.ErrMalformed) {
			t.Errorf("%s: Generate: %v, want ErrMalformed", c.name, err)
		}
	}
}
