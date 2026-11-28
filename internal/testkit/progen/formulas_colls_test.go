package progen_test

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fcoll is a public top-level value a translated body reads by key: a table of Row, a keyed list
// of Item, or a map; key is its key type, val a map's value type, keys its keys as an expression
// writes them, text its declaration.
type fcoll struct {
	name string
	kind string
	key  ftype
	val  ftype
	keys []string
	text string
}

// genColls gives every package a table, a keyed list and a map, with their records. Their values
// are body-sized literals: data TypeScript holds exactly.
func (g *fgen) genColls() {
	for k := range minRowFields + g.r.Intn(maxRowFields-minRowFields+1) {
		g.p.rows = append(g.p.rows, fvar{name: fmt.Sprintf("%s%d", formulaRowField, k), ty: g.kindOf(collKinds)})
	}
	g.p.items = []fvar{{name: formulaKeyField, ty: g.kindOf(keyKinds)}}
	for k := range 1 + g.r.Intn(maxItemFields) {
		g.p.items = append(g.p.items, fvar{name: fmt.Sprintf("%s%d", formulaItemField, k), ty: g.kindOf(collKinds)})
	}
	g.p.colls = []fcoll{g.genTable(), g.genKeyed(), g.genMap()}
}

// kindOf is a scalar type of one of kinds: a field's or a map value's (collKinds), a key's
// (keyKinds).
func (g *fgen) kindOf(kinds []fkind) ftype {
	t := ftype{kind: progen.Pick(g.r, kinds)}
	if t.kind == fkEnum {
		t.enum = g.r.Intn(len(g.p.enums))
	}
	return t
}

// keysOf are n distinct keys of t, in a random order, as an expression writes them.
func (g *fgen) keysOf(t ftype, n int) []string {
	var pool []string
	switch t.kind {
	case fkInt:
		for v := -keySpan; v <= keySpan; v++ {
			pool = append(pool, strconv.Itoa(v))
		}
	case fkString:
		for _, s := range formulaStrings {
			pool = append(pool, strconv.Quote(s))
		}
	default:
		e := g.p.enums[t.enum]
		for _, m := range e.members {
			pool = append(pool, e.name+"."+m)
		}
	}
	order := g.perm(len(pool))
	keys := make([]string, 0, n)
	for _, i := range order[:min(n, len(pool))] {
		keys = append(keys, pool[i])
	}
	return keys
}

// fields writes a record literal's fields of vs, each a body-sized literal.
func (g *fgen) fields(vs []fvar) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.name + ": " + g.literal(v.ty)
	}
	return strings.Join(parts, ", ")
}

func (g *fgen) genTable() fcoll {
	c := fcoll{name: formulaTable, kind: collTable, key: ftype{kind: fkString}}
	names := g.perm(maxEntries)[:minEntries+g.r.Intn(maxEntries-minEntries+1)]
	var entries []string
	for _, k := range names {
		id := fmt.Sprintf("%s%d", formulaEntry, k)
		c.keys = append(c.keys, strconv.Quote(id))
		entries = append(entries, id+" { "+g.fields(g.p.rows)+" }")
	}
	c.text = fmt.Sprintf("let %s: table %s = { %s }", c.name, formulaRow, strings.Join(entries, ", "))
	return c
}

func (g *fgen) genKeyed() fcoll {
	c := fcoll{name: formulaKeyed, kind: collKeyed, key: g.p.items[0].ty}
	c.keys = g.keysOf(c.key, minEntries+g.r.Intn(maxEntries-minEntries+1))
	elems := make([]string, len(c.keys))
	for i, k := range c.keys {
		elems[i] = "{ " + formulaKeyField + ": " + k + ", " + g.fields(g.p.items[1:]) + " }"
	}
	c.text = fmt.Sprintf("let %s: [%s] keyed by %s = [ %s ]", c.name, formulaItem, formulaKeyField, strings.Join(elems, ", "))
	return c
}

func (g *fgen) genMap() fcoll {
	c := fcoll{name: formulaMap, kind: collMap, key: g.kindOf(keyKinds), val: g.kindOf(collKinds)}
	c.keys = g.keysOf(c.key, minEntries+g.r.Intn(maxEntries-minEntries+1))
	pairs := make([]string, len(c.keys))
	for i, k := range c.keys {
		pairs[i] = k + ": " + g.literal(c.val)
	}
	c.text = fmt.Sprintf("let %s: {%s: %s} = { %s }", c.name, g.p.typeText(c.key), g.p.typeText(c.val), strings.Join(pairs, ", "))
	return c
}

