package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// appliedSrc is a record holding records applied to its fields, in every place a value holds one; %[1]s is plan.
const appliedSrc = `package d

record Sub {
  f: Int = 0
  s: Int = f
}

record Arg(q: Sub) {
  n: Int = q.f
  m: Int = 1
}

record Of(r: ref kinds) {
  n: Int = r.f
  m: Int = 1
}

record Nest(q: Sub) {
  a: Arg(q) = {}
  b: Arg(q) = { m: 5 }
  m: Int = 1
}

record Plan {
  z: Int = 0
  e: Sub = { f: 1 }
  q: ref kinds = one
  a: Arg(e) = {}
  l: [Arg(e)] = []
  w: {String: Arg(e)} = {}
  o: Arg(e)?
  v: Of(q) = {}
  d: {x in kinds: Of(x)} = {}
  i: Nest(e) = {}
  h: Int = a.n
  t: Int = d.values().map(.n).sum()
}

let kinds: table Sub = {
  one { f: 1 }
  two { f: 2 }
}

const yes = true

type Fn(q: Sub) = Arg(q)

type Maps(on: Bool) = match on {
  false => {x in kinds: Of(x)}
  true => Int
}

record Chest(q: Sub) {
  l: [Arg(q)] = []
  c: Arg(q) = {}
}

type Chests(q: Sub) = Chest(q)

record Two(q: Sub, r: Sub) {
  n: Int = q.f + r.f
  m: Int = 1
}

record Pair(q: Sub) {
  e: Sub = { f: 1 }
  t: Two(q, e) = {}
}

record Mid(q: Sub) { p: Pair(q) = {} }

type Mids(q: Sub) = Mid(q)

record Fns {
  z: Int = 0
  e: Sub = { f: 1 }
  on: Bool = false
  f: Fn(e) = {}
  p: Maps(on)?
  c: Chests(e) = {}
  t: Mids(e) = {}
}

let mid: Fns = { t: { p: { t: { m: 2 } } } }

let given: Fns = { f: { m: 2 }, p: { one: { m: 2 } } }

let chest: Fns = { c: { l: [{ m: 2 }] } }

let inFn: Fns = { c: { l: [chest.c.l[0], { m: 5 }] } }

let inFnJs: Fns = load("infn.json")

record Deflt {
  e: Sub = { f: 1 }
  c: Chest(e) = { c: { n: 1 }, l: [{ m: 5 }] }
}

let none0: Deflt = {}

let deflt: Deflt = { ...none0, c: { c: {} } }

let fns: Fns = { f: given.f, p: given.p }

let fnjs: Fns = load("fn.json")

let part: Plan = { a: { m: 2 }, l: [{ m: 2 }], w: { "a": { m: 2 } }, d: { one: { m: 2 } } }

let from: Plan = { e: { f: 1 }, a: { n: 1, m: 2 }, i: { a: { n: 7, m: 2 } } }

let zero: Plan = { e: { s: 1 }, a: { m: 2 } }

let plan: Plan = %[1]s

let js: Plan = load("js.json")

record Hold(q: Sub) { u: Sub = { f: q.f } }

record Keep {
  e: Sub = { f: 1 }
  h: Hold(e) = {}
}

let kept: Keep = load("kept.json", partial: true)
`

// appliedCase is an op on plan's text, or on js.json's; want is a text of file (d.canon for none) after it, undone one of it
// after the Undo.
type appliedCase struct {
	name, plan, js     string
	op                 edit.Operation
	file, want, undone string
}

// appliedRuns applies each case's op with no layer and with one active that changes none of it, then its Undo and the Undo of
// that: every value comes back in the base and in the session (undoIn).
func appliedRuns(t *testing.T, cases []appliedCase) {
	t.Helper()
	for _, c := range cases {
		for _, view := range []undoView{inNone, inDev} {
			t.Run(strings.Join(append([]string{c.name}, view.layers...), ", "), func(t *testing.T) {
				t.Parallel()
				c.run(t, view)
			})
		}
	}
}

