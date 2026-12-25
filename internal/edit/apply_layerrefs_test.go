package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// layerRefsSrc is a record whose fields apply records to what a ref reaches, alone, in a list and in dependent maps, and maps of
// those; %[1]s is plan, and rows' entry.
const layerRefsSrc = `package d

record Sub {
  f: Int = 0
  s: Int = f
}

record Kind {
  e: Sub = { f: 1 }
  on: Bool = false
  up: ref tops = gem
  f: Int = 1
}

record Arg(q: Sub) {
  n: Int = q.f
  m: Int = 1
}

record Flag(on: Bool) {
  n: Bool = on
  m: Int = 1
}

record Of(r: ref tops) {
  n: Int = r.f
  m: Int = 1
}

record Out(q: Sub, on: Bool, r: ref tops) {
  a: Arg(q) = {}
  b: Flag(on) = {}
  c: Of(r) = {}
  l: [Arg(q)] = []
}

record Own(k: ref kinds) {
  n: Int = k.f
  m: Bool = false
  h: Int = n
}

record Chest(k: ref kinds) {
  a: Own(k) = {}
  l: [Own(k)] = []
}

type Chests(k: ref kinds) = Chest(k)

type Owns(on: Bool) = match on {
  false => {x in kinds: Own(x)}
  true => Int
}

record Plan {
  z: Int = 0
  k: ref kinds = one
  o: Out(k.e, k.on, k.up) = {}
  i: [Out(k.e, k.on, k.up)] = []
  d: {x in kinds: Out(x.e, x.on, x.up)} = {}
  w: {x in kinds: Own(x)} = {}
  ws: [{x in kinds: Own(x)}] = []
  wm: {String: {x in kinds: Own(x)}} = {}
  wo: {x in kinds: Own(x)}?
  on: Bool = false
  wf: Owns(on)?
  wl: [Owns(on)] = []
  c: Chests(k) = {}
}

let tops: table Sub = {
  gem { f: 1 }
  jade { f: 2 }
}

let kinds: table Kind = {
  one {}
  two { e: { f: 2 }, f: 2 }
}

let plan: Plan = %[1]s

let rows: table Plan = {
  r %[1]s
}

let own: {x in kinds: Own(x)} = { one: { m: true, h: 1 } }

let js: Plan = load("js.json")
`

// refsRuns is layerDefaultRuns over layerRefsSrc, dev active.
func refsRuns(t *testing.T, cases []layerDefaultCase) {
	t.Helper()
	for i := range cases {
		cases[i].text = layerRefsSrc
		if cases[i].js == "" {
			cases[i].js = "{}"
		}
		if cases[i].dev != nil {
			cases[i].view = inDev
		}
	}
	layerDefaultRuns(t, cases)
}

