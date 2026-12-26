package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// classGraph mirrors gen/cpp's class order (CODEGEN.md §2.7): refused are the classes closing a by-value cycle through a variant.
type classGraph struct {
	classes []any
	own     map[any]bool
	boxed   map[*Field]bool
	state   map[any]int
	stack   []any
	// fnIn tells, for each class on stack, that the edge it was entered by is a stored fn's result.
	fnIn    []bool
	refused []any
	// refusedRecords close a cycle of records only, through fields held by value; an optional field on the cycle is boxed and breaks it whatever the declaration order (log-2026-10-06 "U5 review FAIL"). A stored result orders classes like a field but never closes a cycle: one through it is cyclicFn's (CODEGEN.md §2.7, DECISIONS 284).
	refusedRecords []any
}

// classDep is a class another one holds: strong when by value, weak through a list or a map; fn when through a stored fn's result.
type classDep struct {
	to     any
	strong bool
	fn     bool
}

func newClassGraph(p *Package) *classGraph {
	g := &classGraph{classes: packageClasses(p), own: map[any]bool{}, boxed: map[*Field]bool{}, state: map[any]int{}}
	for _, c := range g.classes {
		g.own[c] = true
	}
	boxed := map[*Field]bool{}
	byValue := newCycles(g.byValue) // one walk of the graph: c holds the class by value, so that one reaches it back only in c's component
	for _, c := range g.classes {
		fields, _ := classBody(c)
		for _, f := range fields {
			held := f.Type.Kind == types.Record || f.Type.Kind == types.Variant
			if f.Optional && held && g.own[f.Type.Named] && byValue.SameCycle(f.Type.Named, c) {
				boxed[f] = true
			}
		}
	}
	g.boxed = boxed
	return g
}

// deps are the classes c holds: a variant its cases with fields, a record or case its fields' and stored fns' classes, as gen/cpp orders them (CODEGEN.md §2.7).
func (g *classGraph) deps(c any) []classDep {
	var out []classDep
	if v, ok := c.(*Variant); ok {
		for _, cs := range casesWithFields(v) {
			out = append(out, classDep{to: cs, strong: true})
		}
		return out
	}
	fields, fns := classBody(c)
	for _, f := range fields {
		out = classDeps(f.Type, !g.boxed[f], out)
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated {
			held := len(out)
			out = classDeps(fn.Result, true, out)
			for i := held; i < len(out); i++ {
				out[i].fn = true
			}
		}
	}
	return out
}

// classDeps adds the class t holds: through a list, a map, a dependent map or a table field weakly, through an optional as t is.
func classDeps(t TypeRef, strong bool, out []classDep) []classDep {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return append(out, classDep{to: t.Named, strong: strong})
	case t.Elem == nil:
		return out
	case t.Kind == types.List, t.Kind == types.Map, t.Kind == types.DepMap, t.Kind == types.Table:
		return classDeps(*t.Elem, false, out)
	case t.Kind == types.Optional:
		return classDeps(*t.Elem, strong, out)
	}
	return out
}

// byValue are the package's own classes c holds by value: through fields, optional or not, and cases.
func (g *classGraph) byValue(c any) []any {
	var out []any
	for _, d := range g.deps(c) {
		if d.strong && g.own[d.to] {
			out = append(out, d.to)
		}
	}
	return out
}

// visit orders c, entered through a stored fn's result when viaFn, after the classes it holds, noting c where it holds by value one still being visited; a class held weakly that holds by value one still being visited is left for later, as gen/cpp forward-declares it (sortClasses).
func (g *classGraph) visit(c any, viaFn bool) {
	g.state[c] = visiting
	g.stack = append(g.stack, c)
	g.fnIn = append(g.fnIn, viaFn)
	for _, d := range g.deps(c) {
		switch {
		case !g.own[d.to], g.state[d.to] == visited:
		case g.state[d.to] == visiting && d.strong:
			g.closes(c, d)
		case g.state[d.to] == visiting, !d.strong && g.holdsVisiting(d.to, map[any]bool{}):
		default:
			g.visit(d.to, d.fn)
		}
	}
	g.state[c] = visited
	g.stack = g.stack[:len(g.stack)-1]
	g.fnIn = g.fnIn[:len(g.fnIn)-1]
}

// holdsVisiting reports c a class still being visited, or one holding such a class by value, itself or through the classes it holds by value.
func (g *classGraph) holdsVisiting(c any, seen map[any]bool) bool {
	if g.state[c] == visiting {
		return true
	}
	if !g.own[c] || g.state[c] == visited || seen[c] {
		return false
	}
	seen[c] = true
	for _, d := range g.deps(c) {
		if d.strong && g.holdsVisiting(d.to, seen) {
			return true
		}
	}
	return false
}

// closes notes c, whose by-value dep d closes a cycle, by whether the cycle goes through a variant; a cycle through a stored fn's result is cyclicFn's, one finding per cause (CODEGEN.md §2.7).
func (g *classGraph) closes(c any, d classDep) {
	at := slices.Index(g.stack, d.to)
	if d.fn || slices.Contains(g.fnIn[at+1:], true) {
		return
	}
	cycle := g.stack[at:]
	list := &g.refusedRecords
	if slices.ContainsFunc(cycle, func(x any) bool { _, ok := x.(*Variant); return ok }) {
		list = &g.refused
	}
	if !slices.Contains(*list, c) {
		*list = append(*list, c)
	}
}
