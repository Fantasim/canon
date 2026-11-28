package check

import (
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// findingMark is how many errors, and refinement findings among them, the checker had reported.
type findingMark struct{ reported, refined int }

func (c *checker) mark() findingMark {
	return findingMark{reported: c.reported, refined: c.refined}
}

// foldsDefault reports a default folded after before: a list or map literal holding a constant once its literal elements gave refinement findings at most, which do not stop its evaluation; any other default not a literal once nothing was reported (TYPES.md §7.4).
func (c *checker) foldsDefault(e syntax.Expr, whole bool, before findingMark) bool {
	if whole {
		return c.reported-before.reported == c.refined-before.refined
	}
	return literalOf(e) == nil && c.reported == before.reported
}

// holdsConstantLit reports e a list or map literal holding, at any depth of such literals, an element no literal is.
func (c *checker) holdsConstantLit(e syntax.Expr) bool {
	for _, x := range c.litElems(e) {
		if c.litElems(x) != nil && c.holdsConstantLit(x) || c.litElems(x) == nil && !c.literalElem(x) {
			return true
		}
	}
	return false
}

// literalElem reports x a literal no fold judges: one the literal check judges, a Bool, `none`, an enum member, or nil for a map key written as a word (TYPES.md §15).
func (c *checker) literalElem(x syntax.Expr) bool {
	switch y := inner(x).(type) {
	case nil, *syntax.BoolLit, *syntax.NoneLit:
		return true
	case *syntax.IdentExpr:
		return isMember(c.info.Uses[y])
	case *syntax.SelectorExpr:
		return isMember(c.info.NameUses[y.Name])
	}
	return valueOf(x) != nil
}

func isMember(o Object) bool {
	return o != nil && o.Kind() == ObjMember
}

// litElems is the elements of a list literal, or the keys and values of a map literal, in order; nil for anything else.
func (c *checker) litElems(e syntax.Expr) []syntax.Expr {
	switch x := inner(e).(type) {
	case *syntax.ListLit:
		return x.Elems
	case *syntax.BraceLit:
		if c.info.Literals[x] != LitMap {
			return nil
		}
		var out []syntax.Expr
		for _, it := range x.Items {
			switch m := it.(type) {
			case *syntax.MapItem:
				out = append(out, m.Key, m.Value)
			case *syntax.FieldItem:
				out = append(out, nil, m.Value) // an enum member's key, a literal
			}
		}
		return out
	}
	return nil
}

// foldedLit judges v, folded from x, a list or map literal, at t: each element no literal is as checkFolded judges a folded default, at at; a literal element, and a list literal's own count, are the literal check's (TYPES.md §7.4; DECISIONS 412).
func (c *checker) foldedLit(env *env, at, x syntax.Expr, v value.Value, t types.Type) {
	switch y := t.(type) {
	case *types.Alias:
		c.foldedLit(env, at, x, v, y.Def)
	case *types.OptionalType:
		c.foldedLit(env, at, x, v, y.Elem)
	case *types.Refined:
		if _, isList := inner(x).(*syntax.ListLit); !isList {
			c.foldedRefinement(env, at, v, y)
		}
		c.foldedLit(env, at, x, v, y.Of)
	case *types.ListType:
		if l, ok := v.(*value.List); ok {
			c.foldedElems(env, at, c.litElems(x), l.Elems, func(int) types.Type { return y.Elem })
		}
	case *types.MapType:
		if m, ok := v.(*value.Map); ok {
			c.foldedElems(env, at, c.litElems(x), interleave(m.Keys, m.Vals), func(i int) types.Type { return keyOrValue(y, i) })
		}
	}
}

// foldedElems judges each value vs[i], folded from xs[i], at typeOf(i); nothing when the two do not pair.
func (c *checker) foldedElems(env *env, at syntax.Expr, xs []syntax.Expr, vs []value.Value, typeOf func(int) types.Type) {
	if len(xs) != len(vs) {
		return
	}
	for i, x := range xs {
		switch {
		case c.litElems(x) != nil:
			c.foldedLit(env, at, x, vs[i], typeOf(i))
		case !c.literalElem(x):
			c.checkFolded(env, at, vs[i], typeOf(i))
		}
	}
}

// interleave is each key followed by its value, as litElems lists a map literal's.
func interleave(keys, vals []value.Value) []value.Value {
	if len(keys) != len(vals) {
		return nil
	}
	out := make([]value.Value, 0, len(keys)+len(vals))
	for i := range keys {
		out = append(out, keys[i], vals[i])
	}
	return out
}

// keyOrValue is the type of the i'th of a map's interleaved keys and values.
func keyOrValue(m *types.MapType, i int) types.Type {
	if i&1 == 0 {
		return m.Key
	}
	return m.Value
}
