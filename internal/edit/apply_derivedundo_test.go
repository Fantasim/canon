package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// derivedSrc holds values a spread, a constant's name, a default and a let's own fields give, all or a part.
const derivedSrc = `package d

/// A size.
const num = 5

/// Sizes.
const lst = [1, 2]

/// A wave.
record Wave {
  /// Its size.
  n: Int = 0
}

/// The waves.
let waves: table Wave = {
  one { n: 1 }
  two { n: 2 }
}

/// A part.
record Part {
  /// Across.
  x: Int = 0
  /// Down.
  y: Int = 0
}

/// An act.
variant Act {
  /// Goes.
  go {
    /// Across.
    x: Int = 0
    /// Down.
    y: Int = 0
  }
  /// Stays.
  stay {
    /// Across.
    x: Int = 0
  }
}

/// A plan.
record Plan {
  /// Its step.
  step: Int = 0
  /// Its rest.
  z: Int = 0
  /// Its part.
  p: Part = {}
  /// Its sizes.
  l: [Int] = []
  /// Its counts.
  m: {String: Int} = {}
  /// A constant.
  d: Int = num
  /// Its rest again.
  f: Int = z
  /// Its act.
  act: Act = go {}
  /// Its wave.
  w: ref waves = one
}

/// Writes what defaults may give.
let fixed: Plan = { step: 3, d: 9, f: 8 }

/// Entries that do.
let ks: table Plan = {
  a { d: 9 }
}

/// Holds one.
record Top {
  /// The plan.
  p: Plan
}

/// The plan.
let plan: Plan = { step: 7, p: { x: 1, y: 2 }, l: [1, 2], m: { "k": 1 }, act: go { x: 1, y: 2 } }

/// Spreads it.
let other: Plan = { ...plan, z: 1 }

/// Names constants.
let named: Plan = { step: num, l: lst }

/// Spreads it below.
let top: Top = { p: { ...plan, z: 1 } }

/// Entries of both.
let ps: table Plan = {
  x { ...plan }
  y { step: num }
}

/// Entries, the first as a request may leave the second.
let qs: table Plan = {
  x { step: 9, p: { x: 1, y: 2 }, l: [1, 2], m: { "k": 1 }, act: go { x: 1, y: 2 } }
  y { ...plan }
}

/// Elements of both, the first as a request may leave the second.
let ls: [Plan] = [
  { step: 9, p: { x: 1, y: 2 }, l: [1, 2], m: { "k": 1 }, act: go { x: 1, y: 2 } },
  { ...plan },
  { step: num },
]
`

// API.md E22: the Undo of several operations gives back the values before the request, one an earlier operation changed
// through a spread, a constant's name or a default included, whatever the operation that then writes it.
func TestUndoOfDerivedValue(t *testing.T) {
	t.Parallel()
	step, num := setAt("plan.step", edit.Int(9)), setAt("num", edit.Int(9))
	act := edit.Operation{Kind: edit.OpSetCase, Path: "other.act", Case: "stay"}
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(derivedSrc)}
	for _, c := range []struct {
		name string
		ops  []edit.Operation
	}{
		{"a spread's field", []edit.Operation{step, setAt("other.step", edit.Int(8))}},
		{"a spread's field, set twice", []edit.Operation{step, setAt("other.step", edit.Int(8)), setAt("other.step", edit.Int(6))}},
		{"a field beside a spread, then the spread's", []edit.Operation{step, setAt("other.z", edit.Int(8)), setAt("other.step", edit.Int(8))}},
		{"a spread's field a rename rewrites", []edit.Operation{setAt("plan.w", edit.Key("two")), renameAt("waves.one", edit.Key("uno")), setAt("other.w", edit.Key("uno"))}},
		{"a record's spread", []edit.Operation{step, setAt("other", edit.Source("{ step: 8 }"))}},
		{"a spread's record", []edit.Operation{setAt("plan.p.x", edit.Int(9)), setAt("other.p", edit.Source("{ y: 8 }"))}},
		{"a spread's list", []edit.Operation{{Kind: edit.OpAdd, Path: "plan.l", Value: edit.Int(3)}, {Kind: edit.OpAdd, Path: "other.l", Value: edit.Int(8)}}},
		{"a spread's map", []edit.Operation{addKeyAt("plan.m", edit.Str("j"), edit.Int(2)), addKeyAt("other.m", edit.Str("q"), edit.Int(8))}},
		{"a spread's case", []edit.Operation{setAt("plan.act.x", edit.Int(9)), act}},
		{"a spread below", []edit.Operation{step, setAt("top.p.step", edit.Int(8))}},
		{"a value with a spread below", []edit.Operation{step, setAt("top", edit.Source("{ p: { step: 8 } }"))}},
		{"an entry with a spread", []edit.Operation{step, removeAt("ps.x")}},
		{"an entry with a spread, under a name another had", []edit.Operation{renameAt("qs.x", edit.Key("q")), renameAt("qs.y", edit.Key("x")), step, removeAt("qs.x")}},
		{"a table with one", []edit.Operation{step, setAt("ps", edit.Source("{ x { step: 1 } }"))}},
		{"an element with a spread, one gone before it", []edit.Operation{removeAt("ls[0]"), step, removeAt("ls[0]")}},
		{"a list with one", []edit.Operation{step, setAt("ls", edit.Source("[]"))}},
		{"a default through a spread", []edit.Operation{num, setAt("other.d", edit.Int(8))}},
		{"a default", []edit.Operation{num, setAt("plan.d", edit.Int(8))}},
		{"a default naming a field", []edit.Operation{setAt("plan.z", edit.Int(9)), setAt("plan.f", edit.Int(8))}},
		{"a value its default gives meanwhile", []edit.Operation{num, setAt("fixed.d", edit.Int(1))}},
		{"a value its field's default gives meanwhile", []edit.Operation{setAt("fixed.z", edit.Int(8)), setAt("fixed.f", edit.Int(1))}},
		{"a record with such a value", []edit.Operation{num, setAt("fixed", edit.Source("{ step: 1 }"))}},
		{"an entry with such a value", []edit.Operation{num, removeAt("ks.a")}},
		{"a name in a record", []edit.Operation{num, setAt("named", edit.Source("{ step: 8 }"))}},
		{"a name in an entry", []edit.Operation{num, removeAt("ps.y")}},
		{"a name in an element", []edit.Operation{num, removeAt("ls[2]")}},
	} {
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, c.ops)
		if !ok {
			continue
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, undoView{}, plan.Undo); ok {
			sameIn(t, "API.md E22, "+c.name, fs, back, nil)
		}
	}
}
