package gogen

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// f32 reports a Float32: a float whose width is binary32 (DECISIONS 534). The IR gives every float node its width.
func f32(t ir.TypeRef) bool { return t.Kind == types.Float && t.Bits == float32Bits }

// floatWidth is the width, 32 or 64, of a float type.
func floatWidth(t ir.TypeRef) int {
	if f32(t) {
		return float32Bits
	}
	return float64Bits
}

// typedLit is the Go text v of a Float32 literal x as a typed float32 constant: Go folds two untyped constants exactly, never at binary32 (DECISIONS 535); any other operand is v.
func typedLit(x ir.PExpr, v string) string {
	l, ok := x.(*ir.Lit)
	if !ok || !f32(l.T) || negativeZeroLit(l) {
		return v
	}
	return goFloat32 + lparen + v + rparen
}

// negativeZeroLit reports a -0.0, which floatLit already writes as a typed float32 (decision 181).
func negativeZeroLit(l *ir.Lit) bool {
	f, ok := l.V.(*value.Float)
	return ok && f.V == 0 && math.Signbit(f.V)
}

// convert is a change of float width, the only one (DECISIONS 534): to Float32 rt.ToFloat32 rounds to nearest-even (E3202), to Float it widens exactly.
func (t *tr) convert(x *ir.Convert, b *lines) string {
	return t.widthChange(x, t.expr(x.X, b))
}

// widthChange is x applied to v, the Go text of x.X.
func (t *tr) widthChange(x *ir.Convert, v string) string {
	if f32(x.T) {
		return t.g.rtCall(toFloat32, v)
	}
	return goFloat64 + lparen + typedLit(x.X, v) + rparen
}

// negName is the rt helper of unary minus at t's kind and width.
func negName(t ir.TypeRef) string {
	if f32(t) {
		return negF32
	}
	return negHelper.of(t.Kind == types.Float)
}

// arithName is the rt helper of an arithmetic operator: binary32's when the operation is one, else by operand kind.
func arithName(x *ir.Binary, h helperPair) string {
	if name, ok := opHelper32[x.Op]; ok && f32(x.T) {
		return name
	}
	return h.of(x.X.Type().Kind == types.Float || x.Y.Type().Kind == types.Float)
}

// comparable32 types the operands of a comparison of two literals: Go compares two untyped constants exactly, which two decimals of one binary32 value would pass (DECISIONS 535).
func comparable32(x *ir.Binary, ops []string) []string {
	if _, arithmetic := opHelper[x.Op]; arithmetic || !f32(x.X.Type()) {
		return ops
	}
	if _, ok := x.X.(*ir.Lit); !ok {
		return ops
	}
	if _, ok := x.Y.(*ir.Lit); !ok {
		return ops
	}
	return []string{typedLit(x.X, ops[0]), typedLit(x.Y, ops[1])}
}

// float32Call is a call whose result or arguments are binary32: Float32(x) of an Int is Go's own single-rounding conversion, of a Float rt.Float32Of (E4104); abs, min, max and clamp have binary32 helpers. ok is false for any other call.
func (t *tr) float32Call(x *ir.Call, args []string) (text string, ok bool) {
	switch {
	case x.Fn == ir.BuiltinFloat32 && len(args) == 1 && x.Args[0].Type().Kind == types.Int:
		return goFloat32 + lparen + args[0] + rparen, true
	case x.Fn == ir.BuiltinFloat32 && len(args) == 1:
		return t.g.rtCall(float32Of, args[0]), true
	case x.Fn == ir.BuiltinSqrt && f32(x.T):
		return goFloat32 + lparen + t.g.rtCall(mathHelper[x.Fn].float, goFloat64+lparen+args[0]+rparen) + rparen, true
	case f32(x.T):
		name, found := builtinHelper32[x.Fn]
		if !found {
			return "", false
		}
		return t.foldLeft(x, name, args), true
	}
	return "", false
}

// foldLeft is min, max, bitAnd, bitOr or bitXor nesting left to right, any other helper one call.
func (t *tr) foldLeft(x *ir.Call, name string, args []string) string {
	if !leftFold[x.Fn] {
		return t.g.rtCall(name, args...)
	}
	acc := args[0]
	for _, a := range args[1:] {
		acc = t.g.rtCall(name, acc, a)
	}
	return acc
}

// presentRead splits a `??` left side into the optional read and the width change over it, if any: neither is optional (DECISIONS 534).
func presentRead(x ir.PExpr) (read *ir.ReadRef, conv *ir.Convert) {
	if c, ok := x.(*ir.Convert); ok {
		conv, x = c, c.X
	}
	read, _ = x.(*ir.ReadRef)
	return read, conv
}

// coalesceConverted is `x ?? y` with a width change over the present value only: the conversion runs in the branch taken when the read is present.
func (t *tr) coalesceConverted(x *ir.Coalesce, r *ir.ReadRef, conv *ir.Convert, b *lines) optVal {
	v := t.read(r.Index, true)
	dst := t.newVar(x.T, b)
	b.add(ifOpenFormat, t.p.plan.OKs[r.Index])
	b.add(assignLineFormat, dst.v, t.widthChange(conv, v))
	if dst.ok != "" {
		b.add(assignLineFormat, dst.ok, trueLit)
	}
	b.add(elseLine)
	t.assignVal(dst, x.Y, b)
	b.add(closeBrace)
	return dst
}
