package canon_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// textProject is a project.canon with a translated language, and the head of d's translation.
const textProject = "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n"

// textErrors are expressions with an error, over solo, which a new key solo would name at source in a source and at text in a
// translated text; "" where that word has the error, or names nothing in scope, so that none changes in silence.
var textErrors = []struct{ name, solo, expr, source, text string }{
	{"a value", "let solo: Int = 3\n", "place(solo)", "", "d/fr.canon:4:25"},
	{"a map's key", "let solo: Int = 3\n", "len({ solo: 1 })", "", "d/fr.canon:4:25"},
	{"an optional", "let solo: ref waves? = one\n", "place(solo)", "", "d/fr.canon:4:25"},
	{"an optional, a map's key", "let solo: ref waves? = one\n", "len({ solo: 1 })", "", "d/fr.canon:4:25"},
	{"a key", "let solo: Bool = true\n", "rooms.get(solo)?.n ?? 0", "", "d/fr.canon:4:29"},
	{"a valid word beside", "let solo: String = \"one\"\n", "rooms.hasKey(solo).str() + place(solo).str()", "d/d.canon:26:42", "d/fr.canon:4:32"},
	{"two words", "let solo: Int = 3\n", "place(solo) + len({ solo: 1 })", "", "d/fr.canon:4:25"},
	{"no name in scope", "", "place(solo)", "", ""},
	{"a function's name", "fn solo() -> Int { return 1 }\n", "place(solo)", "", "d/fr.canon:4:25"},
}

// API.md E3, I18N.md T2; DECISIONS 798: a word in error is left to the re-check in a source; in a translated text, whose errors
// are all at the interpolation, any word that names a value of its scope is refused to the key, in error or not.
func TestEditKeyTakesTextInError(t *testing.T) {
	t.Parallel()
	const check = "record R {\n  n: Int = 0\n  check ck: true else \"Bad%s\"\n}\n"
	for _, c := range textErrors {
		head := capturedWaves + "}\n\n" + ambiguousPlaceFn + capturedLen + "record Room {\n  wave: ref waves\n  n: Int = 0\n}\nlet rooms: [Room] keyed by wave = [{ wave: one }]\n" + c.solo
		textInError(t, c.name+", a source", c.source, map[string]string{capturedD: head + fmt.Sprintf(check, " {"+c.expr+"}")})
		textInError(t, c.name+", a text", c.text, map[string]string{capturedD: head + fmt.Sprintf(check, ""), "d/fr.canon": capturedHeads["d/fr.canon"] + "R.check.ck \"Faux {" + c.expr + "}\"\n"})
	}
}

// textInError adds the entry solo to files, which have an error: made for no place, else refused for the word at that place.
func textInError(t *testing.T, name, place string, files map[string]string) {
	t.Helper()
	files["project.canon"] = textProject
	p, _ := openLayers(t, files, nil)
	r, err := p.Check(context.Background())
	if err != nil || !slices.ContainsFunc(r.Findings, func(f canon.Finding) bool { return f.Severity == canon.SeverityError }) {
		t.Fatalf("%s: %v, want its word in error", name, err)
	}
	add := canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})
	if place != "" {
		capturedRefused(t, name, files, add, place+" would name the entry d:waves.solo")
		return
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{add}}); err != nil {
		t.Errorf("DECISIONS 798, %s: %v, want it mended", name, err)
	}
}

// API.md E3, I18N.md T2; DECISIONS 798: an error of the interpolation that goes away with the operation, that of a word which named
// nothing, hides no other word's change of value.
func TestEditKeyTakesTextBesideMendedError(t *testing.T) {
	t.Parallel()
	const decls = capturedWs + ambiguousPlaceFn + capturedLen + "record R {\n  n: Int = 0\n  check ck: true else \"Bad\"\n}\n"
	set := canon.Set("d:waves", canon.Source("{ one {}, two {}, solo {}, tri {} }"))
	for _, c := range []struct {
		name, solo, expr, place string
		op                      canon.Op
	}{
		{"another key of the operation", capturedSolo, "place(solo) + place(tri)", "d/fr.canon:4:25", set},
		{"the key itself", "", "place(solo) + [len({ solo: 1 }) for solo in ws].len()", "d/fr.canon:4:40", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})},
	} {
		files := map[string]string{"project.canon": textProject, capturedD: capturedWaves + "}\n\n" + c.solo + decls, "d/fr.canon": capturedHeads["d/fr.canon"] + "R.check.ck \"Faux {" + c.expr + "}\"\n"}
		capturedRefused(t, c.name, files, c.op, c.place+" would name the entry d:waves.solo")
	}
}

// textRename is a rename of d:items.x to a word that the text at @ reads as another ref of its scope, bare.
type textRename struct {
	name, to string
	files    map[string]string
}

const (
	textCheck  = "check cc: d.items.len() > 0 else \"Bad\"\n"
	textRecord = "record R {\n  a: ref items = \"y\"\n  check ck: true else \"Bad\"\n}\n"
	textCase   = "variant V {\n  box {\n    a: ref items = \"y\"\n  }\n  dot {}\n}\n"
	textFar    = "/// F.\npackage f\n\nimport d\n\n/// F1.\nlet f1: ref d.items = \"y\"\n"
)

