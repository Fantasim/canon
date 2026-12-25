package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// besideFile is besideFS whose plan has fields, more after it, and file name, of package d, holding text.
func besideFile(fields, more, name, text string) mapFS {
	fs := besideFS(fields, more)
	fs["law/d/"+name] = file(text)
	return fs
}

const besideLayer = "package d\nlayer dev\n\namend plan {\n"

// DECISIONS 790, API.md 6.4, E11: a Rename writes a ref bare in a layer's lines too, active or not, as a value and as a
// segment of the path, where its string would be a literal; literals stay, and the Undo gives every value back.
func TestRenameLayerRefBesideLiteral(t *testing.T) {
	t.Parallel()
	const line = "  w: \"one\"\n  k[one]: 3\n  l: [\"one\", \"lone\"]\n  s: \"one\"\n"
	const want = "  w: lone\n  k[lone]: 3\n  l: [lone, \"lone\"]\n  s: \"lone\"\n"
	for _, from := range []string{line, strings.Replace(line, "k[one]", "k[\"one\"]", 1)} {
		fs := besideFile("k: { one: 1, two: 2 }", "", "dev.layer.canon", besideLayer+from+"}\n")
		for _, layers := range [][]string{nil, {"dev"}} {
			plan, after, ok := applyIn(t, "a Rename", fs, undoView{layers: layers}, []edit.Operation{renameAt("waves.one", edit.Key("lone"))})
			if !ok {
				continue
			}
			if got := fileText(after, "law/d/dev.layer.canon"); got != besideLayer+want+"}\n" {
				t.Errorf("DECISIONS 790, API.md 6.4, layers %v: the layer is\n%swant\n%s", layers, got, besideLayer+want+"}\n")
			}
			if _, back, ok := applyIn(t, "its Undo", after, undoView{layers: layers}, plan.Undo); ok {
				sameIn(t, "the Undo", fs, back, nil)
				sameIn(t, "the Undo", fs, back, []string{"dev"})
			}
		}
	}
}

// DECISIONS 790, API.md 6.4, E11: the Rename of a map entry writes its new key in the layer's lines naming the entry as in
// the map: a ref beside a literal of its text bare, that literal a string; the Undo gives every value back.
func TestRenameEntryBesideLiteral(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line string
		key        edit.Lit
		want       string
	}{
		{"a string to the ref", "k[\"one\"]", edit.Source("all"), "k[all]"},
		{"a word to the ref", "k[one]", edit.Source("all"), "k[all]"},
		{"a word to the literal", "k[one]", edit.Key("all"), "k[\"all\"]"},
		{"a word to another ref", "k[one]", edit.Key("two"), "k[two]"},
	} {
		fs := besideFile("k: { one: 1 }", "", "dev.layer.canon", besideLayer+"  "+c.line+": 3\n}\n")
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{renameAt("plan.k[one]", c.key)})
		if !ok {
			continue
		}
		if got := fileText(after, "law/d/dev.layer.canon"); got != besideLayer+"  "+c.want+": 3\n}\n" {
			t.Errorf("DECISIONS 790, %s: the layer is\n%swant the line %s", c.name, got, c.want)
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, undoView{}, plan.Undo); ok {
			sameIn(t, c.name+", Undo", fs, back, nil)
			sameIn(t, c.name+", Undo", fs, back, []string{"dev"})
		}
	}
}

// DECISIONS 790, API.md E22, E23, E25: the Undo of a map entry whose key's string is a literal is the plain inverse, its key
// Canon text, also read back from its JSON form: every file comes back, names in the map and layer lines too.
func TestUndoOfRefKeyBesideLiteral(t *testing.T) {
	t.Parallel()
	const constant, line = "\n/// A size.\nconst num = 5\n", besideLayer + "  s: one\n  k[all]: 3\n}\n"
	for _, c := range []struct {
		name, fields, layer string
		op                  edit.Operation
		kind                edit.Op
	}{
		{"a Remove", "k: { all: 1, one: 2 }", "", removeAt("plan.k[all]"), edit.OpAddEntry},
		{"a Remove beside a name", "k: { all: 1, one: num }", "", removeAt("plan.k[all]"), edit.OpAddEntry},
		{"a Rename", "k: { all: 1, one: 2 }", "", renameAt("plan.k[all]", edit.Key("two")), edit.OpRename},
		{"a Rename beside a name", "k: { all: 1, one: num }", "", renameAt("plan.k[all]", edit.Key("two")), edit.OpRename},
		{"a Rename a layer's line names", "k: { all: 1, one: 2 }", line, renameAt("plan.k[all]", edit.Key("two")), edit.OpRename},
	} {
		fs := besideFS(c.fields, constant)
		if c.layer != "" {
			fs["law/d/dev.layer.canon"] = file(c.layer)
		}
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{c.op})
		if !ok {
			continue
		}
		if u := plan.Undo[0]; u.Kind != c.kind || u.Key != edit.Source("all") {
			t.Errorf("DECISIONS 790, API.md E25, %s: the Undo is %+v, want kind %v first, its key a Source", c.name, plan.Undo, c.kind)
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, undoView{}, asJSON(t, c.name, plan.Undo)); ok {
			sameFiles(t, c.name+", Undo", fs, back)
		}
	}
}

