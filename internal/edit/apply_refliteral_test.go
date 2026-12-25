package edit_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// besideSrc holds refs in unions with literals whose texts are, or become, keys of the refs' own table: as a value, in a
// list, a map, an optional, a computed type and a case, as a map's key, and of a list keyed by a ref (DECISIONS 790).
const besideSrc = `package d

/// A wave.
record Wave {
  /// Its size.
  n: Int = 0
}

/// The waves.
let waves: table Wave = {
  one { n: 1 }
  two { n: 2 }
  all { n: 3 }
}

/// A guard.
record Guard {
  /// Its key.
  wave: ref waves
  /// Its size.
  n: Int = 0
}

/// The guards.
let guards: [Guard] keyed by wave = [{ wave: "one", n: 1 }, { wave: two, n: 2 }]

/// A mark.
record Mark {
  /// Its id.
  id: String
}

/// The marks.
let marks: [Mark] keyed by id = [{ id: "a-b" }, { id: "c" }]

/// What a slot holds.
enum Kind { wave, count, rest }

/// A slot's value.
type Arm(k: Kind) = match k {
  wave => ref waves | "all" | "lone"
  count => Int
  rest => Int
}

/// An act.
variant Act {
  /// Goes.
  go {
    /// Its wave.
    w: ref waves | "all" | "lone"
  }
  /// Stays.
  stay {
    /// Its wave.
    w: ref waves | "all" | "lone"
    /// How long.
    n: Int = 0
  }
}

/// A plan.
record Plan {
  /// A wave, or not.
  w: ref waves | "all" | "lone" = two
  /// One, or none.
  o: (ref waves | "all" | "lone")?
  /// Several.
  l: [ref waves | "all" | "lone"] = []
  /// By name.
  m: {String: ref waves | "all" | "lone"} = {}
  /// As keys.
  k: {(ref waves | "all" | "lone"): Int} = {}
  /// As keys and values.
  r: {(ref waves | "all" | "lone"): ref waves | "all" | "lone"} = {}
  /// Beside a default.
  d: [ref waves | "all" | "lone"] = [all]
  /// A guard, or not.
  g: (ref guards | "all" | "lone")?
  /// A wave.
  s: ref waves = two
  /// What the arm holds.
  kind: Kind = rest
  /// Computed.
  arm: Arm(kind)?
  /// An act.
  act: Act = go { w: two }
  /// A mark, or not.
  z: (ref marks | "a-b" | "c-d")?
}

/// The plan.
let plan: Plan = `

// besideCase is a request on a plan with the fields given, one a line; want are its fields after it, back those its Undo
// leaves, as before when empty; both nothing for a request refused.
type besideCase struct {
	name, fields string
	ops          []edit.Operation
	want, back   string
}

// besideFS is besideSrc whose plan has fields, one a line, and more declarations after it.
func besideFS(fields, more string) mapFS {
	return mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(besideSrc + besidePlan(fields) + more)}
}

func besidePlan(fields string) string {
	return "{\n  " + strings.ReplaceAll(fields, "; ", "\n  ") + "\n}\n"
}

// besideRuns runs each case: the plan it leaves, then the one its Undo leaves, every value given back.
func besideRuns(t *testing.T, more string, cases []besideCase) {
	t.Helper()
	for _, c := range cases {
		fs := besideFS(c.fields, more)
		edited, ok := applied(t, c.name, fs, c.ops)
		if !ok {
			continue
		}
		if got := besideText(edited.fsys, more); got != besidePlan(c.want) {
			t.Errorf("DECISIONS 790, %s: the plan is\n%swant\n%s", c.name, got, besidePlan(c.want))
		}
		back, ok := applied(t, c.name+", Undo", edited.fsys, asJSON(t, c.name, edited.plan.Undo))
		if !ok {
			continue
		}
		sameValues(t, c.name+", Undo", fs, back.fsys)
		if got, want := besideText(back.fsys, more), besidePlan(cmp.Or(c.back, c.fields)); got != want {
			t.Errorf("DECISIONS 789, 790, %s, Undo: the plan is\n%swant\n%s", c.name, got, want)
		}
	}
}

