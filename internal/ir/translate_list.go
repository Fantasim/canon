package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// index is `xs[i]` on a list parameter or read, i an Int (STDLIB.md §4.1; DECISIONS 526 (D-LISTPARAM)), or a key read `c[k]` (keyIndex, 531 (D-KEYREAD)): a slice is E9001 `list`, an index of anything else (a list local, a map, a table not read by key) E9001.
func (t *translator) index(e syntax.Expr) PExpr {
	x := e.(*syntax.IndexExpr)
	if n, isKey := t.keyIndex(x); isKey {
		return n
	}
	if t.kind(x.X) != types.List {
		t.refuseScan(x, x.X, x.Index)
		return nil
	}
	if _, isRange := syntax.Unparen(x.Index).(*syntax.RangeExpr); isRange || t.kind(x.Index) != types.Int {
		t.refuseScanAs(x, diag.E9001.AtList, x.X, x.Index)
		return nil
	}
	if !t.listSource(x.X) {
		t.refuseScan(x, x.X, x.Index)
		return nil
	}
	list, i := t.expr(x.X), t.expr(x.Index)
	if !present(list, i) {
		return nil
	}
	return &Index{T: t.typ(x), X: list, I: i}
}

// listMethod is a method of a list: `xs.len()` on a list parameter or read, an Int; any other is E9001 `list`, whose way out is a for loop (DECISIONS 526 (D-LISTPARAM)); false for a call that is not one.
func (t *translator) listMethod(x *syntax.CallExpr, c *check.Callee) (PExpr, bool) {
	sel, isSel := x.Fun.(*syntax.SelectorExpr)
	if !isSel || sel.X == nil || c.Kind != check.CalleeBuiltin || t.kind(sel.X) != types.List {
		return nil, false
	}
	switch {
	case c.Builtin != listLenMethod || len(x.Args) != 0:
		t.refuseScanAs(x, diag.E9001.AtList, append([]syntax.Expr{sel.X}, argValues(x)...)...)
		return nil, true
	case !t.listSource(sel.X):
		t.refuseScan(x, sel.X)
		return nil, true
	}
	list := t.expr(sel.X)
	if list == nil {
		return nil, true
	}
	return &Len{T: t.s.ref(types.IntType), X: list}, true
}

// listOperand reports an operator or built-in taking a list (`xs + ys`, `x in xs`, `min(xs)`), E9001 `list`.
func (t *translator) listOperand(es ...syntax.Expr) bool {
	for _, e := range es {
		if t.s.info.Types[syntax.Unparen(e)] != nil && t.kind(e) == types.List {
			return true
		}
	}
	return false
}

// comprehension is the list or map comprehension e, E9001: `list` when a clause iterates a list, whose way out is a for loop (DECISIONS 526 (D-LISTPARAM)); the operands of lit, e's literal, are still translated, so a finding of another cause in it is reported (decision 194).
func (t *translator) comprehension(e syntax.Expr, lit syntax.Node, clauses []*syntax.CompClause) {
	if t.rootedAtRefusedParam(e) { // a use of a refused parameter: its operands judged as anywhere (DECISIONS 645)
		t.refused = true
		t.compOperands(lit, clauses)
		return
	}
	at := diag.E9001.AtConstruct
	if slices.ContainsFunc(clauses, func(c *syntax.CompClause) bool { return c.Keyword == syntax.KwFor && c.X != nil && t.listOperand(c.X) }) {
		at = diag.E9001.AtList
	}
	t.refuseAs(e, at)
	t.within(func() { t.compOperands(lit, clauses) })
}

// compOperands translates a comprehension's operands: each clause's expression, then its element or its entries; a name a clause binds is a local of the checker's, read as one.
func (t *translator) compOperands(lit syntax.Node, clauses []*syntax.CompClause) {
	for _, c := range clauses {
		if c.X != nil {
			t.expr(c.X)
		}
	}
	for c := range syntax.Children(lit) {
		switch x := c.(type) {
		case *syntax.CompClause:
		case syntax.Expr:
			t.expr(x)
		default:
			t.scanStmt(x) // a brace literal's entry
		}
	}
}

func (t *translator) listComp(e syntax.Expr) PExpr {
	t.comprehension(e, e, e.(*syntax.ListComp).Clauses)
	return nil
}

// checkedElements reports a list type whose elements a store would check (a sized integer, a range refinement): a local of it is refused, element checks existing only for a list parameter on entry (CONFORMANCE.md §2.2, §2.3).
func checkedElements(ty types.Type) bool {
	l, isList := ty.Base().(*types.ListType)
	if !isList {
		return false
	}
	if refinement(l.Elem, func(r *types.Refined) bool { return r.Range != nil }) != nil {
		return true
	}
	b, isBasic := l.Elem.Base().(types.Basic)
	return isBasic && b.K == types.Int && b != types.IntType
}

// listInto refuses e, a list value meeting the list type want of another element (sameElem), E9001 `list` at e, a conversion being computation over the list (CONFORMANCE.md §2.2): an argument, a branch or arm of the composite holding it, a local's value or an assignment's; false for any other e.
func (t *translator) listInto(e syntax.Expr, want TypeRef) bool {
	ty := t.s.info.Types[syntax.Unparen(e)]
	if want.Kind != types.List || ty == nil || ty.Base().Kind() != types.List || sameElem(t.s.ref(ty), want) || t.refusedResult(want) {
		return false
	}
	t.refuseAs(e, diag.E9001.AtList)
	t.scanChildren(e)
	return true
}

// refusedResult reports want as the fn's own result type, the very TypeRef a return converts to (its Elem shared), when that result is refused (E9004): its conversion is not judged, as convert's is not.
func (t *translator) refusedResult(want TypeRef) bool {
	res := t.site.fn.Result
	return t.badRes && want.Kind == res.Kind && want.Elem == res.Elem
}
