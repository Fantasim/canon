package cppgen

import (
	"fmt"
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// bound is a comparison of the name x with the float literal v, op read with the literal on the right.
type bound struct {
	x    ir.PExpr
	op   ir.Op
	v    float64
	bits int
}

// misjudgedRule is the pair Clang refuses for one join: x eq L beside x at L, or beside x past L⁺, L⁺ the next value above L.
type misjudgedRule struct{ eq, at, past ir.Op }

// misjudged is b when a op b is a misjudgedPairs pair of one name and its type's L, L < 0 above the lowest (DECISIONS 701).
func misjudged(op ir.Op, a, b ir.PExpr) (*ir.Binary, bool) {
	right, isCmp := b.(*ir.Binary)
	p, okP := boundOf(a)
	q, okQ := boundOf(b)
	if !isCmp || !okP || !okQ || p.bits != q.bits || !sameName(p.x, q.x) {
		return nil, false
	}
	return right, refused(op, p, q) || refused(op, q, p)
}

// refused reports eq and other the pair rule of op names.
func refused(op ir.Op, eq, other bound) bool {
	rule, ok := misjudgedPairs[op]
	if !ok || eq.op != rule.eq || eq.v >= 0 || eq.v == lowest(eq.bits) {
		return false
	}
	return other.op == rule.at && other.v == eq.v || other.op == rule.past && other.v == nextUp(eq.v, eq.bits)
}

// boundOf reads n as a comparison of a name with a float literal.
func boundOf(n ir.PExpr) (bound, bool) {
	c, isCmp := n.(*ir.Binary)
	if !isCmp {
		return bound{}, false
	}
	mirror, known := mirroredOp[c.Op]
	if v, bits, ok := floatValue(c.Y); ok && named(c.X) {
		return bound{x: c.X, op: c.Op, v: v, bits: bits}, known
	}
	if v, bits, ok := floatValue(c.X); ok && named(c.Y) {
		return bound{x: c.Y, op: mirror, v: v, bits: bits}, known
	}
	return bound{}, false
}

// floatValue reads n as a float literal: its value and width.
func floatValue(n ir.PExpr) (v float64, bits int, ok bool) {
	l, isLit := n.(*ir.Lit)
	if !isLit || l.T.Kind != types.Float {
		return 0, 0, false
	}
	f, isFloat := l.V.(*value.Float)
	if !isFloat {
		return 0, 0, false
	}
	return f.V, l.T.Bits, true
}

// named reports n a parameter, a read or a local: a C++ name Clang compares by its declaration.
func named(n ir.PExpr) bool {
	switch n.(type) {
	case *ir.ParamRef, *ir.ReadRef, *ir.LocalRef:
		return true
	default:
		return false
	}
}

// sameName reports a and b the same parameter, read or local.
func sameName(a, b ir.PExpr) bool {
	switch x := a.(type) {
	case *ir.ParamRef:
		y, ok := b.(*ir.ParamRef)
		return ok && x.Index == y.Index
	case *ir.ReadRef:
		y, ok := b.(*ir.ReadRef)
		return ok && x.Index == y.Index
	case *ir.LocalRef:
		y, ok := b.(*ir.LocalRef)
		return ok && x.Name == y.Name
	default:
		return false
	}
}

// lowest is the most negative finite value of a float width.
func lowest(bits int) float64 {
	if bits == float32Bits {
		return -math.MaxFloat32
	}
	return -math.MaxFloat64
}

// nextUp is the next value of a float width above v.
func nextUp(v float64, bits int) float64 {
	if bits == float32Bits {
		return float64(math.Nextafter32(float32(v), math.MaxFloat32))
	}
	return math.Nextafter(v, math.MaxFloat64)
}

// braced is the comparison c with its literal written `float{L}` or `double{L}`, which Clang reads as no literal.
func (t *tr) braced(c *ir.Binary, b *block) string {
	return fmt.Sprintf(nativeFormat, bracedSide(c.X, t.expr(c.X, b)), opText[c.Op], bracedSide(c.Y, t.expr(c.Y, b)))
}

// bracedSide is text, the C++ of n, in braces after its type when n is the literal.
func bracedSide(n ir.PExpr, text string) string {
	if l, isLit := n.(*ir.Lit); isLit {
		return floatType(l.T) + openBrace + text + closeBrace
	}
	return text
}