// asJSON is ops, an Undo, read back from its JSON form (API.md E25).
func asJSON(t *testing.T, name string, ops []edit.Operation) []edit.Operation {
	t.Helper()
	var out []edit.Operation
	raw, err := json.Marshal(ops)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Errorf("API.md E25, %s: the Undo %+v has no JSON form: %v", name, ops, err)
	}
	return out
}

// besideText is the text of the plan in fsys, before more.
func besideText(fsys mapFS, more string) string {
	_, text, _ := strings.Cut(fileText(fsys, "law/d/d.canon"), "let plan: Plan = ")
	return strings.TrimSuffix(text, more)
}

func renameAt(path string, k edit.Lit) edit.Operation {
	return edit.Operation{Kind: edit.OpRename, Path: path, Key: k}
}

func addKeyAt(path string, k, v edit.Lit) edit.Operation {
	return edit.Operation{Kind: edit.OpAddEntry, Path: path, Key: k, Value: v}
}

func removeAt(path string) edit.Operation { return edit.Operation{Kind: edit.OpRemove, Path: path} }

// DECISIONS 790, API.md E11, E22: a Rename to a literal's text, or back from one, writes each ref of the entry bare where
// its string would be the literal, a string elsewhere staying one, literals untouched; the Undo gives every value back.
func TestRenameRefBesideLiteral(t *testing.T) {
	t.Parallel()
	lone, back := renameAt("waves.one", edit.Key("lone")), renameAt("waves.all", edit.Key("max"))
	besideRuns(t, "", []besideCase{
		{name: "a string", fields: `w: "one"`, ops: []edit.Operation{lone}, want: "w: lone", back: "w: one"},
		{name: "a bare word", fields: "w: one", ops: []edit.Operation{lone}, want: "w: lone"},
		{name: "a literal's text away and back", fields: "w: all", ops: []edit.Operation{back}, want: `w: "max"`},
		{name: "an optional", fields: `o: "one"`, ops: []edit.Operation{lone}, want: "o: lone", back: "o: one"},
		{
			name: "a list, its literals and a plain ref between", fields: `w: "lone"; l: ["lone", "one", one, "lone", "two"]; s: "one"`, ops: []edit.Operation{lone},
			want: `w: "lone"; l: ["lone", lone, lone, "lone", "two"]; s: "lone"`, back: `w: "lone"; l: ["lone", one, one, "lone", "two"]; s: "one"`,
		},
		{name: "a map's value", fields: `m: { "x": "one", "lone": "lone" }`, ops: []edit.Operation{lone}, want: `m: { "x": lone, "lone": "lone" }`, back: `m: { "x": one, "lone": "lone" }`},
		{name: "a map's key", fields: `k: { "one": 1, two: 3 }`, ops: []edit.Operation{lone}, want: "k: { lone: 1, two: 3 }", back: "k: { one: 1, two: 3 }"},
		{
			name: "a map's keys, each value a ref", fields: `w: "lone"; r: { "one": "one", two: "lone" }`, ops: []edit.Operation{lone},
			want: `w: "lone"; r: { lone: lone, two: "lone" }`, back: `w: "lone"; r: { one: one, two: "lone" }`,
		},
		{name: "a map's bare key", fields: "k: { all: 1, one: 2 }", ops: []edit.Operation{back}, want: `k: { "max": 1, one: 2 }`},
		{name: "a keyed list's element", fields: `g: "one"`, ops: []edit.Operation{lone}, want: "g: lone", back: "g: one"},
		{name: "a computed type", fields: `kind: wave; arm: "one"`, ops: []edit.Operation{lone}, want: "kind: wave; arm: lone", back: "kind: wave; arm: one"},
		{name: "a case", fields: `act: go { w: "one" }`, ops: []edit.Operation{lone}, want: "act: go { w: lone }", back: "act: go { w: one }"},
		{name: "a Set as a string before it", fields: "w: all", ops: []edit.Operation{setAt("plan.w", edit.Source(`"one"`)), lone}, want: "w: lone"},
		{
			name: "a Set of a list, two renames", fields: "l: [two]", want: "l: [all, all]",
			ops: []edit.Operation{setAt("plan.l", edit.Source(`["one", one]`)), renameAt("waves.all", edit.Key("rest")), renameAt("waves.one", edit.Key("all"))},
		},
		{name: "a rename, then a Set", fields: "w: all", ops: []edit.Operation{back, setAt("plan.w", edit.Key("one"))}, want: "w: one"},
	})
}

