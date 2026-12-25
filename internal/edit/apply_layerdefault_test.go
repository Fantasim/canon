package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// layerDefaultSrc is a record whose defaults read its fields, held by every place an op writes: a field,
// a list, a keyed list, a map, a table, a table of entry files and one a JSON file states; %[1]s is plan.
const layerDefaultSrc = `package d

record Sub {
  f: Int = 0
  s: Int = f
  t: Int = s
  n: Int = 1
}

record Deep {
  p: Sub = { f: 1 }
  u: Int = p.t
  v: Int = p.n
}

record Arg(q: Sub, on: Bool) {
  x: Int = q.f
  y: Bool = on
  n: Int = 1
}

record Row {
  id: String
  f: Int = 0
  s: Int = f
}

record Top { n: Int = 2 }

record Kind {
  n: Int = 3
  o: Int = 4
  up: ref tops = gem
  sub: Sub = { f: 1 }
}

record Use {
  k: ref kinds
  c: Int = k.n
  d: Int = 1
}

record Bag {
  us: [Use] = []
  c: Int = us.map(.k.n).sum()
  e: Int = us.map(.k.up.n).sum()
  d: Int = 0
}

record Hold {
  k: ref kinds
  on: Bool = false
  a: Arg(k.sub, on) = {}
}

record Wrap(q: Sub, on: Bool) {
  a: Arg(q, on) = {}
  n: Int = 1
}

record Nest {
  e: Sub = { f: 1 }
  on: Bool = false
  a: Arg(e, on) = {}
  w: Wrap(e, on) = {}
  la: [Arg(e, on)] = []
  sum: Int = la.map(.x).sum()
}

const last = "b"

record Plan {
  z: Int = 0
  b: Int = 0
  e: Sub = { f: 1 }
  g: Deep = {}
  on: Bool = false
  a: Arg(e, on) = {}
  l: [Sub] = []
  r: [Row] keyed by id = []
  m: {String: Sub} = {}
  w: [Use] = []
  h: {String: Use} = {}
  i: Nest = {}
  j: Bag = {}
  o: [Hold] = []
  q: {k in kinds: Arg(k.sub, on)} = { sword: {} }
  s: [{k in kinds: Arg(k.sub, on)}] = [{ sword: {} }]
}

let tops: table Top = { gem {} }

let kinds: table Kind = {
  sword {}
  bow {}
}

let plan: Plan = %[1]s

let copy: Plan = { ...plan, b: 2 }

let deep: Sub = { ...plan.e }

let parts: table Sub = {
  x { f: 3, s: 3 }
  y { f: 3 }
}

let packs: table Use = { p { k: bow } }

@files("uses/{id}.canon")
let uses: table Use = {}

let js: Plan = load("js.json")
`

// layerDefaultCase is ops on plan's text in view, dev holding the lines dev and top the lines top, each `root path: value`;
// want is a text of file (d.canon for none) after it, undone one of it after the Undo; text is the source, layerDefaultSrc for none, js js.json.
type layerDefaultCase struct {
	name, plan string
	dev, top   []string
	view       undoView
	ops        []edit.Operation
	file, want string
	undone     string
	text, js   string
}

// layerFileOf is a layer file of package d holding lines.
func layerFileOf(layer string, lines []string) string {
	var b strings.Builder
	b.WriteString("package d\nlayer " + layer + "\n")
	for _, l := range lines {
		root, rest, _ := strings.Cut(l, " ")
		b.WriteString("\namend " + root + " { " + rest + " }\n")
	}
	return b.String()
}

// layerDefaultFS is the project of c.
func (c layerDefaultCase) fs() mapFS {
	plan, text := c.plan, c.text
	if plan == "" {
		plan = "{ e: { f: 3, s: 3 } }"
	}
	if text == "" {
		text = layerDefaultSrc
	}
	js := "{\n  \"e\": { \"f\": 3, \"s\": 3 },\n  \"l\": [{ \"f\": 1 }]\n}"
	if c.js != "" {
		js = c.js
	}
	return mapFS{
		"law/project.canon":     file(projectCanon),
		"law/d/d.canon":         file(strings.ReplaceAll(text, "%[1]s", plan)),
		"law/d/s.json":          file("{ \"f\": 3 }\n"),
		"law/d/js.json":         file(js + "\n"),
		"law/d/dev.layer.canon": file(layerFileOf("dev", c.dev)),
		"law/d/top.layer.canon": file(layerFileOf("top", c.top)),
	}
}

