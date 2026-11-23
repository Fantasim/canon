package conform

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// isBinary32 reports f a binary32 value: within binary32's range, and unchanged by rounding to it.
func isBinary32(f float64) bool {
	return math.Abs(f) <= math.MaxFloat32 && float64(float32(f)) == f
}

// argsAtWidth reports each argument of a Float32 parameter a binary32 value; a call with another gives no test vector (DECISIONS 587).
func argsAtWidth(args []value.Value, params []types.Type) bool {
	for i, a := range args {
		f, ok := a.(*value.Float)
		if ok && i < len(params) && params[i].Base() == types.Type(types.Float32Type) && !isBinary32(f.V) {
			return false
		}
	}
	return true
}

// readsAtWidth reports each projected Float32 leaf a binary32 value; a call with another gives no tuple (DECISIONS 587).
func readsAtWidth(vs []value.Value, reads []*ir.Read) bool {
	for i, v := range vs {
		if i < len(reads) && !leafAtWidth(v, reads[i].Type) {
			return false
		}
	}
	return true
}

// leafAtWidth is readsAtWidth for one read value v of type t.
func leafAtWidth(v value.Value, t ir.TypeRef) bool {
	f, ok := v.(*value.Float)
	return !ok || types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed} != types.Float32Type || isBinary32(f.V)
}