// DECISIONS 790, 337, API.md M7: an op writes a ref whose string would be a literal bare, as a value, in a list, a map and
// a case, as a map's key and in a kept field; a literal stays a string; the Undo writes the old one alike.
func TestWriteRefBesideLiteral(t *testing.T) {
	t.Parallel()
	all, str := edit.Key("all"), edit.Str("all")
	besideRuns(t, "", []besideCase{
		{name: "Set, a Key", fields: "w: one", ops: []edit.Operation{setAt("plan.w", all)}, want: "w: all"},
		{name: "Set, the literal", fields: "w: all", ops: []edit.Operation{setAt("plan.w", str)}, want: `w: "all"`},
		{name: "Set, from the literal", fields: `w: "all"`, ops: []edit.Operation{setAt("plan.w", all)}, want: "w: all"},
		{name: "Set, away", fields: "w: all", ops: []edit.Operation{setAt("plan.w", edit.Key("one"))}, want: "w: one"},
		{name: "Set, a Source", fields: "l: [two]", ops: []edit.Operation{setAt("plan.l", edit.Source(`[all, "all", "one"]`))}, want: `l: [all, "all", "one"]`},
		{name: "Add", fields: "l: [two]", ops: []edit.Operation{{Kind: edit.OpAdd, Path: "plan.l", Value: all}}, want: "l: [two, all]"},
		{name: "Remove", fields: `l: [all, "all"]`, ops: []edit.Operation{removeAt("plan.l[0]")}, want: `l: ["all"]`},
		{name: "Set a map's value", fields: `m: { "x": one }`, ops: []edit.Operation{setAt(`plan.m["x"]`, all)}, want: `m: { "x": all }`},
		{name: "AddEntry, a ref's key", fields: "k: { one: 1 }", ops: []edit.Operation{addKeyAt("plan.k", edit.Source("all"), edit.Int(5))}, want: "k: { one: 1, all: 5 }"},
		{name: "AddEntry, a literal's key", fields: "k: { one: 1 }", ops: []edit.Operation{addKeyAt("plan.k", all, edit.Int(5))}, want: `k: { one: 1, "all": 5 }`},
		{name: "Remove a ref's key", fields: "k: { all: 1, one: 2 }", ops: []edit.Operation{removeAt("plan.k[all]")}, want: "k: { one: 2 }"},
		{name: "Remove a literal's key", fields: `k: { "all": 1, one: 2 }`, ops: []edit.Operation{removeAt(`plan.k["all"]`)}, want: "k: { one: 2 }"},
		{name: "Rename a key to a ref", fields: "k: { one: 1 }", ops: []edit.Operation{renameAt("plan.k[one]", edit.Source("all"))}, want: "k: { all: 1 }"},
		{name: "Rename a string key to a ref", fields: `k: { "one": 1 }`, ops: []edit.Operation{renameAt("plan.k[one]", edit.Source("all"))}, want: "k: { all: 1 }", back: "k: { one: 1 }"},
		{name: "Rename a key to a literal", fields: "k: { one: 1 }", ops: []edit.Operation{renameAt("plan.k[one]", all)}, want: `k: { "all": 1 }`, back: `k: { "one": 1 }`},
		{name: "Rename a literal's key", fields: `k: { "all": 1 }`, ops: []edit.Operation{renameAt(`plan.k["all"]`, edit.Key("one"))}, want: `k: { "one": 1 }`},
		{name: "Rename a ref's key", fields: "k: { all: 1 }", ops: []edit.Operation{renameAt("plan.k[all]", edit.Key("one"))}, want: "k: { one: 1 }"},
		{name: "Set a map", fields: "k: { all: 1, two: 2 }", ops: []edit.Operation{setAt("plan.k", edit.Source("{ one: 1 }"))}, want: "k: { one: 1 }"},
		{name: "SetCase, a kept field", fields: "act: go { w: all }", ops: []edit.Operation{{Kind: edit.OpSetCase, Path: "plan.act", Case: "stay", Value: edit.Obj{"n": edit.Int(2)}}}, want: "act: stay { w: all, n: 2 }"},
		{name: "a computed type", fields: "kind: wave; arm: one", ops: []edit.Operation{setAt("plan.arm", all)}, want: "kind: wave; arm: all"},
		{name: "a computed type, dropped by a cascade", fields: "kind: wave; arm: all", ops: []edit.Operation{setAt("plan.kind", edit.Member("count"))}, want: "kind: count"},
		{name: "a whole plan", fields: "w: all; s: one", ops: []edit.Operation{setAt("plan", edit.Source("{ l: [all], s: one }"))}, want: "l: [all]; s: one"},
	})
}

