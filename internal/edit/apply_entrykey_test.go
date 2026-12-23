package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/edit"
)

// entryKeySrc holds lists keyed by a String, an enum, an integer and a ref, and a table, each with
// its entries in files; `inline` states its one element in the let, the key in its body.
const entryKeySrc = `package d

/// A tone.
enum Tone { calm, loud }

/// A place.
record At {
  /// X.
  x: Int = 1
  /// Y.
  y: Int = 2
}

/// A rank.
record Rank {
  /// Its key.
  code: String(1..)
  /// Its title.
  title: String(1..)
  /// Its invites.
  invites: Int = 0
  /// A note.
  note: String?
  /// Its tags.
  tags: [Int] = [1, 2]
  /// Its place.
  at: At = { x: 3 }
}

/// Keyed by an enum, after a field.
record ByTone {
  /// N.
  n: Int = 0
  /// Its key.
  tone: Tone
}

/// Keyed by an integer.
record ByInt {
  /// Its key.
  id: Int
  /// N.
  n: Int = 0
}

/// Keyed by a ref, between two fields.
record ByRef {
  /// N.
  n: Int = 0
  /// Its key.
  to: ref ranks
  /// M.
  m: Int = 0
}

/// A key with a default.
record Named {
  /// Its key.
  id: String = "unnamed"
  /// Its label.
  label: String = ""
  /// N.
  n: Int = 0
}

/// A table's row.
record Row {
  /// N.
  n: Int = 0
  /// M.
  m: Int = 0
}

/// Ranks.
let ranks: [Rank] keyed by code = [{ code: "private", title: "Private", invites: 4 }]

/// By tone.
let tones: [ByTone] keyed by tone = []

/// By integer.
let ints: [ByInt] keyed by id = []

/// By ref.
let refs: [ByRef] keyed by to = []

/// Named.
let names: [Named] keyed by id = []

/// Rows.
let rows: table Row = {}
`

// The entry files of entryKeyFS the cases edit, by the name law gives them.
const (
	captainFile  = "law/d/ranks/captain.canon"
	twoRanksFile = "law/d/ranks/two.canon"
	layerFile    = "law/d/dev.layer.canon"
)

// captainPath is the element captain.canon states.
const captainPath = "ranks[\"captain\"]"

const captainText = "package d\n\n/// The captain.\nentry ranks.captain {\n  // Shown.\n  title: \"Captain\"\n  invites: 5\n  note: \"n\"\n" +
	"  tags: [3]\n  at: { x: 9, y: 8 }\n}\n"

func entryKeyFS() mapFS {
	return mapFS{
		"law/project.canon":       file(projectCanon),
		"law/d/d.canon":           file(entryKeySrc),
		captainFile:               file(captainText),
		twoRanksFile:              file("package d\n\nentry ranks.major { title: \"Major\", invites: 7 }\n\nentry ranks.colonel { title: \"Colonel\", invites: 8 }\n"),
		"law/d/tones/calm.canon":  file("package d\n\nentry tones.calm { n: 5 }\n"),
		"law/d/ints/7.canon":      file("package d\n\nentry ints.7 { n: 5 }\n"),
		"law/d/refs/major.canon":  file("package d\n\nentry refs.major { n: 5, m: 6 }\n"),
		"law/d/names/first.canon": file("package d\n\nentry names.first { label: \"L\", n: 5 }\n"),
		"law/d/rows/a.canon":      file("package d\n\nentry rows.a { n: 5, m: 6 }\n"),
	}
}

func resetAt(path string) edit.Operation { return edit.Operation{Kind: edit.OpReset, Path: path} }

// entryKeyCase is ops on entryKeyFS and the text they leave in one file; valuesOnly: the Undo gives
// the values back, not the bytes (E22).
type entryKeyCase struct {
	name       string
	ops        []edit.Operation
	file, want string
	valuesOnly bool
}

// entryKeyWritten applies c's ops: the file holds c.want, no other file changes, the re-check finds
// no error (E18; E3321 where the body gives the key), and the Undo gives everything back (E22).
func entryKeyWritten(t *testing.T, c entryKeyCase) {
	t.Helper()
	fsys := entryKeyFS()
	got, ok := applied(t, c.name, fsys, c.ops)
	if !ok {
		return
	}
	want := entryKeyFS()
	want[c.file] = file(c.want)
	sameFiles(t, c.name, want, got.fsys)
	noErrors(t, got.fsys, nil)
	if c.valuesOnly {
		undoTwice(t, c.name, fsys, c.ops)
		return
	}
	undoTwiceFiles(t, c.name, fsys, c.ops)
}

// noErrors reports every error finding of package d in fsys with layers active (API.md E18).
func noErrors(t *testing.T, fsys mapFS, layers []string) {
	t.Helper()
	for _, f := range open(t, fsys, layers, "", "d").a.Bag("d").Findings() {
		if f.Severity == diag.Error {
			t.Errorf("layers %v: after the edit (API.md E18): %s %s", layers, f.Code, f.Message)
		}
	}
}

