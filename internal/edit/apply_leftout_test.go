package edit_test

import (
	"strings"
	"testing"
)

// leftOutSrc is a record whose fields apply records and type functions to what a record it holds may leave out, to a ref and to
// an enum; part and s.json give one of each without its defaults, %[1]s is plan.
const leftOutSrc = `package d

enum Mode { low, mid, high }

record Kind {
  f: Int = 1
  up: ref kinds = one
}

record Head {
  b: Bool = false
  f: Int = 3
  c: Bool = b
  q: ref kinds = one
}

record Flag(p: Bool) {
  s: Bool = p
  f: Int = 0
}

record Pass(p: Bool) {
  b: Bool = p
  c: Bool = b
}

record Two(p: Bool, o: Bool) {
  s: Bool = p
  u: Bool = o
  f: Int = 0
}

record Of(p: Bool, r: ref kinds) {
  s: Bool = p
  n: Int = r.f
  f: Int = 0
}

record Kept(r: ref kinds) {
  n: Int = r.f
  f: Int = 0
}

record By(x: Mode) {
  n: Int = if x == mid { 1 } else { 2 }
  s: Bool = x == mid
  f: Int = 0
}

record Held(x: Mode) { y: By(x) = {} }

record Reads {
  r: ref kinds = one
  n: Int = r.f
  g: Kept(r.up) = {}
}

type AnyReads(x: Mode) = Reads

type Kinds(r: ref kinds) = Kept(r)

record Plan {
  z: Int = 0
  b: Bool = false
  h: Head = {}
  a: Flag(h.b) = {}
  ac: Flag(h.c) = {}
  ap: Pass(h.b) = {}
  t: Two(b, h.b) = {}
  tc: Two(b, h.c) = {}
  ta: Two(b, ap.c) = {}
  l: [Two(b, h.b)] = []
  w: {String: Two(b, h.b)} = {}
  o: Two(b, h.b)?
  v: Of(b, h.q) = {}
  vu: Of(b, h.q.up) = {}
  x: Mode = low
  y: By(x) = {}
  yh: Held(x) = {}
  r: AnyReads(x) = {}
  rn: Int = r.n
  e: Reads = {}
  k: ref kinds = one
  g: Kinds(k) = {}
  gl: [Kinds(k)] = []
}

const yes = true

let kinds: table Kind = {
  one {}
  two { f: 2 }
  three {}
}

let part: Plan = {
  t: { f: 3 }, tc: { f: 3 }, ta: { f: 3 }, l: [{ f: 3 }], w: { "a": { f: 3 } }, o: { f: 3 }, v: { f: 3 }, vu: { f: 3 }
}

let plan: Plan = %[1]s

let rows: table Plan = { r {} }

let js: Plan = load("js.json")
`

// leftOutRuns is layerDefaultRuns over leftOutSrc, dev active in a case giving its lines.
func leftOutRuns(t *testing.T, cases []layerDefaultCase) {
	t.Helper()
	for i := range cases {
		cases[i].text = leftOutSrc
		if cases[i].plan == "" {
			cases[i].plan = "{}"
		}
		if cases[i].js == "" {
			cases[i].js = "{}"
		}
		if cases[i].dev != nil && cases[i].view.layers == nil {
			cases[i].view = inDev
		}
	}
	layerDefaultRuns(t, cases)
}

// API.md M1, TYPES.md 11.1: an argument a field the op leaves out gives is that field's default, so a name, a load or an if
// whose applied record the op gives with its defaults written out is left as it is, with layers active and with none.
func TestAppliedArgumentLeftOutLeavesText(t *testing.T) {
	t.Parallel()
	const given, js = "{ s: false, u: false, f: 3 }", `{ "h": { "f": 5 }, "t": { "f": 3 } }`
	var cases []layerDefaultCase
	for _, dev := range [][]string{nil, {"kinds two.f: 9"}} {
		same := func(name, field, text, value string) {
			plan := "{ h: { f: 5 }, " + field + ": " + text + " }"
			ops := ops1(setAt("plan", src("{ h: { f: 5 }, "+field+": "+value+" }")))
			cases = append(cases, layerDefaultCase{name: name + ", " + strings.Join(dev, ""), plan: plan, dev: dev, ops: ops, want: "plan: Plan = " + plan})
		}
		same("a name", "t", "part.t", given)
		same("a load", "t", `load("s.json")`, given)
		same("an if", "t", "if yes { part.t } else { { f: 7 } }", given)
		same("a list", "l", "part.l", "["+given+"]")
		same("a map", "w", "part.w", `{ "a": `+given+" }")
		same("an optional", "o", "part.o", given)
		same("a default of a default", "tc", "part.tc", given)
		same("an applied record's", "ta", "part.ta", given)
		same("a ref", "v", "part.v", "{ s: false, n: 1, f: 3 }")
		same("a ref's ref", "vu", "part.vu", "{ s: false, n: 1, f: 3 }")
		cases = append(cases, layerDefaultCase{name: "a member, " + strings.Join(dev, ""), js: js, dev: dev, ops: ops1(setAt("js", src("{ h: { f: 5 }, t: "+given+" }"))), file: "js.json", want: js})
	}
	leftOutRuns(t, cases)
}

