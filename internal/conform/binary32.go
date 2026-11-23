package conform

import (
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// isBinary32 reports f a binary32 value: within binary32's range, and unchanged by rounding to it.
func isBinary32(f float64) bool {
	return math.Abs(f) <= math.MaxFloat32 && float64(float32(f)) == f
}

// argsAtWidth reports each float at a Float32 parameter, list elements and optionals included, binary32; else no test vector (DECISIONS 587).
func argsAtWidth(args []value.Value, params []types.Type) bool {
	for i, a := range args {
		if i < len(params) && !atWidth(a, params[i]) {
			return false
		}
	}
	return true
}

// atWidth is argsAtWidth for one value v of type t.
func atWidth(v value.Value, t types.Type) bool {
	switch x := t.Base().(type) {
	case *types.OptionalType:
		return atWidth(v, x.Elem)
	case *types.ListType:
		l, isList := v.(*value.List)
		return !isList || !slices.ContainsFunc(l.Elems, func(e value.Value) bool { return !atWidth(e, x.Elem) })
	}
	f, ok := v.(*value.Float)
	return !ok || t.Base() != types.Type(types.Float32Type) || isBinary32(f.V)
}

// readsAtWidth reports each projected Float32 leaf, list elements included, a binary32 value; a call with another gives no tuple (DECISIONS 587).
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
	if l, isList := v.(*value.List); isList && t.Kind == types.List && t.Elem != nil {
		return !slices.ContainsFunc(l.Elems, func(e value.Value) bool { return !leafAtWidth(e, *t.Elem) })
	}
	f, ok := v.(*value.Float)
	return !ok || types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed} != types.Float32Type || isBinary32(f.V)
}
