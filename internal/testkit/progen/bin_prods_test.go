package progen_test

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// bscalarFields are the scalars production's lists (Vector 1, values.canon's Scalars): a field per scalar kind, Int and
// UInt64 at their full ranges as TypeScript bigints.
var bscalarFields = []struct {
	name, decl string
	kind       bkind
	lo, hi     int64
}{
	{"bools", "[Bool]", bkBool, 0, 0}, {"ints", "[Int] @ts(bigint)", bkInt, math.MinInt64, math.MaxInt64},
	{"i8", "[Int8]", bkInt8, math.MinInt8, math.MaxInt8}, {"u8", "[UInt8]", bkUInt8, 0, math.MaxUint8},
	{"i16", "[Int16]", bkInt16, math.MinInt16, math.MaxInt16}, {"u16", "[UInt16]", bkUInt16, 0, math.MaxUint16},
	{"i32", "[Int32]", bkInt32, math.MinInt32, math.MaxInt32}, {"u32", "[UInt32]", bkUInt32, 0, math.MaxUint32},
	{"u64", "[UInt64] @ts(bigint)", bkUInt64, 0, math.MaxInt64}, {"floats", "[Float]", bkFloat, 0, 0},
	{"f32s", "[Float32]", bkF32, 0, 0}, {"durs", "[Duration]", bkDur, 0, 0}, {"strs", "[String]", bkString, 0, 0},
}

// bscalarEdges are the edge values each non-integer list always holds.
var bscalarEdges = map[bkind][]string{
	bkBool:   {"true", "false"},
	bkFloat:  {"0.0", "-0.0", "0.1", "5e-324", "1.7976931348623157e308"},
	bkF32:    {"1.4e-45", "-0.0", "3.4028235e38"},
	bkDur:    {"0s", "1ms", "1h"},
	bkString: {`""`, `"é"`, `"a\u{0}b"`},
}

// prodScalars is Vector 1: every scalar at its bounds, beside random values.
func (g *bgen) prodScalars(bool) {
	g.begin()
	var decls, vals []string
	for _, f := range bscalarFields {
		decls = append(decls, f.name+": "+f.decl)
		items := bscalarEdges[f.kind]
		if items == nil {
			items = []string{intText(f.lo), intText(f.hi), "0", intText(max(f.lo, -1)), "1"}
		}
		for range binHalf {
			items = append(items, g.scalarIn(f.kind, f.lo, f.hi))
		}
		vals = append(vals, f.name, "["+strings.Join(items, ", ")+"]")
	}
	g.record("Sc", decls...)
	g.line("\nlet scalars: Sc = %s", fields(vals...))
	for _, c := range []string{covScalarBounds, covF32Subnormal, covNegZero, covDuration, covStrEmpty, covStrNonASCII, covStrNUL, covBoolList} {
		g.tag(c)
	}
	g.end("scalars")
}

// scalarIn is a random value of kind k, an integer within [lo, hi].
func (g *bgen) scalarIn(k bkind, lo, hi int64) string {
	if _, ok := bintRange[k]; ok {
		return intText(g.intIn(lo, hi))
	}
	return g.leaf(k)
}

// intText is an integer literal; Int's least value, which no literal writes, as an expression.
func intText(v int64) string {
	if v == math.MinInt64 {
		return strconv.FormatInt(v+1, decimalBase) + " - 1"
	}
	return strconv.FormatInt(v, decimalBase)
}

// prodOpts is Vector 2: optional fields, a Bool field, optional lists and a bits field, with a stored Bool.
func (g *bgen) prodOpts(bool) {
	g.begin()
	g.record("Op", "name: String", "on: Bool", "hp: Int?", "alive: Bool?", "tags: [String?] = []", "bo: [Bool?] = []",
		"flags: [F] where it.isUnique() = [] @json(bits)", "export fn hasHp(self) -> Bool { return hp != none }")
	n := 1 + g.r.Intn(binMaxRows)
	rows := make([]string, n)
	for j := range rows {
		flags := binSubset(g.r, []string{"f1", "f2", "f3"}, j == 0)
		rows[j] = fmt.Sprintf("o%d %s", j, fields("name", g.str(), "on", g.leaf(bkBool), "hp", g.value(btype{kind: bkInt, opt: true}),
			"alive", g.value(btype{kind: bkBool, opt: true}), "tags", g.value(btype{kind: bkList, elem: &btype{kind: bkString, opt: true}}),
			"bo", g.value(btype{kind: bkList, elem: &btype{kind: bkBool, opt: true}}), "flags", "["+strings.Join(flags, ", ")+"]"))
	}
	g.entries("let opts: table Op", rows)
	g.tag(covBits)
	g.tag(covBoolField)
	g.rows(n)
	g.end("opts")
}

