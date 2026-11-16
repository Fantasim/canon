package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

// refuseRecursion is E9001 `recursion` at each call of a built body leading back to its caller, and refuses every fn of the cycle (CONFORMANCE.md §2.5, DECISIONS 523 (D-CTLREC)).
func refuseRecursion(all []*translation) {
	index := make(map[*ExportFn]int, len(all))
	for i, tr := range all {
		index[tr.t.site.fn] = i
	}
	g := newSCC(len(all))
	calls := make([][]*CallFn, len(all))
	for i, tr := range all {
		calls[i] = tr.t.translatedCalls(tr.body, index)
		for _, c := range calls[i] {
			g.edges[i] = append(g.edges[i], index[c.Fn])
		}
	}
	comp := g.components()
	for i, tr := range all {
		for _, c := range calls[i] {
			if comp[index[c.Fn]] == comp[i] {
				tr.recursive = true
				tr.t.reportCall(c)
			}
		}
	}
}

// translatedCalls are the calls of a fn in index that body makes outside a refused construct, in
// evaluation order; a node two branches share (a Bool match's one arm) is walked once.
func (t *translator) translatedCalls(body PExpr, index map[*ExportFn]int) []*CallFn {
	var out []*CallFn
	seen := map[PExpr]bool{}
	Inspect(body, func(n PExpr) bool {
		if seen[n] {
			return false
		}
		seen[n] = true
		if c, isCall := n.(*CallFn); isCall {
			_, translated := index[c.Fn]
			if _, at := t.callAt[c]; translated && at {
				out = append(out, c)
			}
		}
		return true
	})
	return out
}

// reportCall is E9001 `recursion` at call c, which refuses the fn.
func (t *translator) reportCall(c *CallFn) {
	t.report(t.callAt[c], func(sp source.Span) *diag.Builder { return diag.E9001.AtRecursion(sp, sp, t.site.label) })
}

// scc numbers the strongly connected components of a graph (Tarjan): comp[v] is v's. index[v] is
// v's visit rank from 1, 0 before its visit; low[v] the least rank v reaches on the stack.
type scc struct {
	edges       [][]int
	index, low  []int
	onStack     []bool
	stack, comp []int
	next, comps int
}

func newSCC(n int) *scc {
	return &scc{edges: make([][]int, n), index: make([]int, n), low: make([]int, n), onStack: make([]bool, n), comp: make([]int, n)}
}

func (g *scc) components() []int {
	for v := range g.edges {
		if g.index[v] == 0 {
			g.visit(v)
		}
	}
	return g.comp
}

func (g *scc) visit(v int) {
	g.next++
	g.index[v], g.low[v] = g.next, g.next
	g.stack = append(g.stack, v)
	g.onStack[v] = true
	for _, x := range g.edges[v] {
		switch {
		case g.index[x] == 0:
			g.visit(x)
			g.low[v] = min(g.low[v], g.low[x])
		case g.onStack[x]:
			g.low[v] = min(g.low[v], g.index[x])
		}
	}
	if g.low[v] == g.index[v] {
		g.pop(v)
	}
}

// pop numbers the component v roots: the stack down to v.
func (g *scc) pop(v int) {
	for {
		x := g.stack[len(g.stack)-1]
		g.stack = g.stack[:len(g.stack)-1]
		g.onStack[x] = false
		g.comp[x] = g.comps
		if x == v {
			break
		}
	}
	g.comps++
}