// inline is text on one line without its commas, which its layout leaves out at a line's end.
func inline(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, ",", " ")), " ")
}

// layerDefaultRuns applies each case's ops, want then in its file, and undoes them twice: every value comes back with the
// view's layers active and with none (undoIn).
func layerDefaultRuns(t *testing.T, cases []layerDefaultCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fsys := c.fs()
			plan, after, ok := applyIn(t, c.name, fsys, c.view, c.ops)
			if !ok {
				return
			}
			c.holds(t, after, c.want)
			if c.undone != "" {
				if _, back, ok := applyIn(t, c.name+", Undo", after, c.view, plan.Undo); ok {
					c.holds(t, back, c.undone)
				}
			}
			undoIn(t, undoSpec{name: c.name, fsys: fsys, view: c.view, ops: c.ops, views: [][]string{c.view.layers, nil}})
		})
	}
}

// holds reports c's file of fsys without the text want.
func (c layerDefaultCase) holds(t *testing.T, fsys mapFS, want string) {
	t.Helper()
	name := "d.canon"
	if c.file != "" {
		name = c.file
	}
	if text := inline(fileText(fsys, "law/d/"+name)); !strings.Contains(text, inline(want)) {
		t.Errorf("DECISIONS 793: %s holds\n%s\nwant in it %s", name, text, want)
	}
}

// inDev is a base edit with dev active, and one with none.
var inDev, inNone = undoView{layers: []string{"dev"}}, undoView{}

// src is a Canon text as an op's value.
func src(text string) edit.Source { return edit.Source(text) }

func ops1(ops ...edit.Operation) []edit.Operation { return ops }

