package progen_test

import (
	"fmt"
	"strings"
)

// cHeldHead begins a package holding the hollow package's Shape, Husk and Bits as another package's (CODEGEN.md §8a.5 CS-16; DECISIONS 780): a variant of this package holding them, then record Row's first field.
const cHeldHead = `package %[1]s.%[2]s

import %[1]s.hollow { Bits, Grade, Husk, Shape }

variant Pick {
  nought
  each {
    shape: Shape
    bits: Bits?
    export fn again(self) -> Shape? { return if bits == none { none } else { shape } }
  }
  empty { husk: Husk }
}

record Row {
  n: Int
`

// cHeldFields are the places of the three a data file's record has too: fields, optional ones, a case's and stored results.
var cHeldFields = []cHollowShape{
	{"a field", "shape: Shape\n  husk: Husk\n  bits: Bits", func(g *cgenRec) []string { return []string{"shape", g.shape(), "husk", cHusk, "bits", g.bits()} }},
	{"an optional field", "mayShape: Shape?\n  mayHusk: Husk?\n  mayBits: Bits?", func(g *cgenRec) []string {
		return []string{"mayShape", g.maybeShape(), "mayHusk", g.maybe(cHusk), "mayBits", g.maybe(g.bits())}
	}},
	{"a case's field", "pick: Pick", func(g *cgenRec) []string {
		picks := []string{"nought", "each " + fields("shape", g.shape(), "bits", g.maybe(g.bits())), "empty " + fields("husk", cHusk)}
		return []string{"pick", picks[g.r.Intn(len(picks))]}
	}},
	{"a stored result", "export fn aShape(self) -> Shape { return shape }\n  export fn aHusk(self) -> Husk { return husk }\n  export fn aBits(self) -> Bits { return bits }", func(*cgenRec) []string { return nil }},
	{"an optional stored result", "export fn maybeShape(self) -> Shape? { return mayShape }\n  export fn maybeHusk(self) -> Husk? { return if n > 1 { husk } else { none } }\n  export fn maybeBits(self) -> Bits? { return mayBits }", func(*cgenRec) []string { return nil }},
}

// cHeldColls are the places of them a baked emit alone holds: collections of them, and of optional ones, and cells.
var cHeldColls = []cHollowShape{
	{"a list", "shapes: [Shape]\n  husks: [Husk]\n  pairs: [Bits]", func(g *cgenRec) []string {
		return []string{"shapes", g.seq(g.shape), "husks", g.seq(func() string { return cHusk }), "pairs", g.seq(g.bits)}
	}},
	{"a list of optional ones", "someShapes: [Shape?]\n  someHusks: [Husk?]\n  someBits: [Bits?]", func(g *cgenRec) []string {
		return []string{"someShapes", g.seq(g.maybeShape), "someHusks", g.seq(func() string { return g.maybe(cHusk) }), "someBits", g.seq(func() string { return g.maybe(g.bits()) })}
	}},
	{"a map", "shapeBy: {String: Shape}\n  huskBy: {Grade: Husk}\n  bitsBy: {Grade: Bits?}\n  mayShapeBy: {String: Shape?}", func(g *cgenRec) []string {
		return []string{"shapeBy", g.byName(g.shape), "huskBy", g.byGrade(func() string { return cHusk }), "bitsBy", g.byGrade(func() string { return g.maybe(g.bits()) }), "mayShapeBy", g.byName(g.maybeShape)}
	}},
	{"a finite method's result", "export fn shapeFor(self, g: Grade) -> Shape { return if g == top { shape } else { dot } }\n  export fn huskFor(self, g: Grade) -> Husk { return husk }\n  export fn bitsFor(self, g: Grade) -> Bits? { return if g == top { bits } else { none } }", func(*cgenRec) []string { return nil }},
}

// cHeldTables are the tables of them, and the values, of a baked emit alone when it is not a table, keyed list or record.
const (
	cHeldTables = "}\n\nlet rows: table Row = {\n  a %s\n  retired b %s\n}\n\nlet husks: table Husk = { one %s }\n\nlet pairs: table Bits = {\n  one %s\n  two %s\n}\n\nlet bits: Bits = %s\n\n"
	cHeldValues = "let shape: Shape = %s\n\nlet noHusk: Husk? = %s\n\nlet shapes: [Shape?] = %s\n\nexport fn oneShape() -> Shape { return shape }\n\nexport fn shapesFor(g: Grade) -> [Shape?] { return if g == top { shapes } else { [] } }\n\n"
	cDataEmit   = "emit c { out: \"@out/c/%[1]s/\", mode: data }\nemit bin { out: \"@out/bin/%[1]s/\" }\n"
)

// held is package pkg holding the hollow package's classes in every place: a baked emit's, or a data emit's (CODEGEN.md §8a.12), which has no collection of them.
func (g *cgenRec) held(name, pkg string, data bool) string {
	shapes, emit := append(append([]cHollowShape{}, cHeldFields...), cHeldColls...), cEmit(name+"/"+pkg)
	if data {
		shapes, emit = cHeldFields, fmt.Sprintf(cDataEmit, name+"/"+pkg)
	}
	var b strings.Builder
	fmt.Fprintf(&b, cHeldHead, name, pkg)
	for _, s := range shapes {
		b.WriteString("  " + s.members + "\n")
	}
	fmt.Fprintf(&b, cHeldTables, g.hollowRow(shapes), g.hollowRow(shapes), cHusk, g.bits(), g.bits(), g.bits())
	if !data {
		fmt.Fprintf(&b, cHeldValues, g.shape(), g.maybe(cHusk), g.seq(g.maybeShape))
	}
	return b.String() + emit
}
