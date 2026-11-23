package tsgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// rounds reports a Convert to Float32, which rounds (E3202); a widening is the operand itself, since a binary32 value is an exact number (DECISIONS 534 (D-F32ARITH), CONFORMANCE.md §3).
func rounds(x *ir.Convert) bool { return x.T.Bits == float32Bits }

// convert is a change of float width: canonF32 (nearest even, E3202 on overflow) to Float32, the operand itself to Float.
func (t *tr) convert(x *ir.Convert) string {
	if !rounds(x) {
		return t.expr(x.X)
	}
	return fmt.Sprintf(callFormat, t.g.helper(canonF32Name), t.expr(x.X))
}

// coalesce is `x ?? y`; a rounding Convert of the optional read converts the present value only (`r === null ? null : canonF32(r)`), a widening is the read itself (IR invariant 2, DECISIONS 534).
func (t *tr) coalesce(x *ir.Coalesce) string {
	switch l := x.X.(type) {
	case *ir.NoneLit: // TypeScript refuses `null ?? y` (TS2871): the IR folds it, a hand-built one is folded here
		return t.expr(x.Y)
	case *ir.Wrap: // and a value it types never null (TS2869)
		return t.expr(l.X)
	}
	if c, ok := x.X.(*ir.Convert); ok && rounds(c) {
		read := t.operand(c.X)
		return lparen + fmt.Sprintf(nullGuardFormat, read, t.g.helper(canonF32Name), read) + rparen + coalesceOp + t.operand(x.Y)
	}
	return t.operand(x.X) + coalesceOp + t.operand(x.Y)
}

// float32Of is `Float32(x)`: an Int rounded once by Math.fround, a Float by canonFround (E4104 when it rounds to an infinity).
func (t *tr) float32Of(arg ir.PExpr, text string) string {
	if arg.Type().Kind == types.Int {
		return mathCall(mathFround, []string{text})
	}
	return fmt.Sprintf(callFormat, t.g.helper(canonFroundName), text)
}