func (c appliedCase) run(t *testing.T, view undoView) {
	t.Helper()
	plan, js, name := "{}", "{}", "law/d/d.canon"
	if c.plan != "" {
		plan = c.plan
	}
	if c.js != "" {
		js = c.js
	}
	if c.file != "" {
		name = "law/d/" + c.file
	}
	fsys := mapFS{
		"law/project.canon":     file(projectCanon),
		"law/d/d.canon":         file(strings.ReplaceAll(appliedSrc, "%[1]s", plan)),
		"law/d/js.json":         file(js + "\n"),
		"law/d/a.json":          file("{ \"m\": 2 }\n"),
		"law/d/infn.json":       file("{ \"c\": { \"l\": [{ \"m\": 2 }, { \"m\": 5 }] } }\n"),
		"law/d/fn.json":         file("{ \"f\": { \"m\": 2 }, \"p\": { \"one\": { \"m\": 2 } } }\n"),
		"law/d/kept.json":       file("{ \"h\": { \"u\": { \"f\": 5, \"note\": true } } }\n"),
		"law/d/dev.layer.canon": file(layerFileOf("dev", []string{"plan z: 9", "js z: 9"})),
	}
	done, after, ok := applyIn(t, c.name, fsys, view, ops1(c.op))
	if !ok {
		return
	}
	holds := func(fsys mapFS, want string) {
		if text := inline(fileText(fsys, name)); !strings.Contains(text, inline(want)) {
			t.Errorf("TYPES.md 11.1, API.md E6: %s holds\n%s\nwant in it %s", name, text, want)
		}
	}
	holds(after, c.want)
	if _, back, ok := applyIn(t, c.name+", Undo", after, view, done.Undo); ok {
		holds(back, c.undone)
	}
	undoIn(t, undoSpec{name: c.name, fsys: fsys, view: view, ops: ops1(c.op), views: [][]string{nil, {"dev"}}})
}

// TYPES.md 11.1, API.md E6, E22, M1: a field given equal to the default it had is written where the same Set changes the argument
// its default reads, in the op and in its Undo, wherever the applied record lies.
func TestAppliedArgumentChanges(t *testing.T) {
	t.Parallel()
	both := src("{ e: { f: 2 }, a: { n: 1, m: 2 } }")
	appliedRuns(t, []appliedCase{
		{name: "a field", plan: "{ e: { f: 1 }, a: { m: 2 } }", op: setAt("plan", both), want: "{ e: { f: 2 }, a: { n: 1, m: 2 } }", undone: "a: { m: 2 } }"},
		{name: "a ref", plan: "{ q: two, v: { n: 1, m: 2 } }", op: setAt("plan", src("{ q: one, v: { m: 2 } }")), want: "Plan = { v: { m: 2 } }", undone: "{ q: two, v: { n: 1, m: 2 } }"},
		{name: "a list", plan: "{ e: { f: 1 }, l: [{ m: 2 }, {}] }", op: setAt("plan", src("{ e: { f: 2 }, l: [{ n: 1, m: 2 }, { n: 2 }] }")), want: "l: [{ n: 1, m: 2 }, {}] }", undone: "l: [{ m: 2 }, {}] }"},
		{name: "a map", plan: `{ e: { f: 1 }, w: { "a": { m: 2 } } }`, op: setAt("plan", src(`{ e: { f: 2 }, w: { "a": { n: 1, m: 2 } } }`)), want: `w: { "a": { n: 1, m: 2 } } }`, undone: `w: { "a": { m: 2 } } }`},
		{name: "an optional", plan: "{ e: { f: 1 }, o: { m: 2 } }", op: setAt("plan", src("{ e: { f: 2 }, o: { n: 1, m: 2 } }")), want: "o: { n: 1, m: 2 } }", undone: "o: { m: 2 } }"},
		{name: "an argument of an argument", plan: "{ e: { f: 1 }, i: { a: { m: 2 } } }", op: setAt("plan", src("{ e: { f: 2 }, i: { a: { n: 1, m: 2 } } }")), want: "i: { a: { n: 1, m: 2 } } }", undone: "i: { a: { m: 2 } } }"},
		{name: "one left out", plan: "{ e: { f: 1 }, i: { m: 2 } }", op: setAt("plan", src("{ e: { f: 2 }, i: { b: { n: 1, m: 5 }, m: 2 } }")), want: "i: { b: { n: 1, m: 5 }, m: 2 } }", undone: "i: { m: 2 } }"},
		{name: "a member", js: `{ "e": { "f": 1 }, "a": { "m": 2 } }`, op: setAt("js", both), file: "js.json", want: `"a": { "n": 1 "m": 2 }`, undone: `{ "a": { "m": 2 } }`},
	})
}