// DECISIONS 793, API.md E6, E22: a field an op writes equal to its default stays written where a line of an active layer gives a
// field its default reads, wherever the record holding it lies in the value.
func TestLayerDefaultWritten(t *testing.T) {
	t.Parallel()
	lines := []string{"plan e.f: 9"}
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "a field kept", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4, n: 2 }"))), want: "e: { f: 4, s: 4, n: 2 }"},
		{name: "a field changed around it", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, n: 2 }"))), want: "e: { f: 4, n: 2 }"},
		{name: "a field the literal lacks", plan: "{ e: { f: 3 } }", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 3, s: 3 }"))), want: "plan: Plan = { e: { f: 3, s: 3 } }"},
		{name: "a new literal", plan: "{}", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4 }"))), want: "e: { f: 4, s: 4 }"},
		{name: "the whole let", dev: lines, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, e: { f: 4, s: 4 } }"))), want: "{ z: 1, e: { f: 4, s: 4 } }"},
		{name: "the whole let, no s", dev: lines, view: inDev, ops: ops1(setAt("plan", src("{ e: { f: 3, n: 2 } }"))), want: "{ e: { f: 3, n: 2 } }"},
		{name: "the field alone", plan: "{ e: { f: 3, s: 8 } }", dev: lines, view: inDev, ops: ops1(setAt("plan.e.s", edit.Int(3))), want: "e: { f: 3, s: 3 }"},
		{name: "a second op beside it", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, n: 2 }")), setAt("plan.z", edit.Int(5))), want: "{ z: 5, e: { f: 4, n: 2 } }"},
		{name: "a field over another left out", plan: "{ e: { f: 3, t: 3 } }", dev: lines, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, t: 4 }"))), want: "e: { f: 4, t: 4 }"},
		{name: "a record equal to its default", plan: "{ g: { u: 7 } }", dev: []string{"plan g.p.f: 9"}, view: inDev, ops: ops1(setAt("plan.g", src("{ p: { f: 1, s: 1 }, u: 7 }"))), want: "g: { p: { f: 1, s: 1 }, u: 7 }"},
		{name: "a default through a record", plan: "{ g: { p: { f: 3, t: 3 }, u: 3 } }", dev: []string{"plan g.p.f: 9", "plan g.p.t: 8"}, view: inDev, ops: ops1(setAt("plan.g", src("{ p: { f: 4, t: 4 }, u: 4 }"))), want: "g: { p: { f: 4 }, u: 4 }"},
		{name: "a default of a field kept", plan: "{ g: { u: 3 } }", dev: []string{"plan g.p.f: 9"}, view: inDev, ops: ops1(setAt("plan.g", src("{ p: { f: 4, t: 4 }, u: 4 }"))), want: "g: { p: { f: 4, t: 4 } }"},
		{name: "a record left out", plan: "{ z: 1 }", dev: []string{"plan g.p.f: 9"}, view: inDev, ops: ops1(setAt("plan.g", src("{ u: 1, v: 1 }"))), want: "g: { u: 1 }"},
		{name: "a field of a record left out", plan: "{ z: 1 }", dev: []string{"plan g.p.f: 9"}, view: inDev, ops: ops1(setAt("plan.g.p.s", edit.Int(1))), want: "g: { p: { f: 1, s: 1 } }"},
		{name: "two lines", dev: []string{"plan e.f: 9", "plan e.n: 4"}, view: inDev, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4, n: 1 }"))), want: "e: { f: 4, s: 4 }"},
		{name: "a parameter's driver", dev: lines, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, a: { x: 1, y: false, n: 1 } }"))), want: "Plan = { z: 1, a: { x: 1, y: false } }"},
		{name: "a driver inside", dev: []string{"plan i.e.f: 9"}, view: inDev, ops: ops1(setAt("plan.i", src("{ a: { x: 1, y: false, n: 2 } }"))), want: "i: { a: { x: 1, n: 2 } }"},
		{name: "a driver of a driver", dev: []string{"plan i.e.f: 9"}, view: inDev, ops: ops1(setAt("plan.i", src("{ w: { a: { x: 1, y: false, n: 2 } } }"))), want: "i: { w: { a: { x: 1, n: 2 } } }"},
		{name: "a driver of items", dev: []string{"plan i.e.f: 9"}, view: inDev, ops: ops1(setAt("plan.i", src("{ la: [{ n: 2 }], sum: 1 }"))), want: "i: { la: [{ n: 2 }], sum: 1 }"},
		{name: "two layers", dev: []string{"plan z: 1"}, top: lines, view: undoView{layers: []string{"dev", "top"}}, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4 }"))), want: "e: { f: 4, s: 4 }"},
	})
}