// API.md M1, TYPES.md 11.1: a field given is written where the default the argument's left-out field gives is another value.
func TestAppliedArgumentLeftOutWritten(t *testing.T) {
	t.Parallel()
	const held = "{ h: { b: true }, a: { f: 1 } }"
	const js = `{ "h": { "b": true }, "a": { "f": 1 } }`
	leftOutRuns(t, []layerDefaultCase{
		{name: "a field", plan: held, ops: ops1(setAt("plan", src("{ h: {}, a: { s: true, f: 1 } }"))), want: "Plan = { a: { s: true, f: 1 } }", undone: "Plan = " + held},
		{name: "a default of a default", plan: "{ h: { b: true }, ac: { f: 1 } }", ops: ops1(setAt("plan", src("{ h: {}, ac: { s: true, f: 1 } }"))), want: "Plan = { ac: { s: true, f: 1 } }", undone: "Plan = { h: { b: true }, ac: { f: 1 } }"},
		{name: "a field, a layer", plan: held, dev: []string{"kinds two.f: 9"}, ops: ops1(setAt("plan", src("{ h: {}, a: { s: true, f: 1 } }"))), want: "Plan = { a: { s: true, f: 1 } }", undone: "Plan = " + held},
		{name: "a member", js: js, ops: ops1(setAt("js", src("{ h: {}, a: { s: true, f: 1 } }"))), file: "js.json", want: `{ "a": { "s": true "f": 1 } }`, undone: js},
	})
}

// API.md M1, TYPES.md 11.1: an applied record given to a parameter keeps its own arguments, which the fields of the record it
// is given to do not name: a field that default does not give is written.
func TestAppliedArgumentOfParameterLeftOut(t *testing.T) {
	t.Parallel()
	const text = `package d

record Flag(p: Bool) {
  s: Bool = p
  f: Int = 0
}

record Thru(p: Bool, q: Flag(p)) {
  z: Int = 0
  y: Bool = false
  g: Flag(q.s) = {}
}

record Plan {
  z: Int = 0
  b: Bool = true
  a: Flag(b) = {}
  x: Thru(b, a) = {}
  l: [Thru(b, a)] = []
}

let plan: Plan = %[1]s
`
	kept := func(name, held, given string) layerDefaultCase {
		return layerDefaultCase{name: name, text: text, plan: held, ops: ops1(setAt("plan", src(given))), want: "Plan = " + given, undone: "Plan = " + held}
	}
	layerDefaultRuns(t, []layerDefaultCase{
		kept("a field", "{ a: { f: 1 }, x: { g: { f: 1 } } }", "{ a: { f: 1 }, x: { g: { s: false, f: 4 } } }"),
		kept("an argument changed", "{ b: false, a: { f: 1 }, x: { g: { f: 1 } } }", "{ a: { f: 1 }, x: { g: { s: false, f: 1 } } }"),
		kept("a list", "{ b: false, a: { f: 1 }, l: [{ g: { f: 1 } }] }", "{ a: { f: 1 }, l: [{ g: { s: false, f: 1 } }] }"),
	})
}

// API.md M1, TYPES.md 11.1: an argument whose default computes nothing is unknown, and the fields it feeds are written as given.
func TestAppliedArgumentDefaultFails(t *testing.T) {
	t.Parallel()
	const text = `package d

record Flag(p: Bool) {
  s: Bool = p
  f: Int = 0
}

record Plan {
  z: Int = 1
  b: Bool = 1 / z == 1
  a: Flag(b) = {}
  l: [Flag(a.s)] = []
}

let plan: Plan = %[1]s
`
	const given = "{ z: 0, a: { f: 2 }, l: [{ s: true, f: 4 }] }"
	c := layerDefaultCase{text: text, plan: "{ a: { f: 2 }, l: [{ f: 1 }] }"}
	if _, after, ok := applyIn(t, "a division by zero", c.fs(), inNone, ops1(setAt("plan", src(given)))); ok {
		c.holds(t, after, "Plan = "+given)
	}
}