// DECISIONS 793, TYPES.md 11.1, API.md E22: an argument read through a ref is the entry's as an active layer leaves it, for an
// applied record inside another, wherever that one lies, in the op and in its Undo.
func TestLayerReadsArgumentThroughRef(t *testing.T) {
	t.Parallel()
	const held = "{ o: { a: { m: 2 } } }"
	sub, two, three := []string{"kinds one.e.f: 9"}, src("{ m: 3 }"), src("{ n: 1, m: 3 }")
	insert := func(path string, v edit.Source) []edit.Operation {
		return ops1(edit.Operation{Kind: edit.OpInsert, Path: path, Index: 1, Value: v})
	}
	refsRuns(t, []layerDefaultCase{
		{name: "a field", plan: held, dev: sub, ops: ops1(setAt("plan.o.a", three)), want: "Plan = { o: { a: { n: 1, m: 3 } } }", undone: "Plan = " + held},
		{name: "a field, undone", plan: "{ o: { a: { n: 1, m: 2 } } }", dev: sub, ops: ops1(setAt("plan.o.a", two)), want: "Plan = { o: { a: { m: 3 } } }", undone: "Plan = { o: { a: { n: 1, m: 2 } } }"},
		{name: "its record", plan: held, dev: sub, ops: ops1(setAt("plan.o", src("{ a: { n: 1, m: 3 } }"))), want: "Plan = { o: { a: { n: 1, m: 3 } } }", undone: "Plan = " + held},
		{name: "another field's line", plan: held, dev: []string{"kinds one.e.s: 9"}, ops: ops1(setAt("plan.o.a", three)), want: "Plan = { o: { a: { m: 3 } } }", undone: "Plan = " + held},
		{name: "another entry's line", plan: held, dev: []string{"kinds two.e.f: 9"}, ops: ops1(setAt("plan.o.a", three)), want: "Plan = { o: { a: { m: 3 } } }", undone: "Plan = " + held},
		{name: "a Bool", plan: "{ o: { b: { m: 2 } } }", dev: []string{"kinds one.on: true"}, ops: ops1(setAt("plan.o.b", src("{ n: false, m: 3 }"))), want: "Plan = { o: { b: { n: false, m: 3 } } }", undone: "Plan = { o: { b: { m: 2 } } }"},
		{name: "a ref", plan: "{ o: { c: { m: 2 } } }", dev: []string{"kinds one.up: jade"}, ops: ops1(setAt("plan.o.c", three)), want: "Plan = { o: { c: { n: 1, m: 3 } } }", undone: "Plan = { o: { c: { m: 2 } } }"},
		{name: "a list item", plan: "{ i: [{ a: { m: 2 } }] }", dev: sub, ops: ops1(setAt("plan.i[0].a", three)), want: "Plan = { i: [{ a: { n: 1, m: 3 } }] }", undone: "Plan = { i: [{ a: { m: 2 } }] }"},
		{name: "an item beside one", plan: "{ i: [{ a: { m: 2 } }] }", dev: sub, ops: insert("plan.i", src("{ a: { n: 1, m: 3 } }")), want: "{ a: { m: 2 } }, { a: { n: 1, m: 3 } }"},
		{name: "an item of its list", plan: "{ o: { l: [{ m: 2 }] } }", dev: sub, ops: insert("plan.o.l", three), want: "{ m: 2 }, { n: 1, m: 3 }"},
		{name: "a dependent map", plan: "{ d: { one: { a: { m: 2 } } } }", dev: sub, ops: ops1(setAt("plan.d[one].a", three)), want: "Plan = { d: { one: { a: { n: 1, m: 3 } } } }", undone: "Plan = { d: { one: { a: { m: 2 } } } }"},
		{name: "a dependent map's new entry", plan: "{ d: { one: { a: { m: 2 } } } }", dev: []string{"kinds two.e.f: 9"}, ops: ops1(addKeyAt("plan.d", edit.Key("two"), src("{ a: { n: 2, m: 3 } }"))), want: "two: { a: { n: 2, m: 3 } }"},
		{name: "an argument a type function leaves unknown", plan: "{ c: { a: { m: true } } }", dev: []string{"kinds one.f: 9"}, ops: ops1(setAt("plan.c.a", src("{ h: 1 }"))), want: "Plan = { c: { a: { h: 1 } } }", undone: "Plan = { c: { a: { m: true } } }"},
		{name: "an item of one", plan: "{ c: { l: [{ m: true, h: 1 }] } }", dev: []string{"kinds one.f: 9"}, ops: ops1(setAt("plan.c.l[0]", src("{ n: 1 }"))), want: "Plan = { c: { l: [{ n: 1 }] } }", undone: "Plan = { c: { l: [{ m: true, h: 1 }] } }"},
		{name: "a table entry", plan: held, dev: sub, ops: ops1(setAt("rows.r.o.a", three)), want: "r { o: { a: { n: 1, m: 3 } } }", undone: "r " + held},
		{name: "a JSON file", js: `{ "o": { "a": { "m": 2 } } }`, dev: sub, ops: ops1(setAt("js.o.a", three)), file: "js.json", want: `"a": { "n": 1, "m": 3 }`, undone: `"a": { "m": 2 }`},
		{name: "no layer", plan: held, ops: ops1(setAt("plan.o.a", three)), want: "Plan = { o: { a: { m: 3 } } }", undone: "Plan = " + held},
	})
}

