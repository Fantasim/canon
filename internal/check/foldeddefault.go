package check

import (
	"slices"
	"strconv"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// foldedDefault checks a field default that is a constant expression, and not itself a literal, as the value it folds to: at the default, whether or not a value takes it; a list or map literal holding a constant is folded whole (TYPES.md §7.3, §7.4; DECISIONS 412).
func (c *checker) foldedDefault(env *env, e syntax.Expr, got, want types.Type, before findingMark) {
	whole := c.holdsConstantLit(e)
	if !c.foldsDefault(e, whole, before) || got.Kind() == types.Error || !foldable(want) {
		return
	}
	if !c.constantDefault(e) || c.readsBroken(e) || c.spentNow(env.pkg) || c.syntaxIn(env.owner, e) {
		return
	}
	if c.buildsOf(e, env.file).done() {
		return // a record it builds is broken, or not yet buildable: the storage-time check stands (EVALUATION.md §1)
	}
	v, ok, silent := c.foldStored(env, e, want)
	switch {
	case ok && whole:
		c.foldedLit(env, e, e, v, want)
	case ok:
		c.checkFolded(env, e, v, want)
	case silent && c.readsFailed(e):
		c.breakFolded(env.owner) // a read of a const whose fold failed with a finding: its owner breaks with that error as the one finding (DECISIONS 150)
	}
}

// constantDefault reports e built only of literals, collections, record literals, operators, built-ins, constants of any package and fields read from these; a field of the record, a parameter, `self` or a user fn is no constant (TYPES.md §7.4, §15; DECISIONS 444).
func (c *checker) constantDefault(e syntax.Expr) bool {
	ok := true
	syntax.Inspect(e, func(n syntax.Node) bool {
		switch x := n.(type) {
		case nil, *syntax.IntLit, *syntax.FloatLit, *syntax.DurationLit, *syntax.BoolLit, *syntax.RawStringLit,
			*syntax.StringLit, *syntax.ParenExpr, *syntax.UnaryExpr, *syntax.BinaryExpr, *syntax.ListLit,
			*syntax.BraceLit, *syntax.MapItem, *syntax.IndexExpr, *syntax.CallExpr, *syntax.Arg, *syntax.Ident,
			*syntax.TypedLit, *syntax.QualifiedName, *syntax.FieldItem:
		case *syntax.IdentExpr:
			ok = ok && constantObject(c.info.Uses[x])
		case *syntax.SelectorExpr:
			ok = ok && c.constantSelection(x)
			return ok && !c.wholeSelection(x)
		default:
			ok = false
		}
		return ok
	})
	return ok
}

// constantSelection reports x a built-in method, a package constant or a field read; the receiver of a field read is judged next (DECISIONS 444).
func (c *checker) constantSelection(x *syntax.SelectorExpr) bool {
	return c.selectsField(x) || constantObject(c.info.NameUses[x.Name])
}

// wholeSelection reports x a package constant, judged whole: a built-in method or a field read keeps its receiver.
func (c *checker) wholeSelection(x *syntax.SelectorExpr) bool {
	if c.selectsField(x) {
		return false
	}
	o := c.info.NameUses[x.Name]
	return o == nil || o.Kind() != ObjBuiltin
}

// selectsField reports x selecting a field of its receiver.
func (c *checker) selectsField(x *syntax.SelectorExpr) bool {
	sel := c.info.Selections[x]
	return sel != nil && sel.Kind == SelField
}

// foldable reports a type checkFolded judges, holding no record whose body may be unchecked yet (EVALUATION.md §1).
func foldable(t types.Type) bool {
	switch x := t.(type) {
	case *types.Alias:
		return foldable(x.Def)
	case *types.OptionalType:
		return foldable(x.Elem)
	case *types.Refined:
		return foldable(x.Of)
	case types.Basic, *types.EnumType:
		return true
	case *types.ListType:
		return foldable(x.Elem)
	case *types.MapType:
		return foldable(x.Key) && foldable(x.Value)
	default:
		return false
	}
}

// constantObject reports o a constant, a built-in or an enum member, a literal (TYPES.md §15).
func constantObject(o Object) bool {
	return o != nil && (o.Kind() == ObjConst || o.Kind() == ObjBuiltin || o.Kind() == ObjMember)
}

// syntaxIn reports a syntax error in owner's declaration or a lexer error in e: neither is folded, the evaluator cannot read it (DECISIONS 214, 215, 320).
func (c *checker) syntaxIn(owner *object, e syntax.Expr) bool {
	return owner != nil && c.syntaxHeld[owner.decl] || c.lexIn(e)
}

// checkFolded is the static check of a folded value v against want, a literal's check on a value: the first refinement or limit v breaks is reported at at, and reports true (TYPES.md §7.2, §7.4).
func (c *checker) checkFolded(env *env, at syntax.Expr, v value.Value, want types.Type) bool {
	switch x := want.(type) {
	case *types.Alias:
		return c.checkFolded(env, at, v, x.Def)
	case *types.OptionalType:
		return c.checkFolded(env, at, v, x.Elem)
	case *types.Refined:
		return c.foldedRefinement(env, at, v, x) || c.checkFolded(env, at, v, x.Of)
	case types.Basic:
		return c.foldedLimits(env, at, v, x)
	case *types.ListType:
		l, ok := v.(*value.List)
		return ok && slices.ContainsFunc(l.Elems, func(e value.Value) bool { return c.checkFolded(env, at, e, x.Elem) })
	case *types.MapType:
		m, ok := v.(*value.Map)
		return ok && (slices.ContainsFunc(m.Keys, func(k value.Value) bool { return c.checkFolded(env, at, k, x.Key) }) ||
			slices.ContainsFunc(m.Vals, func(e value.Value) bool { return c.checkFolded(env, at, e, x.Value) }))
	default:
		return false
	}
}

// foldedRefinement is E3205 or E3204 for v against one written refinement, as literalRefinement.
func (c *checker) foldedRefinement(env *env, at syntax.Expr, v value.Value, r *types.Refined) bool {
	if s, isStr := v.(*value.Str); isStr && r.Pattern != nil && !r.Pattern.MatchString(s.V) {
		c.patternFinding(env, at, r, types.QuoteString(s.V))
		return true
	}
	if r.Range == nil {
		return false
	}
	k := r.Of.Base().Kind()
	m, text, ok := measureValue(v, k)
	m.F = stored(r.Of, m.F)
	if _, isFloat := v.(*value.Float); isFloat {
		if isFloat32(r.Of) && float64(float32(m.F)) != m.F {
			return false // past binary32: storage's E3202, never compared with a range (TYPES.md §7.3)
		}
		text = storedText(r.Of, m.F)
	}
	if !ok || inBound(m, r.Range, k) {
		return false
	}
	c.rangeFinding(env, at, r, text)
	return true
}

// foldedLimits is E3201 for an Int or Duration v outside the sized type b.
func (c *checker) foldedLimits(env *env, at syntax.Expr, v value.Value, b types.Basic) bool {
	lo, hi, ok := b.Limits()
	if !ok {
		return false
	}
	switch x := v.(type) {
	case *value.Int:
		if b.K == types.Int && (x.V < lo || x.V > hi) {
			c.limitFinding(env, at, b, strconv.FormatInt(x.V, decimalBase))
			return true
		}
	case *value.Dur:
		if b.K == types.Duration && (x.Ms < lo || x.Ms > hi) {
			c.limitFinding(env, at, b, types.DurationText(x.Ms))
			return true
		}
	}
	return false
}

// measureValue is what a range refinement of kind k compares for a folded value, with its canonical text, as measure does for a literal.
func measureValue(v value.Value, k types.Kind) (types.Limit, string, bool) {
	switch x := v.(type) {
	case *value.Int:
		return types.Limit{I: x.V, F: float64(x.V)}, strconv.FormatInt(x.V, decimalBase), k == types.Int || k == types.Float
	case *value.Float:
		return types.Limit{F: x.V}, types.FloatText(x.V, bits64), k == types.Float
	case *value.Dur:
		return types.Limit{I: x.Ms}, types.DurationText(x.Ms), k == types.Duration
	case *value.Str:
		return types.Limit{I: int64(len(x.V))}, types.QuoteString(x.V), k == types.String
	case *value.List:
		return types.Limit{I: int64(len(x.Elems))}, strconv.Itoa(len(x.Elems)), k == types.List
	case *value.Map:
		return types.Limit{I: int64(len(x.Keys))}, strconv.Itoa(len(x.Keys)), k == types.Map
	default:
		return types.Limit{}, "", false
	}
}

// storedText is the canonical text of f, a float stored at t: its shortest binary32 digits at a Float32, else binary64's (STDLIB.md §9.1, §9.2; DECISIONS 535).
func storedText(t types.Type, f float64) string {
	if isFloat32(t) {
		return types.FloatText(f, types.Float32Type.Bits)
	}
	return types.FloatText(f, bits64)
}