// textRenames are such texts, where @ stands before the word x.
var textRenames = []textRename{
	{"an import of its source's file", "f1", map[string]string{"e/e.canon": "/// E.\npackage e\n\nimport d\nimport f { f1 }\n\n" + textCheck, "e/fr.canon": "check.cc \"Faux {d.pit(@x)}\"\n", "f/f.canon": textFar}},
	{"an import's alias of its source's file", "g", map[string]string{"e/e.canon": "/// E.\npackage e\n\nimport d\nimport f as g\n\n" + textCheck, "e/fr.canon": "check.cc \"Faux {d.pit(@x)}\"\n", "f/f.canon": textFar}},
	{"an import of another source file", "f1", map[string]string{"e/a.canon": "package e\n\nimport f { f1 }\n\nlet used: Int = f1.n\n", "e/e.canon": "/// E.\npackage e\n\nimport d\n\n" + textCheck, "e/fr.canon": "check.cc \"Faux {d.pit(@x)}\"\n", "f/f.canon": textFar}},
	{"an import of a source file after it", "f1", map[string]string{"e/e.canon": "/// E.\npackage e\n\nimport d\n\n" + textCheck, "e/fr.canon": "check.cc \"Faux {d.pit(@x)}\"\n", "e/z.canon": "package e\n\nimport f { f1 }\n\nlet used: Int = f1.n\n", "f/f.canon": textFar}},
	{"a view of an alias", "a", map[string]string{capturedD: textRecord + "type A = R\nview A {\n  title \"T {pit(@x)}\"\n}\n"}},
	{"a view of an alias of an alias", "a", map[string]string{capturedD: textRecord + "type A = R\ntype B = A\nview B {\n  title \"T {pit(@x)}\"\n}\n"}},
	{"a view of a case of an alias", "a", map[string]string{capturedD: textCase + "type A = V\nview A.box {\n  title \"T {pit(@x)}\"\n}\n"}},
	{"a text of a record", "a", map[string]string{capturedD: textRecord, "d/fr.canon": "R.check.ck \"Faux {pit(@x)}\"\n"}},
	{"a text of a record's view", "a", map[string]string{capturedD: textRecord + "view R {\n  title \"T\"\n}\n", "d/fr.canon": "R.title \"T {pit(@x)}\"\n"}},
}

// textItems are the table each textRename renames an entry of: its keys read from a file, or stated.
var textItems = map[string]string{"loaded": "load(\"items.json\")", "stated": "{\n  x { n: 1 }\n  y { n: 2 }\n}"}

// TYPES.md 3.3, I18N.md T1, API.md E11, E22; DECISIONS 496: a text is read in the scope of what it is the text of, with the imports
// of that one's file and the names of the type an alias is: a word one of them takes is a string there, and still names the entry.
func TestEditRenameTextQuotes(t *testing.T) {
	t.Parallel()
	for _, c := range textRenames {
		for kind, items := range textItems { //canon:unordered each its own project
			textRenamed(t, c, kind, c.project(items))
		}
	}
}

// project is c's files beside d's table items, stated as given.
func (c textRename) project(items string) map[string]string {
	head := "/// D.\npackage d\n\n/// Item.\nrecord Item {\n  /// N.\n  n: Int = 0\n}\n\n/// Items.\nlet items: table Item = " + items + "\n\n/// Pit.\nfn pit(r: ref items) -> Int { return r.n }\n"
	files := map[string]string{"project.canon": textProject, capturedD: head, "d/items.json": "{\n  \"x\": {\n    \"n\": 1\n  },\n  \"y\": {\n    \"n\": 2\n  }\n}\n"}
	for name, text := range c.files { //canon:unordered each its own file
		switch {
		case name == capturedD:
			text = head + "\n" + text
		case strings.HasSuffix(name, "/fr.canon"):
			text = capturedHeads[name] + text
		}
		files[name] = strings.Replace(text, "@x", "x", 1)
	}
	return files
}

// textRenamed makes c's rename on files, an error in none, and its Undo: the text's word becomes a string, and nothing is in error.
func textRenamed(t *testing.T, c textRename, kind string, files map[string]string) {
	t.Helper()
	capturedProject{name: c.name + ", " + kind}.analyzes(t, files)
	p, m := openLayers(t, files, nil)
	before := sources(m)
	res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename("d:items.x", canon.Key(c.to))}})
	if err != nil {
		t.Errorf("DECISIONS 496, %s, %s: %v", c.name, kind, err)
		return
	}
	if want := "pit(\"" + c.to + "\")"; !strings.Contains(strings.Join(slices.Collect(maps.Values(sources(m))), ""), want) {
		t.Errorf("DECISIONS 496, %s, %s: want %s in\n%s", c.name, kind, want, sources(m))
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Errorf("API.md E22, %s, %s: %v", c.name, kind, err)
	}
	back := sources(m)
	for name, text := range back { //canon:unordered each its own file
		back[name] = strings.Replace(text, "pit(\"x\")", "pit(x)", 1) // it stays a string (DECISIONS 496)
	}
	if diff := filesUnlike(before, back); diff != "" {
		t.Errorf("API.md E22, %s, %s, undone:%s", c.name, kind, diff)
	}
}
