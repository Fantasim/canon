package progen_test

import (
	"fmt"
	"strconv"
	"strings"
)

// bcodeTypes are a coded table's code types: signed ones are written as svarints (BINARY.md §4.9).
var bcodeTypes = []struct {
	kind   bkind
	signed bool
}{{bkInt, true}, {bkInt8, true}, {bkInt16, true}, {bkInt32, true}, {bkUInt8, false}, {bkUInt16, false}, {bkUInt32, false}}

// prodCoded is Vectors 8-10: a signed and an unsigned coded table with a retired entry, a local coded table, and a
// table of coded refs into them and into the ids package.
func (g *bgen) prodCoded(bool) {
	signed, unsigned := g.codeType(true), g.codeType(false)
	g.codedTable("Cs", "codesS", signed, covCodedSigned, "")
	g.codedTable("Cu", "codesU", unsigned, covCodedUnsigned, "")
	g.codedTable("Cl", "codesL", unsigned, "", "local ")
	g.begin()
	g.record("Cr", "c: ref codesS", "u: [ref codesU] = []", "l: ref codesL?", "t: ref tags?")
	var rows []string
	for j := range 1 + g.r.Intn(binMaxRows) {
		rows = append(rows, fmt.Sprintf("x%d %s", j, fields("c", pick(g.r, []string{"m0", "m1"}),
			"u", "["+strings.Join(binSubset(g.r, []string{"m0", "m1"}, false), ", ")+"]",
			"l", pick(g.r, []string{"none", "m0", "m1"}), "t", pick(g.r, []string{"none", "t0", "t2", "t3"}))))
	}
	g.entries("let coded: table Cr", rows)
	g.tag(covCodedRef)
	g.tag(covLocalCoded)
	g.end("coded")
}

// codeType is a code type of the sign asked.
func (g *bgen) codeType(signed bool) bkind {
	for {
		c := pick(g.r, bcodeTypes)
		if c.signed == signed {
			return c.kind
		}
	}
}

// codedTable writes record rec with a @stable code of kind k and `<prefix>let <name>: stable table`: two live entries
// m0 and m1 and a retired one, of distinct codes, the row c counted.
func (g *bgen) codedTable(rec, name string, k bkind, c, prefix string) {
	g.begin()
	g.record(rec, "code: "+bkindText[k]+" @stable", "label: String")
	codes := map[int64]bool{}
	var rows []string
	for _, key := range []string{"m0", "m1", "retired m2"} {
		r := bintRange[k]
		v := g.intIn(r[0], r[1])
		for codes[v] {
			v = g.intIn(r[0], r[1])
		}
		codes[v] = true
		rows = append(rows, key+" "+fields("code", intText(v), "label", g.str()))
	}
	g.entries(prefix+"let "+name+": stable table "+rec, rows)
	g.tag(c)
	g.end(name)
}

// prodKeyed is keyed lists keyed by a String, a negative Int, an enum, a ref and a coded ref, and a keyed list nested
// in a record.
func (g *bgen) prodKeyed(bool) {
	g.keyedList("Ks", "byStr", "key: String", "key", g.distinct(g.str))
	g.keyedList("Ki", "byInt", "id: Int", "id", append([]string{strconv.Itoa(-1 - g.r.Intn(binCodeSpan))}, g.distinct(func() string { return g.leaf(bkInt16) })...))
	g.keyedList("Ke", "byEnum", "k: K", "k", binSubset(g.r, []string{"k0", "k1", "k2"}, true))
	g.keyedList("Kr", "byRef", "to: ref keys", "to", binSubset(g.r, []string{"a", "b"}, true))
	g.keyedList("Kc", "byCode", "tag: ref tags", "tag", binSubset(g.r, []string{"t0", "t2", "t3"}, true))
	g.begin()
	g.record("Kn", "label: String", "inner: [In] keyed by key = []")
	g.line("\nlet nested: Kn = %s", fields("label", g.str(), "inner", fmt.Sprintf("[{ key: \"a\", n: %s }, { key: \"b\", n: %s }]", g.leaf(bkInt8), g.leaf(bkInt8))))
	g.tag(covNestedKeyed)
	g.end("nested")
}

// keyedList writes record rec of key field decl and a random field, and `let <name>: [rec] keyed by <key>`, a row per
// key; a key written twice is dropped.
func (g *bgen) keyedList(rec, name, decl, key string, keys []string) {
	g.begin()
	t := g.genType(binDepth)
	g.record(rec, decl, "v: "+t.text())
	seen := map[string]bool{}
	var rows []string
	for _, k := range keys {
		if !seen[k] {
			seen[k] = true
			rows = append(rows, fields(key, k, "v", g.value(t)))
		}
	}
	g.line("\nlet %s: [%s] keyed by %s = [%s]", name, rec, key, strings.Join(rows, ", "))
	g.rows(len(rows))
	g.end(name)
}

// distinct are up to binMaxRows values of draw, each once.
func (g *bgen) distinct(draw func() string) []string {
	seen := map[string]bool{}
	var out []string
	for range binMaxRows {
		if v := draw(); !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// prodSeveral is A12: a second TypeScript data copy, under its own root, of a value the first copy reads too.
func (g *bgen) prodSeveral(bool) {
	g.web = true
	g.tags[g.name+".keys"] = []string{covSeveral}
}
