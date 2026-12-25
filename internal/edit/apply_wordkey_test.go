package edit_test

import (
	"cmp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// wordKeySrc keys maps by a ref, alone or beside a literal, and holds a union with another literal, "a-b".
const wordKeySrc = `package d

/// A mark.
record Mark {
  /// Its id.
  id: String
  /// Its size.
  n: Int = 0
}

/// The marks.
let marks: [Mark] keyed by id = [{ id: "a-b" }, { id: "c" }]

/// The maps.
record Maps {
  /// By mark.
  r: {ref marks: Int} = {}
  /// By mark, a map by mark.
  rr: {ref marks: {ref marks: Int}} = {}
  /// By mark, a mark.
  rv: {ref marks: ref marks} = {}
  /// By mark, or by a text.
  u: {(ref marks | "all"): Int} = {}
  /// A mark, or a text.
  o: (ref marks | "a-b")?
}

/// The maps.
let maps: Maps = `

const wordKeyLayer = "package d\nlayer dev\n\namend maps {\n"

// DECISIONS 496, 790, API.md E11, E22: a Rename to a key that is no word gives an item keyed by a word a string, its value
// and its comments kept, and the Undo gives the word back; a ref alone follows its key where another union has the text.
func TestRenameWordKeyToString(t *testing.T) {
	t.Parallel()
	away, back := renameAt(`marks["c"]`, edit.Key("x-y")), renameAt(`marks["a-b"]`, edit.Key("all"))
	for _, c := range []struct {
		name, fields, line string
		op                 edit.Operation
		want, wantLine     string
		undone             string // the fields the Undo leaves, as before when empty
	}{
		{"a ref's map", "r: { c: 1 }", "", away, `r: { "x-y": 1 }`, "", `r: { "c": 1 }`},
		{"a map in a map", "rr: { c: { c: 1 } }", "", away, `rr: { "x-y": { "x-y": 1 } }`, "", `rr: { "c": { "c": 1 } }`},
		{"a ref in the item", "rv: { c: c }", "", away, `rv: { "x-y": "x-y" }`, "", `rv: { "c": "c" }`},
		{"beside a comment", "r: { c: 1 } // one", "", away, `r: { "x-y": 1 } // one`, "", `r: { "c": 1 } // one`},
		{"beside a literal", `u: { "a-b": 1, c: 2 }`, "", back, "u: { all: 1, c: 2 }", "", ""},
		{"a word beside a literal", "u: { c: 1 }", "", away, `u: { "x-y": 1 }`, "", `u: { "c": 1 }`},
		{"a layer's segments", "r: { c: 1 }; u: { c: 1 }", "  r[c]: 3\n  u[\"c\"]: 3\n", away, `r: { "x-y": 1 }; u: { "x-y": 1 }`, "  r[\"x-y\"]: 3\n  u[\"x-y\"]: 3\n", `r: { "c": 1 }; u: { "c": 1 }`},
		{"a layer's map", "r: {}", "  r: { c: 1 }\n", away, "r: {}", "  r: { \"x-y\": 1 }\n", ""},
		{"an entry of a ref's map", "r: { c: 1 }", "", renameAt("maps.r[c]", edit.Key("a-b")), `r: { "a-b": 1 }`, "", `r: { "c": 1 }`},
		{"an entry beside a literal", "u: { c: 1 }", "", renameAt("maps.u[c]", edit.Key("a-b")), `u: { "a-b": 1 }`, "", `u: { "c": 1 }`},
		{"an entry by the ref beside a literal", `u: { "a-b": 1 }`, "", renameAt(`maps.u["a-b"]`, edit.Key("c")), `u: { "c": 1 }`, "", ""},
	} {
		fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(wordKeySrc + besidePlan(c.fields))}
		if c.line != "" {
			fs["law/d/dev.layer.canon"] = file(wordKeyLayer + c.line + "}\n")
		}
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{c.op})
		if !ok {
			continue
		}
		wordKeyIs(t, c.name, after, c.want)
		if c.line != "" && fileText(after, "law/d/dev.layer.canon") != wordKeyLayer+c.wantLine+"}\n" {
			t.Errorf("DECISIONS 496, %s: the layer is\n%swant the lines\n%s", c.name, fileText(after, "law/d/dev.layer.canon"), c.wantLine)
		}
		_, undone, ok := applyIn(t, c.name+", Undo", after, undoView{}, asJSON(t, c.name, plan.Undo))
		if !ok {
			continue
		}
		wordKeyIs(t, c.name+", Undo", undone, cmp.Or(c.undone, c.fields))
		sameIn(t, c.name+", Undo", fs, undone, nil)
		if c.line != "" {
			sameIn(t, c.name+", Undo", fs, undone, []string{"dev"})
		}
	}
}

// wordKeyIs checks the maps fs holds.
func wordKeyIs(t *testing.T, name string, fs mapFS, fields string) {
	t.Helper()
	_, got, _ := strings.Cut(fileText(fs, "law/d/d.canon"), "let maps: Maps = ")
	if got != besidePlan(fields) {
		t.Errorf("DECISIONS 496, 790, %s: the maps are\n%swant\n%s", name, got, besidePlan(fields))
	}
}