// besideHidden declares names of the words of two literals: a bare word there is that name (DECISIONS 496, 790).
const besideHidden = "\n/// Hides a key.\nlet all: Int = 1\n\n/// Hides a key.\nlet lone: Int = 1\n"

// besideRefused checks that ops on fs is refused with want, a *ValueError as "value", else a *NameError whose Detail it is.
func besideRefused(t *testing.T, name string, s session, ops []edit.Operation, want string) {
	t.Helper()
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops})
	var ve *edit.ValueError
	var ne *edit.NameError
	switch {
	case err == nil:
		t.Errorf("DECISIONS 790, %s: %+v writes\n%s\nwant it refused", name, ops, planText(plan))
	case want == "value":
		if !errors.As(err, &ve) {
			t.Errorf("DECISIONS 790, %s: %+v: %v, want a *ValueError", name, ops, err)
		}
	case !errors.As(err, &ne) || !errors.Is(err, edit.ErrNameClash) || ne.Detail != want:
		t.Errorf("DECISIONS 790, %s: %+v: %v, want ErrNameClash, %q", name, ops, err, want)
	}
}

// planText is the plan's own text where p writes it, "" for none.
func planText(p *edit.Plan) string {
	for _, ch := range p.Changes {
		if _, text, ok := strings.Cut(string(ch.After), "let plan: Plan = "); ok {
			return text
		}
	}
	return ""
}

// besideAt is the Detail of a Rename refused for the token of text at in fs's d.canon, which would be literal lit.
func besideAt(t *testing.T, fs mapFS, name, at, lit string) string {
	t.Helper()
	text := fileText(fs, "law/"+name)
	i := strings.LastIndex(text, at) // the plan's own field comes last
	if i < 0 {
		t.Fatalf("no %q in %s", at, name)
	}
	before := text[:i+len(at)]
	line := strings.Count(before, "\n") + 1
	return fmt.Sprintf("%s:%d:%d would be the literal %q", name, line, len(before)-strings.LastIndex(before, "\n"), lit)
}

