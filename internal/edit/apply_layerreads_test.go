package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// layerReadsSrc is a record whose defaults read maps' keys and applied records inside collections, and lets that give a value by
// a spread or a name; %[1]s is plan.
const layerReadsSrc = `package d

record Sub {
  f: Int = 0
  s: Int = f
  t: Int = s
}

record Arg(q: Sub) {
  n: Int = q.f
  m: Int = 1
}

record Of(r: ref kinds) {
  n: Int = r.f
  m: Int = 1
}

record Deep { p: Sub = { f: 1 } }

record Use {
  k: ref kinds
  c: Int = k.f
  b: Int = 0
}

record Nest {
  e: Sub = {}
  l: [Arg(e)] = [{}]
  n: Int = l[0].n
}

record Holds(q: Sub) { a: Arg(q) = {} }

record Kept(r: ref kinds) {
  e: Sub = { f: r.f }
  a: Arg(e) = {}
}

record Box {
  i: [Sub] = []
  x: Int = i.map(.f).sum()
}

record Plan {
  z: Int = 0
  e: Sub = { f: 1 }
  g: Deep = {}
  u: Use = { k: one }
  q: ref kinds = one
  m: {ref kinds: Int} = {}
  mk: Int = m.keys().map(.f).sum()
  d: {x in kinds: Of(x)} = { one: {} }
  dk: Int = d.keys().map(.f).sum()
  dn: Int = d.values().map(.n).sum()
  l: [Arg(e)] = [{}]
  ln: Int = l[0].n
  o: Arg(e)? = {}
  on: Int = o?.n ?? 0
  w: {String: [Arg(e)]} = { "a": [{}] }
  wn: Int = w["a"][0].n
  v: Of(q)? = {}
  vn: Int = v?.n ?? 0
  i: [Sub] = []
  h: {String: Sub} = {}
  y: Sub?
  ns: [Nest] = []
  a: Arg(e) = {}
  b: Holds(e) = {}
  c: {x in kinds: Kept(x)} = {}
  p: {x in kinds: Arg(e)} = { one: {} }
  pn: Int = p.values().map(.n).sum()
  x: Box = {}
}

const fixed = Sub { f: 3 }

fn made(n: Int) -> Sub { return { f: n } }

let kinds: table Sub = {
  one { f: 1 }
  two { f: 2 }
}

let name: Sub = { f: 3 }

let bare: Sub = {}

let wire: Sub = load("s.json")

record Row { e: Sub = {} }

let rows: table Row = {}

entry rows.r { e: load("s.json") }

let from: Plan = { e: { f: 3 }, g: {}, u: { k: one }, i: [{ f: 3 }], h: { "a": { f: 3 } }, y: { f: 3 }, ns: [{ e: { f: 3 } }], x: { i: [{ f: 3 }] } }

let less: Plan = { z: 2 }

let twin: Plan = { ...from }

let plan: Plan = %[1]s
`

// readsRuns is layerDefaultRuns over layerReadsSrc, dev active.
func readsRuns(t *testing.T, cases []layerDefaultCase) {
	t.Helper()
	for i := range cases {
		cases[i].text = layerReadsSrc
		if cases[i].dev != nil && cases[i].view.layers == nil {
			cases[i].view = inDev
		}
	}
	layerDefaultRuns(t, cases)
}

// DECISIONS 793, 795: a default reading the entries a map's keys name, one of which an active layer amends.
func TestLayerReadsMapKeys(t *testing.T) {
	t.Parallel()
	one, two := []string{"kinds one.f: 9"}, []string{"kinds two.f: 9"}
	readsRuns(t, []layerDefaultCase{
		{name: "a map", plan: "{ m: { one: 5 }, mk: 1 }", dev: one, ops: ops1(setAt("plan", src("{ m: { one: 6 }, mk: 1 }"))), want: "Plan = { m: { one: 6 }, mk: 1 }"},
		{name: "a dependent map", plan: "{ dk: 5 }", dev: one, ops: ops1(setAt("plan", src("{ z: 1, dk: 1 }"))), want: "Plan = { z: 1, dk: 1 }", undone: "Plan = { dk: 5 }"},
		{name: "a dependent map, undone", plan: "{ dk: 1 }", dev: one, ops: ops1(setAt("plan", src("{ z: 1 }"))), want: "Plan = { z: 1 }", undone: "Plan = { dk: 1 }"},
		{name: "another entry", plan: "{ m: { one: 5 }, mk: 1 }", dev: two, ops: ops1(setAt("plan", src("{ m: { one: 5, two: 6 }, mk: 3, dk: 1 }"))), want: "m: { one: 5, two: 6 }, mk: 3 }"},
		{name: "an entry no key names", plan: "{ z: 1 }", dev: two, ops: ops1(setAt("plan", src("{ m: { one: 6 }, mk: 1 }"))), want: "Plan = { m: { one: 6 } }"},
	})
}