// API.md E6, E2, E7, M1, M6, E22 (TYPES.md 9.3): a Set to the default, a Reset or a Set of none in a
// keyed list's `entry` file removes the field's line and nothing else: its key stays in its name.
func TestEntryKeyDefaultRemovesOnlyTheField(t *testing.T) {
	const head = "package d\n\n/// The captain.\nentry ranks.captain {\n  // Shown.\n  title: \"Captain\"\n"
	const invites, note, tags, at = "  invites: 5\n", "  note: \"n\"\n", "  tags: [3]\n", "  at: { x: 9, y: 8 }\n"
	noInvites := head + note + tags + at + "}\n"
	for _, c := range []entryKeyCase{
		{name: "Set to the default (E6)", ops: []edit.Operation{setAt(captainPath+".invites", edit.Int(0))}, file: captainFile, want: noInvites},
		{name: "Reset (E2)", ops: []edit.Operation{resetAt(captainPath + ".invites")}, file: captainFile, want: noInvites},
		{name: "none (E7)", ops: []edit.Operation{setAt(captainPath+".note", edit.None{})}, file: captainFile, want: head + invites + tags + at + "}\n"},
		{name: "a default list", ops: []edit.Operation{setAt(captainPath+".tags", edit.Source("[1, 2]"))}, file: captainFile, want: head + invites + note + at + "}\n"},
		{name: "a default record", ops: []edit.Operation{setAt(captainPath+".at", edit.Source("{ x: 3 }"))}, file: captainFile, want: head + invites + note + tags + "}\n"},
		{name: "a field below", ops: []edit.Operation{setAt(captainPath+".at.y", edit.Int(2))}, file: captainFile, want: head + invites + note + tags + "  at: { x: 9 }\n}\n"},
		{name: "several fields", ops: []edit.Operation{setAt(captainPath+".invites", edit.Int(0)), setAt(captainPath+".note", edit.None{}), resetAt(captainPath + ".tags")},
			file: captainFile, want: head + at + "}\n"},
	} {
		t.Run(c.name, func(t *testing.T) { entryKeyWritten(t, c) })
	}
}

// API.md E6, M1, E22 (TYPES.md 9.3): the same for a key of every type, a key with a
// default, a table's entry and a file of two entries; an element the let states keeps its key.
func TestEntryKeyDefaultEveryKey(t *testing.T) {
	major, colonel := "entry ranks.major { title: \"Major\", invites: 7 }\n", "entry ranks.colonel { title: \"Colonel\", invites: 8 }\n"
	major0, colonel0 := "entry ranks.major { title: \"Major\" }\n", "entry ranks.colonel { title: \"Colonel\" }\n"
	setMajor, setColonel := setAt("ranks[major].invites", edit.Int(0)), setAt("ranks[colonel].invites", edit.Int(0))
	const pkg = "package d\n\n"
	for _, c := range []entryKeyCase{
		{name: "enum key", ops: []edit.Operation{setAt("tones[calm].n", edit.Int(0))}, file: "law/d/tones/calm.canon", want: pkg + "entry tones.calm {}\n"},
		{name: "integer key", ops: []edit.Operation{setAt("ints[7].n", edit.Int(0))}, file: "law/d/ints/7.canon", want: pkg + "entry ints.7 {}\n"},
		{name: "ref key, the field before", ops: []edit.Operation{setAt("refs[major].n", edit.Int(0))}, file: "law/d/refs/major.canon", want: pkg + "entry refs.major { m: 6 }\n"},
		{name: "ref key, the field after", ops: []edit.Operation{setAt("refs[major].m", edit.Int(0))}, file: "law/d/refs/major.canon", want: pkg + "entry refs.major { n: 5 }\n"},
		{name: "a key with a default", ops: []edit.Operation{setAt("names[first].n", edit.Int(0))}, file: "law/d/names/first.canon", want: pkg + "entry names.first { label: \"L\" }\n"},
		{name: "table entry", ops: []edit.Operation{setAt("rows.a.n", edit.Int(0))}, file: "law/d/rows/a.canon", want: pkg + "entry rows.a { m: 6 }\n"},
		{name: "first of two entries", ops: []edit.Operation{setMajor}, file: twoRanksFile, want: pkg + major0 + "\n" + colonel},
		{name: "second of two entries", ops: []edit.Operation{setColonel}, file: twoRanksFile, want: pkg + major + "\n" + colonel0},
		{name: "both entries", ops: []edit.Operation{setMajor, setColonel}, file: twoRanksFile, want: pkg + major0 + "\n" + colonel0},
	} {
		t.Run(c.name, func(t *testing.T) { entryKeyWritten(t, c) })
	}
	t.Run("an element in the let", func(t *testing.T) {
		const was, now = "{ code: \"private\", title: \"Private\", invites: 4 }", "{ code: \"private\", title: \"Private\" }"
		entryKeyWritten(t, entryKeyCase{name: "inline", ops: []edit.Operation{setAt("ranks[private].invites", edit.Int(0))}, file: "law/d/d.canon",
			want: strings.Replace(entryKeySrc, was, now, 1)})
	})
}