// DECISIONS 793, API.md M1, M7: the same in a list by index, from its end and at an inserted element, in a keyed list, a map, a
// table and a table's entry; an item no line names leaves its default out.
func TestLayerDefaultInItems(t *testing.T) {
	t.Parallel()
	list := "{ l: [{ f: 1 }, { f: 2 }] }"
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "an element", plan: list, dev: []string{"plan l[1].f: 9"}, view: inDev, ops: ops1(setAt("plan.l[1]", src("{ f: 4, s: 4 }"))), want: "l: [{ f: 1 }, { f: 4, s: 4 }]"},
		{name: "an element beside", plan: list, dev: []string{"plan l[1].f: 9"}, view: inDev, ops: ops1(setAt("plan.l[0]", src("{ f: 4, s: 4 }"))), want: "l: [{ f: 4 }, { f: 2 }]"},
		{name: "a list", plan: list, dev: []string{"plan l[-1].f: 9"}, view: inDev, ops: ops1(setAt("plan.l", src("[{ f: 1, s: 1 }, { f: 2 }, { f: 4, s: 4 }]"))), want: "l: [{ f: 1 }, { f: 2 }, { f: 4, s: 4 }]"},
		{name: "a position", plan: list, dev: []string{"plan l[#0].f: 9"}, view: inDev, ops: ops1(setAt("plan.l", src("[{ f: 1, s: 1 }, { f: 2, s: 2 }, {}]"))), want: "l: [{ f: 1, s: 1 }, { f: 2 }, {}]"},
		{name: "an element inserted", plan: list, dev: []string{"plan l[1].f: 9"}, view: inDev, ops: ops1(edit.Operation{Kind: edit.OpInsert, Path: "plan.l", Index: 1, Value: src("{ f: 4, s: 4 }")}), want: "l: [{ f: 1 }, { f: 4, s: 4 }, { f: 2 }]"},
		{name: "an element added", plan: list, dev: []string{"plan l[-1].f: 9"}, view: inDev, ops: ops1(edit.Operation{Kind: edit.OpAdd, Path: "plan.l", Value: src("{ f: 4, s: 4 }")}), want: "{ f: 2 }, { f: 4, s: 4 }]"},
		{name: "a keyed element", plan: `{ r: [{ id: "a", f: 1 }, { id: "b", f: 2 }] }`, dev: []string{"plan r[b].f: 9"}, view: inDev, ops: ops1(setAt("plan.r", src(`[{ id: "a", f: 4, s: 4 }, { id: "b", f: 4, s: 4 }]`))), want: `r: [{ id: "a", f: 4 }, { id: "b", f: 4, s: 4 }]`},
		{name: "an element with every field", plan: `{ r: [{ id: "a", f: 3 }] }`, dev: []string{"plan r[a].f: 9"}, view: inDev, ops: ops1(setAt("plan.r[a]", src(`{ id: "a", f: 3, s: 3 }`))), want: `r: [{ id: "a", f: 3, s: 3 }]`},
		{name: "a key of a constant", plan: `{ m: { "a": { f: 1 }, "b": { f: 2 } } }`, dev: []string{`plan m[last].f: 9`}, view: inDev, ops: ops1(setAt("plan.m", src(`{ "a": { f: 4, s: 4 }, "b": { f: 4, s: 4 } }`))), want: `"b": { f: 4, s: 4 } }`},
		{name: "a value at a key of a constant", plan: `{ m: { "b": { f: 2 } } }`, dev: []string{`plan m[last].f: 9`}, view: inDev, ops: ops1(setAt(`plan.m["b"]`, src("{ f: 4, s: 4 }"))), want: `m: { "b": { f: 4, s: 4 } }`},
		{name: "a map's value", plan: `{ m: { "a": { f: 1 }, "b": { f: 2 } } }`, dev: []string{`plan m["b"].f: 9`}, view: inDev, ops: ops1(setAt("plan.m", src(`{ "a": { f: 4, s: 4 }, "b": { f: 4, s: 4 } }`))), want: `m: { "a": { f: 4 }, "b": { f: 4, s: 4 } }`},
		{name: "a table", dev: []string{"parts y.f: 9"}, view: inDev, ops: ops1(setAt("parts", src("{ x { f: 4, s: 4 }, y { f: 4, s: 4 } }"))), want: "x { f: 4 }, y { f: 4, s: 4 }"},
		{name: "an entry", dev: []string{"parts x.f: 9"}, view: inDev, ops: ops1(setAt("parts.x", src("{ f: 4, s: 4, n: 2 }"))), want: "x { f: 4, s: 4, n: 2 }"},
	})
}

// DECISIONS 793, API.md M8: the same in a JSON source, a member kept, one added and an object written whole.
func TestLayerDefaultInJSON(t *testing.T) {
	t.Parallel()
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "a member kept", dev: []string{"js e.f: 9"}, view: inDev, ops: ops1(setAt("js.e", src("{ f: 4, s: 4 }"))), file: "js.json", want: `"e": { "f": 4, "s": 4 }`},
		{name: "a member dropped", dev: []string{"js e.n: 9"}, view: inDev, ops: ops1(setAt("js.e", src("{ f: 4, s: 4 }"))), file: "js.json", want: `"e": { "f": 4 }`},
		{name: "an object", dev: []string{"js g.p.f: 9"}, view: inDev, ops: ops1(setAt("js.g", src("{ p: { f: 4, s: 4 } }"))), file: "js.json", want: `"p": { "f": 4, "s": 4 }`},
		{name: "an element added", dev: []string{"js l[-1].f: 9"}, view: inDev, ops: ops1(edit.Operation{Kind: edit.OpAdd, Path: "js.l", Value: src("{ f: 4, s: 4 }")}), file: "js.json", want: `{ "f": 1 }, { "f": 4, "s": 4 }`},
		{name: "from JSON", dev: []string{"js e.f: 9"}, view: inDev, ops: ops1(setAt("js.e", edit.FromJSON(`{"f": 4, "s": 4, "n": 2}`))), file: "js.json", want: `"e": { "f": 4, "s": 4, "n": 2 }`},
	})
}