// DECISIONS 793, 795, TYPES.md 11.1, 11.5: a default reading a field left out that holds a record applied to what an active layer
// changes, inside a list, an optional or a map, its argument a field, a ref or a dependent map's key.
func TestLayerReadsAppliedInside(t *testing.T) {
	t.Parallel()
	lines, one := []string{"plan e.f: 9"}, []string{"kinds one.f: 9"}
	set := func(field string) []edit.Operation { return ops1(setAt("plan", src("{ e: { f: 3 }, "+field+": 3 }"))) }
	readsRuns(t, []layerDefaultCase{
		{name: "a list", plan: "{ e: { f: 2 }, ln: 2 }", dev: lines, ops: set("ln"), want: "{ e: { f: 3 }, ln: 3 }"},
		{name: "a list, from JSON", plan: "{ e: { f: 2 }, ln: 2 }", dev: lines, ops: ops1(setAt("plan", edit.FromJSON(`{ "e": { "f": 3 }, "ln": 3 }`))), want: "{ e: { f: 3 }, ln: 3 }"},
		{name: "an optional", plan: "{ e: { f: 2 }, on: 2 }", dev: lines, ops: set("on"), want: "{ e: { f: 3 }, on: 3 }"},
		{name: "a map of lists", plan: "{ e: { f: 2 }, wn: 2 }", dev: lines, ops: set("wn"), want: "{ e: { f: 3 }, wn: 3 }"},
		{name: "a dependent map", plan: "{ dn: 5 }", dev: one, ops: ops1(setAt("plan", src("{ z: 1, dn: 1 }"))), want: "Plan = { z: 1, dn: 1 }", undone: "Plan = { dn: 5 }"},
		{name: "an optional of a ref", plan: "{ q: two, vn: 5 }", dev: one, ops: ops1(setAt("plan", src("{ z: 1, vn: 1 }"))), want: "Plan = { z: 1, vn: 1 }", undone: "Plan = { q: two, vn: 5 }"},
		{name: "an optional of a ref, undone", plan: "{ vn: 1 }", dev: one, ops: ops1(setAt("plan", src("{ z: 1 }"))), want: "Plan = { z: 1 }", undone: "Plan = { vn: 1 }"},
		{name: "a dependent map, its argument a field", plan: "{ e: { f: 2 }, pn: 2 }", dev: lines, ops: set("pn"), want: "{ e: { f: 3 }, pn: 3 }"},
		{name: "a list given", plan: "{ e: { f: 2 }, l: [{ m: 4 }], ln: 2 }", dev: lines, ops: ops1(setAt("plan", src("{ e: { f: 3 }, l: [{ m: 5 }], ln: 3 }"))), want: "l: [{ m: 5 }], ln: 3 }"},
		{name: "a field no default reads", plan: "{ e: { f: 2 } }", dev: []string{"plan e.t: 9"}, ops: set("ln"), want: "Plan = { e: { f: 3 } }"},
	})
}

