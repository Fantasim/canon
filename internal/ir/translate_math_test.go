package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

const mathSrc = `package a

/// Root.
export fn root(x: Float) -> Float { return sqrt(x) }

/// Root of a Float32.
export fn root32(x: Float32) -> Float32 { return sqrt(x) }

/// Root of a literal.
export fn rootLit(x: Float) -> Float { return x + sqrt(2) }

/// Power by an Int.
export fn power(x: Float, n: Int) -> Float { return pow(x, n) }

/// Power by a literal.
export fn square(x: Float) -> Float { return pow(x, 2) }

/// Power by a sized Int.
export fn small(x: Float, n: Int8) -> Float { return pow(x, n) }

/// Power of a literal base.
export fn base(n: Int) -> Float { return pow(2, n) }

/// And.
export fn and2(a: Int, b: Int) -> Int { return bitAnd(a, b) }

/// And of three.
export fn and3(a: Int, b: Int8, c: Int) -> Int { return bitAnd(a, b, c) }

/// Or.
export fn or2(a: Int, b: Int) -> Int { return bitOr(a, b) }

/// Xor of three.
export fn xor3(a: Int, b: Int, c: Int) -> Int { return bitXor(a, b, c) }

/// Not.
export fn not1(a: Int) -> Int { return bitNot(a) }

/// Left.
export fn left(a: Int, n: Int) -> Int { return shiftLeft(a, n) }

/// Right.
export fn right(a: Int, n: Int) -> Int { return shiftRight(a, n) }

emit go { out: "@features/a", package: "a" }
`

// CONFORMANCE.md §2.2 (DECISIONS 532 (D-POWINT), 537 (D-BITS)): sqrt, pow with an Int exponent and the six bit functions translate to one Call of their built-in, every argument kept in order and positional; sqrt keeps its argument's width, pow and the bit functions compute a Float and an Int.
func TestTranslateMathBits(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(mathSrc))
	fns := map[string]*ir.ExportFn{}
	for _, p := range w.build(t) {
		for _, fn := range p.Fns {
			fns[fn.Name] = fn
		}
	}
	f64, f32, i64 := types.FloatType.Bits, types.Float32Type.Bits, 0
	cases := []struct {
		fn    string
		want  ir.Builtin
		kinds []types.Kind
		bits  int // a Float's width; 0 for an Int
	}{
		{"root", ir.BuiltinSqrt, []types.Kind{types.Float}, f64},
		{"root32", ir.BuiltinSqrt, []types.Kind{types.Float}, f32},
		{"power", ir.BuiltinPow, []types.Kind{types.Float, types.Int}, f64},
		{"square", ir.BuiltinPow, []types.Kind{types.Float, types.Int}, f64},
		{"small", ir.BuiltinPow, []types.Kind{types.Float, types.Int}, f64},
		{"base", ir.BuiltinPow, []types.Kind{types.Float, types.Int}, f64},
		{"and2", ir.BuiltinBitAnd, []types.Kind{types.Int, types.Int}, i64},
		{"and3", ir.BuiltinBitAnd, []types.Kind{types.Int, types.Int, types.Int}, i64},
		{"or2", ir.BuiltinBitOr, []types.Kind{types.Int, types.Int}, i64},
		{"xor3", ir.BuiltinBitXor, []types.Kind{types.Int, types.Int, types.Int}, i64},
		{"not1", ir.BuiltinBitNot, []types.Kind{types.Int}, i64},
		{"left", ir.BuiltinShiftLeft, []types.Kind{types.Int, types.Int}, i64},
		{"right", ir.BuiltinShiftRight, []types.Kind{types.Int, types.Int}, i64},
	}
	for _, c := range cases {
		fn := fns[c.fn]
		if fn == nil || fn.Body == nil {
			t.Errorf("%s has no body:\n%s", c.fn, w.findings(t))
			continue
		}
		call, ok := fn.Body.(*ir.Call)
		if !ok {
			t.Errorf("%s: body %#v, want a Call", c.fn, fn.Body)
			continue
		}
		kind := types.Float
		if c.bits == i64 {
			kind = types.Int
		}
		if call.Fn != c.want || call.T.Kind != kind || kind == types.Float && call.T.Bits != c.bits || !argKinds(call.Args, c.kinds) {
			t.Errorf("%s: Call{Fn %d, T %v/%d, %d args}, want Fn %d, T %v/%d, argument kinds %v", c.fn, call.Fn, call.T.Kind, call.T.Bits, len(call.Args), c.want, kind, c.bits, c.kinds)
		}
	}
	if b, ok := fns["rootLit"].Body.(*ir.Binary); !ok || !isCall(b.Y, ir.BuiltinSqrt) {
		t.Errorf("rootLit: %#v, want x + a sqrt Call", fns["rootLit"].Body)
	}
}

// argKinds reports arguments of exactly the given kinds, in order.
func argKinds(args []ir.PExpr, kinds []types.Kind) bool {
	if len(args) != len(kinds) {
		return false
	}
	for i, a := range args {
		if a.Type().Kind != kinds[i] {
			return false
		}
	}
	return true
}

// isCall reports a Call of the built-in fn.
func isCall(n ir.PExpr, fn ir.Builtin) bool {
	c, ok := n.(*ir.Call)
	return ok && c.Fn == fn
}
