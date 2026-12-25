package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// spreadDepthSrc holds, at every depth, a spread giving fields whose defaults follow one written beside it.
const spreadDepthSrc = `package d

/// A part.
record Part {
  /// Its size.
  a: Int = 0
  /// Its rest, its size at first.
  b: Int = a
  /// Its rest again.
  s: Int = self.b
}

/// Reads below its part.
record Below {
  /// Its part.
  p: Part = {}
  /// The part's size.
  h: Int = p.a
}

/// Reads its part's size.
let reads: Below = { p: { a: 3 } }

/// Spreads it.
let below: Below = { ...reads, p: { b: 7 } }

/// Spreads it, its own size written.
let under: Below = { ...reads, p: { b: 7 }, h: 0 }

/// Holds parts.
record Hold {
  /// One.
  p: Part = {}
  /// Several.
  l: [Part] = []
}

/// An act.
variant Act {
  /// Goes.
  go {
    /// Its part.
    p: Part
  }
  /// Stays.
  stay {}
}

/// Holds all.
record Top {
  /// A part.
  p: Part = {}
  /// Its holds.
  h: [Hold] = []
  /// By name.
  m: {String: Part} = {}
  /// An act.
  act: Act = stay {}
}

/// Spread below.
let base: Part = {}

/// A part.
let one: Part = { ...base, a: 5 }

/// Several.
let list: [Part] = [{ ...base, a: 5 }, { a: 1 }]

/// Holds.
let holds: [Hold] = [{ p: { ...base, a: 5 }, l: [{ ...base, a: 6 }] }]

/// By name.
let byName: {String: Part} = { "k": { ...base, a: 5 }, "z": one }

/// Entries.
let tab: table Hold = {
  x { p: { ...base, a: 5 }, l: [{ ...base, a: 6 }] }
  y {}
}

/// All.
let top: Top = {
  p: { ...base, a: 5 }
  h: [{ p: { ...base, a: 5 } }]
  m: { "k": { ...base, a: 5 } }
  act: go { p: { ...base, a: 5 } }
}

/// Spreads all.
let other: Top = { ...top, h: [{ ...holds[0] }] }

/// Names itself.
let own: Part = { b: 3, s: 8 }

/// Spreads in its defaults.
record Def {
  /// Below.
  q: Part = {}
  /// One.
  p: Part = { ...q, a: 5 }
  /// Several.
  l: [Part] = [{ ...q, a: 5 }]
}

/// Defaults.
let def: Def = {}
`

// API.md E22: a field a spread gave comes back as the value it had, written out, at every depth of the value an Undo
// writes, where its default beside the fields written gives another; so does one whose default names self.
func TestUndoOfSpreadAtDepth(t *testing.T) {
	t.Parallel()
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(spreadDepthSrc)}
	src := func(path, text string) edit.Operation { return setAt(path, edit.Source(text)) }
	for _, c := range []struct {
		name string
		ops  []edit.Operation
	}{
		{"Set a list", []edit.Operation{src("list", "[]")}},
		{"Set an element", []edit.Operation{src("list[0]", "{ a: 1 }")}},
		{"Remove an element", []edit.Operation{removeAt("list[0]")}},
		{"Remove two elements", []edit.Operation{removeAt("list[0]"), removeAt("list[0]")}},
		{"Set holds", []edit.Operation{src("holds", "[]")}},
		{"Set a hold", []edit.Operation{src("holds[0]", "{}")}},
		{"Set a hold's part", []edit.Operation{src("holds[0].p", "{}")}},
		{"Reset a hold's part", []edit.Operation{{Kind: edit.OpReset, Path: "holds[0].p"}}},
		{"Remove a hold", []edit.Operation{removeAt("holds[0]")}},
		{"Set a map", []edit.Operation{src("byName", "{}")}},
		{"Remove a map's entry", []edit.Operation{removeAt(`byName["k"]`)}},
		{"Set a table", []edit.Operation{src("tab", "{}")}},
		{"Set an entry", []edit.Operation{src("tab.x", "{}")}},
		{"Remove an entry", []edit.Operation{removeAt("tab.x")}},
		{"Set a record", []edit.Operation{src("top", "{}")}},
		{"SetCase", []edit.Operation{{Kind: edit.OpSetCase, Path: "top.act", Case: "stay"}}},
		{"Set a record that spreads", []edit.Operation{src("other", "{}")}},
		{"Set a list in one that spreads", []edit.Operation{src("other.h", "[]")}},
		{"Set a part a spread gave", []edit.Operation{src("other.p", "{ a: 1 }")}},
		{"the spread's base, then a list", []edit.Operation{setAt("base.a", edit.Int(9)), src("list", "[]")}},
		{"the spread's base, then an entry", []edit.Operation{setAt("base.b", edit.Int(9)), removeAt("tab.x")}},
		{"the spread's base, then a record", []edit.Operation{setAt("base.s", edit.Int(9)), src("top", "{}")}},
		{"Set a field of a default that spreads", []edit.Operation{setAt("def.p.a", edit.Int(6))}},
		{"Add to a default that spreads", []edit.Operation{{Kind: edit.OpAdd, Path: "def.l", Value: edit.Source("{ a: 7 }")}}},
		{"Set beside a spread, a default reading below a field", []edit.Operation{src("under", "{ p: { a: 4 }, h: 9 }")}},
		{"a default naming self", []edit.Operation{setAt("own.b", edit.Int(8)), setAt("own.s", edit.Int(1))}},
	} {
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, c.ops)
		if !ok {
			continue
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, undoView{}, asJSON(t, c.name, plan.Undo)); ok {
			sameIn(t, "API.md E22, "+c.name, fs, back, nil)
		}
	}
}

// API.md W9, M7: an operation inside a default a spread gave a part of keeps every other value; beside a spread a field left
// out holds its default, one that reads below another field too.
func TestWriteBesideSpread(t *testing.T) {
	t.Parallel()
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(spreadDepthSrc)}
	const part = "Part{a: 5, b: 0, s: 0}"
	for _, c := range []struct {
		op   edit.Operation
		want string
	}{
		{setAt("below", edit.Source("{ p: { b: 8 } }")), "Below{p: Part{a: 0, b: 8, s: 8}, h: 0}"},
		{setAt("def.p.a", edit.Int(6)), "Def{q: Part{a: 0, b: 0, s: 0}, p: Part{a: 6, b: 0, s: 0}, l: [" + part + "]}"},
		{edit.Operation{Kind: edit.OpAdd, Path: "def.l", Value: edit.Source("{ a: 7 }")}, "Def{q: Part{a: 0, b: 0, s: 0}, p: " + part + ", l: [" + part + ", Part{a: 7, b: 7, s: 7}]}"},
	} {
		_, after, ok := applyIn(t, c.op.Path, fs, undoView{}, []edit.Operation{c.op})
		if !ok {
			continue
		}
		root, _, _ := strings.Cut(c.op.Path, ".")
		if got := values(open(t, after, nil, "", "d"), false)["d:"+root]; got != c.want {
			t.Errorf("API.md W9, M7, %+v: %s = %s, want %s", c.op, root, got, c.want)
		}
	}
}