// TYPES.md 11.1, API.md E6, M1: the same where the argument leaves out the field the default reads, or where another argument of
// the record is a type function's, read from around the op; a name whose argument stays is kept there too.
func TestAppliedArgumentLeavesOut(t *testing.T) {
	t.Parallel()
	changes := func(name, field, was, given string) appliedCase {
		return appliedCase{name: name, plan: "{ e: { f: 1, s: 1 }, " + field + ": " + was + " }", op: setAt("plan", src("{ e: { s: 1 }, "+field+": "+given+" }")), want: "Plan = { e: { s: 1 }, " + field + ": " + given + " }", undone: field + ": " + was + " }"}
	}
	appliedRuns(t, []appliedCase{
		changes("a field", "a", "{ m: 2 }", "{ n: 1, m: 2 }"),
		changes("a list", "l", "[{ m: 2 }]", "[{ n: 1, m: 2 }]"),
		changes("a map", "w", `{ "a": { m: 2 } }`, `{ "a": { n: 1, m: 2 } }`),
		changes("inside another", "i", "{ a: { m: 2 } }", "{ a: { n: 1, m: 2 }, b: { n: 1, m: 5 } }"),
		{name: "a member", js: `{ "e": { "f": 1, "s": 1 }, "a": { "m": 2 } }`, op: setAt("js", src("{ e: { s: 1 }, a: { n: 1, m: 2 } }")), file: "js.json", want: `{ "e": { "s": 1 } "a": { "n": 1 "m": 2 } }`, undone: `"a": { "m": 2 } }`},
		{name: "beside a type function's", op: setAt("mid.t.p", src("{ e: { f: 2 }, t: { n: 2, m: 2 } }")), want: "mid: Fns = { t: { p: { e: { f: 2 }, t: { n: 2, m: 2 } } } }", undone: "mid: Fns = { t: { p: { t: { m: 2 } } } }"},
		{name: "a name, its argument kept", plan: "{ e: { s: 1 }, a: zero.a }", op: setAt("plan", src("{ z: 1, e: { s: 1 }, a: { n: 0, m: 2 } }")), want: "Plan = { z: 1, e: { s: 1 }, a: zero.a }", undone: "Plan = { e: { s: 1 }, a: "},
	})
}

// TYPES.md 11.1, API.md E6, M1, M8: a field given its default under the argument the op leaves is not written, and one written
// goes; one equal to an argument that stays changes nothing.
func TestAppliedDefaultLeftOut(t *testing.T) {
	t.Parallel()
	const five = "{ e: { f: 1 }, a: { n: 5, m: 2 } }"
	js := `{ "e": { "f": 1 }, "a": { "n": 5, "m": 2 } }`
	appliedRuns(t, []appliedCase{
		{name: "a new default", plan: "{ e: { f: 1 }, a: { m: 2 } }", op: setAt("plan", src("{ e: { f: 2 }, a: { n: 2, m: 2 } }")), want: "{ e: { f: 2 }, a: { m: 2 } }", undone: "a: { m: 2 } }"},
		{name: "one written", plan: five, op: setAt("plan.a", src("{ n: 1, m: 2 }")), want: "{ e: { f: 1 }, a: { m: 2 } }", undone: five},
		{name: "the argument stays", plan: "{ a: { m: 2 } }", op: setAt("plan", src("{ z: 1, a: { n: 1, m: 2 } }")), want: "{ z: 1, a: { m: 2 } }", undone: "{ a: { m: 2 } }"},
		{name: "a dependent map", plan: "{ d: { two: { m: 2 } } }", op: setAt("plan.d", src("{ two: { n: 2, m: 3 } }")), want: "d: { two: { m: 3 } }", undone: "d: { two: { m: 2 } }"},
		{name: "a member written", js: js, op: setAt("js.a", src("{ n: 1, m: 2 }")), file: "js.json", want: `"a": { "m": 2 }`, undone: `"a": { "n": 5 "m": 2 }`},
		{name: "a member of a dependent map", js: `{ "d": { "two": { "m": 2 } } }`, op: setAt("js.d", src("{ two: { n: 2, m: 3 } }")), file: "js.json", want: `"two": { "m": 3 }`, undone: `"two": { "m": 2 }`},
		{name: "a member beside a kept key", op: setAt("kept.h", src("{ u: { f: 1 } }")), file: "kept.json", want: `"u": { "f": 1 "note": true }`, undone: `"u": { "f": 5 "note": true }`},
		{name: "a member beside a kept key, alone", op: setAt("kept.h.u", src("{ f: 1 }")), file: "kept.json", want: `"u": { "f": 1 "note": true }`, undone: `"u": { "f": 5 "note": true }`},
	})
}

