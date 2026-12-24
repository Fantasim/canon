package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// refSpellSrc writes refs' keys as strings and as bare words, of a table, of a list keyed by numbers and of one whose
// keys are no words, in every place a ref stands (DECISIONS 785).
const refSpellSrc = `package d

/// A wave.
record Wave {
  /// Its size.
  n: Int = 0
}

/// The waves.
let waves: table Wave = {
  one { n: 1 }
  two { n: 2 }
  three { n: 3 }
}

/// A step.
record Step {
  /// Its code.
  code: Int
}

/// The steps.
let steps: [Step] keyed by code = [{ code: 31 }, { code: 7 }]

/// A mark.
record Mark {
  /// Its id.
  id: String
}

/// The marks.
let marks: [Mark] keyed by id = [{ id: "a-b" }, { id: "c d" }]

/// A spot.
record Spot {
  /// Its wave.
  wave: ref waves
  /// Its other wave.
  other: ref waves?
}

/// A plan.
record Plan {
  /// Written as a string.
  text: ref waves
  /// Written bare.
  word: ref waves
  /// Written raw.
  raw: ref waves
  /// Written as a string.
  maybe: ref waves?
  /// Written both ways.
  list: [ref waves]
  /// Written both ways.
  by: {String: ref waves}
  /// Keys written both ways.
  weights: {ref waves: Int}
  /// Nested.
  at: Spot
  /// Written in hexadecimal.
  step: ref steps
  /// No word.
  mark: ref marks
}

/// The plan.
let plan: Plan = {
  text: "one"
  word: one
  raw: r"one"
  maybe: "two"
  list: ["one", two, "three"]
  by: { "x": "one", "y": two }
  weights: { "one": 1, two: 2 }
  at: { wave: "one", other: two }
  step: 0x1F
  mark: "a-b"
}
`

func refSpellFS() mapFS {
	return mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(refSpellSrc)}
}

// DECISIONS 785 (3), API.md E22: an Undo writes a ref's key back as the source wrote it, a string as a string, a bare
// word bare and a number as spelled, wherever the ref stands; the Undo of the Undo gives the edit's own text back.
func TestUndoKeepsRefKeySpelling(t *testing.T) {
	t.Parallel()
	three := edit.Key("three")
	for _, c := range []struct {
		name string
		ops  []edit.Operation
	}{
		{"a string key", []edit.Operation{setAt("plan.text", three)}},
		{"a bare key", []edit.Operation{setAt("plan.word", three)}},
		{"a raw string key", []edit.Operation{setAt("plan.raw", three)}},
		{"an optional ref, set", []edit.Operation{setAt("plan.maybe", three)}},
		{"an optional ref, to none", []edit.Operation{setAt("plan.maybe", edit.None{})}},
		{"an optional ref, reset", []edit.Operation{{Kind: edit.OpReset, Path: "plan.at.other"}}},
		{"a list element, string", []edit.Operation{setAt("plan.list[0]", edit.Key("two"))}},
		{"a list element, bare", []edit.Operation{setAt("plan.list[1]", three)}},
		{"a list element removed", []edit.Operation{{Kind: edit.OpRemove, Path: "plan.list[2]"}}},
		{"a whole list", []edit.Operation{setAt("plan.list", edit.Source("[two]"))}},
		{"a map value, string", []edit.Operation{setAt(`plan.by["x"]`, three)}},
		{"a map value, bare", []edit.Operation{setAt(`plan.by["y"]`, three)}},
		{"a whole map", []edit.Operation{setAt("plan.by", edit.Source(`{ "z": two }`))}},
		{"a map's ref keys", []edit.Operation{setAt("plan.weights", edit.Source("{ three: 3 }"))}},
		{"a nested record's field, string", []edit.Operation{setAt("plan.at.wave", three)}},
		{"a nested record's field, bare", []edit.Operation{setAt("plan.at.other", three)}},
		{"a whole nested record", []edit.Operation{setAt("plan.at", edit.Source("{ wave: three }"))}},
		{"a number key", []edit.Operation{setAt("plan.step", edit.IntKey(7))}},
		{"a key that is no word", []edit.Operation{setAt("plan.mark", edit.Key("c d"))}},
		{"several ops", []edit.Operation{setAt("plan.text", three), setAt("plan.word", three), setAt("plan.text", edit.Key("two"))}},
		{"set and set back", []edit.Operation{setAt("plan.text", three), setAt("plan.text", edit.Key("one"))}},
		{"an op's own spelling", []edit.Operation{setAt("plan.word", edit.Source(`"three"`)), setAt("plan.text", edit.Source("three"))}},
	} {
		undoTwiceFiles(t, c.name, refSpellFS(), c.ops)
	}
}