// prodDrop is Vector 3: a variant and an optional one, a field-less case among them.
func (g *bgen) prodDrop(bool) {
	g.begin()
	g.record("Dr", "main: V", "alt: V?", "more: [V] = []")
	g.line("\nlet drops: Dr = %s", fields("main", g.variant(), "alt", "c2", "more", g.value(btype{kind: bkList, elem: &btype{kind: bkV}})))
	g.tag(covFieldless)
	g.end("drops")
}

// prodTable is Vector 4: a table of random fields, refs into itself, a retired entry, a stored Bool and the lookups a
// data-mode reader takes, over an enum and over Bool.
func (g *bgen) prodTable(bool) {
	g.begin()
	types := make([]btype, 1+g.r.Intn(binMaxFields))
	decls := make([]string, 0, len(types))
	for i := range types {
		types[i] = g.genType(binDepth)
		decls = append(decls, fmt.Sprintf("f%d: %s", i, types[i].text()))
	}
	decls = append(decls, "next: [ref rows] = []", "export fn st(self) -> Bool { return next.isEmpty() }",
		"export fn byK(self, x: K) -> Int { return if x == k1 { next.len() } else { 1 } }",
		"export fn byB(self, x: Bool) -> Int { return if x { next.len() } else { 0 } }")
	g.record("Row", decls...)
	n := 1 + g.r.Intn(binMaxRows)
	keys := make([]string, n)
	for j := range keys {
		keys[j] = "r" + strconv.Itoa(j)
	}
	var rows []string
	for j, k := range keys {
		rows = append(rows, k+" "+g.rowValue(types, "next", "["+strings.Join(binSubset(g.r, keys, false), ", ")+"]"))
		if j == 0 && g.r.OneIn(binOptOneIn) {
			rows = append(rows, "retired gone "+g.rowValue(types))
		}
	}
	g.entries("let rows: table Row", rows)
	g.tag(covLookupEnum)
	g.tag(covLookupBool)
	g.rows(n)
	g.end("rows")
}

// rowValue is a value of the fields f0…, then the extra pairs given.
func (g *bgen) rowValue(types []btype, extra ...string) string {
	var pairs []string
	for i, t := range types {
		g.tagIf(t.kind == bkBool && !t.opt, covBoolField)
		pairs = append(pairs, fmt.Sprintf("f%d", i), g.value(t))
	}
	return fields(append(pairs, extra...)...)
}

// prodChunks is Vector 5: keyed lists made by comprehensions, of the coverage table's row counts (every count and an
// empty table in the focus case, else two of them).
func (g *bgen) prodChunks(focus bool) {
	g.record("Nm", "n: Int", "x: Int?", "s: String?", "e: E")
	counts := []int{binRowCounts[g.r.Intn(len(binRowCounts))], binRowCounts[g.r.Intn(len(binRowCounts))]}
	if focus {
		counts = binRowCounts
		g.begin()
		g.line("\nlet nt: table Nm = {}")
		g.rows(0)
		g.end("nt")
	}
	for j, c := range counts {
		g.begin()
		m, k := 2+g.r.Intn(binMaxRows), 1+g.r.Intn(binCodeSpan)
		name := "nm" + strconv.Itoa(j)
		g.line("\nlet %s: [Nm] keyed by n = [%s for i in 0..%d]", name, fields("n", "i",
			"x", fmt.Sprintf("if i %% %d == 0 { none } else { i * %d }", m, k),
			"s", fmt.Sprintf(`if i %% %d == 1 { none } else { "r{i}" }`, m), "e", "if i % 2 == 0 { e1 } else { e4 }"), c)
		g.tag(covEnumCodes)
		g.tag(covEnumRetired)
		g.rows(c)
		g.end(name)
	}
}