// TYPES.md 11.1, API.md E6, W9: a field an op leaves out of an applied record beside a spread is written with the default its own
// argument gives, and so is one whose default reads an applied record.
func TestAppliedDefaultBesideSpread(t *testing.T) {
	t.Parallel()
	appliedRuns(t, []appliedCase{
		{name: "a record's field", plan: "{ e: { f: 4 }, a: { ...from.a, m: 3 } }", op: setAt("plan.a", src("{ m: 3 }")), want: "a: { ...from.a, n: 4, m: 3 }", undone: "a: { ...from.a, n: 1, m: 3 }"},
		{name: "a field that is one", plan: "{ i: { ...from.i, m: 3 } }", op: setAt("plan.i", src("{ m: 3 }")), want: "i: { ...from.i, a: {}, m: 3 }", undone: "i: { ...from.i, a: { n: 7, m: 2 }, b: { m: 5 }, m: 3 }"},
		{name: "a default reading a dependent map", plan: "{ ...from, z: 1 }", op: setAt("plan", src("{ z: 1, d: { two: { m: 2 } } }")), want: "d: { two: { m: 2 } }, i: {}, t: 2 }", undone: "t: 0 }"},
		{name: "one inside another", plan: "{ ...from, e: { ...from.e, s: 3 }, i: { ...from.i, m: 3 } }", op: setAt("plan", src("{ e: { f: 4 }, i: { m: 3 } }")), want: "Plan = { ...from, e: { ...from.e, f: 4, s: 4 }, a: {}, i: { ...from.i, a: {}, b: { m: 5 }, m: 3 }, h: 4 }", undone: "a: { m: 2 }, i: { ...from.i, a: { n: 7, m: 2 }, b: { m: 5 }, m: 3 }, h: 1 }"},
		{name: "a default holding one", op: setAt("deflt", src("{ e: { f: 4 } }")), want: "deflt: Deflt = { ...none0, e: { f: 4 }, c: { l: [{ m: 5 }], c: { n: 1 } } }", undone: "deflt: Deflt = { ...none0, e: { f: 1 }, c: "},
		{name: "a default reading one", plan: "{ ...from, z: 0 }", op: setAt("plan", src("{ e: { f: 4 }, a: { m: 2 } }")), want: "{ ...from, z: 0, e: { f: 4 }, a: { m: 2 }, i: {}, h: 4 }", undone: "h: 1 }"},
	})
}