// API.md E11, E22, DECISIONS 785 (3): two key renames in one request, and one beside a Set of a ref it rewrites, keep a
// string key a string and a bare one bare, and their Undo gives every byte back. The base holds no raw string, which
// comes back plain (TestUndoKeyRenamePlainForm).
func TestUndoKeyRenamesRefKeySpelling(t *testing.T) {
	t.Parallel()
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(strings.Replace(refSpellSrc, `r"one"`, `"one"`, 1))}
	one := edit.Operation{Kind: edit.OpRename, Path: "waves.one", Key: edit.Key("uno")}
	two := edit.Operation{Kind: edit.OpRename, Path: "waves.two", Key: edit.Key("dos")}
	undoTwiceFiles(t, "two renames of keys", fs, []edit.Operation{one, two})
	undoTwiceFiles(t, "a rename and a Set", fs, []edit.Operation{one, setAt("plan.text", edit.Key("three")), setAt("plan.list[0]", edit.Key("three"))})
}

// API.md E11, E22: the Undo of a key's Rename is one Rename, whose cascade writes each ref again: a key written as a raw
// string, with an escape or as a number in another form comes back in its plain form, in every place and in a layer; a
// string stays a string, a bare word bare, every other byte and every value as it was.
func TestUndoKeyRenamePlainForm(t *testing.T) {
	t.Parallel()
	const layer = "package d\nlayer dev\n\namend plan {\n  text: r\"two\" // kept\n  word: one\n}\n"
	uno, dos := edit.Key("uno"), edit.Key("dos")
	for _, c := range []struct {
		path           string
		to             edit.Lit
		spelled, plain string
	}{
		{"waves.one", uno, `raw: r"one"`, `raw: "one"`},
		{"waves.one", uno, `text: "\u{6f}ne"`, `text: "one"`},
		{"waves.one", uno, `by: { "x": r"one", "y": two }`, `by: { "x": "one", "y": two }`},
		{"waves.one", uno, `weights: { r"one": 1, two: 2 }`, `weights: { "one": 1, two: 2 }`},
		{"waves.two", dos, `list: ["one", two, r"two", "tw\u{6f}"]`, `list: ["one", two, "two", "two"]`},
		{"steps[31]", edit.IntKey(40), "step: 0x1F", "step: 31"},
		{"marks[\"a-b\"]", edit.Key("c-d"), `mark: r"a-b"`, `mark: "a-b"`},
	} {
		name, _, _ := strings.Cut(c.spelled, ":")
		src := withField(t, refSpellSrc, name, c.spelled)
		fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(src), "law/d/dev.layer.canon": file(layer)}
		edited, ok := applied(t, c.spelled, fs, []edit.Operation{{Kind: edit.OpRename, Path: c.path, Key: c.to}})
		if !ok {
			continue
		}
		back, ok := applied(t, c.spelled+", Undo", edited.fsys, edited.plan.Undo)
		if !ok {
			continue
		}
		sameValues(t, c.spelled, fs, back.fsys)
		want := mapFS{"law/d/d.canon": file(plainRefs(withField(t, src, name, c.plain), c.path)), "law/d/dev.layer.canon": file(layer)}
		if c.path == "waves.two" {
			want["law/d/dev.layer.canon"] = file(strings.Replace(layer, `r"two"`, `"two"`, 1))
		}
		sameFiles(t, "API.md E22, "+c.spelled, want, back.fsys)
	}
}

// withField is src with the line of plan's field name written as line.
func withField(t *testing.T, src, name, line string) string {
	t.Helper()
	at := strings.Index(src, "\n  "+name+": ") // the record's own line comes first
	last := strings.LastIndex(src, "\n  "+name+": ")
	if at < 0 || at == last {
		t.Fatalf("no field %s in plan", name)
	}
	rest := src[last+1:]
	return src[:last+1] + "  " + line + rest[strings.Index(rest, "\n"):]
}

// plainRefs is src, its one raw ref of the base plain when the Rename of path rewrites it.
func plainRefs(src, path string) string {
	if path != "waves.one" {
		return src
	}
	return strings.Replace(src, `raw: r"one"`, `raw: "one"`, 1)
}

