package gogen_test

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

func not(x ir.PExpr) *ir.Unary { return &ir.Unary{T: boolT, Op: ir.OpNot, X: x} }
func neg(t ir.TypeRef, x ir.PExpr) *ir.Unary {
	return &ir.Unary{T: t, Op: ir.OpNeg, X: x}
}

// notMethods are Potion methods whose `not` and `==` meet an `is` test (CODEGEN.md §6, CONFORMANCE.md §2.2: a unary `!` binds tighter than the `==` an `is` prints as).
func (c *calc) notMethods() []spec {
	is := func(k int) *ir.IsCase { return &ir.IsCase{T: boolT, X: rd(0, c.shapeT), Case: k} }
	reads := []*ir.Read{{Name: "shape", Path: []string{"shape"}, Type: c.shapeT}}
	circle, dot := vals(&value.CaseKind{Index: 0}), vals(&value.CaseKind{Index: 1})
	return []spec{
		{
			name: "notRound", params: params(intT, "n"), result: boolT, reads: reads, body: not(is(0)),
			vecs: []vec{ok(circle, yes(false), num(1)), ok(dot, yes(true), num(1))},
		},
		{
			name: "sameShape", params: params(boolT, "b"), result: boolT, reads: reads,
			body: bin(ir.OpEq, boolT, prm(0, boolT), is(0)),
			vecs: []vec{ok(circle, yes(true), yes(true)), ok(dot, yes(false), yes(true)), ok(dot, yes(true), yes(false))},
		},
	}
}

// logicFns are package fns where a unary operator meets a binary operand (CONFORMANCE.md §2.2).
func logicFns() []spec {
	a, b := prm(0, intT), prm(1, intT)
	x, y := prm(0, fltT), prm(1, fltT)
	bc := []*ir.Param{{Name: "b", Type: boolT}, {Name: "c", Type: boolT}}
	return []spec{
		{
			name: "notEq", params: params(intT, "a", "b"), result: boolT, body: not(bin(ir.OpEq, boolT, a, b)),
			vecs: []vec{ok(nil, yes(false), num(1), num(1)), ok(nil, yes(true), num(1), num(2))},
		},
		{
			name: "notLt", params: params(intT, "a", "b"), result: boolT, body: not(bin(ir.OpLt, boolT, a, b)),
			vecs: []vec{ok(nil, yes(true), num(2), num(1)), ok(nil, yes(false), num(1), num(2))},
		},
		{
			name: "notAnd", params: bc, result: boolT, body: not(bin(ir.OpAnd, boolT, prm(0, boolT), prm(1, boolT))),
			vecs: []vec{ok(nil, yes(false), yes(true), yes(true)), ok(nil, yes(true), yes(true), yes(false))},
		},
		{
			name: "negNegInt", params: params(intT, "a"), result: intT, body: neg(intT, neg(intT, a)),
			vecs: []vec{ok(nil, num(5), num(5)), ok(nil, num(-3), num(-3))},
		},
		{
			name: "negNegFloat", params: params(fltT, "x"), result: fltT, body: neg(fltT, neg(fltT, x)),
			vecs: []vec{ok(nil, flt(2.5), flt(2.5)), ok(nil, flt(-1.5), flt(-1.5))},
		},
		{
			name: "negSum", params: params(fltT, "x", "y"), result: fltT, body: neg(fltT, bin(ir.OpAdd, fltT, x, y)),
			vecs: []vec{ok(nil, flt(-3), flt(1), flt(2))},
		},
	}
}
