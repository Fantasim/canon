package clayout

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// graph is a package's class graph and its strongly connected components by Tarjan's algorithm (CL-02).
type graph struct {
	own   []any
	names map[any]string
	index map[any]int
	low   map[any]int
	on    map[any]bool
	comp  map[any]int
	self  map[any]bool
	sizes []int
	stack []any
	next  int
}

func newGraph(p *ir.Package) *graph {
	g := &graph{
		names: map[any]string{}, index: map[any]int{}, low: map[any]int{}, on: map[any]bool{},
		comp: map[any]int{}, self: map[any]bool{},
	}
	for _, t := range p.Types {
		switch x := t.(type) {
		case *ir.Record:
			g.own, g.names[x] = append(g.own, x), x.QName()
		case *ir.Variant:
			g.addVariant(x)
		}
	}
	for _, c := range g.own {
		g.reach(c)
	}
	return g
}

// addVariant adds a variant and its cases with fields, in declaration order.
func (g *graph) addVariant(v *ir.Variant) {
	g.own, g.names[v] = append(g.own, v), v.QName()
	for _, c := range v.Cases {
		if len(c.Fields) > 0 {
			g.own, g.names[c] = append(g.own, c), v.QName()+sepField+c.Name
		}
	}
}

// casesWithFields are the cases of v that the class graph holds.
func casesWithFields(v *ir.Variant) []any {
	var out []any
	for _, c := range v.Cases {
		if len(c.Fields) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// deps are the classes c holds, in declaration order: a copy of ir's unexported classDeps and
// casesWithFields, pinned by TestClassGraph (owed line 10).
func deps(c any) []any {
	switch x := c.(type) {
	case *ir.Variant:
		return casesWithFields(x)
	case *ir.Record:
		return bodyDeps(x.Fields, x.Methods)
	case *ir.Case:
		return bodyDeps(x.Fields, x.Methods)
	}
	return nil
}

func bodyDeps(fields []*ir.Field, fns []*ir.ExportFn) []any {
	var out []any
	for _, f := range fields {
		out = held(&f.Type, out)
	}
	for _, fn := range stored(fns) {
		out = held(&fn.Result, out)
	}
	return out
}

// held adds the class t holds, through lists, maps, dependent maps, keyed lists, table fields and optionals.
func held(t *ir.TypeRef, out []any) []any {
	switch t.Kind {
	case types.Record, types.Variant:
		if t.Named != nil {
			return append(out, t.Named)
		}
	case types.List, types.Map, types.DepMap, types.Table, types.Optional:
		if t.Elem != nil {
			return held(t.Elem, out)
		}
	default:
	}
	return out
}

// stored are the fns of a class whose results the data holds: every one but the translated.
func stored(fns []*ir.ExportFn) []*ir.ExportFn {
	var out []*ir.ExportFn
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			out = append(out, fn)
		}
	}
	return out
}

// reach runs Tarjan's algorithm from c unless c has its component.
func (g *graph) reach(c any) {
	if _, seen := g.index[c]; !seen {
		g.connect(c)
	}
}

func (g *graph) connect(v any) {
	g.index[v], g.low[v] = g.next, g.next
	g.next++
	g.stack, g.on[v] = append(g.stack, v), true
	for _, w := range deps(v) {
		g.self[v] = g.self[v] || w == v
		if _, seen := g.index[w]; !seen {
			g.connect(w)
			g.low[v] = min(g.low[v], g.low[w])
		} else if g.on[w] {
			g.low[v] = min(g.low[v], g.index[w])
		}
	}
	if g.low[v] != g.index[v] {
		return
	}
	id := len(g.sizes)
	g.sizes = append(g.sizes, 0)
	for {
		w := g.stack[len(g.stack)-1]
		g.stack, g.on[w], g.comp[w] = g.stack[:len(g.stack)-1], false, id
		g.sizes[id]++
		if w == v {
			return
		}
	}
}

// recursive reports c on a cycle: its component holds more than one class, or an edge to itself.
func (g *graph) recursive(c any) bool {
	g.reach(c)
	return g.sizes[g.comp[c]] > 1 || g.self[c]
}

// classes are the package's recursive classes in declaration order, each with its cuts (CL-02).
func (g *graph) classes() []*Class {
	var out []*Class
	for _, c := range g.own {
		if !g.recursive(c) {
			continue
		}
		k := &Class{Name: g.names[c]}
		for _, f := range classFields(c) {
			if g.cuts(c, f) {
				k.Cuts = append(k.Cuts, f.Name)
			}
		}
		out = append(out, k)
	}
	return out
}

func (g *graph) cuts(c any, f *ir.Field) bool {
	for _, h := range held(&f.Type, nil) {
		g.reach(h)
		if g.comp[h] == g.comp[c] {
			return true
		}
	}
	return false
}

// classFields are the fields of a record or case.
func classFields(c any) []*ir.Field {
	switch x := c.(type) {
	case *ir.Record:
		return x.Fields
	case *ir.Case:
		return x.Fields
	}
	return nil
}
