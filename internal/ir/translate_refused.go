package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
)

// rootedAtRefusedParam reports n as a use rooted at a parameter E9006 refuses: selectors, indexes, call receivers, `?.` and `!` lead down to that parameter, or to a binder over such a use; the right of `in` and a comprehension's source are such uses too (rootedUse). The use reports nothing more, its E9006 being the fn's finding (CONFORMANCE.md §2.1, DECISIONS 645); a local that shadows the parameter's name is not the parameter.
func (t *translator) rootedAtRefusedParam(n syntax.Node) bool {
	e, isExpr := n.(syntax.Expr)
	for isExpr && e != nil && len(t.refusedParams) > 0 {
		switch x := syntax.Unparen(e).(type) {
		case *syntax.SelectorExpr:
			if x.X == nil {
				return t.refusedRoots[x]
			}
			e = x.X
		case *syntax.IndexExpr:
			e = x.X
		case *syntax.CallExpr:
			e = x.Fun
		case *syntax.ForceExpr:
			e = x.X
		case *syntax.IdentExpr:
			return t.refusedParam(x)
		default:
			return t.rootedUse(x)
		}
	}
	return false
}

// rootedUse reports a construct whose refusal an operand rooted at a refused parameter causes (DECISIONS 645): an operator on such an operand (rootedBinary), `x is c` on one, and a comprehension one of whose `for` clauses iterates one.
func (t *translator) rootedUse(e syntax.Expr) bool {
	switch x := e.(type) {
	case *syntax.BinaryExpr:
		return t.rootedBinary(x)
	case *syntax.IsExpr:
		return t.rootedAtRefusedParam(x.X)
	case *syntax.ListComp:
		return t.rootedSource(x.Clauses)
	case *syntax.BraceLit:
		return t.rootedSource(x.Clauses)
	case *syntax.TypedLit:
		return x.Lit != nil && t.rootedSource(x.Lit.Clauses)
	}
	return false
}

// rootedBinary reports `k in c` with c rooted at a refused parameter, `x ?? y` with x rooted at one, and any other operator one of whose list, record, variant or ref operands, the ones its refusal is about (operandsRefusal), is rooted at one.
func (t *translator) rootedBinary(x *syntax.BinaryExpr) bool {
	if x.Op == syntax.KwIn {
		return t.rootedAtRefusedParam(x.Y)
	}
	if x.Op == syntax.TokCoalesce {
		return t.rootedAtRefusedParam(x.X)
	}
	return t.rootedSubject(x.X) || t.rootedSubject(x.Y)
}

// rootedSubject reports an operand an operator refuses for its kind, a list or a record, variant or ref value, that is rooted at a refused parameter.
func (t *translator) rootedSubject(e syntax.Expr) bool {
	return (t.listOperand(e) || t.valueOperand(e)) && t.rootedAtRefusedParam(e)
}

// rootedSource reports comprehension clauses one of whose `for` clauses iterates a use rooted at a refused parameter.
func (t *translator) rootedSource(clauses []*syntax.CompClause) bool {
	return slices.ContainsFunc(clauses, func(c *syntax.CompClause) bool {
		return c.Keyword == syntax.KwFor && t.rootedAtRefusedParam(c.X)
	})
}

// refusedParam reports x as naming a declared parameter of the fn that E9006 refuses, or a binder over a use rooted at one (refusedBinders).
func (t *translator) refusedParam(x *syntax.IdentExpr) bool {
	o := t.s.info.Uses[x]
	if o == nil || t.refusedLoops[o] {
		return o != nil
	}
	if o.Kind() != check.ObjParam {
		return false
	}
	i := t.paramIndex(o)
	return i >= 0 && t.refusedParams[t.site.fn.Params[i].Name]
}

// refusedBinders records the binders whose values come from a use rooted at a refused parameter, so their uses are that parameter's (DECISIONS 645): a `for` loop's and a comprehension clause's over it, a lambda's and a shorthand lambda's root passed to a call on it. Inspect meets an outer binder before a use of it; each binder is the checker's object, so a local of the same name elsewhere is still judged.
func (t *translator) refusedBinders() {
	t.refusedLoops, t.refusedRoots = map[check.Object]bool{}, map[*syntax.SelectorExpr]bool{}
	if len(t.refusedParams) == 0 {
		return
	}
	syntax.Inspect(t.site.decl.Body, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.ForStmt:
			t.bindOver(x.Iter, x.Vars)
		case *syntax.CompClause:
			if x.Keyword == syntax.KwFor {
				t.bindOver(x.X, x.Vars)
			}
		case *syntax.CallExpr:
			t.bindLambdas(x)
		}
		return true
	})
}

// bindOver records vars as binders over a refused parameter when over is rooted at one.
func (t *translator) bindOver(over syntax.Expr, vars []*syntax.Ident) {
	if !t.rootedAtRefusedParam(over) {
		return
	}
	for _, v := range vars {
		if o := t.s.info.Defs[v]; v != nil && o != nil {
			t.refusedLoops[o] = true
		}
	}
}

// bindLambdas records the parameters of each lambda, and the implicit root of each shorthand lambda, passed to a call on a use rooted at a refused parameter.
func (t *translator) bindLambdas(x *syntax.CallExpr) {
	for _, a := range x.Args {
		switch l := syntax.Unparen(a.Value).(type) {
		case *syntax.LambdaExpr:
			t.bindOver(x, l.Params)
		case *syntax.ShorthandLambda:
			if t.rootedAtRefusedParam(x) {
				t.markImplicitRoots(l.Body)
			}
		}
	}
}

// markImplicitRoots records the implicit roots (`.f`) of a shorthand lambda's body, a nested shorthand lambda's excepted.
func (t *translator) markImplicitRoots(body syntax.Expr) {
	syntax.Inspect(body, func(n syntax.Node) bool {
		if s, isSel := n.(*syntax.SelectorExpr); isSel && s.X == nil {
			t.refusedRoots[s] = true
		}
		_, nested := n.(*syntax.ShorthandLambda)
		return !nested
	})
}

// useOperands translates the operands of a use rooted at a refused parameter outside any refused construct, so each refusal of another cause in them reports (DECISIONS 645): a lambda's body, a range's bounds, every other operand but a path of self or of a structured parameter (decision 194).
func (t *translator) useOperands(operands ...syntax.Expr) {
	for _, x := range operands {
		if x == nil {
			continue
		}
		switch y := syntax.Unparen(x).(type) {
		case *syntax.LambdaExpr:
			t.useOperands(y.Body)
		case *syntax.ShorthandLambda:
			t.useOperands(y.Body)
		case *syntax.RangeExpr:
			t.useOperands(y.Lo, y.Hi)
		default:
			if !t.rooted(y) {
				t.expr(y)
			}
		}
	}
}
