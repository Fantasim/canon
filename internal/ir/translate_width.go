package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// isFloat32 reports a type whose base is Float32 (TYPES.md §2).
func isFloat32(ty types.Type) bool {
	return ty != nil && ty.Base() == types.Type(types.Float32Type)
}

// widthOf is the float type of ty's width, without refinement: Float32 for a Float32, Float for any other.
func widthOf(ty types.Type) types.Type {
	if isFloat32(ty) {
		return types.Float32Type
	}
	return types.FloatType
}

// binary32 reports a TypeRef of a Float32 value.
func binary32(tr TypeRef) bool {
	return tr.Kind == types.Float && tr.Bits == types.Float32Type.Bits
}

// floatRef is a float TypeRef's width as a TypeRef without refinement: Float32 or Float.
func (t *translator) floatRef(tr TypeRef) TypeRef {
	if binary32(tr) {
		return t.s.ref(types.Float32Type)
	}
	return t.s.ref(types.FloatType)
}

// widened is a and b at one width, a Float32 beside a Float widened exactly: operators never round an operand (TYPES.md §7.1, §7.5; DECISIONS 534).
func (t *translator) widened(a, b PExpr) (PExpr, PExpr) {
	ta, tb := a.Type(), b.Type()
	switch {
	case ta.Kind != types.Float || tb.Kind != types.Float || binary32(ta) == binary32(tb):
		return a, b
	case binary32(ta):
		return &Convert{T: t.s.ref(types.FloatType), X: a}, b
	}
	return a, &Convert{T: t.s.ref(types.FloatType), X: b}
}

// toWidth is n converted to want's float width when it has the other one (TYPES.md §6.2): a store's rounding or widening.
func (t *translator) toWidth(n PExpr, want TypeRef) PExpr {
	have := n.Type()
	if have.Kind != types.Float || want.Kind != types.Float || binary32(have) == binary32(want) {
		return n
	}
	return &Convert{T: t.floatRef(want), X: n}
}

// widthConv is n under the checker's FloatWiden or FloatRound to conv.To's width: a literal takes the value, anything else is a Convert (DECISIONS 534).
func (t *translator) widthConv(n PExpr, conv *check.Conversion) PExpr {
	to := widthOf(conv.To)
	lit, isLit := n.(*Lit)
	if !isLit {
		return &Convert{T: t.s.ref(to), X: n}
	}
	return &Lit{T: t.s.ref(to), V: floatAt(lit.V, to)}
}

// floatAt is v, a number folded with or without its conversion, as a value of the float type to: rounded once to its width, or widened exactly.
func floatAt(v value.Value, to types.Type) value.Value {
	switch x := v.(type) {
	case *value.Int:
		if isFloat32(to) {
			return &value.Float{V: float64(float32(x.V)), T: to, P: x.P} // once, from the integer (TYPES.md §5.3)
		}
		return &value.Float{V: float64(x.V), T: to, P: x.P}
	case *value.Float:
		switch {
		case isFloat32(x.T) == isFloat32(to):
			return x
		case isFloat32(to):
			return &value.Float{V: float64(float32(x.V)), T: to, P: x.P}
		}
		return &value.Float{V: x.V, T: to, P: x.P}
	}
	return v
}

// isWidthConv reports the checker's conversion of a float to the other width.
func isWidthConv(conv *check.Conversion) bool {
	return conv != nil && (conv.Kind == check.ConvFloatWiden || conv.Kind == check.ConvFloatRound)
}

// presentWidth is a ?? operand's read under Present of a width conversion: a Convert of the read's present value, T its element at the new width (TYPES.md §6.2).
func (t *translator) presentWidth(left syntax.Expr, read PExpr) PExpr {
	conv := t.s.info.Conv[left]
	if read == nil || conv == nil || conv.Kind != check.ConvPresent || !isWidthConv(conv.Inner) {
		return read
	}
	return &Convert{T: t.s.ref(widthOf(conv.Inner.To)), X: read}
}

// widthConversion is `Float(x)` of a Float32 x, its widening, or `Float32(x)` of one, x itself (STDLIB.md §2.1); false for any other call, a built-in.
func (t *translator) widthConversion(x *syntax.CallExpr, spec builtinSpec) (PExpr, bool) {
	toFloat32 := spec.fn == BuiltinFloat32
	if spec.kinds == nil || spec.fn != BuiltinFloat && !toFloat32 || len(x.Args) != 1 || x.Args[0].Name != nil ||
		!isFloat32(t.s.info.Types[syntax.Unparen(x.Args[0].Value)]) {
		return nil, false
	}
	n := t.expr(x.Args[0].Value)
	if n == nil {
		return nil, true
	}
	want := types.Type(types.FloatType)
	if toFloat32 {
		want = types.Float32Type
	}
	return t.toWidth(n, t.s.ref(want)), true
}
