package tsgen

import (
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// bound is an integer expression's bound, an inclusive int64 interval; the zero value is none (CONFORMANCE.md §4, Bit functions).
type bound struct {
	lo, hi int64
	known  bool
}

// int32Bound is the bound of bitAnd, bitOr and bitXor over int32 arguments (rule 7).
var int32Bound = bound{lo: math.MinInt32, hi: math.MaxInt32, known: true}

// within reports a bound inside lo..=hi.
func (b bound) within(lo, hi int64) bool { return b.known && b.lo >= lo && b.hi <= hi }

func (b bound) int32() bool { return b.within(math.MinInt32, math.MaxInt32) }

// hull is the smallest bound holding a and b, none when either is (rule 6).
func hull(a, b bound) bound {
	if !a.known || !b.known {
		return bound{}
	}
	return bound{lo: min(a.lo, b.lo), hi: max(a.hi, b.hi), known: true}
}

// bits32 is a bit function outside a @ts(bigint) fn written with JavaScript's own operator, parenthesized, where the bounds prove it gives the 64-bit result; false for the BigInt helper (CONFORMANCE.md §4, Bit functions; DECISIONS 538 (D-BITS-TS)).
func (t *tr) bits32(x *ir.Call) (string, bool) {
	op, ok := bitOperators[x.Fn]
	if !ok || t.fn.BigInt || !t.int32Operands(x) {
		return "", false
	}
	return t.bitForm(x, op), true
}

// bitForm is a bit function written with JavaScript's operator op over its operands, parenthesized: `(a & b & c)`, `(~a)`, `(a << n)`.
func (t *tr) bitForm(x *ir.Call, op string) string {
	operands := make([]string, len(x.Args))
	for i, a := range x.Args {
		operands[i] = t.operand(a)
	}
	if x.Fn == ir.BuiltinBitNot {
		return lparen + op + operands[0] + rparen
	}
	return lparen + strings.Join(operands, space+op+space) + rparen
}

// int32Operands reports every argument within int32, a shift's count within 0..31, and a left shift's rule 9 bound within int32.
func (t *tr) int32Operands(x *ir.Call) bool {
	switch x.Fn {
	case ir.BuiltinShiftLeft:
		return t.callBound(x).int32() // rule 9 bounds x within int32 and n within 0..31 only
	case ir.BuiltinShiftRight:
		return len(x.Args) == shiftArgs && t.exprBound(x.Args[0]).int32() && t.exprBound(x.Args[1]).within(0, maxShift32)
	case ir.BuiltinBitNot:
		return len(x.Args) == 1 && t.allInt32(x.Args)
	default:
		return len(x.Args) > 1 && t.allInt32(x.Args)
	}
}

func (t *tr) allInt32(args []ir.PExpr) bool {
	for _, a := range args {
		if !t.exprBound(a).int32() {
			return false
		}
	}
	return true
}

// exprBound is n's bound by the rules of CONFORMANCE.md §4's Bit functions bullet; an optional's is its present value's.
func (t *tr) exprBound(n ir.PExpr) bound {
	if !intValued(n.Type()) {
		return bound{}
	}
	switch x := n.(type) {
	case *ir.Lit:
		return litBound(x)
	case *ir.ParamRef:
		return t.paramBound(x.Index)
	case *ir.ReadRef:
		return t.readBound(x.Index)
	case *ir.LocalRef:
		b, _ := t.lookup(x.Name)
		return b.bound
	case *ir.Unwrap:
		return t.exprBound(x.X)
	case *ir.Unary:
		return t.negBound(x)
	case *ir.If:
		return hull(t.exprBound(x.Then), t.exprBound(x.Else))
	case *ir.Coalesce:
		return hull(t.exprBound(x.X), t.exprBound(x.Y))
	case *ir.Call:
		return t.callBound(x)
	}
	return bound{}
}

// intValued reports an Int, or an optional Int.
func intValued(t ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	return t.Kind == types.Int
}

// litBound is [v, v] (rule 1).
func litBound(x *ir.Lit) bound {
	v, ok := x.V.(*value.Int)
	if !ok || v == nil {
		return bound{}
	}
	return bound{lo: v.V, hi: v.V, known: true}
}

// paramBound is a declared parameter's, as its entry checks hold it (rule 2; CONFORMANCE.md §2.3).
func (t *tr) paramBound(i int) bound {
	in, ok := t.paramIn(i)
	if !ok {
		return bound{}
	}
	return declaredBound(in.t, t.g.rangeOf(in))
}

// readBound is a read of self's, valid since built (rule 3; CONFORMANCE.md §2.3); a structured parameter's read is none (rule 10).
func (t *tr) readBound(i int) bound {
	if i < 0 || i >= len(t.fn.Reads) {
		return bound{}
	}
	r := t.fn.Reads[i]
	if _, structured := r.Root(); structured || r.Presence {
		return bound{}
	}
	return declaredBound(r.Type, r.Type.Range)
}

// declaredBound is the range of the sized type t (Int8 … UInt32) intersected with the refinement r, `a..b` as `a..=b−1`; none when a side stays open.
func declaredBound(t ir.TypeRef, r *types.Bound) bound {
	if t.Kind != types.Int {
		return bound{}
	}
	b, hasLo, hasHi := bound{lo: math.MinInt64, hi: math.MaxInt64, known: true}, false, false
	if t.Bits > 0 && t.Bits < int64Bits {
		b.lo, b.hi, _ = types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
		hasLo, hasHi = true, true
	}
	if r != nil && r.HasLo {
		b.lo, hasLo = max(b.lo, r.Lo.I), true
	}
	if r != nil && r.HasHi {
		hi, ok := inclusiveHi(r)
		b.hi, hasHi = min(b.hi, hi), ok
	}
	if !hasLo || !hasHi || b.lo > b.hi {
		return bound{}
	}
	return b
}

// inclusiveHi is r's upper side as an inclusive one; false for an exclusive side below which no Int lies.
func inclusiveHi(r *types.Bound) (int64, bool) {
	if r.HiIncluded {
		return r.Hi.I, true
	}
	if r.Hi.I == math.MinInt64 {
		return 0, false
	}
	return r.Hi.I - 1, true
}

// negBound is −e's, [−hi, −lo] when lo exceeds the smallest Int (rule 5).
func (t *tr) negBound(x *ir.Unary) bound {
	b := t.exprBound(x.X)
	if x.Op != ir.OpNeg || !b.known || b.lo == math.MinInt64 {
		return bound{}
	}
	return bound{lo: -b.hi, hi: -b.lo, known: true}
}

// callBound is a bit function's bound (rules 7-9); any other call's is none (rule 10).
func (t *tr) callBound(x *ir.Call) bound {
	switch {
	case x.Fn == ir.BuiltinBitAnd || x.Fn == ir.BuiltinBitOr || x.Fn == ir.BuiltinBitXor:
		if len(x.Args) > 0 && t.allInt32(x.Args) {
			return int32Bound
		}
	case x.Fn == ir.BuiltinBitNot && len(x.Args) == 1:
		if b := t.exprBound(x.Args[0]); b.known {
			return bound{lo: ^b.hi, hi: ^b.lo, known: true} // [−hi−1, −lo−1], which no int64 overflows
		}
	case len(x.Args) == shiftArgs:
		return shiftBound(x.Fn, t.exprBound(x.Args[0]), t.exprBound(x.Args[1]))
	}
	return bound{}
}

// shiftBound is shiftRight's [min(lo, 0), max(hi, 0)] for n within 0..63 (rule 8), shiftLeft's corners for x within int32 and n within 0..31 (rule 9).
func shiftBound(fn ir.Builtin, x, n bound) bound {
	switch {
	case fn == ir.BuiltinShiftRight && x.known && n.within(0, maxShift64):
		return bound{lo: min(x.lo, 0), hi: max(x.hi, 0), known: true}
	case fn == ir.BuiltinShiftLeft && x.int32() && n.within(0, maxShift32):
		lo, hi := x.lo<<n.lo, x.lo<<n.hi // |x| ≤ 2^31 and n ≤ 31: every product is exact, within ±2^62
		top, end := x.hi<<n.lo, x.hi<<n.hi
		return bound{lo: min(lo, hi), hi: max(top, end), known: true}
	}
	return bound{}
}
