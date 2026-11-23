package cppgen

import (
	"fmt"
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// f32 reports a Float32: a float whose width is binary32 (DECISIONS 534 (D-F32ARITH)). The IR gives every float node its width.
func f32(t ir.TypeRef) bool { return t.Kind == types.Float && t.Bits == float32Bits }

// floatWidth is the width, 32 or 64, of a float type.
func floatWidth(t ir.TypeRef) int {
	if f32(t) {
		return float32Bits
	}
	return bits64
}

// exact reports f a finite value of the slot's width, else records the malformed IR: NaN and the infinities are no Canon value, and a Float32 slot (a literal, a bound, a bound constant, a range side, a vector value) holds exactly a binary32 value (EVALUATION.md §6.2; DECISIONS 534, 535).
func (g *gen) exact(f float64, bits int) bool {
	if ir.ExactAt(f, bits) {
		return true
	}
	g.fail(&notFiniteError{f: f, bits: bits, at: g.at})
	return false
}

// boundText is a bound of a slot of that width, judged at the width and written with the shortest binary64 digits that read back exactly: a Float32 bound is compared in binary64 (CODEGEN.md §5.15; DECISIONS 535 (D-F32BOUND)).
func (g *gen) boundText(f float64, bits int) string {
	if !g.exact(f, bits) {
		return cppInvalid
	}
	return g.floatLit(f, bits64)
}

// below is the float of that width just under h, a value of the width: the largest value an exclusive bound admits.
func below(h float64, bits int) float64 {
	if bits == float32Bits {
		return float64(math.Nextafter32(float32(h), float32(math.Inf(-1))))
	}
	return math.Nextafter(h, math.Inf(-1))
}

// narrowed is v, a binary64 helper's result that is exactly a binary32 value (-a, abs, min, max, clamp and a range check of a Float32), as a float: an explicit conversion, warning-free under MSVC /W4 (CONFORMANCE.md §3).
func narrowed(v string) string { return fmt.Sprintf(staticCastFormat, cppFloat, v) }

// widthChange is the change of float width x applied to v, the C++ text of x.X: to Float32 canon::ToFloat32 rounds to nearest-even (E3202), to Float static_cast<double> widens exactly (DECISIONS 534; CONFORMANCE.md §2.3).
func widthChange(x *ir.Convert, v string) string {
	if f32(x.T) {
		return fmt.Sprintf(helperFormat, toFloat32, unparen(v))
	}
	return fmt.Sprintf(staticCastFormat, cppDouble, unparen(v))
}

// convert is a Convert, the only change of float width; one between other kinds is malformed IR.
func (t *tr) convert(x *ir.Convert, b *block) string {
	if x.T.Kind != types.Float || x.X == nil || x.X.Type().Kind != types.Float {
		t.g.fail(fmt.Errorf(floatNodeFormat, errFloatNode, x, t.g.at))
		return cppInvalid
	}
	return widthChange(x, t.expr(x.X, b))
}

// float32Of is `Float32(x)`: of an Int C++'s own single rounding, of a Float canon::Float32Of (E4104 when it rounds to an infinity) (CONFORMANCE.md §3).
func float32Of(arg ir.PExpr, v string) string {
	if arg.Type().Kind == types.Int {
		return fmt.Sprintf(staticCastFormat, cppFloat, v)
	}
	return fmt.Sprintf(helperFormat, float32OfHelper, v)
}

// arithHelper is the helper of an arithmetic operator: binary32's when the operation is one, a Duration division's, else by operand kind; ok is false for an operator binary32 has no helper for (`%`, E3007).
func arithHelper(x *ir.Binary) (helper string, ok bool) {
	xk, yk := x.X.Type().Kind, x.Y.Type().Kind
	switch {
	case f32(x.T):
		helper, ok = opHelper32[x.Op]
		return helper, ok
	case x.Op == ir.OpDiv && xk == types.Duration && yk == types.Duration:
		return divDuration, true
	case xk == types.Float || yk == types.Float:
		return opHelper[x.Op] + floatSuffix, true
	}
	return opHelper[x.Op] + intSuffix, true
}

// presentRead splits a `??` left side into the optional read and the width change over its present value, if any (IR invariant 2, DECISIONS 534).
func presentRead(x ir.PExpr) (read *ir.ReadRef, conv *ir.Convert) {
	if c, ok := x.(*ir.Convert); ok {
		conv, x = c, c.X
	}
	read, _ = x.(*ir.ReadRef)
	return read, conv
}

// sameWidth records malformed IR when a v, stored, passed or returned as dst, an operand of an operation of type dst, or a branch or arm of a join of type dst, is a float of the other width: the IR converts a width only in a Convert, so every store, return, argument, operand and branch is at its destination's width (IR invariants 1 and 3, DECISIONS 534), and C++ would narrow a double silently.
func (g *gen) sameWidth(dst ir.TypeRef, vs ...ir.PExpr) {
	dst = presentType(dst)
	for _, v := range vs {
		if v == nil {
			continue
		}
		vt := presentType(v.Type())
		if dst.Kind != types.Float || vt.Kind != types.Float || floatWidth(dst) == floatWidth(vt) {
			continue
		}
		g.fail(&widthError{got: floatWidth(vt), want: floatWidth(dst), at: g.at})
	}
}

// presentType is an optional type's element, the type itself otherwise: an optional is stored and passed at its element's width (DECISIONS 534).
func presentType(t ir.TypeRef) ir.TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return *t.Elem
	}
	return t
}

// presentValue is a `??` left side's present value, the expression whose width the join's must equal: the Convert over the read, else the read at its own type.
func presentValue(r *ir.Read, conv *ir.Convert) ir.PExpr {
	if conv != nil {
		return conv
	}
	return &ir.ReadRef{T: r.Type}
}
