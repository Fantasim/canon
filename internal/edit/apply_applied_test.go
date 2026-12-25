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

let from: Plan = { e: { f: 1 }, a: { n: 1, m: 2 }, i: { a: { n: 7, m: 2 } } }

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
		{name: "a default reading one", plan: "{ ...from, z: 0 }", op: setAt("plan", src("{ e: { f: 4 }, a: { m: 2 } }")), want: "{ ...from, z: 0, e: { f: 4 }, a: { m: 2 }, i: {}, h: 4 }", undone: "h: 1 }"},
	})
}
