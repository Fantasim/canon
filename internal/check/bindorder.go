package check

import (
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// ownChecked are the types of a numeric parameter's own arguments, and whether checking each reported nothing.
type ownChecked struct {
	ts    []types.Type
	clean []bool
}

// failsNumeric reports an argument whose type breaks the parameter's constraint, an Int given to Flt aside (E3311): the binding then follows the arguments' order.
func failsNumeric(ts []types.Type, v *tvar) bool {
	return slices.ContainsFunc(ts, func(t types.Type) bool {
		return t != nil && t.Kind() != types.Error && !satisfies(t, v.cons) && (v.cons != consFlt || t.Base().Kind() != types.Int)
	})
}

// bindFirst binds v, when an argument is no number, to the first argument that is no integer literal, so findings blame that argument (STDLIB.md §1.1).
func (c *checker) bindFirst(env *env, bc *builtinCall, v *tvar, a numArgs, oc ownChecked) {
	k := slices.Index(a.own, a.first)
	if k >= 0 && oc.ts[k] == nil {
		oc.ts[k] = c.synth(env, bc.x.Args[a.first].Value) // an untyped if, match or `??` binds as it synthesizes
	}
	switch {
	case k >= 0 && oc.ts[k].Kind() == types.Error:
		bc.b.poison(v)
		return
	case k >= 0:
		bc.b.bind(v, oc.ts[k])
		bc.b.src[v] = bc.x.Args[a.first].Value
	default:
		_, float := literalResults(bc.x.Args[a.first].Value)
		bc.b.bind(v, literalsType(v, float))
	}
	want := bc.b.subst(v)
	for j, i := range a.own {
		if j != k {
			c.checkOwn(env, bc.x.Args[i].Value, oc.ts[j], want, oc.clean[j])
		}
	}
}

// checkOwn checks an own argument against want: one left untyped, or an if, a match or a `??` that reported nothing, is checked against it.
func (c *checker) checkOwn(env *env, e syntax.Expr, t, want types.Type, clean bool) {
	switch {
	case t == nil:
		c.expr(env, e, want)
	case t.Kind() == types.Error:
	case clean && isBranching(inner(e)):
		c.expr(env, e, want)
	default:
		c.accept(env, e, t, want)
	}
}

// isOrderedArg is an argument bound first in the arguments' order: neither a lambda nor an integer literal.
func isOrderedArg(e syntax.Expr) bool { return !isLambda(e) && !isIntLiteral(e) }

// joinable reports types that have a join, their errors and untyped ones aside (TYPES.md §6.4).
func (c *checker) joinable(ts []types.Type) bool {
	var j types.Type
	for _, t := range ts {
		if t == nil || t.Kind() == types.Error {
			continue
		}
		if j == nil {
			j = t
			continue
		}
		u, ok := types.Join(c.unbroken(j), c.unbroken(t))
		if !ok {
			return false
		}
		j = u
	}
	return true
}

// leadingLiteral is the type a literal argument coming before every other gives the context an if, a match or a `??` is checked in, when no
// other argument types itself; nil otherwise. It never joins the binding (DECISIONS 572).
func (c *checker) leadingLiteral(bc *builtinCall, v *tvar, a numArgs) types.Type {
	if a.first < 0 || slices.Contains(a.own, a.first) {
		return nil
	}
	if lit, float := literalResults(bc.x.Args[a.first].Value); lit {
		return literalsType(v, float)
	}
	return nil
}

// orLead is the join j, else the leading literal's type.
func orLead(j, lead types.Type) types.Type {
	if j == nil {
		return lead
	}
	return j
}