// DECISIONS 790, API.md E11, E22, E35: where a name of the key's word is in scope, or the key is no word, neither form names
// the ref: a Rename is ErrNameClash at the ref's place, any other op a ValueError, and so is an edit whose Undo would be.
func TestRefBesideLiteralRefused(t *testing.T) {
	t.Parallel()
	all, lone := edit.Key("all"), renameAt("waves.one", edit.Key("lone"))
	for _, c := range []struct {
		name, fields string
		op           edit.Operation
		want         string // "value", or what stands before the ref's token
		lit          string
	}{
		{"Rename, a string", `s: "one"; w: "one"`, lone, "  w: ", "lone"},
		{"Rename, a bare word", "s: one; w: one", lone, "  w: ", "lone"},
		{"Rename, a list", `l: ["lone", two, one]`, lone, "  l: [\"lone\", two, ", "lone"},
		{"Rename, a map's key", `k: { "one": 1 }`, lone, "  k: { ", "lone"},
		{"Rename, a keyed list's element", `g: "one"`, lone, "  g: ", "lone"},
		{"Rename, a computed type", `kind: wave; arm: "one"`, lone, "  arm: ", "lone"},
		{"Rename, a key that is no word", "z: c", renameAt("marks[c]", edit.Key("c-d")), "  z: ", "c-d"},
		{"Rename, a map entry's key", "k: { one: 1 }", renameAt("plan.k[one]", edit.Source("all")), "  k: { ", "all"},
		{"Set", "w: one", setAt("plan.w", all), "value", ""},
		{"Set, no word", "z: c", setAt("plan.z", edit.Key("a-b")), "value", ""},
		{"Set, a list", "l: [one]", setAt("plan.l", edit.Source("[one, all]")), "value", ""},
		{"Set, a computed type", "kind: wave; arm: one", setAt("plan.arm", all), "value", ""},
		{"Add", "l: [one]", edit.Operation{Kind: edit.OpAdd, Path: "plan.l", Value: all}, "value", ""},
		{"AddEntry, a value", `m: { "x": one }`, addKeyAt("plan.m", edit.Str("y"), all), "value", ""},
		{"AddEntry, a key", "k: { one: 1 }", addKeyAt("plan.k", edit.Source("all"), edit.Int(1)), "value", ""},
		{"SetCase, a kept field", "act: go { w: all }", edit.Operation{Kind: edit.OpSetCase, Path: "plan.act", Case: "stay"}, "value", ""},
		{"the Undo of a Rename", "w: all", renameAt("waves.all", edit.Key("max")), "  d: [ref waves | \"all\" | \"lone\"] = [", "all"}, // the first place
		{"the Undo of a Rename of a map entry", "k: { all: 1 }", renameAt("plan.k[all]", edit.Key("one")), "  k: { ", "all"},
		{"the Undo of a Set", "w: all", setAt("plan.w", edit.Key("one")), "value", ""},
		{"the Undo of a Set of a list", "l: [all, one]", setAt("plan.l", edit.Source("[one]")), "value", ""},
		{"the Undo of a Remove", "l: [all, one]", removeAt("plan.l[0]"), "value", ""},
		{"the Undo of a Remove of a map entry", "k: { all: 1, one: 2 }", removeAt("plan.k[all]"), "value", ""},
		{"the Undo of a cascade", "kind: wave; arm: all", setAt("plan.kind", edit.Member("count")), "value", ""},
	} {
		fs, want := besideFS(c.fields, besideHidden), c.want
		if want != "value" {
			want = besideAt(t, fs, "d/d.canon", c.want, c.lit)
		}
		besideRefused(t, c.name, open(t, fs, nil, "", "d"), []edit.Operation{c.op}, want)
	}
}

// DECISIONS 790, API.md M1, M7: beside a name of the key's word, what writes no such ref still applies: the literal, a plain
// ref as a string, an op that leaves the ref's own text, and a Rename no union reads as its literal.
func TestRefBesideLiteralHidden(t *testing.T) {
	t.Parallel()
	besideRuns(t, besideHidden, []besideCase{
		{name: "the literal", fields: "w: one", ops: []edit.Operation{setAt("plan.w", edit.Str("all"))}, want: `w: "all"`},
		{name: "a plain ref", fields: "s: one", ops: []edit.Operation{setAt("plan.s", edit.Key("all"))}, want: `s: "all"`},
		{name: "a ref left as it is", fields: "w: all; s: one", ops: []edit.Operation{setAt("plan", edit.Source("{ w: all, l: [one] }"))}, want: "w: all; l: [one]"},
		{name: "an element added beside it", fields: "l: [all]", ops: []edit.Operation{{Kind: edit.OpAdd, Path: "plan.l", Value: edit.Key("one")}}, want: "l: [all, one]"},
		{name: "a Rename of a plain ref", fields: `w: "lone"; s: one`, ops: []edit.Operation{renameAt("waves.one", edit.Key("lone"))}, want: `w: "lone"; s: "lone"`, back: `w: "lone"; s: "one"`},
	})
}
