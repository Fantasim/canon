package progen_test

import (
	"fmt"
	"strings"
)

// cHollowHead holds the types the shapes name, of this package or of one importing it (c_held_test.go): an enum of codes, records of nothing or of presence bits alone and a variant of optional members, then record Row's first field.
const cHollowHead = `package %s.hollow

enum Grade @codes(Int16) { low = -5, mid = 40, top = 7 }

record Nil {}

record Husk {
  core: Nil
  gone: Never?
}

record Bits {
  one: Nil?
  two: Husk?
}

record Leaf {
  n: Int
  text: String?
}

record Graded {
  grade: Grade
  n: Int
}

variant Shape {
  dot
  box {
    side: Int
    of: Leaf?
    wide: Int?
    export fn twice(self) -> Int? { return if wide == none { none } else { side * 2 } }
  }
  bare { h: Husk }
}

record Row {
  n: Int
`

// cHollowTail is what follows Row: a record its stored results give, declared after it, and a lookup by a grade.
const cHollowTail = `}

record After {
  n: Int
  text: String
}

export fn gradeWorth(g: Grade) -> Int { return if g == top { 2 } else { 1 } }

`

// cHollowShape is a shape whose C did not build in v0.5.2, or read a wrong row there (DECISIONS 780, 781): Row's members of it, and a row's values of those that are fields.
type cHollowShape struct {
	name, members string
	draw          func(*cgenRec) []string
}

// cHollowShapes are every shape of the hollow package, which holds them all.
var cHollowShapes = []cHollowShape{
	{"a record without fields", "nil: Nil", func(*cgenRec) []string { return []string{"nil", cEmpty} }},
	{"a record of such records alone", "husk: Husk", func(*cgenRec) []string { return []string{"husk", cHusk} }},
	{"an optional one", "void: Nil?\n  shell: Husk?", func(g *cgenRec) []string { return []string{"void", g.maybe(cEmpty), "shell", g.maybe(cHusk)} }},
	{"a list of them", "nils: [Nil]\n  husks: [Husk]", func(g *cgenRec) []string {
		return []string{"nils", g.seq(func() string { return cEmpty }), "husks", g.seq(func() string { return cHusk })}
	}},
	{"a map of them", "named: {String: Nil}\n  marked: {Grade: Husk}", func(g *cgenRec) []string {
		return []string{"named", g.byName(func() string { return cEmpty }), "marked", g.byGrade(func() string { return cHusk })}
	}},
	{"a list of optional ones", "gaps: [Nil?]", func(g *cgenRec) []string { return []string{"gaps", g.seq(func() string { return g.maybe(cEmpty) })} }},
	{"[T?] of records and variants", "leaves: [Leaf?]\n  shapes: [Shape?]", func(g *cgenRec) []string {
		return []string{"leaves", g.seq(g.maybeLeaf), "shapes", g.seq(g.maybeShape)}
	}},
	{"{K: V?} of records and variants", "byName: {String: Leaf?}\n  byGrade: {Grade: Shape?}", func(g *cgenRec) []string {
		return []string{"byName", g.byName(g.maybeLeaf), "byGrade", g.byGrade(g.maybeShape)}
	}},
	{"a Never? field", "gone: Never?", func(*cgenRec) []string { return nil }},
	{"a stored result of a record declared later", "export fn after(self) -> After { return { n: n + 1, text: \"t{n}\" } }", func(*cgenRec) []string { return nil }},
	{"a stored result of a record without a view", "export fn blank(self) -> Nil { return {} }\n  export fn maybeBlank(self) -> Husk? { return if n > 1 { { core: {} } } else { none } }", func(*cgenRec) []string { return nil }},
	{"an enum of codes as a key", "graded: {Grade: Int}\n  ranked: [Graded] keyed by grade\n  export fn worth(self, g: Grade) -> Int { return if g == top { n } else { 9 } }", func(g *cgenRec) []string {
		return []string{"graded", g.byGrade(g.number), "ranked", "[" + strings.Join(g.grades(func(m string) string { return fields("grade", m, "n", g.number()) }), ", ") + "]"}
	}},
}

const (
	cEmpty       = "{}"
	cHusk        = "{ core: {} }"
	cHollowTable = "let rows: table Row = {\n  a %s\n  retired b %s\n}\n\nlet list: [Row] = [%s]\n\nlet nil: Nil = {}\n\nlet husks: [Husk] = [%s, %s]\n\n%s"
)

// hollow is the package of the shapes, three rows of each.
func (g *cgenRec) hollow(name string, shapes []cHollowShape) string {
	var b strings.Builder
	fmt.Fprintf(&b, cHollowHead, name)
	for _, s := range shapes {
		b.WriteString("  " + s.members + "\n")
	}
	b.WriteString(cHollowTail)
	fmt.Fprintf(&b, cHollowTable, g.hollowRow(shapes), g.hollowRow(shapes), g.hollowRow(shapes), cHusk, cHusk, cEmit(name+"/hollow"))
	return b.String()
}

// hollowRow is a value of Row.
func (g *cgenRec) hollowRow(shapes []cHollowShape) string {
	row := []string{"n", g.number()}
	for _, s := range shapes {
		row = append(row, s.draw(g)...)
	}
	return fields(row...)
}

func (g *cgenRec) number() string { return fmt.Sprint(g.r.Intn(cRecDepth)) }

// maybe is x, or none half the time.
func (g *cgenRec) maybe(x string) string {
	if g.r.OneIn(binHalf) {
		return cNone
	}
	return x
}

func (g *cgenRec) maybeLeaf() string {
	return g.maybe(fields("n", g.number(), "text", g.maybe("\"é\"")))
}

func (g *cgenRec) maybeShape() string {
	return g.maybe(g.shape())
}

// shape is a value of Shape.
func (g *cgenRec) shape() string {
	shapes := []string{"dot", "box " + fields("side", g.number(), "of", g.maybeLeaf(), "wide", g.maybe(g.number())), "bare " + fields("h", cHusk)}
	return shapes[g.r.Intn(len(shapes))]
}

// bits is a value of Bits.
func (g *cgenRec) bits() string { return fields("one", g.maybe(cEmpty), "two", g.maybe(cHusk)) }

// seq is a list literal of up to cRecDepth values of one.
func (g *cgenRec) seq(one func() string) string {
	var xs []string
	for range g.r.Intn(cRecDepth + 1) {
		xs = append(xs, one())
	}
	return "[" + strings.Join(xs, ", ") + "]"
}

// byName is a map literal by up to cRecDepth names of values of one.
func (g *cgenRec) byName(one func() string) string {
	var xs []string
	for k := range g.r.Intn(cRecDepth + 1) {
		xs = append(xs, fmt.Sprintf("\"k%d\": %s", k, one()))
	}
	return "{" + strings.Join(xs, ", ") + "}"
}

// byGrade is a map literal by some of Grade's members of values of one.
func (g *cgenRec) byGrade(one func() string) string {
	return "{" + strings.Join(g.grades(func(m string) string { return m + ": " + one() }), ", ") + "}"
}

// grades are what one gives for some of Grade's members, one at least.
func (g *cgenRec) grades(one func(string) string) []string {
	members := binSubset(g.r, []string{"low", "mid", "top"}, true)
	for i, m := range members {
		members[i] = one(m)
	}
	return members
}