// DECISIONS 790, API.md 6.4, W11: an edit layer's line names a ref's key bare where its string would be the literal's, as a
// segment and as a value; beside a name of its word it is refused.
func TestLayerLineRefBesideLiteral(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, fields string
		op           edit.Operation
		want         string
		hidden       bool // whether a name of the word refuses it
	}{
		{"a ref's segment", "k: { all: 1 }", setAt("plan.k[all]", edit.Int(5)), "  k[all]: 5\n", true},
		{"a literal's segment", "k: { \"all\": 1 }", setAt("plan.k[\"all\"]", edit.Int(5)), "  k[\"all\"]: 5\n", false},
		{"another ref's segment", "k: { one: 1 }", setAt("plan.k[one]", edit.Int(5)), "  k[\"one\"]: 5\n", false},
		{"a value", "w: one", setAt("plan.w", edit.Key("all")), "  w: all\n", true},
		{"a new key", "k: { one: 1 }", addKeyAt("plan.k", edit.Source("all"), edit.Int(5)), "  k[all]: 5\n", true},
	} {
		fs, view := besideFile(c.fields, "", "dev.layer.canon", besideLayer+"  s: one\n}\n"), undoView{[]string{"dev"}, "dev"}
		plan, after, ok := applyIn(t, c.name, fs, view, []edit.Operation{c.op})
		if !ok {
			continue
		}
		if got := fileText(after, "law/d/dev.layer.canon"); got != besideLayer+"  s: one\n"+c.want+"}\n" {
			t.Errorf("DECISIONS 790, %s: the layer is\n%swant\n%s", c.name, got, besideLayer+"  s: one\n"+c.want+"}\n")
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, view, plan.Undo); ok {
			sameIn(t, c.name+", Undo", fs, back, []string{"dev"})
		}
		s := open(t, besideFile(c.fields, besideHidden, "dev.layer.canon", besideLayer+"  s: one\n}\n"), []string{"dev"}, "dev", "d")
		if c.hidden {
			besideRefused(t, c.name, s, []edit.Operation{c.op}, "value")
		}
	}
	old := besideFile("k: { all: 1 }", besideHidden, "dev.layer.canon", besideLayer+"  w: all\n}\n")
	besideRefused(t, "the Undo of a line", open(t, old, []string{"dev"}, "dev", "d"), []edit.Operation{setAt("plan.w", edit.Key("one"))}, "value")
}

// API.md W11, E22, E25; DECISIONS 790: an edit layer's line taken away comes back under its key, the ref's word where a string
// would be the literal.
func TestUndoOfLayerLineBesideLiteral(t *testing.T) {
	t.Parallel()
	view := undoView{[]string{"dev"}, "dev"}
	for _, line := range []string{"  k[all]: 5\n", "  k[\"all\"]: 5\n"} {
		fs := besideFile("k: { one: 1 }", "", "dev.layer.canon", besideLayer+"  s: one\n"+line+"}\n")
		path := "plan." + strings.TrimSuffix(strings.TrimSpace(line), ": 5")
		for _, op := range []edit.Operation{removeAt(path), {Kind: edit.OpReset, Path: path}} {
			plan, after, ok := applyIn(t, path, fs, view, []edit.Operation{op})
			if !ok {
				continue
			}
			if _, back, ok := applyIn(t, path+", Undo", after, view, asJSON(t, path, plan.Undo)); ok {
				sameIn(t, "API.md E25, "+path+", Undo", fs, back, []string{"dev"})
			}
		}
	}
}

const besideRows = "\n/// A row.\nrecord Row {\n  /// Its wave.\n  w: ref waves | \"all\" | \"lone\"\n}\n\n/// The rows.\n@files(\"{id}.canon\")\nlet rows: table Row = {}\n"