// DECISIONS 793, TYPES.md 11.1, 11.5: an applied record set alone, whose argument an active layer changes, or the driver of its
// argument, has each field equal to its default written.
func TestLayerReadsOwnArgument(t *testing.T) {
	t.Parallel()
	e, one, three := []string{"plan e.f: 9"}, []string{"kinds one.f: 9"}, src("{ n: 1, m: 3 }")
	readsRuns(t, []layerDefaultCase{
		{name: "a field", plan: "{ a: { m: 2 } }", dev: e, ops: ops1(setAt("plan.a", three)), want: "a: { n: 1, m: 3 }", undone: "a: { m: 2 }"},
		{name: "a field, undone", plan: "{ a: { n: 5, m: 2 } }", dev: e, ops: ops1(setAt("plan.a", src("{ n: 1 }"))), want: "a: { n: 1 }", undone: "a: { n: 5, m: 2 }"},
		{name: "a field, no layer", plan: "{ a: { m: 2 } }", ops: ops1(setAt("plan.a", three)), want: "a: { m: 3 }", undone: "a: { m: 2 }"},
		{name: "a field, another field's line", plan: "{ a: { m: 2 } }", dev: []string{"plan e.t: 9"}, ops: ops1(setAt("plan.a", three)), want: "a: { m: 3 }", undone: "a: { m: 2 }"},
		{name: "an element", plan: "{ l: [{ m: 2 }] }", dev: e, ops: ops1(setAt("plan.l[0]", three)), want: "l: [{ n: 1, m: 3 }]", undone: "l: [{ m: 2 }]"},
		{name: "a list", plan: "{ l: [{ m: 2 }] }", dev: e, ops: ops1(setAt("plan.l", src("[{ n: 1, m: 3 }]"))), want: "l: [{ n: 1, m: 3 }]", undone: "l: [{ m: 2 }]"},
		{name: "a list in a map", plan: `{ w: { "a": [{ m: 2 }] } }`, dev: e, ops: ops1(setAt(`plan.w["a"][0]`, three)), want: `{ "a": [{ n: 1, m: 3 }] }`, undone: `{ "a": [{ m: 2 }] }`},
		{name: "an optional", plan: "{ o: { m: 2 } }", dev: e, ops: ops1(setAt("plan.o", three)), want: "o: { n: 1, m: 3 }", undone: "o: { m: 2 }"},
		{name: "an argument of an argument", plan: "{ b: { a: { m: 2 } } }", dev: e, ops: ops1(setAt("plan.b.a", three)), want: "b: { a: { n: 1, m: 3 } }", undone: "b: { a: { m: 2 } }"},
		{name: "an argument of an argument, another field's line", plan: "{ b: { a: { m: 2 } } }", dev: []string{"plan e.t: 9"}, ops: ops1(setAt("plan.b.a", three)), want: "b: { a: { m: 3 } }", undone: "b: { a: { m: 2 } }"},
		{name: "a ref", plan: "{ v: { m: 2 } }", dev: one, ops: ops1(setAt("plan.v", three)), want: "v: { n: 1, m: 3 }", undone: "v: { m: 2 }"},
		{name: "a dependent map's key", plan: "{ d: { one: { m: 2 } } }", dev: one, ops: ops1(setAt("plan.d[one]", three)), want: "d: { one: { n: 1, m: 3 } }", undone: "d: { one: { m: 2 } }"},
		{name: "a field a dependent map's key gives", plan: "{ c: { one: { a: { m: 2 } } } }", dev: one, ops: ops1(setAt("plan.c[one].a", three)), want: "{ one: { a: { n: 1, m: 3 } } }", undone: "{ one: { a: { m: 2 } } }"},
		{name: "in a layer under another", dev: []string{"plan a: { m: 2 }"}, top: e, view: undoView{layers: []string{"dev", "top"}, edit: "dev"}, ops: ops1(setAt("plan.a", src("{ n: 9, m: 3 }"))), file: "dev.layer.canon", want: "a: { n: 9, m: 3 }", undone: "a: { m: 2 }"},
		{name: "a spread of a let amended", plan: "{ ...from, a: { m: 2 } }", dev: []string{"from e.f: 9"}, ops: ops1(setAt("plan.a", src("{ n: 3, m: 3 }"))), want: "a: { n: 3, m: 3 }", undone: "a: { m: 2 }"},
		{name: "a name of a let amended", plan: "{ e: name, l: [{ m: 2 }] }", dev: []string{"name f: 9"}, ops: ops1(setAt("plan.l[0]", src("{ n: 3, m: 3 }"))), want: "l: [{ n: 3, m: 3 }]", undone: "l: [{ m: 2 }]"},
		{name: "a name of a let amended elsewhere", plan: "{ e: name, a: { m: 2 } }", dev: []string{"name t: 9"}, ops: ops1(setAt("plan.a", src("{ n: 3, m: 3 }"))), want: "a: { m: 3 }", undone: "a: { m: 2 }"},
		{name: "the ref's line", plan: "{ q: two, v: { m: 2 } }", dev: []string{"plan q: one"}, ops: ops1(setAt("plan.v", src("{ n: 2, m: 3 }"))), want: "v: { n: 2, m: 3 }", undone: "v: { m: 2 }"},
	})
}