// DECISIONS 793, TYPES.md 11.1: a field whose default reads, through a ref the op leaves out, an entry an active layer changes is
// written, in the op and its Undos; one whose entry the layer leaves alone is not.
func TestLayerReadsArgumentLeftOut(t *testing.T) {
	t.Parallel()
	const held, js = "{ h: { f: 5 }, v: { f: 3 }, vu: { f: 3 } }", `{ "h": { "f": 5 }, "v": { "f": 3 }, "vu": { "f": 3 } }`
	both := src("{ h: { f: 5 }, v: { n: 1, f: 4 }, vu: { n: 1, f: 4 } }")
	leftOutRuns(t, []layerDefaultCase{
		{name: "an entry's field", plan: held, dev: []string{"kinds one.f: 9"}, ops: ops1(setAt("plan", both)), want: "v: { n: 1, f: 4 } vu: { n: 1, f: 4 }", undone: "Plan = " + held},
		{name: "an entry's ref", plan: held, dev: []string{"kinds one.up: two"}, ops: ops1(setAt("plan", both)), want: "v: { f: 4 } vu: { n: 1, f: 4 }", undone: "Plan = " + held},
		{name: "a member", js: js, dev: []string{"kinds one.up: two"}, ops: ops1(setAt("js", both)), file: "js.json", want: `"v": { "f": 4 } "vu": { "n": 1 "f": 4 }`, undone: js},
		{name: "another entry", plan: held, dev: []string{"kinds two.f: 9"}, ops: ops1(setAt("plan", both)), want: "v: { f: 4 } vu: { f: 4 }", undone: "Plan = " + held},
	})
}

// API.md E6, DECISIONS 793: a Set of an applied record to the default it has leaves the text where the layers that change its
// argument leave that default the same, and writes the field they change.
func TestLayerSetsArgumentDefault(t *testing.T) {
	t.Parallel()
	high, given := []string{"plan x: high"}, src("{ s: false, f: 0 }")
	up, below := []string{"kinds one.up: two"}, undoView{layers: []string{"dev", "top"}, edit: "dev"}
	leftOutRuns(t, []layerDefaultCase{
		{name: "an enum", dev: high, ops: ops1(setAt("plan.y", given)), want: "plan: Plan = {}"},
		{name: "every field", dev: high, ops: ops1(setAt("plan.y", src("{ n: 2, s: false, f: 0 }"))), want: "plan: Plan = {}"},
		{name: "a record holding one", dev: high, ops: ops1(setAt("plan.yh", src("{ y: { s: false } }"))), want: "plan: Plan = {}"},
		{name: "an entry", dev: []string{"rows r.x: high"}, ops: ops1(setAt("rows.r.y", given)), want: "rows: table Plan = { r {} }"},
		{name: "a member", dev: []string{"js x: high"}, ops: ops1(setAt("js.y", given)), file: "js.json", want: "{}"},
		{name: "a ref", dev: []string{"kinds one.up: three"}, ops: ops1(setAt("plan.vu", src("{ n: 1, f: 0 }"))), want: "plan: Plan = {}"},
		{name: "in a layer below another", dev: []string{"plan e: { g: { f: 3 } }"}, top: []string{"plan e.r: two"}, view: below, ops: ops1(setAt("plan.e.g", src("{ n: 1, f: 0 }"))), file: "dev.layer.canon", want: "e: { g: { n: 1 } }"},
		{name: "a ref to another value", dev: up, ops: ops1(setAt("plan.vu", src("{ n: 1, f: 0 }"))), want: "Plan = { vu: { n: 1 } }", undone: "Plan = {}"},
	})
}

// DECISIONS 793, TYPES.md 11.2: a default reading a record a type function gives is written where a layer changes what that reads.
func TestLayerReadsTypeFunctionRecord(t *testing.T) {
	t.Parallel()
	op := ops1(setAt("plan", src("{ z: 1, rn: 1 }")))
	leftOutRuns(t, []layerDefaultCase{
		{name: "its line", plan: "{ rn: 5 }", dev: []string{"kinds one.f: 9"}, ops: op, want: "Plan = { z: 1, rn: 1 }", undone: "Plan = { rn: 5 }"},
		{name: "another line", plan: "{ rn: 5 }", dev: []string{"kinds two.f: 9"}, ops: op, want: "Plan = { z: 1 }", undone: "Plan = { rn: 5 }"},
	})
}

// API.md M1, TYPES.md 11.2: a field an applied record of a type function keeps is written where the op changes the function's
// argument, alone, in a list and inside a record.
func TestAppliedArgumentOfTypeFunctionChanges(t *testing.T) {
	t.Parallel()
	kept := func(name, held, given string) layerDefaultCase {
		return layerDefaultCase{name: name, plan: held, ops: ops1(setAt("plan", src(given))), want: "Plan = " + given, undone: "Plan = " + held}
	}
	leftOutRuns(t, []layerDefaultCase{
		kept("a field", "{ g: { f: 1 } }", "{ k: two, g: { n: 1, f: 1 } }"),
		kept("a list", "{ gl: [{ f: 1 }] }", "{ k: two, gl: [{ n: 1, f: 1 }] }"),
	})
}
