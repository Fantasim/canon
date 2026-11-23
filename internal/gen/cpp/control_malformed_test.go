package cppgen_test

import (
	"errors"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
)

// CONFORMANCE.md §2.5 (DECISIONS 522): a list loop over a value that is no list, a `break` outside a loop and a `for` without its body are malformed IR, never written.
func TestControlMalformedIR(t *testing.T) {
	cases := []struct {
		name string
		st   ir.Stmt
	}{
		{"list loop", &ir.ForList{Var: "x", List: &ir.ParamRef{T: tInt}, Body: block(ret(lit(tInt, num(1))))}},
		{"break outside", &ir.BreakStmt{}},
		{"continue", &ir.ContinueStmt{}},
		{"for no body", &ir.ForRange{Var: "i", Lo: lit(tInt, num(0)), Hi: lit(tInt, num(1))}},
		{"match no value", &ir.MatchStmt{}},
		{"let no value", &ir.LetStmt{Name: "y"}},
	}
	for _, c := range cases {
		name, st := c.name, c.st
		p := pipeline()
		fn := p.Types[0].(*ir.Record).Methods[1]
		fn.Body = &ir.Block{T: tInt, Stmts: []ir.Stmt{st, ret(lit(tInt, num(0)))}}
		if _, err := cppgen.Generate(p, p.Emits[1]); !errors.Is(err, cppgen.ErrMalformed) {
			t.Errorf("%s: Generate: %v, want ErrMalformed", name, err)
		}
	}
}