// writeColls writes the records of the table and the keyed list, then the three values.
func (p *fpkg) writeColls(b *strings.Builder) {
	for _, r := range []struct {
		name string
		vs   []fvar
	}{{formulaRow, p.rows}, {formulaItem, p.items}} {
		fmt.Fprintf(b, "\n/// %s.\nrecord %s {\n", r.name, r.name)
		for _, v := range r.vs {
			fmt.Fprintf(b, "  /// %s.\n  %s: %s\n", v.name, v.name, p.typeText(v.ty))
		}
		b.WriteString("}\n")
	}
	for _, c := range p.colls {
		fmt.Fprintf(b, "\n/// %s.\n%s\n", c.name, c.text)
	}
}

// key is a key expression of c: one of its keys, written, or any expression of its key type.
func (g *fgen) key(c fcoll, depth int) *fnode {
	if g.r.OneIn(2) {
		return leaf(c.key, progen.Pick(g.r, c.keys), false)
	}
	return g.expr(c.key, depth-1)
}

// valuesOf are the fields (or, for a map, the value) of c of t's kind, as the steps after a read.
func (p *fpkg) valuesOf(c fcoll, t ftype) []string {
	var steps []string
	switch c.kind {
	case collMap:
		if c.val.base() == t.base() {
			steps = append(steps, "")
		}
	case collTable:
		steps = stepsOf(p.rows, t)
	default:
		steps = stepsOf(p.items[1:], t)
	}
	return steps
}

func stepsOf(vs []fvar, t ftype) []string {
	var steps []string
	for _, v := range vs {
		if v.ty.base() == t.base() {
			steps = append(steps, "."+v.name)
		}
	}
	return steps
}

// prodKeyRead reads a value of t's kind by key: `c[k].f`, `m[k]`, or `c.get(k)?.f ?? d` (`find` on a
// table or keyed list); the first form fails when the key is absent.
func prodKeyRead(g *fgen, t ftype, depth int) *fnode {
	var cands []struct {
		c    fcoll
		step string
	}
	for _, c := range g.p.colls {
		for _, s := range g.p.valuesOf(c, t) {
			cands = append(cands, struct {
				c    fcoll
				step string
			}{c, s})
		}
	}
	if len(cands) == 0 || g.safe {
		return nil
	}
	pick := progen.Pick(g.r, cands)
	method := ""
	if g.r.OneIn(2) {
		method = progen.Pick(g.r, getMethods[pick.c.kind])
	}
	return g.readOf(pick.c, pick.step, method, t, depth)
}

// readOf reads c by key then step: `c[k].f`, or with a method `c.get(k)?.f ?? d`.
func (g *fgen) readOf(c fcoll, step, method string, t ftype, depth int) *fnode {
	k := g.key(c, depth)
	if method == "" {
		return g.node(t, readTags[c.kind], c.name+"[%s]"+step, k)
	}
	step = strings.Replace(step, ".", "?.", 1)
	d := g.expr(t, depth-1)
	n := g.node(t, readTags[c.kind]+method, "("+c.name+"."+method+"(%s)"+step+" ?? %s)", k, d)
	n.dflt = d
	return join(n, 1, narrow(t, d.decl)) // the default meets the destination as a branch does (TYPES.md §5.1)
}

// prodKeyHas tests a key: `c.hasKey(k)` on a table or keyed list, `m.contains(k)` or `k in m`.
func prodKeyHas(g *fgen, t ftype, depth int) *fnode {
	if len(g.p.colls) == 0 || g.safe {
		return nil
	}
	return g.hasOf(progen.Pick(g.r, g.p.colls), g.r.OneIn(2), depth)
}

// hasOf tests a key of c; a map's by `contains`, or by `in` when asked.
func (g *fgen) hasOf(c fcoll, in bool, depth int) *fnode {
	k := g.key(c, depth)
	switch {
	case c.kind != collMap:
		return g.node(boolType, tagHas+c.kind, c.name+".hasKey(%s)", k)
	case in && !branchy(k):
		return g.node(boolType, tagIn, "(%s in "+c.name+")", k)
	}
	return g.node(boolType, tagContains, c.name+".contains(%s)", k)
}

// perm is a random permutation of 0..n-1.
func (g *fgen) perm(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	shuffle(g, out)
	return out
}

// shuffle permutes xs in place (Fisher–Yates), from g's draws.
func shuffle[T any](g *fgen, xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := g.r.Intn(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// branchy tells an if or match expression, or a ?? whose default is one, which the translator
// refuses as the key of `k in m` though `m.contains(k)` takes it. K1: remove when IR-FUZZV04 lands.
func branchy(n *fnode) bool {
	switch {
	case n.tag == tagIfExpr || n.tag == tagMatchExpr || n.tag == tagMatchWildExpr:
		return true
	case n.dflt != nil:
		return branchy(n.dflt)
	}
	return false
}
