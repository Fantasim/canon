package std

import (
	"math"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Arith32 is a op b on two Float32s: binary64, rounded once to binary32; E4104 for NaN or an infinity (TYPES.md §7.3).
func Arith32(h Host, op Op, a, b value.Value, p *value.Prov) (value.Value, bool) {
	return float32Result(h, floatArith(op, floatOf(a), floatOf(b)), p)
}

// add32 is a + b in binary32 (sum's accumulator over a Float32 list).
func add32(h Host, a, b value.Value, p *value.Prov) (value.Value, bool) {
	return Arith32(h, OpAdd, a, b, p)
}

// float32Result is f rounded once to binary32, E4104 for NaN or a rounding to an infinity (EVALUATION.md §6.2).
func float32Result(h Host, f float64, p *value.Prov) (value.Value, bool) {
	if !(math.Abs(f) < float32Max) {
		h.Fail(diag.E4104.At(h.Site(), h.Site()))
		return nil, false
	}
	return &value.Float{V: float64(float32(f)), T: types.Float32Type, P: p}, true
}

// isFloat32 reports a type whose base is Float32 (TYPES.md §2).
func isFloat32(t types.Type) bool {
	return t != nil && t.Base() == types.Type(types.Float32Type)
}

// floatType is the float type of t's width: Float32 for a Float32, Float for any other.
func floatType(t types.Type) types.Type {
	if isFloat32(t) {
		return types.Float32Type
	}
	return types.FloatType
}

// widthResult is f at the width of the static result t, E4104 for NaN or an infinity there (TYPES.md §7.3).
func widthResult(h Host, f float64, t types.Type, p *value.Prov) (value.Value, bool) {
	if isFloat32(t) {
		return float32Result(h, f, p)
	}
	return floatResult(h, f, p)
}

// convFloat32 is Float32(x): rounded once to binary32, E4104 when a Float rounds to an infinity (STDLIB.md §2.1).
func convFloat32(h Host, c *Call) (value.Value, bool) {
	switch x := c.arg(0).(type) {
	case *value.Int:
		return &value.Float{V: float64(float32(x.V)), T: types.Float32Type, P: c.Prov}, true
	case *value.Float:
		return float32Result(h, x.V, c.Prov)
	}
	return nil, false
}