// DECISIONS 785 (3), API.md M7: an op's Source writes a ref's key as it spells it, in every place a ref stands.
func TestSourceRefKeySpelling(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		path      string
		v         edit.Lit
		want, why string
	}{
		{"plan.word", edit.Source(`"three"`), "  word: \"three\"\n", "a string"},
		{"plan.word", edit.Source(`r"three"`), "  word: r\"three\"\n", "a raw string"},
		{"plan.text", edit.Source("three"), "  text: three\n", "a bare word"},
		{"plan.text", edit.Key("three"), "  text: three\n", "a Key spells nothing"},
		{"plan.maybe", edit.Source(`"three"`), "  maybe: \"three\"\n", "an optional ref"},
		{"plan.mark", edit.Source(`"c d"`), "  mark: \"c d\"\n", "a key that is no word"},
		{"plan.mark", edit.Source(`r"c d"`), "  mark: r\"c d\"\n", "a key that is no word, raw"},
		{"plan.step", edit.Source("0x7"), "  step: 0x7\n", "a number"},
		{"plan.list", edit.Source(`["two", three]`), "  list: [\"two\", three]\n", "a list"},
		{"plan.list[1]", edit.Source(`"three"`), "  list: [\"one\", \"three\", \"three\"]\n", "a list element"},
		{"plan.by", edit.Source(`{ "z": "two" }`), "  by: { \"z\": \"two\" }\n", "a map value"},
		{"plan.weights", edit.Source(`{ "three": 3, two: 5 }`), "  weights: { \"three\": 3, two: 5 }\n", "a map key"},
		{"plan.weights", edit.Source(`{ "three": 3, one: 1 }`), "  weights: { \"three\": 3, \"one\": 1 }\n", "a map item that keeps its key and value keeps its text (M1)"},
		{"plan.word", edit.Source(`"one"`), "  word: one\n", "a value that stays writes nothing (M1)"},
		{"plan.at", edit.Source(`{ wave: "two", other: three }`), "  at: { wave: \"two\", other: three }\n", "a nested record"},
	} {
		_, f, ok := applyIn(t, c.why, refSpellFS(), undoView{}, []edit.Operation{setAt(c.path, c.v)})
		if ok && !strings.Contains(fileText(f, "law/d/d.canon"), c.want) {
			t.Errorf("API.md M7, %s: %s := %v, want the line %q:\n%s", c.why, c.path, c.v, c.want, fileText(f, "law/d/d.canon"))
		}
	}
}

// refKindsSrc writes refs' keys as strings where the ref's type is computed, in a union, into a list keyed by an enum, and
// a keyed list's own key.
const refKindsSrc = `package d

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

/// What a slot holds.
enum Kind { wave, count }

/// A slot's value.
type Arm(k: Kind) = match k {
  wave => ref waves
  count => Int
}

/// A slot.
record Slot {
  /// What it holds.
  kind: Kind
  /// Its value.
  arm: Arm(kind)
}

/// Written as a string.
let slot: Slot = { kind: wave, arm: "one" }

/// Written bare.
let bare: Slot = { kind: wave, arm: one }

/// A grade.
record Grade {
  /// Its kind.
  kind: Kind
}

/// The grades.
let grades: [Grade] keyed by kind = [{ kind: wave }, { kind: count }]

/// A spawn.
record Spawn {
  /// Its key.
  wave: ref waves
  /// How many.
  n: Int
}

/// The spawns.
let spawns: [Spawn] keyed by wave = [{ wave: "one", n: 1 }, { wave: two, n: 2 }]

/// A choice.
record Choice {
  /// A wave, or all.
  who: ref waves | "all"
  /// A grade.
  grade: ref grades
}

/// The choice.
let choice: Choice = { who: "one", grade: "wave" }
`

// DECISIONS 785 (3), API.md E22, V1: the Undo writes a string key back as a string where the ref's type is computed from a
// driver, whose own Undo it follows, in a union with a literal, into an enum-keyed list, and as a keyed list's own key.
func TestUndoRefKeySpellingKinds(t *testing.T) {
	t.Parallel()
	two := edit.Key("two")
	for _, c := range []struct {
		name string
		ops  []edit.Operation
	}{
		{"computed, a string", []edit.Operation{setAt("slot.arm", two)}},
		{"computed, bare", []edit.Operation{setAt("bare.arm", two)}},
		{"computed, with its driver", []edit.Operation{setAt("slot.kind", edit.Member("count")), setAt("slot.arm", edit.Int(3))}},
		{"computed, whole", []edit.Operation{setAt("slot", edit.Source("{ kind: count, arm: 0x3 }"))}},
		{"a union, to its literal", []edit.Operation{setAt("choice.who", edit.Str("all"))}},
		{"a union, to a key", []edit.Operation{setAt("choice.who", two)}},
		{"into an enum-keyed list", []edit.Operation{setAt("choice.grade", edit.Member("count"))}},
		{"beside a string key", []edit.Operation{setAt("spawns[one].n", edit.Int(4))}},
		{"an element with a string key removed", []edit.Operation{{Kind: edit.OpRemove, Path: "spawns[one]"}}},
		{"every element", []edit.Operation{setAt("spawns", edit.Source(`[{ wave: "two", n: 7 }]`))}},
	} {
		undoTwiceFiles(t, c.name, mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(refKindsSrc)}, c.ops)
	}
}

// DECISIONS 785 (3), API.md E22, W11: an amendment line's string key comes back as written, its layer active or not.
func TestUndoLayerRefKeySpelling(t *testing.T) {
	t.Parallel()
	fs := refSpellFS()
	fs["law/d/dev.layer.canon"] = file("package d\nlayer dev\n\namend plan {\n  text: \"two\"\n  word: two\n}\n")
	for _, layers := range [][]string{{"dev"}, nil} {
		for _, path := range []string{"plan.text", "plan.word"} {
			undoIn(t, undoSpec{name: path, fsys: fs, view: undoView{layers, "dev"}, views: [][]string{{"dev"}, nil},
				files: []string{"law/d/d.canon", "law/d/dev.layer.canon"}, ops: []edit.Operation{setAt(path, edit.Key("three"))}})
		}
	}
}