// DECISIONS 793, TYPES.md 11.5, API.md E22, E23: a value that is a dependent map, or holds some, is read with its declared type: a
// field equal to the default a layer changes the source of is written, in the op, its Undo and the Undo of that.
func TestLayerReadsDependentMapWhole(t *testing.T) {
	t.Parallel()
	const m, new = "{ one: { m: true, h: 1 } }", "{ one: { h: 1 } }"
	line, noh := []string{"kinds one.f: 7"}, "{ one: { m: true } }"
	remove := func(path string) []edit.Operation { return ops1(edit.Operation{Kind: edit.OpRemove, Path: path}) }
	refsRuns(t, []layerDefaultCase{
		{name: "a field reset", plan: "{ w: " + m + " }", dev: line, ops: ops1(resetAt("plan.w")), want: "Plan = {}", undone: "Plan = { w: " + m + " }"},
		{name: "a field set", plan: "{ w: " + noh + " }", dev: line, ops: ops1(setAt("plan.w", src("{ one: { m: false, h: 1 } }"))), want: "Plan = { w: " + new + " }", undone: "Plan = { w: " + noh + " }"},
		{name: "an entry reset", plan: "{ w: " + m + " }", dev: line, ops: ops1(resetAt("rows.r.w")), want: "r {}", undone: "r { w: " + m + " }"},
		{name: "a list's item removed", plan: "{ ws: [" + m + ", {}] }", dev: line, ops: remove("plan.ws[0]"), want: "Plan = { ws: [{}] }", undone: "Plan = { ws: [ " + m + ", {} ] }"},
		{name: "a list set", plan: "{ ws: [" + m + ", {}] }", dev: line, ops: ops1(setAt("plan.ws", src("[]"))), want: "Plan = {}", undone: "Plan = { ws: [ " + m + ", {} ] }"},
		{name: "a list's new item", plan: "{ ws: [" + m + "] }", dev: line, ops: ops1(edit.Operation{Kind: edit.OpInsert, Path: "plan.ws", Value: src(new)}), want: "Plan = { ws: [ " + new + ", " + m + " ] }"},
		{name: "a map's value removed", plan: `{ wm: { "a": ` + m + " } }", dev: line, ops: remove(`plan.wm["a"]`), want: "Plan = { wm: {} }", undone: `Plan = { wm: { "a": ` + m + " } }"},
		{name: "a map's value set", plan: `{ wm: { "a": ` + m + " } }", dev: line, ops: ops1(setAt(`plan.wm["a"]`, src("{ one: { m: false, h: 1 } }"))), want: `Plan = { wm: { "a": ` + new + " } }", undone: `Plan = { wm: { "a": ` + m + " } }"},
		{name: "a map's new value", dev: line, plan: "{ wm: {} }", ops: ops1(addKeyAt("plan.wm", edit.Key("a"), src(new))), want: `Plan = { wm: { "a": ` + new + " } }"},
		{name: "an optional", plan: "{ wo: " + m + " }", dev: line, ops: ops1(setAt("plan.wo", edit.None{})), want: "Plan = {}", undone: "Plan = { wo: " + m + " }"},
		{name: "a root", dev: line, ops: ops1(setAt("own", src("{}"))), want: "Own(x)} = {}", undone: "Own(x)} = " + m},
		{name: "a type function's", plan: "{ wf: " + m + " }", dev: line, ops: ops1(resetAt("plan.wf")), want: "Plan = {}", undone: "Plan = { wf: " + m + " }"},
		{name: "an item of a type function's", plan: "{ wl: [" + m + ", {}] }", dev: line, ops: remove("plan.wl[0]"), want: "Plan = { wl: [{}] }", undone: "Plan = { wl: [ " + m + ", {} ] }"},
		{name: "a member", js: `{ "w": { "one": { "m": true, "h": 1 } } }`, dev: line, ops: ops1(resetAt("js.w")), file: "js.json", want: "{}", undone: `"one": { "m": true, "h": 1 }`},
		{name: "another entry's line", plan: "{ w: " + m + " }", dev: []string{"kinds two.f: 7"}, ops: ops1(resetAt("plan.w")), want: "Plan = {}", undone: "Plan = { w: " + noh + " }"},
		{name: "no layer", plan: "{ w: " + m + " }", ops: ops1(resetAt("plan.w")), want: "Plan = {}", undone: "Plan = { w: " + noh + " }"},
	})
}
