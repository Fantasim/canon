package progen_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fhead is a for's header, the count of its iterations at most, and its construct.
type fhead struct {
	text  string
	count int
	tag   string
	elem  *ftype // a list's element type: the binder's
}

// loopHeads are a for's headers: literals, a refined parameter's range, a list parameter.
var loopHeads = []func(g *fgen) (fhead, bool){(*fgen).rangeHead, (*fgen).paramHead, (*fgen).listHead}

// genFor is a for whose body assigns the vars declared before it, leaves early or returns, and
// nests at most maxLoopNest deep. Its work, count × (1 + its body's), comes out of the fn's
// budget, so that no static work limit nor a vector's step limit is ever met.
func genFor(g *fgen, depth int) ([]fstmt, bool) {
	if g.loops >= maxLoopNest {
		return nil, false
	}
	h, ok := progen.Pick(g.r, loopHeads)(g)
	if !ok {
		return nil, false
	}
	return g.loopOf(h, nil, depth)
}

// loopOf is a for with header h whose body starts with first's statement, when given.
func (g *fgen) loopOf(h fhead, first fstmtProd, depth int) ([]fstmt, bool) {
	if g.budget/h.count-1 < minLoopBudget+1 {
		return nil, false
	}
	var pre []fstmt
	if len(g.vars) == 0 {
		saved := g.budget
		g.budget = 0 // the var the loop assigns calls no fn: the loop keeps its budget
		pre, _ = genVarStmt(g, depth)
		g.budget = saved - 1
	}
	outer := g.budget
	inner := outer/h.count - 1
	if inner < minLoopBudget {
		return pre, len(pre) > 0
	}
	binder := fmt.Sprintf("%s%d", formulaBinder, g.binderNum)
	if g.r.OneIn(blankOneIn) {
		binder = blankBinder
	}
	g.binderNum++
	n := len(g.scope)
	if binder != blankBinder {
		bt := intType
		if h.elem != nil {
			bt = *h.elem
		}
		g.scope = append(g.scope, fvar{name: binder, ty: bt})
	}
	g.budget = inner
	g.loops++
	var body []fstmt
	if first != nil {
		g.budget--
		body, _ = first(g, depth)
	}
	body = append(body, g.genBlock(loopStmts, maxLoopStmts, depth)...)
	g.loops--
	g.budget = outer - h.count*(1+inner-g.budget)
	g.scope = g.scope[:n]
	g.fn.looped = g.fn.looped || h.tag == tagForParam
	return append(pre, fstmt{unit: g.unit(), tag: h.tag, loop: &floop{binder: binder, head: h.text, body: body}}), true
}

// rangeHead is `0..k`, `0..=k-1` or `s..s+k`, k at most maxRangeCount.
func (g *fgen) rangeHead() (fhead, bool) {
	k := 1 + g.r.Intn(maxRangeCount)
	switch g.r.Intn(rangeHeadForms) {
	case 0:
		return fhead{text: fmt.Sprintf("0..%d", k), count: k, tag: tagForRange}, true
	case 1:
		return fhead{text: fmt.Sprintf("0..=%d", k-1), count: k, tag: tagForRange}, true
	}
	s := g.r.Intn(2*rangeStartSpan+1) - rangeStartSpan
	return fhead{text: fmt.Sprintf("%d..%d", s, s+k), count: k, tag: tagForRange}, true
}

// paramHead runs from a range-refined parameter's lower bound to it, or from it to its upper
// bound, a span of at most maxParamSpan; none in an unlooped fn.
func (g *fgen) paramHead() (fhead, bool) {
	if g.unlooped {
		return fhead{}, false
	}
	var ps []fvar
	for _, v := range g.fn.params {
		if v.ty.kind == fkInt && !v.ty.list && v.ty.ranged && v.ty.hi-v.ty.lo <= maxParamSpan && v.ty.hi > v.ty.lo {
			ps = append(ps, v)
		}
	}
	if len(ps) == 0 {
		return fhead{}, false
	}
	v := progen.Pick(g.r, ps)
	span := int(v.ty.hi - v.ty.lo)
	switch g.r.Intn(paramHeadForms) {
	case 0:
		return fhead{text: fmt.Sprintf("%d..%s", v.ty.lo, v.name), count: span, tag: tagForParam}, true
	case 1:
		return fhead{text: fmt.Sprintf("%s..%d", v.name, v.ty.hi), count: span, tag: tagForParam}, true
	}
	if span >= maxParamSpan {
		return fhead{text: fmt.Sprintf("%d..%s", v.ty.lo, v.name), count: span, tag: tagForParam}, true
	}
	return fhead{text: fmt.Sprintf("%d..=%s", v.ty.lo, v.name), count: span + 1, tag: tagForParam}, true
}

// listHead runs over a list parameter, whose vectors hold at most maxListRun elements.
func (g *fgen) listHead() (fhead, bool) {
	if len(g.lists) == 0 {
		return fhead{}, false
	}
	v := progen.Pick(g.r, g.lists)
	et := v.ty.elem()
	return fhead{text: v.name, count: maxListRun, tag: tagForList, elem: &et}, true
}