// API.md E5, W7, W8, M1 (TYPES.md 9.3): a field the entry leaves out is inserted, and a whole element
// set, its key given or not, without writing the key in the body.
func TestEntryKeyOtherWrites(t *testing.T) {
	const pkg, colonel = "package d\n\n", "\nentry ranks.colonel { title: \"Colonel\", invites: 8 }\n"
	for _, c := range []entryKeyCase{
		{name: "an absent field (W7)", ops: []edit.Operation{setAt("ranks[major].note", edit.Str("x"))}, file: twoRanksFile,
			want: pkg + "entry ranks.major { title: \"Major\", invites: 7, note: \"x\" }\n" + colonel},
		{name: "a field below an absent one (W8)", ops: []edit.Operation{setAt("ranks[major].at.y", edit.Int(6))}, file: twoRanksFile,
			want: pkg + "entry ranks.major { title: \"Major\", invites: 7, at: { x: 3, y: 6 } }\n" + colonel, valuesOnly: true},
		{name: "the whole element, no key (E5)", ops: []edit.Operation{setAt("ranks[major]", edit.Source("{ title: \"M\" }"))}, file: twoRanksFile,
			want: pkg + "entry ranks.major { title: \"M\" }\n" + colonel},
		{name: "the whole element, its key (E5)", ops: []edit.Operation{setAt("ranks[major]", edit.Source("{ code: \"major\", title: \"M\" }"))}, file: twoRanksFile,
			want: pkg + "entry ranks.major { title: \"M\" }\n" + colonel},
		{name: "a whole ref-keyed element (E5)", ops: []edit.Operation{setAt("refs[major]", edit.Source("{ m: 1 }"))}, file: "law/d/refs/major.canon",
			want: pkg + "entry refs.major { m: 1 }\n"},
	} {
		t.Run(c.name, func(t *testing.T) { entryKeyWritten(t, c) })
	}
}

// API.md W11, E6, E22: through an edit layer, active or not, the entry file is not written: the layer
// gets a line, a whole element's holding its key (E3302 without it); an edit of the base below an
// active layer writes the entry file, without the key.
func TestEntryKeyUnderEditLayer(t *testing.T) {
	t.Parallel()
	const layer = "package d\nlayer dev\n\namend ranks {\n"
	setInvites := setAt(captainPath+".invites", edit.Int(0))
	for _, c := range []struct {
		name, before, after string
		op                  edit.Operation
	}{
		{"a line added", "  major.title: \"L\"\n", "  major.title: \"L\"\n  captain.invites: 0\n", setInvites},
		{"a line changed", "  captain.invites: 6\n", "  captain.invites: 0\n", setInvites},
		{"a field of a whole element's line", "  captain: { code: \"captain\", title: \"L\", invites: 6 }\n", "  captain: { code: \"captain\", title: \"L\" }\n", setInvites},
		{"a whole element", "  major.title: \"L\"\n", "  major.title: \"L\"\n  captain: { code: \"captain\", title: \"Z\" }\n",
			setAt(captainPath, edit.Source("{ title: \"Z\" }"))},
	} {
		fsys := entryKeyFS()
		fsys[layerFile] = file(layer + c.before + "}\n")
		for _, active := range [][]string{{"dev"}, nil} {
			t.Run(c.name, func(t *testing.T) {
				v, ops := undoView{active, "dev"}, []edit.Operation{c.op}
				_, got, ok := applyIn(t, c.name, fsys, v, ops)
				if !ok {
					return
				}
				want := entryKeyFS()
				want[layerFile] = file(layer + c.after + "}\n")
				sameFiles(t, c.name, want, got)
				noErrors(t, got, []string{"dev"})
				undoIn(t, undoSpec{name: c.name, fsys: fsys, view: v, ops: ops, views: [][]string{{"dev"}, nil}, files: []string{captainFile, layerFile}})
			})
		}
	}
	t.Run("the base below an active layer", func(t *testing.T) {
		fsys := entryKeyFS()
		fsys[layerFile] = file(layer + "  captain.title: \"L\"\n}\n")
		v, ops := undoView{[]string{"dev"}, ""}, []edit.Operation{setInvites}
		if _, got, ok := applyIn(t, "base", fsys, v, ops); ok {
			want := entryKeyFS()
			want[captainFile] = file(strings.Replace(captainText, "  invites: 5\n", "", 1))
			want[layerFile] = fsys[layerFile]
			sameFiles(t, "base", want, got)
			undoIn(t, undoSpec{name: "base", fsys: fsys, view: v, ops: ops, views: [][]string{{"dev"}, nil}, files: []string{captainFile, layerFile}})
		}
	})
}
