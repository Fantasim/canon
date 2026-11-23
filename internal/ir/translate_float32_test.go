package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

const float32Src = `package a

/// Binary32.
export fn ops(x: Float32, y: Float32) -> Float32 { return x * y }

/// Mixed.
export fn mixed(x: Float32, f: Float) -> Float { return x + f }

/// Halves x.
export fn half(x: Float32) -> Float32 { return x / 2.0 }

/// Calls half with a Float.
export fn caller(y: Float) -> Float32 { return half(y / 3.0) }

/// Rounds n.
export fn conv(n: Int) -> Float32 { return Float32(n) }

/// A typed Float32 let.
export fn typed(f: Float) -> Float32 {
  let a: Float32 = f
  return a
}

/// A refined Float32.
export fn refined(x: Float32(0.0..=0.05)) -> Float32 { return x }

emit go { out: "@features/a", package: "a" }
`

// CONFORMANCE.md §2.2, §2.3 (DECISIONS 534 (D-F32ARITH), 535 (D-F32BOUND), 536 (D-F32FIX)): the shapes generators read the width from.
func TestFloat32Shapes(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(float32Src))
	fns := map[string]*ir.ExportFn{}
	for _, p := range w.build(t) {
		for _, fn := range p.Fns {
			fns[fn.Name] = fn
		}
	}
	for _, name := range []string{"ops", "mixed", "caller", "conv", "typed", "refined"} {
		if fns[name] == nil || fns[name].Body == nil {
			t.Fatalf("%s has no body:\n%s", name, w.findings(t))
		}
	}
	if b, ok := fns["ops"].Body.(*ir.Binary); !ok || b.T.Bits != types.Float32Type.Bits {
		t.Errorf("ops: %#v, want a Binary of T.Bits 32", fns["ops"].Body)
	}
	if b, ok := fns["mixed"].Body.(*ir.Binary); !ok || b.T.Bits != types.FloatType.Bits || !widening(b.X) {
		t.Errorf("mixed: %#v, want a Float Binary over a widening Convert", fns["mixed"].Body)
	}
	if c, ok := fns["caller"].Body.(*ir.CallFn); !ok || len(c.Args) != 1 || !rounding(c.Args[0]) {
		t.Errorf("caller: %#v, want half's Float argument rounded by a Convert", fns["caller"].Body)
	}
	if c, ok := fns["conv"].Body.(*ir.Call); !ok || c.Fn != ir.BuiltinFloat32 || c.T.Bits != types.Float32Type.Bits {
		t.Errorf("conv: %#v, want the built-in Float32", fns["conv"].Body)
	}
	if b, ok := fns["typed"].Body.(*ir.Block); !ok || len(b.Stmts) == 0 || !typedRound(b.Stmts[0]) {
		t.Errorf("typed: %#v, want a let whose value a Convert rounds, checked at Float32", fns["typed"].Body)
	}
	if got := ir.RangeText(&fns["refined"].Params[0].Type); got != "0..=0.05" {
		t.Errorf("refined: RangeText %q, want %q", got, "0..=0.05")
	}
}

// widening reports a Convert of a Float32 to Float.
func widening(n ir.PExpr) bool {
	c, ok := n.(*ir.Convert)
	return ok && c.T.Bits == types.FloatType.Bits && c.X.Type().Bits == types.Float32Type.Bits
}

// rounding reports a Convert of a Float to Float32.
func rounding(n ir.PExpr) bool {
	c, ok := n.(*ir.Convert)
	return ok && c.T.Bits == types.Float32Type.Bits && c.X.Type().Bits == types.FloatType.Bits
}

// typedRound reports `let a: Float32 = f`: a rounding Convert, checked at Float32.
func typedRound(s ir.Stmt) bool {
	l, ok := s.(*ir.LetStmt)
	return ok && rounding(l.Value) && l.Check != nil && l.Check.Bits == types.Float32Type.Bits
}