// prodMisc is Vector 6: a map keyed by a coded enum, a literal union over an enum, a nested table with a retired entry
// and an optional Duration.
func (g *bgen) prodMisc(bool) {
	g.begin()
	g.line("\nenum Sd { left, right = \"RIGHT\" }")
	g.record("Mi", "weights: {E: Float32}", "side: Sd | \"both\" = \"both\"", "sub: table In = {}", "span: Duration?")
	var sub []string
	for j := range 1 + g.r.Intn(binMaxRows) {
		sub = append(sub, fmt.Sprintf("s%d %s", j, g.named(bkIn)))
	}
	sub = append(sub, "retired z "+g.named(bkIn))
	g.line("\nlet misc: Mi = %s", fields("weights", g.mapValue(btype{kind: bkMap, key: &btype{kind: bkE}, elem: &btype{kind: bkF32}}),
		"side", pick(g.r, []string{"left", "right", `"both"`}), "sub", "{ "+strings.Join(sub, ", ")+" }",
		"span", g.value(btype{kind: bkDur, opt: true})))
	g.tag(covLitEnum)
	g.tag(covNestedRetired)
	g.end("misc")
}

// prodMaps is a record of maps keyed by String, a negative Int, an enum and a ref.
func (g *bgen) prodMaps(bool) {
	g.begin()
	g.record("Mp", "ms: {String: Int}", "mi: {Int: String}", "me: {K: Int}", "mr: {ref keys: Int}")
	neg := fmt.Sprintf("{ %d: %s, %d: %s }", -1-g.r.Intn(binCodeSpan), g.str(), g.r.Intn(binCodeSpan), g.str())
	mapOf := func(k bkind) string {
		return g.mapValue(btype{kind: bkMap, key: &btype{kind: k}, elem: &btype{kind: bkInt}})
	}
	g.line("\nlet maps: Mp = %s", fields("ms", mapOf(bkString), "mi", neg, "me", mapOf(bkK), "mr", mapOf(bkRef)))
	g.tag(covMapString)
	g.tag(covMapNegInt)
	g.tag(covMapEnum)
	g.tag(covMapRef)
	g.end("maps")
}

// prodUnions is a table of literal unions over String, an enum and a ref.
func (g *bgen) prodUnions(bool) {
	g.begin()
	g.record("Un", `a: String | "any" = "any"`, `b: K | "none" = "none"`, `c: ref keys | "self" = "self"`)
	var rows []string
	for j := range 1 + g.r.Intn(binMaxRows) {
		rows = append(rows, fmt.Sprintf("u%d %s", j, fields("a", pick(g.r, []string{`"any"`, g.str()}),
			"b", pick(g.r, []string{`"none"`, g.named(bkK)}), "c", pick(g.r, []string{`"self"`, "a", "b"}))))
	}
	g.entries("let unions: table Un", rows)
	g.tag(covLitString)
	g.tag(covLitEnum)
	g.tag(covLitRef)
	g.end("unions")
}

// bdepArms are P's arms by discriminant and L's by the medium of each coded entry of the ids package.
var (
	bdepArms = map[string]bkind{"k0": bkInt, "k1": bkString, "k2": bkBool}
	blesArms = map[string]bkind{"t0": bkString, "t2": bkInt, "t3": bkString}
)

// prodDep is a table of dependent fields: one decided by an enum field of its record, one through a coded ref into
// another package.
func (g *bgen) prodDep(bool) {
	g.begin()
	g.record("Dp", "k: K", "p: P(k)", "tag: ref tags", "les: L(tag.medium)")
	var rows []string
	for j := range 1 + g.r.Intn(binMaxRows) {
		k, tag := g.named(bkK), pick(g.r, []string{"t0", "t2", "t3"})
		rows = append(rows, fmt.Sprintf("d%d %s", j, fields("k", k, "p", g.leaf(bdepArms[k]), "tag", tag, "les", g.leaf(blesArms[tag]))))
	}
	g.entries("let deps: table Dp", rows)
	g.tag(covDepInRecord)
	g.tag(covDepRef)
	g.tag(covCodedRef)
	g.end("deps")
}