// DECISIONS 793, API.md W11, W11a: an edit layer's own line, new or edited, under a line of a layer stacked after it; one of a
// layer before it changes nothing the line gives.
func TestLayerDefaultInLayer(t *testing.T) {
	t.Parallel()
	both, line := undoView{layers: []string{"dev", "top"}, edit: "dev"}, "dev.layer.canon"
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "a new line", top: []string{"plan e.f: 9"}, view: both, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4 }"))), file: line, want: "e: { f: 4, s: 4 }"},
		{name: "its line", dev: []string{"plan e: { f: 5, s: 5 }"}, top: []string{"plan e.f: 9"}, view: both, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4 }"))), file: line, want: "e: { f: 4, s: 4 }"},
		{name: "a layer before it", top: []string{"plan e: { f: 5 }"}, dev: []string{"plan e.f: 9"}, view: undoView{layers: []string{"dev", "top"}, edit: "top"}, ops: ops1(setAt("plan.e", src("{ f: 4, s: 4 }"))), file: "top.layer.canon", want: "e: { f: 4 }"},
		{name: "a field of its line", dev: []string{"plan e: { f: 5 }"}, top: []string{"plan e.f: 9"}, view: both, ops: ops1(setAt("plan.e.s", edit.Int(5))), file: line, want: "e: { f: 5, s: 5 }"},
		{name: "a record in its line", dev: []string{"plan g: { u: 7 }"}, top: []string{"plan g.p.f: 9"}, view: both, ops: ops1(setAt("plan.g.p", src("{ f: 1, s: 1 }"))), file: line, want: "g: { p: { f: 1, s: 1 }, u: 7 }"},
		{name: "an inactive layer's line", dev: []string{"parts x: { f: 5, s: 5 }"}, top: []string{"parts x.f: 9"}, view: undoView{layers: []string{"top"}, edit: "dev"}, ops: ops1(setAt("parts.x", src("{ f: 4, s: 4 }"))), file: line, want: "x: { f: 4 }"},
	})
}

