package gogen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// f32Const is a Float32 literal holding the binary32 value of v, as the evaluator does.
func f32Const(v float64) *ir.Lit {
	return lit(f32T, &value.Float{V: float64(float32(v)), T: types.Float32Type})
}

// widen is the exact Float32 to Float change of x.
func widen(x ir.PExpr) *ir.Convert { return &ir.Convert{T: fltT, X: x} }

// sqrt32 is the evaluator's sqrt of a Float32: the binary64 root rounded once to binary32 (STDLIB.md §2.2).
func sqrt32(v float64) *value.Float {
	return &value.Float{V: float64(float32(math.Sqrt(float64(float32(v))))), T: types.Float32Type}
}

// f32ConstFns are a Float32 constant that is no binary64 value (1e-45 a subnormal, 0.1 inexact) in every position that widens it to binary64: it is its binary32 value there, never the untyped constant (TYPES.md §7.3, CONFORMANCE.md §5, DECISIONS 533, 535).
func f32ConstFns() []spec {
	var out []spec
	for _, c := range []struct {
		name string
		v    float64
	}{{"Tiny", 1e-45}, {"Tenth", 0.1}} {
		x := float64(float32(c.v))
		out = append(out, []spec{
			{
				name: "sqrt" + c.name, params: params(intT, "n"), result: f32T, body: builtin(ir.BuiltinSqrt, f32T, f32Const(c.v)),
				vecs: []vec{ok(nil, sqrt32(c.v), num(0))},
			},
			{
				name: "pow" + c.name, params: params(intT, "n"), result: fltT,
				body: builtin(ir.BuiltinPow, fltT, widen(f32Const(c.v)), lit(intT, num(2))),
				vecs: []vec{ok(nil, flt(math.Pow(x, 2)), num(0))},
			},
			{
				name: "widen" + c.name, params: params(intT, "n"), result: fltT, body: widen(f32Const(c.v)),
				vecs: []vec{ok(nil, flt(x), num(0))},
			},
			{
				name: "mixed" + c.name, params: params(fltT, "y"), result: fltT,
				body: bin(ir.OpAdd, fltT, widen(f32Const(c.v)), prm(0, fltT)),
				vecs: []vec{ok(nil, flt(x+1), flt(1))},
			},
			{
				name: "cmp" + c.name, params: params(fltT, "y"), result: boolT,
				body: bin(ir.OpEq, boolT, widen(f32Const(c.v)), prm(0, fltT)),
				vecs: []vec{ok(nil, yes(true), flt(x)), ok(nil, yes(false), flt(c.v))},
			},
		}...)
	}
	return out
}