// API.md M1, M6, TYPES.md 11.1: an applied record given by a name, a constant expression, a comprehension or a load stays as
// written where the op repeats its value under the same argument, each default included.
func TestAppliedValueGivenStays(t *testing.T) {
	t.Parallel()
	const one = "{ n: 1, m: 2 }"
	stays := func(name, field, given, value string) appliedCase {
		return appliedCase{name: name, plan: "{ " + field + ": " + given + " }", op: setAt("plan", src("{ z: 1, "+field+": "+value+" }")), want: "Plan = { z: 1, " + field + ": " + given + " }", undone: "Plan = { " + field + ": "}
	}
	appliedRuns(t, []appliedCase{
		stays("a name", "a", "part.a", one),
		stays("a name, an optional", "o", "part.a", one),
		stays("a name of a list", "l", "part.l", "["+one+"]"),
		stays("a name of a map", "w", "part.w", `{ "a": `+one+" }"),
		stays("a name of a dependent map", "d", "part.d", "{ one: "+one+" }"),
		stays("an item", "l", "[part.a, { m: 5 }]", "["+one+", { m: 5 }]"),
		stays("a value of a map", "w", `{ "a": part.a }`, `{ "a": `+one+" }"),
		stays("a value of a dependent map", "d", "{ one: part.d[one] }", "{ one: "+one+" }"),
		stays("an if", "a", "if yes { part.a } else { { m: 7 } }", one),
		stays("a comprehension", "l", "[part.a for x in [1]]", "["+one+"]"),
		stays("a load", "a", `load("a.json")`, one),
		stays("inside another", "i", "{ a: part.a }", "{ a: "+one+" }"),
		{name: "a type function's", op: setAt("fns", src("{ z: 1, f: "+one+", p: { one: "+one+" } }")), want: "Fns = { z: 1, f: given.f, p: given.p }", undone: "Fns = { f: { m: 2 }, p: { one: { m: 2 } } }"},
		{name: "a type function's, a member", op: setAt("fnjs", src("{ z: 1, f: "+one+", p: { one: "+one+" } }")), file: "fn.json", want: `{ "z": 1, "f": { "m": 2 }, "p": { "one": { "m": 2 } } }`, undone: `{ "f": { "m": 2 }, "p": { "one": { "m": 2 } } }`},
	})
}

// API.md M1, M6, TYPES.md 11.2: the same inside a type function's record, whose argument no op in it changes.
func TestAppliedValueGivenStaysInTypeFunction(t *testing.T) {
	t.Parallel()
	const items = "[{ n: 1, m: 2 }, { m: 6 }]"
	for _, c := range []appliedCase{
		{name: "an item", op: setAt("inFn.c.l", src(items)), want: "inFn: Fns = { c: { l: [chest.c.l[0], { m: 6 }] } }", undone: "inFn: Fns = { c: { l: [{ m: 2 }, { m: 5 }] } }"},
		{name: "a member", op: setAt("inFnJs.c.l", src(items)), file: "infn.json", want: `"l": [ { "m": 2 }, { "m": 6 } ]`, undone: `"l": [ { "m": 2 }, { "m": 5 } ]`},
	} {
		c.run(t, inNone)
	}
}

// TYPES.md 11.1, API.md E6, M1: the same, but the op changes the argument: a name's value is of the old one, and a load's reads
// its defaults from the new one, so each is written as a literal of the op's value where a default no longer gives it.
func TestAppliedValueGivenArgumentChanges(t *testing.T) {
	t.Parallel()
	const one = "{ n: 1, m: 2 }"
	changes := func(name, field, given, value string) appliedCase {
		return appliedCase{name: name, plan: "{ " + field + ": " + given + " }", op: setAt("plan", src("{ e: { f: 2 }, "+field+": "+value+" }")), want: "Plan = { e: { f: 2 }, " + field + ": " + value + " }", undone: "Plan = { " + field + ": "}
	}
	appliedRuns(t, []appliedCase{
		changes("a name", "a", "part.a", one),
		changes("a name of a list", "l", "part.l", "["+one+"]"),
		changes("a name of a map", "w", "part.w", `{ "a": `+one+" }"),
		changes("an item", "l", "[part.a, { m: 5 }]", "["+one+", { n: 1, m: 5 }]"),
		changes("an if", "a", "if yes { part.a } else { { m: 7 } }", one),
		changes("a comprehension", "l", "[part.a for x in [1]]", "["+one+"]"),
		changes("a load", "a", `load("a.json")`, one),
		changes("inside another", "i", "{ a: part.a }", "{ a: "+one+", b: { n: 1, m: 5 } }"),
	})
}