// DECISIONS 793, TYPES.md 15: a default reading an entry of another let, one an active layer amends, wherever the op writes the
// record: an item, an entry, an entry file; one reading a field of the entry no line gives is left out.
func TestLayerDefaultThroughRef(t *testing.T) {
	t.Parallel()
	n, o := []string{"kinds sword.n: 9"}, []string{"kinds sword.o: 9"}
	add := addKeyAt("uses", edit.Key("one"), src("{ k: sword, c: 3 }"))
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "an item", dev: n, view: inDev, ops: ops1(setAt("plan.w", src("[{ k: sword, c: 3 }, { k: bow, c: 3 }]"))), want: "w: [{ k: sword, c: 3 }, { k: bow }]"},
		{name: "another field of the entry", dev: o, view: inDev, ops: ops1(setAt("plan.w", src("[{ k: sword, c: 3 }]"))), want: "w: [{ k: sword }]"},
		{name: "an entry file", dev: n, view: inDev, ops: ops1(add), file: "uses/one.canon", want: "{ k: sword, c: 3 }"},
		{name: "an entry file, no line", dev: o, view: inDev, ops: ops1(add), file: "uses/one.canon", want: "{ k: sword }"},
		{name: "a table's entry", dev: n, view: inDev, ops: ops1(addKeyAt("packs", edit.Key("one"), src("{ k: sword, c: 3 }"))), want: "one { k: sword, c: 3 }"},
		{name: "a map's entry beside another", plan: `{ h: { "a": { k: bow } } }`, dev: n, view: inDev, ops: ops1(addKeyAt("plan.h", edit.Key("one"), src("{ k: sword, c: 3 }"))), want: `"one": { k: sword, c: 3 } }`},
		{name: "a map's entry", dev: n, view: inDev, ops: ops1(addKeyAt("plan.h", edit.Key("one"), src("{ k: sword, c: 3 }"))), want: `h: { "one": { k: sword, c: 3 } }`},
		{name: "a function of items", dev: n, view: inDev, ops: ops1(setAt("plan.j", src("{ us: [{ k: sword }, { k: bow }], c: 6, e: 4, d: 1 }"))), want: "j: { us: [{ k: sword }, { k: bow }], c: 6, e: 4, d: 1 }"},
		{name: "a function of entries' entries", dev: []string{"tops gem.n: 9"}, view: inDev, ops: ops1(setAt("plan.j", src("{ us: [{ k: bow, c: 3 }], c: 3, e: 2, d: 1 }"))), want: "j: { us: [{ k: bow }], c: 3, e: 2, d: 1 }"},
		{name: "a driver in an entry", dev: []string{"kinds sword.sub.f: 9"}, view: inDev, ops: ops1(setAt("plan.o", src("[{ k: sword, a: { x: 1, n: 2 } }, { k: bow, a: { x: 1, n: 2 } }]"))), want: "{ k: sword, a: { x: 1, n: 2 } }, { k: bow, a: { n: 2 } }"},
		{name: "a map's key", dev: []string{"kinds sword.sub.f: 9"}, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, q: { sword: { x: 1, y: false, n: 1 } } }"))), want: "Plan = { z: 1, q: { sword: { x: 1"},
		{name: "a list of maps", dev: []string{"kinds sword.sub.f: 9"}, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, s: [{ sword: { x: 1, y: false, n: 1 } }] }"))), want: "{ sword: { x: 1, y: false } }"},
		{name: "a map's key, no line", dev: []string{"kinds bow.sub.f: 9"}, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, q: { sword: { x: 1, y: false, n: 1 } } }"))), want: "Plan = { z: 1 }"},
		{name: "a function of other items", dev: n, view: inDev, ops: ops1(setAt("plan.j", src("{ us: [{ k: bow }], c: 3, d: 1 }"))), want: "j: { us: [{ k: bow }], d: 1 }"},
		{name: "a JSON element", dev: n, view: inDev, ops: ops1(setAt("js.w", src("[{ k: sword, c: 3 }]"))), file: "js.json", want: `"c": 3`},
		{name: "a JSON map's entry", dev: n, view: inDev, ops: ops1(addKeyAt("js.h", edit.Key("one"), src("{ k: sword, c: 3 }"))), file: "js.json", want: `"c": 3`},
	})
}

// DECISIONS 793: what no line of an active layer can change is left out as with no layer: an inactive layer, a line giving the
// whole record, a default reading nothing, or a field beside the ones the line gives.
func TestLayerDefaultLeftOut(t *testing.T) {
	t.Parallel()
	given := setAt("plan.e", src("{ f: 4, s: 4, n: 1 }"))
	layerDefaultRuns(t, []layerDefaultCase{
		{name: "an inactive layer", dev: []string{"plan e.f: 9"}, view: inNone, ops: ops1(given), want: "Plan = { e: { f: 4 } }"},
		{name: "no line", view: inDev, ops: ops1(given), want: "Plan = { e: { f: 4 } }"},
		{name: "another field's line", dev: []string{"plan e.n: 9"}, view: inDev, ops: ops1(given), want: "Plan = { e: { f: 4 } }"},
		{name: "a default reading nothing", dev: []string{"plan e.f: 9"}, view: inDev, ops: ops1(given), want: "Plan = { e: { f: 4, s: 4 } }"},
		{name: "another field of a driver", dev: []string{"plan e.n: 9"}, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, a: { x: 1, y: false, n: 1 } }"))), want: "Plan = { z: 1 }"},
		{name: "a line above the record", dev: []string{"plan e: { f: 9 }"}, view: inDev, ops: ops1(setAt("plan", src("{ z: 1, e: { f: 4, s: 4 } }"))), want: "Plan = { z: 1, e: { f: 4 } }"},
		{name: "another field of the record it reads", plan: "{ g: { p: { f: 3 } } }", dev: []string{"plan g.p.f: 9"}, view: inDev, ops: ops1(setAt("plan.g", src("{ p: { f: 4, n: 2 }, v: 2 }"))), want: "g: { p: { f: 4, n: 2 } }"},
	})
}

