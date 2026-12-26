package ir

// ClassDeps are the classes c holds, the edges of its package's class graph (CODEGEN.md §8a.2 CL-02): a variant's cases with fields; a record's or case's every class its fields and stored fns' results hold, through lists, maps, dependent maps, keyed lists, table fields and optionals, weak and strong alike, in declaration order; none for any other c.
func ClassDeps(c any) []any {
	if v, ok := c.(*Variant); ok {
		return casesWithFields(v)
	}
	fields, fns := classBody(c)
	var deps []classDep
	for _, f := range fields {
		deps = classDeps(f.Type, false, deps)
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated {
			deps = classDeps(fn.Result, false, deps)
		}
	}
	out := make([]any, 0, len(deps))
	for _, d := range deps {
		if d.to != nil {
			out = append(out, d.to)
		}
	}
	return out
}

// CasesWithFields are the cases of v that hold fields, in declaration order: the classes v holds in its package's class graph (CL-02).
func CasesWithFields(v *Variant) []any { return casesWithFields(v) }

// ClassCycles are the strongly connected components of a class graph, that of its deps (ClassDeps' for NewClassCycles), by Tarjan's algorithm, found as classes are asked of it (CODEGEN.md §8a.2 CL-02): package imports have no cycle, so no component crosses packages, and each is the one its package's graph has, whatever class is asked first.
type ClassCycles struct {
	deps  func(c any) []any
	nodes map[any]*cycleNode
	stack []any
	count int
	sizes []int
}

// cycleNode is one class in Tarjan's algorithm: its number, the lowest number it reaches, its component, whether it is on the stack, and whether it holds itself.
type cycleNode struct {
	num, low, comp int
	onStack, self  bool
}

// NewClassCycles is a class graph with no class visited yet.
func NewClassCycles() *ClassCycles { return newCycles(ClassDeps) }

// newCycles is the components of the graph deps draws.
func newCycles(deps func(any) []any) *ClassCycles {
	return &ClassCycles{deps: deps, nodes: map[any]*cycleNode{}}
}

// Recursive reports a recursive class (CL-02): its component holds more than one class, or it holds itself.
func (g *ClassCycles) Recursive(c any) bool {
	n := g.node(c)
	return g.sizes[n.comp] > 1 || n.self
}

// SameCycle reports two classes of one component: a field of a recursive class holding a class of its own component is a cut (CL-02).
func (g *ClassCycles) SameCycle(a, b any) bool { return g.node(a).comp == g.node(b).comp }

func (g *ClassCycles) node(c any) *cycleNode {
	if n, seen := g.nodes[c]; seen {
		return n
	}
	return g.visit(c)
}

// visit numbers c, then the classes it holds, depth first in the order deps gives them, and closes c's component when c is its root.
func (g *ClassCycles) visit(c any) *cycleNode {
	n := &cycleNode{num: g.count, low: g.count, onStack: true}
	g.count++
	g.nodes[c] = n
	g.stack = append(g.stack, c)
	for _, d := range g.deps(c) {
		n.self = n.self || d == c
		m, seen := g.nodes[d]
		switch {
		case !seen:
			n.low = min(n.low, g.visit(d).low)
		case m.onStack:
			n.low = min(n.low, m.num)
		}
	}
	if n.low == n.num {
		g.close(c)
	}
	return n
}

// close makes one component of c and every class above it on the stack.
func (g *ClassCycles) close(c any) {
	comp := len(g.sizes)
	g.sizes = append(g.sizes, 0)
	for {
		top := g.stack[len(g.stack)-1]
		g.stack = g.stack[:len(g.stack)-1]
		n := g.nodes[top]
		n.onStack, n.comp = false, comp
		g.sizes[comp]++
		if top == c {
			return
		}
	}
}
