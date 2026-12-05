package check

import (
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// typedOperand is a name, a collection literal or a lambda beside other: checked against it, synthesized beside the error type.
func (c *checker) typedOperand(env *env, e syntax.Expr, other types.Type) types.Type {
	if other.Kind() == types.Error {
		return c.synth(env, e)
	}
	return c.checkedOperand(env, e, other)
}

// operandOf is env for checking e: a collection literal operand passes its operand mode to its elements only (DECISIONS 534).
func (env *env) operandOf(e syntax.Expr, want types.Type) *env {
	if env.mode&modeOperand == 0 {
		return env
	}
	switch e.(type) {
	case *syntax.ListLit:
		return env
	case *syntax.BraceLit:
		if _, isMap := unwrap(want).(*types.MapType); isMap {
			return env
		}
	}
	if isBranching(e) || isLiteralArith(e) {
		return env
	}
	out := env.with()
	out.mode &^= modeOperand
	return out
}

// isBranching reports an if, a match or a `??`.
func isBranching(e syntax.Expr) bool {
	switch x := e.(type) {
	case *syntax.IfExpr, *syntax.MatchExpr:
		return true
	case *syntax.BinaryExpr:
		return x.Op == syntax.TokCoalesce
	}
	return false
}

// operandWant is want for e in an operand's element: a non-literal float keeps its own width, a literal takes want's (DECISIONS 534).
func operandWant(env *env, e syntax.Expr, s, want types.Type) types.Type {
	if env.mode&modeOperand == 0 || isNumLiteral(e) {
		return want
	}
	return rewidth(want, s)
}

// rewidth is want with each float at s's width where s holds a float at that place, through `?`, lists and maps.
func rewidth(want, s types.Type) types.Type {
	sb := s.Base()
	switch w := want.Base().(type) {
	case types.Basic:
		return rewidthFloat(want, w, sb)
	case *types.OptionalType:
		return rewidthOptional(want, w, sb)
	case *types.ListType, *types.MapType:
		return rewidthComposite(want, w, sb)
	}
	return want
}

// rewidthFloat is a float want at sb's width when sb, through one `?`, is a float of the other width.
func rewidthFloat(want types.Type, w types.Basic, sb types.Type) types.Type {
	fb := optBase(sb)
	if w.K != types.Float || fb.Kind() != types.Float || isFloat32(w) == isFloat32(fb) {
		return want
	}
	return floatWidth(fb)
}

// rewidthOptional is rewidth through a `?`, sb's own `?` looked through.
func rewidthOptional(want types.Type, w *types.OptionalType, sb types.Type) types.Type {
	if so, ok := sb.(*types.OptionalType); ok {
		sb = so.Elem
	}
	if e := rewidth(w.Elem, sb); e != w.Elem {
		return &types.OptionalType{Elem: e}
	}
	return want
}

// rewidthComposite is rewidth on a list's element or a map's value, the key kept.
func rewidthComposite(want, wb, sb types.Type) types.Type {
	switch w := wb.(type) {
	case *types.ListType:
		if sl, ok := sb.(*types.ListType); ok {
			if e := rewidth(w.Elem, sl.Elem); e != w.Elem {
				return &types.ListType{Elem: e, KeyedBy: w.KeyedBy}
			}
		}
	case *types.MapType:
		if sm, ok := sb.(*types.MapType); ok {
			if v := rewidth(w.Value, sm.Value); v != w.Value {
				return &types.MapType{Key: w.Key, Value: v}
			}
		}
	}
	return want
}

// keyOperand checks a literal beside a ref against the ref, a key: a wrong form is E3002 at the literal, a leaf's range applies (TYPES.md §5.3, §7.5, DECISIONS 656).
func (c *checker) keyOperand(env *env, e syntax.Expr, other types.Type) types.Type {
	want := optElem(other)
	t := c.expr(env, e, want)
	if t.Kind() != types.Error && !c.assignable(t, want) {
		return types.ErrorType // reported by expr's accept
	}
	return t
}

// literalLeft types `"k" == y`: y against String, then the literal against y's type, a key, when y is a ref (TYPES.md §7.5, DECISIONS 656).
func (c *checker) literalLeft(env *env, e *syntax.BinaryExpr) (tx, ty types.Type) {
	ty = c.comparedOperand(env, e, e.Y, types.StringType)
	if c.liveRef(ty) {
		return c.keyOperand(env, e.X, ty), ty
	}
	return c.synth(env, e.X), ty
}

// liveRef reports a ref or an optional ref whose target resolved: beside a ref in error a literal stays a String (TYPES.md §1).
func (c *checker) liveRef(t types.Type) bool {
	r, ok := unwrap(t).(*types.RefType)
	return ok && !c.brokenRef(r)
}

// isKeyLiteral reports a string or integer literal token under parentheses: `-(5)` is none (TYPES.md §5.3, DECISIONS 460).
func isKeyLiteral(e syntax.Expr) bool {
	return isIntLiteral(e) || isStringLiteral(e)
}

// isStringLiteral reports a string literal token with no interpolation, under parentheses.
func isStringLiteral(e syntax.Expr) bool {
	switch literalOf(e).(type) {
	case *syntax.StringLit, *syntax.RawStringLit:
		return true
	default:
		return false
	}
}