// layerSourceSrc is two tables and a record with no value, a required field left out, in a .canon file and a JSON file.
const layerSourceSrc = `package d

record Kind { n: Int = 3 }

record Use {
  k: ref kinds
  c: Int = k.n
  q: Int
}

let kinds: table Kind = { sword {} }

let bad: table Use = { a { k: sword } }

let one: Use = { k: sword }

let jt: table Use = load("jt.json")
`

// layerSourceFS is layerSourceSrc's project, dev giving the field a default reads.
func layerSourceFS() mapFS {
	return mapFS{
		"law/project.canon":     file(projectCanon),
		"law/d/d.canon":         file(layerSourceSrc),
		"law/d/jt.json":         file("{ \"a\": { \"k\": \"sword\", \"c\": 3 } }\n"),
		"law/d/dev.layer.canon": file(layerFileOf("dev", []string{"kinds sword.n: 9"})),
	}
}

// DECISIONS 793, API.md E19: the same in a root with no value, which no layer amends: an op written from its sources alone, a
// default reading an entry of a let a layer amends.
func TestLayerDefaultInSources(t *testing.T) {
	t.Parallel()
	val, text := src("{ k: sword, c: 3, q: 1 }"), "{ k: sword, c: 3, q: 1 }"
	wire := `{ "k": "sword", "c": 3, "q": 1 }`
	for _, c := range []struct {
		name       string
		view       undoView
		op         edit.Operation
		file, want string
	}{
		{"an entry", inDev, setAt("bad.a", val), "d.canon", "a " + text},
		{"a new entry", inDev, addKeyAt("bad", edit.Key("b"), val), "d.canon", "b " + text},
		{"a root", inDev, setAt("one", val), "d.canon", "one: Use = " + text},
		{"a JSON entry", inDev, setAt("jt.a", val), "jt.json", `"a": ` + wire},
		{"a new JSON entry", inDev, addKeyAt("jt", edit.Key("b"), val), "jt.json", `"b": ` + wire},
		{"no layer", inNone, setAt("bad.a", val), "d.canon", "a { k: sword, q: 1 }"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, after, ok := applyIn(t, c.name, layerSourceFS(), c.view, ops1(c.op))
			if !ok {
				return
			}
			if got := inline(fileText(after, "law/d/"+c.file)); !strings.Contains(got, inline(c.want)) {
				t.Errorf("DECISIONS 793: %s holds\n%s\nwant in it %s", c.file, got, c.want)
			}
		})
	}
}

// layerCascadeSrc is a record whose fields' types its way computes, in a .canon file and a JSON file, and a stable table.
const layerCascadeSrc = `package d

enum Way { a, b, c }

enum Color { red, green }

record Kind { n: Int = 3 }

record Use {
  k: ref kinds
  c: Int = k.n
  d: Int = 1
}

type Pay(w: Way) = match w {
  a => Use
  b => Int
  c => Int
}

type Pick(w: Way) = match w {
  a => Color
  b => ref kinds
  c => Never
}

record Quest {
  w: Way
  pay: Pay(w)?
  by: {Pick(w): Use} = {}
  one: Pick(w)?
  two: Pick(w)? = one
}

let kinds: table Kind = { red {}, sword {} }

let q: Quest = { w: a, pay: { k: sword, c: 3 } }

let jq: Quest = load("jq.json")

let held: Quest = load("held.json")

let st: stable table Use = { x { k: sword, c: 3 } }

record Cell {
  a: Int = 1
  b: Int = a
}

let cells: stable table Cell = { x { a: 5, b: 5 } }
`

// layerCascadeFS is layerCascadeSrc's project with a line of layer dev; held.json holds a map its way does not take.
func layerCascadeFS(line string) mapFS {
	by := `"by": { "red": { "k": "sword", "c": 3 } }`
	return mapFS{
		"law/project.canon":     file(projectCanon),
		"law/d/d.canon":         file(layerCascadeSrc),
		"law/d/jq.json":         file("{ \"w\": \"a\", " + by + " }\n"),
		"law/d/held.json":       file("{ \"w\": \"c\", " + by + " }\n"),
		"law/d/dev.layer.canon": file(layerFileOf("dev", []string{line})),
	}
}