// DECISIONS 790, API.md N5: an entry file writes such a ref bare, by an AddEntry, a Set and a Rename; beside a name of its
// word, which every file of the package sees, each is refused.
func TestEntryFileRefBesideLiteral(t *testing.T) {
	t.Parallel()
	const head = "package d\n\n/// A.\nentry rows.a "
	fs := besideFile("s: one", besideRows, "a.canon", head+"{ w: \"one\" }\n")
	for _, c := range []struct {
		name, file string
		op         edit.Operation
		want       string
	}{
		{"AddEntry", "b.canon", addKeyAt("rows", edit.Key("b"), edit.Source("{ w: all }")), "package d\n\nentry rows.b { w: all }\n"},
		{"Set", "a.canon", setAt("rows.a.w", edit.Key("all")), head + "{ w: all }\n"},
		{"Rename", "a.canon", renameAt("waves.one", edit.Key("lone")), head + "{ w: lone }\n"},
	} {
		plan, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{c.op})
		if !ok {
			continue
		}
		if got := fileText(after, "law/d/"+c.file); got != c.want {
			t.Errorf("DECISIONS 790, %s: %s is\n%swant\n%s", c.name, c.file, got, c.want)
		}
		if _, back, ok := applyIn(t, c.name+", Undo", after, undoView{}, plan.Undo); ok {
			sameIn(t, c.name+", Undo", fs, back, nil)
		}
		hidden, want := besideFile("s: one", besideRows+besideHidden, "a.canon", head+"{ w: \"one\" }\n"), "value"
		if c.op.Kind == edit.OpRename {
			want = besideAt(t, hidden, "d/a.canon", "{ w: ", "lone")
		}
		besideRefused(t, c.name, open(t, hidden, nil, "", "d"), []edit.Operation{c.op}, want)
	}
}

const besideRoots = "\n/// The conf.\nlet conf: Plan = load(\"conf.json\")\n\n/// Loose waves.\nlet loose: [ref waves | \"all\" | \"lone\"] = load(\"loose.json\")\n" +
	"\n/// By wave.\nlet bag: {(ref waves | \"all\" | \"lone\"): Int} = load(\"bag.json\")\n"

func besideJSON() mapFS {
	fs := besideFile("s: one", besideRoots, "conf.json", "{\n  \"w\": \"one\",\n  \"l\": [\n    \"two\",\n    \"all\"\n  ],\n  \"m\": {\n    \"x\": \"two\"\n  },\n  \"k\": {\n    \"two\": 1\n  },\n  \"s\": \"two\",\n  \"kind\": \"wave\",\n  \"arm\": \"two\"\n}\n")
	fs["law/d/loose.json"] = file("[\n  \"two\"\n]\n")
	fs["law/d/bag.json"] = file("{\n  \"two\": 1\n}\n")
	return fs
}

// DECISIONS 790, API.md V1, E11: in a JSON source a ref is a string, so one whose string is a literal of its union cannot be
// written: a ValueError, ErrNameClash for a Rename, a default written whole included; what writes no such ref applies.
func TestJSONRefBesideLiteral(t *testing.T) {
	t.Parallel()
	all, bare := edit.Key("all"), edit.Source("all")
	add := func(path string, v edit.Lit) edit.Operation {
		return edit.Operation{Kind: edit.OpAdd, Path: path, Value: v}
	}
	fs := besideJSON()
	for _, c := range []struct {
		name string
		op   edit.Operation
		want string // "value", the Detail of a Rename, or a line written
	}{
		{"Set", setAt("conf.w", all), "value"},
		{"Set a list", setAt("conf.l", edit.Source("[all]")), "value"},
		{"Set an element", setAt("conf.l[0]", all), "value"},
		{"Set a field left out", setAt("conf.o", all), "value"},
		{"Set a map's value", setAt("conf.m[\"x\"]", all), "value"},
		{"Set a computed type", setAt("conf.arm", all), "value"},
		{"Set a map", setAt("conf.k", edit.Source("{ all: 1 }")), "value"},
		{"Set whole", setAt("conf", edit.Source("{ o: all }")), "value"},
		{"Set whole, a computed type", setAt("conf", edit.Source("{ kind: wave, arm: all }")), "value"},
		{"Add", add("conf.l", all), "value"},
		{"Add beside a default", add("conf.d", edit.Key("two")), "value"},
		{"AddEntry, a value", addKeyAt("conf.m", edit.Str("y"), all), "value"},
		{"AddEntry, a key", addKeyAt("conf.k", bare, edit.Int(2)), "value"},
		{"Add to a root list", add("loose", all), "value"},
		{"Set a root list's element", setAt("loose[0]", all), "value"},
		{"AddEntry into a root map", addKeyAt("bag", bare, edit.Int(2)), "value"},
		{"Rename a map entry", renameAt("conf.k[two]", bare), besideAt(t, fs, "d/conf.json", "\"k\": {\n    ", "all")},
		{"Rename", renameAt("waves.one", edit.Key("lone")), besideAt(t, fs, "d/conf.json", "\"w\": ", "lone")},
		{"Set the literal", setAt("conf.w", edit.Str("all")), "\"w\": \"all\","},
		{"Set a plain ref", setAt("conf.s", all), "\"s\": \"all\","},
		{"Set a default", setAt("conf.d", edit.Source("[all]")), ""},
		{"AddEntry, a literal's key", addKeyAt("conf.k", all, edit.Int(2)), "\"all\": 2"},
		{"Rename to another key", renameAt("waves.one", edit.Key("uno")), "\"w\": \"uno\","},
	} {
		if c.want == "value" || strings.Contains(c.want, "would be") {
			besideRefused(t, c.name, open(t, fs, nil, "", "d"), []edit.Operation{c.op}, c.want)
			continue
		}
		_, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{c.op})
		if ok && !strings.Contains(fileText(after, "law/d/conf.json"), c.want) {
			t.Errorf("DECISIONS 790, %s: conf.json is\n%swant the line %s", c.name, fileText(after, "law/d/conf.json"), c.want)
		}
	}
}

