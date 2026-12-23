package progen_test

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// cEmit is the emit c of the package written under `@out/c/<dir>`.
func cEmit(dir string) string { return fmt.Sprintf("emit c { out: \"@out/c/%s/\" }\n", dir) }

// genCProgram is genBinProgram's case i with an emit c in each package, plus a package of recursive values (ADR-0030 §7.3), one of the shapes DECISIONS 780 and 781 (1) fix, and two holding its classes as another package's, one baked and one read from data files.
func genCProgram(seed uint64, i int) *bprog {
	p := genBinProgram(seed, i)
	for path, dir := range map[string]string{ //canon:unordered each file alone
		p.name + "/" + p.name + canonExt: p.name,
		p.name + "/ids/ids" + canonExt:   p.name + "/ids",
		p.name + "/fns/fns" + canonExt:   p.name + "/fns",
	} {
		p.files[path] += cEmit(dir)
	}
	g := &cgenRec{r: progen.NewRand(seed)}
	p.files[p.name+"/rec/rec"+canonExt] = g.source(p.name)
	p.files[p.name+"/hollow/hollow"+canonExt] = g.hollow(p.name, cHollowShapes)
	p.files[p.name+"/held/held"+canonExt] = g.held(p.name, "held", false)
	p.files[p.name+"/filed/filed"+canonExt] = g.held(p.name, "filed", true)
	return p
}

// cgenRec draws the recursive package's values.
type cgenRec struct{ r *progen.Rand }

// source is the recursive package: a record through a list, an optional and a map of itself, two records through each
// other, a variant through itself, and values of each to a random depth.
func (g *cgenRec) source(name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s.rec\n\n", name)
	b.WriteString("record Tree {\n  n: Int\n  label: String\n  kids: [Tree]\n  next: Tree?\n  by: {String: Tree}\n}\n\n")
	b.WriteString("record Ping {\n  n: Int\n  pong: Pong?\n}\n\nrecord Pong {\n  on: Bool\n  pings: [Ping]\n}\n\n")
	b.WriteString("variant Node {\n  leaf { v: Int }\n  wrap { inner: Node? }\n  many { all: [Node] }\n  nil\n}\n\n")
	fmt.Fprintf(&b, "let tree: Tree = %s\n\nlet forest: [Tree] = %s\n\n", g.tree(cRecDepth), g.list(cRecDepth, g.tree))
	fmt.Fprintf(&b, "let pings: [Ping] = %s\n\nlet nodes: [Node] = %s\n\n", g.list(cRecDepth, g.ping), g.list(cRecDepth, g.node))
	b.WriteString("let zeros: [Float] = [-0.0, 0.0]\n\n")
	fmt.Fprintf(&b, "let rows: table Tree = {\n  a %s\n  b %s\n}\n\n%s", g.tree(cRecDepth), g.tree(cRecDepth), cEmit(name+"/rec"))
	return b.String()
}

// list is a list literal of up to cRecFan values of one, empty at depth 0.
func (g *cgenRec) list(depth int, one func(int) string) string {
	var xs []string
	for range g.width(depth) {
		xs = append(xs, one(depth-1))
	}
	return "[" + strings.Join(xs, ", ") + "]"
}

func (g *cgenRec) width(depth int) int {
	if depth <= 0 {
		return 0
	}
	return g.r.Intn(cRecFan + 1)
}

func (g *cgenRec) tree(depth int) string {
	next := cNone
	if depth > 0 && g.r.OneIn(binHalf) {
		next = g.tree(depth - 1)
	}
	var by []string
	for k := range g.width(depth) {
		by = append(by, fmt.Sprintf("\"k%d\": %s", k, g.tree(depth-cRecFan)))
	}
	label := slices.Repeat([]string{"é"}, g.r.Intn(cRecFan))
	return fields("n", fmt.Sprint(g.r.Intn(binCodeSpan)), "label", fmt.Sprintf("%q", strings.Join(label, "")),
		"kids", g.list(depth, g.tree), "next", next, "by", "{"+strings.Join(by, ", ")+"}")
}

func (g *cgenRec) ping(depth int) string {
	pong := cNone
	if depth > 0 && g.r.OneIn(binHalf) {
		pong = fields("on", fmt.Sprint(g.r.OneIn(binHalf)), "pings", g.list(depth-1, g.ping))
	}
	return fields("n", fmt.Sprint(g.r.Intn(binCodeSpan)), "pong", pong)
}

func (g *cgenRec) node(depth int) string {
	if depth <= 0 {
		return "nil"
	}
	switch g.r.Intn(cRecNodeCases) {
	case 0:
		return "leaf " + fields("v", fmt.Sprint(g.r.Intn(binCodeSpan)))
	case 1:
		return "wrap " + fields("inner", g.node(depth-1))
	default:
		return "many " + fields("all", g.list(depth, g.node))
	}
}