// DECISIONS 793, API.md E15, E22: a value the Undo gives back after a cascade dropped it keeps each field whose default the
// layer changes, and so does a name a JSON source writes.
func TestLayerDefaultInCascade(t *testing.T) {
	t.Parallel()
	kinds := "kinds sword.n: 9"
	for _, c := range []struct {
		name, line string
		op         edit.Operation
		want       string
	}{
		{"dropped", kinds, setAt("q.w", src("c")), ""},
		{"dropped from JSON", kinds, setAt("jq.w", src("c")), ""},
		{"a name in JSON", "jq one: green", setAt("jq", src("{ w: a, one: red, two: red }")), `"one": "red", "two": "red"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fsys, ops := layerCascadeFS(c.line), ops1(c.op)
			if _, after, ok := applyIn(t, c.name, fsys, inDev, ops); ok {
				if got := inline(fileText(after, "law/d/jq.json")); !strings.Contains(got, inline(c.want)) {
					t.Errorf("DECISIONS 793: jq.json holds %s, want in it %s", got, c.want)
				}
			}
			undoIn(t, undoSpec{name: c.name, fsys: fsys, view: inDev, ops: ops, views: [][]string{{"dev"}, nil}})
		})
	}
}

// DECISIONS 793, API.md E19, E23: an old value the Undo carries keeps the same: a stable table's entries, a value held as its
// JSON file wrote it, an entry of a root with no value.
func TestLayerDefaultInUndo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		fsys mapFS
		ops  []edit.Operation
		want string
	}{
		{"a stable table", layerCascadeFS("kinds sword.n: 9"), ops1(setAt("st", src("{ x { k: sword }, y { k: sword, c: 3 } }"))), "{ x { k: sword, c: 3 }, y { k: sword, c: 3 } }"},
		{"an entry beside a new one", layerCascadeFS("cells x.a: 9"), ops1(setAt("cells", src("{ x { a: 2 }, y { a: 3 } }"))), "{ x { a: 5, b: 5 }, y { a: 3 } }"},
		{"a held value", layerCascadeFS("kinds sword.n: 9"), ops1(setAt("held.w", src("a"))), `{"red":{"k":"sword","c":3}}`},
		{"a JSON entry of no value", layerSourceFS(), ops1(setAt("jt.a", src("{ k: sword, q: 1 }"))), "{ k: sword, c: 3 }"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			plan, _, ok := applyIn(t, c.name, c.fsys, inDev, c.ops)
			if !ok {
				return
			}
			var got strings.Builder
			for _, op := range plan.Undo {
				if raw, isJSON := op.Value.(edit.FromJSON); isJSON {
					got.Write(raw)
				}
				if text, isText := op.Value.(edit.Source); isText {
					got.WriteString(string(text) + "\n")
				}
			}
			if !strings.Contains(got.String(), c.want) {
				t.Errorf("DECISIONS 793: the Undo carries\n%s\nwant in it %s", got.String(), c.want)
			}
		})
	}
}

// DECISIONS 793, API.md E17a: the same where the entry a default reads is of a package the session only imports.
func TestLayerDefaultThroughImport(t *testing.T) {
	t.Parallel()
	const name, use = "law/q/q.canon", "let use: Use = { k: sword, c: 3"
	fsys := layerCascadeFS("kinds sword.n: 9")
	fsys[name] = file("package q\n\nimport d { Use, kinds }\n\n" + use + ", d: 4 }\n")
	ses := applySession{inDev, []string{"q"}}
	plan, after, ok := applyPkgs(t, name, fsys, ses, ops1(setAt("q:use", src("{ k: sword, c: 3 }"))))
	if !ok {
		return
	}
	if got := fileText(after, name); !strings.Contains(got, use+" }") {
		t.Errorf("DECISIONS 793: q.canon holds\n%s\nwant in it %s }", got, use)
	}
	if _, back, ok := applyPkgs(t, name, after, ses, plan.Undo); ok && fileText(back, name) != fileText(fsys, name) {
		t.Errorf("DECISIONS 793, E22: the Undo gives\n%s", fileText(back, name))
	}
}