// DECISIONS 793, 486, API.md E22: a record a spread or a name gave re-derives no default under a layer's line, so the Undo writes
// each field the line changes the default of, at every depth; with no layer active, or in a record of the let's own, none.
func TestLayerReadsCopies(t *testing.T) {
	t.Parallel()
	e, whole := []string{"plan e.f: 9"}, ops1(setAt("plan", src("{ z: 4 }")))
	set := ops1(setAt("plan.e", src("{ f: 4 }")))
	const given = "{ ...from }"
	readsRuns(t, []layerDefaultCase{
		{name: "a spread", plan: given, dev: e, ops: set, want: "e: { f: 4 }", undone: "e: { f: 3, s: 3 }"},
		{name: "a spread, set from JSON", plan: given, dev: e, ops: ops1(setAt("plan.e", edit.FromJSON(`{ "f": 4 }`))), want: "e: { f: 4 }", undone: "e: { f: 3, s: 3 }"},
		{name: "a spread, no layer", plan: given, ops: set, want: "e: { f: 4 }", undone: "e: { f: 3 }"},
		{name: "another field's line", plan: given, dev: []string{"plan e.t: 9"}, ops: set, want: "e: { f: 4 }", undone: "e: { f: 3 }"},
		{name: "the whole let", plan: given, dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a spread inside", plan: "{ e: { ...name } }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a name", plan: "{ e: name }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a name, no layer", plan: "{ e: name }", ops: whole, want: "z: 4", undone: "e: { f: 3 }"},
		{name: "a name of defaults", plan: "{ e: bare }", dev: e, ops: whole, want: "z: 4", undone: "e: { s: 0 }"},
		{name: "a field of a name", plan: "{ e: from.e }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a constant", plan: "{ e: fixed }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a name of a JSON file", plan: "{ e: wire }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3, s: 3 }"},
		{name: "a JSON file", plan: `{ e: load("s.json") }`, dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3 }"},
		{name: "an entry's JSON file", dev: []string{"rows r.e.f: 9"}, ops: ops1(resetAt("rows.r.e")), want: "entry rows.r {}", undone: "entry rows.r { e: { f: 3 } }"},
		{name: "a function's record", plan: "{ e: made(3) }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3 }"},
		{name: "its own record", plan: "{ e: { f: 3 } }", dev: e, ops: whole, want: "z: 4", undone: "e: { f: 3 }"},
		{name: "a record left out inside", plan: given, dev: []string{"plan g.p.f: 9"}, ops: ops1(setAt("plan.g", src("{ p: { f: 4 } }"))), want: "g: { p: { f: 4 } }", undone: "g: { p: { f: 1, s: 1 } }"},
		{name: "an element", plan: given, dev: []string{"plan i[0].f: 9"}, ops: ops1(setAt("plan.i", src("[{ f: 4 }]"))), want: "i: [{ f: 4 }]", undone: "i: [{ f: 3, s: 3 }]"},
		{name: "a map's value", plan: given, dev: []string{`plan h["a"].f: 9`}, ops: ops1(setAt("plan.h", src(`{ "a": { f: 4 } }`))), want: `h: { "a": { f: 4 } }`, undone: `h: { "a": { f: 3, s: 3 } }`},
		{name: "a map's value beside a new one", plan: given, dev: []string{`plan h["a"].f: 9`}, ops: ops1(addKeyAt("plan.h", edit.Key("b"), src("{ f: 4 }"))), want: `h: { "a": { f: 3, s: 3 }, "b": { f: 4 } }`},
		{name: "a new element in one", plan: given, dev: []string{"plan ns[0].e.f: 9"}, ops: ops1(edit.Operation{Kind: edit.OpInsert, Path: "plan.ns", Value: src("{ e: { f: 4 }, n: 4 }")}), want: "{ e: { f: 4 }, n: 4 } { e: { f: 3, s: 3 }"},
		{name: "a new element in one, from JSON", plan: given, dev: []string{"plan ns[0].e.f: 9"}, ops: ops1(edit.Operation{Kind: edit.OpInsert, Path: "plan.ns", Value: edit.FromJSON(`{ "e": { "f": 4 }, "n": 4 }`)}), want: "{ e: { f: 4 }, n: 4 } { e: { f: 3, s: 3 }"},
		{name: "an optional", plan: given, dev: []string{"plan y.f: 9"}, ops: ops1(setAt("plan.y", src("{ f: 4 }"))), want: "y: { f: 4 }", undone: "y: { f: 3, s: 3 }"},
		{name: "a default of the let it copies", plan: "{ ...less }", dev: e, ops: set, want: "e: { f: 4 }", undone: "e: { f: 1, s: 1 }"},
		{name: "a default reading a list of one", plan: given, dev: []string{"plan x.i[0].f: 9"}, ops: ops1(setAt("plan.x", src("{ i: [{ f: 4 }] }"))), want: "x: { i: [{ f: 4 }] }", undone: "x: { i: [{ f: 3, s: 3 }], x: 3 }"},
		{name: "another copy, no line in it", plan: given, dev: []string{"plan g.p.f: 9"}, ops: []edit.Operation{setAt("plan.g", src("{ p: { f: 4 } }")), setAt("twin.g", src("{ p: { f: 4 } }"))}, want: "twin: Plan = { ...from, g: { p: { f: 4 } } }", undone: "twin: Plan = { ...from, g: {} }"},
		{name: "a default another let's line changes", plan: given, dev: []string{"kinds one.f: 9"}, ops: ops1(setAt("plan.u", src("{ k: two }"))), want: "u: { k: two }", undone: "u: { k: one }"},
		{name: "a default another let's line changes, beside a line", plan: given, dev: []string{"plan u.b: 9", "kinds one.f: 9"}, ops: ops1(setAt("plan.u", src("{ k: two }"))), want: "u: { k: two }", undone: "u: { k: one }"},
	})
}