const besideCode = "\n/// Sizes a wave.\nfn size(k: ref waves | \"all\" | \"lone\", s: ref waves) -> Int {\n  return if k == \"one\" or s == \"one\" { 1 } else { 0 }\n}\n" +
	"\n/// A size.\nlet sized: Int = size(\"one\", \"one\") + size(\"lone\", \"two\")\n" +
	"\n/// A root.\nlet solo: ref waves | \"all\" | \"lone\" = \"one\"\n" +
	"\n/// A holder.\nrecord Holder {\n  /// Its wave.\n  w: ref waves | \"all\" | \"lone\" = \"one\"\n  /// Its string.\n  s: String = \"lone\"\n}\n\n/// Held.\nlet held: Holder = {}\n"

// DECISIONS 790, API.md E11, R7: in code, an argument, a comparison, a default and a let, a Rename writes such a ref bare too;
// a Set of the let does, and beside a name of the word both are refused.
func TestCodeRefBesideLiteral(t *testing.T) {
	t.Parallel()
	fs := besideFS("s: one", besideCode)
	plan, after, ok := applyIn(t, "a Rename", fs, undoView{}, []edit.Operation{renameAt("waves.one", edit.Key("lone"))})
	if ok {
		text := fileText(after, "law/d/d.canon")
		for _, want := range []string{"if k == lone or s == \"lone\"", "size(lone, \"lone\") + size(\"lone\", \"two\")", "solo: ref waves | \"all\" | \"lone\" = lone\n", "\"lone\" = lone\n  /// Its string.\n  s: String = \"lone\"\n"} {
			if !strings.Contains(text, want) {
				t.Errorf("DECISIONS 790, a Rename: no %s in\n%s", want, text[strings.Index(text, "/// Sizes"):])
			}
		}
		if _, back, ok := applyIn(t, "its Undo", after, undoView{}, plan.Undo); ok {
			sameIn(t, "the Undo", fs, back, nil)
		}
	}
	set := []edit.Operation{setAt("solo", edit.Key("all"))}
	if _, after, ok := applyIn(t, "a Set", fs, undoView{}, set); ok && !strings.Contains(fileText(after, "law/d/d.canon"), "\"lone\" = all\n") {
		t.Errorf("DECISIONS 790: the let is not set bare:\n%s", fileText(after, "law/d/d.canon"))
	}
	hidden := besideFS("s: one", besideCode+besideHidden)
	besideRefused(t, "a Set of a let", open(t, hidden, nil, "", "d"), set, "value")
	besideRefused(t, "a Rename in code", open(t, hidden, nil, "", "d"), []edit.Operation{renameAt("waves.one", edit.Key("lone"))}, besideAt(t, hidden, "d/d.canon", "if k == ", "lone"))
	loose := besideFS("s: one", strings.NewReplacer("{\n  return", "{ return", "0 }\n}", "0 } }").Replace(besideCode)+besideHidden) // laid out by the edit (M9)
	besideRefused(t, "a Rename in a file not canonical", open(t, loose, nil, "", "d"), []edit.Operation{renameAt("waves.one", edit.Key("lone"))}, besideAt(t, loose, "d/d.canon", "if k == ", "lone"))
}
