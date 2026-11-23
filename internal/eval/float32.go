package eval

import (
	"math"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// isFloat32 reports a type whose base is Float32 (TYPES.md §2).
func isFloat32(t types.Type) bool {
	return t != nil && t.Base() == types.Type(types.Float32Type)
}

// floatOfWidth is the float type of t's width: Float32 for a Float32, Float for any other.
func floatOfWidth(t types.Type) types.Basic {
	if isFloat32(t) {
		return types.Float32Type
	}
	return types.FloatType
}

// intToFloat is an integer literal as a float of to's width, rounded once (TYPES.md §5.3).
func intToFloat(i *value.Int, to types.Type) *value.Float {
	if isFloat32(to) {
		return &value.Float{V: float64(float32(i.V)), T: types.Float32Type, P: i.P}
	}
	return &value.Float{V: float64(i.V), T: types.FloatType, P: i.P}
}

// widen is a Float32 where a Float is expected: the same value, now a Float (TYPES.md §6.2, DECISIONS 536).
func (r *run) widen(v value.Value) value.Value {
	f, ok := v.(*value.Float)
	if !ok || f.T == types.Type(types.FloatType) {
		return v
	}
	return r.ev.carry(v, &value.Float{V: f.V, T: types.FloatType, P: f.P})
}

// round is a Float where a Float32 is expected: nearest binary32, E3202 on overflow, left to store at a storage value (TYPES.md §6.2).
func (r *run) round(v value.Value, e syntax.Expr, at *vpath) value.Value {
	f, ok := v.(*value.Float)
	switch {
	case !ok:
		return v
	case r.stored[e] > 0 && math.Abs(f.V) >= float32Max:
		return v // its storage point reports it, naming the holder (DECISIONS 464): an argument's before the next (587)
	}
	return r.round32(f, types.Float32Type, site{}, at)
}

// narrowArg gives an argument its parameter's float width before the next is evaluated; entry checks the rest (DECISIONS 587).
func (r *run) narrowArg(v value.Value, t types.Type, s site) value.Value {
	if v == nil || !holdsFloat32(t) {
		return v
	}
	outer := r.conv
	r.conv = conversion{root: v, widths: true}
	w := r.walk(v, t, s, nil)
	r.conv = outer
	return w
}

// evalStored evaluates e, the value of a storage point: an overflowing rounding inside it is store's to report (API.md F12).
func (r *run) evalStored(e syntax.Expr, at *vpath) value.Value {
	parts := storedParts(e)
	if r.stored == nil {
		r.stored = map[syntax.Expr]int{}
	}
	for _, x := range parts {
		r.stored[x]++
	}
	v := r.evalAt(e, at)
	for _, x := range parts {
		if r.stored[x]--; r.stored[x] == 0 {
			delete(r.stored, x)
		}
	}
	return v
}

// storedParts are e and what its value is made of as stored: list elements, map keys and values, branches, `??` operands.
func storedParts(e syntax.Expr) []syntax.Expr {
	var out []syntax.Expr
	for stack := []syntax.Expr{e}; len(stack) > 0; {
		x := syntax.Unparen(stack[len(stack)-1])
		stack = append(stack[:len(stack)-1], storedOf(x)...)
		out = append(out, x)
	}
	return out
}

// storedOf are the subexpressions whose values x's value holds as they are.
func storedOf(x syntax.Expr) []syntax.Expr {
	switch y := x.(type) {
	case *syntax.ListLit:
		return y.Elems
	case *syntax.BraceLit:
		return mapLitParts(y)
	case *syntax.IfExpr:
		return branchesOf(y)
	case *syntax.MatchExpr:
		out := make([]syntax.Expr, len(y.Arms))
		for i, a := range y.Arms {
			out[i] = a.Body
		}
		return out
	case *syntax.BinaryExpr:
		if y.Op == syntax.TokCoalesce {
			return []syntax.Expr{y.X, y.Y}
		}
	}
	return nil
}

// mapLitParts are the keys and values of a map literal.
func mapLitParts(b *syntax.BraceLit) []syntax.Expr {
	var out []syntax.Expr
	for _, it := range b.Items {
		if m, ok := it.(*syntax.MapItem); ok {
			out = append(out, m.Key, m.Value)
		}
	}
	return out
}

// branchesOf are the results of an if expression's branches.
func branchesOf(x *syntax.IfExpr) []syntax.Expr {
	var out []syntax.Expr
	for ; x != nil; x = x.ElseIf {
		for _, b := range []*syntax.ExprBody{x.Then, x.Else} {
			if b != nil {
				out = append(out, b.X)
			}
		}
	}
	return out
}

// arithAt is the arithmetic of type t, binary32 for a Float32; a compound assignment's, at its operands' width (TYPES.md §7.3).
func (r *run) arithAt(n syntax.Node, t types.Type) func(std.Host, std.Op, value.Value, value.Value, *value.Prov) (value.Value, bool) {
	if s, ok := n.(*syntax.AssignStmt); ok && !isFloat32(r.convertedType(s.Value)) {
		return std.Arith
	}
	if isFloat32(t) {
		return std.Arith32
	}
	return std.Arith
}

// convertedType is e's static type once its conversion, if any, applied.
func (r *run) convertedType(e syntax.Expr) types.Type {
	e = syntax.Unparen(e)
	if c := r.ev.info.Conv[e]; c != nil {
		return c.To
	}
	return r.typeOf(e)
}

// widthConv applies a conversion at e to a float: an integer literal's, a widening or a rounding (TYPES.md §6.2).
func (r *run) widthConv(v value.Value, c *check.Conversion, e syntax.Expr, at *vpath) value.Value {
	switch c.Kind {
	case check.ConvFloatWiden:
		return r.widen(v)
	case check.ConvFloatRound:
		return r.round(v, e, at)
	default:
	}
	if i, ok := v.(*value.Int); ok {
		return r.ev.carry(v, intToFloat(i, c.To))
	}
	return v
}
