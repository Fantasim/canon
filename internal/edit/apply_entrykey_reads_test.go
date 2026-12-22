package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// readKeySrc holds keyed lists whose fields default to what their key gives, their entries in files.
const readKeySrc = `package d

/// A tone.
enum Tone { calm, loud }

/// Its label is its key's; the key has a default of its own.
record Named {
  /// Its key.
  id: String = "unnamed"
  /// Its label.
  label: String = id
  /// Its title, from the label.
  title: String = "The {label}"
  /// N.
  n: Int = 0
}

/// Keyed by an enum.
record Shown {
  /// Its key.
  tone: Tone
  /// Whether it is heard.
  heard: Bool = tone == loud
}

/// Keyed by an integer.
record Step {
  /// Its key.
  id: Int
  /// Twice the key.
  twice: Int = id * 2
}

/// Names.
let names: [Named] keyed by id = [{ id: "inline", label: "I" }]

/// Shown.
let shown: [Shown] keyed by tone = []

/// Steps.
let steps: [Step] keyed by id = []
`

// The files of readKeyFS and the ones an Add makes beside them.
const (
	firstNameFile = "law/d/names/first.canon"
	newNameFile   = "law/d/names/z.canon"
	loudFile      = "law/d/shown/loud.canon"
	stepFile      = "law/d/steps/7.canon"
)

func readKeyFS() mapFS {
	return mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon":     file(readKeySrc),
		firstNameFile:       file("package d\n\nentry names.first { label: \"L\", n: 5 }\n"),
		loudFile:            file("package d\n\nentry shown.loud { heard: false }\n"),
		stepFile:            file("package d\n\nentry steps.7 { twice: 1 }\n"),
	}
}

// addAt adds the element source writes to the list at path.
func addAt(path, source string) []edit.Operation {
	return []edit.Operation{{Kind: edit.OpAdd, Path: path, Value: edit.Source(source)}}
}

// API.md E6, E5, N5, M7, E22 (TYPES.md 9.3, EVALUATION.md 2.2): a default is judged with the key the
// `entry` names: a field equal to it is not written, one that is not is, and either reads back.
func TestEntryKeyReadByDefault(t *testing.T) {
	const pkg, inline = "package d\n\n", "Named{id: \"inline\", label: \"I\", title: \"The I\", n: 0}"
	names := func(rest string) string { return "[" + inline + ", " + rest + "]" }
	const first = "Named{id: \"first\", label: \"L\", title: \"The L\", n: 5}"
	set := func(path string, v edit.Lit) []edit.Operation { return []edit.Operation{setAt(path, v)} }
	for _, c := range []struct {
		name             string
		ops              []edit.Operation
		file, want       string
		list, valuesRead string
	}{
		{"a Set to the key", set("names[first].label", edit.Str("first")), firstNameFile, pkg + "entry names.first { n: 5 }\n",
			"names", names("Named{id: \"first\", label: \"first\", title: \"The first\", n: 5}")},
		{"a Set to the key's default", set("names[first].label", edit.Str("unnamed")), firstNameFile, pkg + "entry names.first { label: \"unnamed\", n: 5 }\n",
			"names", names("Named{id: \"first\", label: \"unnamed\", title: \"The unnamed\", n: 5}")},
		{"a Reset", []edit.Operation{resetAt("names[first].label")}, firstNameFile, pkg + "entry names.first { n: 5 }\n",
			"names", names("Named{id: \"first\", label: \"first\", title: \"The first\", n: 5}")},
		{"the whole element", set("names[first]", edit.Source("{ label: \"first\", n: 1 }")), firstNameFile, pkg + "entry names.first { n: 1 }\n",
			"names", names("Named{id: \"first\", label: \"first\", title: \"The first\", n: 1}")},
		{"an enum key", set("shown[loud].heard", edit.Bool(true)), loudFile, pkg + "entry shown.loud {}\n",
			"shown", "[Shown{tone: loud, heard: true}]"},
		{"an integer key", set("steps[7].twice", edit.Int(14)), stepFile, pkg + "entry steps.7 {}\n",
			"steps", "[Step{id: 7, twice: 14}]"},
		{"an Add equal to its key", addAt("names", "{ id: \"z\", label: \"z\" }"), newNameFile, pkg + "entry names.z {}\n",
			"names", names(first + ", Named{id: \"z\", label: \"z\", title: \"The z\", n: 0}")},
		{"an Add equal to its key's default", addAt("names", "{ id: \"z\", label: \"unnamed\" }"), newNameFile, pkg + "entry names.z { label: \"unnamed\" }\n",
			"names", names(first + ", Named{id: \"z\", label: \"unnamed\", title: \"The unnamed\", n: 0}")},
		{"an Add of a default of a default", addAt("names", "{ id: \"z\", title: \"The z\" }"), newNameFile, pkg + "entry names.z {}\n",
			"names", names(first + ", Named{id: \"z\", label: \"z\", title: \"The z\", n: 0}")},
	} {
		t.Run(c.name, func(t *testing.T) {
			fsys := readKeyFS()
			got, ok := applied(t, c.name, fsys, c.ops)
			if !ok {
				return
			}
			want := readKeyFS()
			want[c.file] = file(c.want)
			sameFiles(t, c.name, want, got.fsys)
			noErrors(t, got.fsys, nil)
			if v := values(open(t, got.fsys, nil, "", "d"), false)["d:"+c.list]; v != c.valuesRead {
				t.Errorf("%s reads back as %s, want %s", c.list, v, c.valuesRead)
			}
			undoTwiceFiles(t, c.name, fsys, c.ops)
		})
	}
}
