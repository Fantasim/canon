package check

import (
	"math"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// foldOverflow is E3202 at the location of the first float of v, folded from e and stored at t, past binary32 at a Float32, wherever the evaluator left it; true when reported (TYPES.md §7.3, §7.4; DECISIONS 412).
func (c *checker) foldOverflow(env *env, e syntax.Expr, v value.Value, t types.Type) bool {
	f := pastFloat32(v, t)
	if f == nil {
		return false
	}
	span, p := env.span(e), valueOrigin(f.P)
	if p != nil {
		span = p.Span
	}
	c.breakFolded(env.owner)                                 // first, so a session journals the break as the fold's (DECISIONS 150)
	wide := &value.Float{V: f.V, T: types.FloatType, P: f.P} // the value as the evaluator prints it, past binary32
	c.report(env, diag.E3202.AtFloat32(span, wide).Pointer(p.Pointer()).Layer(p.Layer()))
	return true
}

// valueOrigin is eval's origin (internal/eval/run.go), whose package check does not import: through spreads to the copied value (EVALUATION.md §13).
func valueOrigin(p *value.Prov) *value.Prov {
	for p != nil && p.Kind == value.ProvSpread && p.Via != nil {
		p = p.Via
	}
	return p
}

// foldedType is the type e's value takes once converted (Info.Conv), else its own.
func (c *checker) foldedType(e syntax.Expr) types.Type {
	if conv := c.info.Conv[e]; conv != nil {
		return conv.To
	}
	return c.info.Types[e]
}

// pastFloat32 is the first float of v stored at a Float32 of t that rounds to an infinity, nil when none (TYPES.md §7.3).
func pastFloat32(v value.Value, t types.Type) *value.Float {
	switch x := t.(type) {
	case *types.Alias:
		return pastFloat32(v, x.Def)
	case *types.OptionalType:
		return pastFloat32(v, x.Elem)
	case *types.Refined:
		return pastFloat32(v, x.Of)
	case *types.ListType:
		if l, ok := v.(*value.List); ok {
			return firstPast(l.Elems, x.Elem)
		}
	case *types.MapType:
		if m, ok := v.(*value.Map); ok {
			return firstPastOf(firstPast(m.Keys, x.Key), m.Vals, x.Value)
		}
	case types.Basic:
		if f, ok := v.(*value.Float); ok && x == types.Float32Type && math.IsInf(float64(float32(f.V)), 0) {
			return f
		}
	}
	return nil
}

// firstPast is the first float of vs past binary32 at t.
func firstPast(vs []value.Value, t types.Type) *value.Float {
	for _, v := range vs {
		if f := pastFloat32(v, t); f != nil {
			return f
		}
	}
	return nil
}

// firstPastOf is found, else the first float of vs past binary32 at t.
func firstPastOf(found *value.Float, vs []value.Value, t types.Type) *value.Float {
	if found != nil {
		return found
	}
	return firstPast(vs, t)
}
