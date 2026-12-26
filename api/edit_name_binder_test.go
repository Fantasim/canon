package canon_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// capturedProject is a project whose word solo, where @ stands, names a value of its scope: its files by path, d/d.canon's
// text following waves, a package's head left out, and e importing d.
type capturedProject struct {
	name  string
	files map[string]string
	lone  bool // with an entry solo its word names nothing its place holds, an error
}

// Files of a capturedProject, and what several declare.
const (
	capturedD     = "d/d.canon"
	capturedE     = "e/e.canon"
	capturedLayer = "d/dev.layer.canon"
	capturedRooms = "record Room {\n  wave: ref waves\n  n: Int = 0\n}\nlet rooms: [Room] keyed by wave = [{ wave: one, n: 1 }, { wave: two, n: 2 }]\n"
	capturedText  = "let solo: String = \"one\"\n"
	capturedWs    = "let ws: [ref waves] = [two]\n"
	capturedPd    = "enum Kind { ka, kb }\ntype Pd(k: Kind) = match k {\n  ka => ref waves\n  kb => String\n}\nrecord Dp {\n  k: Kind\n  m: {Pd(k): Int}\n}\n"
	capturedLen   = "fn len(m: {ref waves: Int}) -> Int { return m.len() }\n"
)

// capturedHeads open a file of a capturedProject.
var capturedHeads = map[string]string{
	capturedE: "/// E.\npackage e\n\nimport d\n\n", capturedLayer: "package d\nlayer dev\n\n",
	"e/dev.layer.canon": "package e\nlayer dev\n\n", "d/fr.canon": "package d\ntranslation fr\n\n", "e/fr.canon": "package e\ntranslation fr\n\n",
}

// capturedKeys are places a ref is asked for by another type's value: a key read at its chain's leaf.
var capturedKeys = []capturedProject{
	{"a String key asked of a keyed list", map[string]string{capturedD: capturedRooms + capturedText + "let named: Bool = rooms.hasKey(@solo)\n"}, false},
	{"a String key got", map[string]string{capturedD: capturedRooms + capturedText + "let named: Int = rooms.get(@solo)?.n ?? 9\n"}, false},
	{"a String key indexed", map[string]string{capturedD: capturedRooms + capturedText + "let named: Int = rooms[@solo].n\n"}, true},
	{"a String key found", map[string]string{capturedD: capturedRooms + capturedText + "let named: Int? = rooms.find(@solo)?.n\n"}, false},
	{"a const as a key", map[string]string{capturedD: capturedRooms + "const solo = \"one\"\nlet named: Bool = rooms.hasKey(@solo)\n"}, false},
	{"another package's String key", map[string]string{capturedD: capturedRooms, capturedE: capturedText + "let named: Bool = d.rooms.hasKey(@solo)\n"}, false},
	{"a layer path's String key", map[string]string{capturedD: capturedRooms + capturedText, capturedLayer: "amend rooms {\n  [@solo].n: 5\n}\n"}, true},
	{"a map's word key, a computed type", map[string]string{capturedD: capturedPd + "let solo: ref waves = waves.two\nlet named: Dp = { k: ka, m: { @solo: 1 } }\n"}, false},
	{"a map's key, a computed type", map[string]string{capturedD: capturedPd + "let solo: ref waves = waves.two\nlet named: Dp = { k: ka, m: { (@solo): 1 } }\n"}, false},
}

// capturedBinders bind solo in each way the grammar has whose value may be a ref (GRAMMAR.md 5.3 to 5.11), in every kind of file.
var capturedBinders = []capturedProject{
	{"a comprehension's variable", map[string]string{capturedD: capturedWs + "let named: [{ref waves: Int}] = [{ @solo: 1 } for solo in ws]\n"}, false},
	{"a comprehension's second variable", map[string]string{capturedD: "let ws: {String: ref waves} = { \"a\": two }\nlet named: [{ref waves: Int}] = [{ @solo: 1 } for k, solo in ws]\n"}, false},
	{"a comprehension's let", map[string]string{capturedD: capturedWs + "let named: [{ref waves: Int}] = [{ @solo: 1 } for w in ws let solo = w]\n"}, false},
	{"a map comprehension's variable", map[string]string{capturedD: capturedLen + "let ws: {ref waves: ref waves} = { one: two }\nlet named: {ref waves: Int} = { k: len({ @solo: 1 }) for k, solo in ws }\n"}, false},
	{"a lambda's parameter", map[string]string{capturedD: capturedWs + capturedLen + "let named: [Int] = ws.map(solo => len({ @solo: 1 }))\n"}, false},
	{"a test's let", map[string]string{capturedD: "test \"t\" {\n  let solo: ref waves = two\n  let m: {ref waves: Int} = { @solo: 1 }\n  expect m.len() == 1\n}\n"}, false},
	{"a check's for", map[string]string{capturedD: capturedWs + "check {\n  for solo in ws {\n    let m: {ref waves: Int} = { @solo: 1 }\n    if m.len() > 1 {\n      fail(m, \"x\")\n    }\n  }\n}\n"}, false},
	{"a comprehension in a check", map[string]string{capturedD: capturedWs + capturedLen + "check [len({ @solo: 1 }) for solo in ws].len() == 1 else \"x\"\n"}, false},
	{"a function's var", map[string]string{capturedD: "fn f(n: Int) -> {ref waves: Int} {\n  var solo: ref waves = waves.one\n  solo = waves.two\n  return { @solo: n }\n}\nlet named: {ref waves: Int} = f(1)\n"}, false},
	{"a method's parameter", map[string]string{capturedD: "record Q {\n  n: Int = 1\n  fn f(self, solo: ref waves) -> {ref waves: Int} { return { @solo: n } }\n}\nlet q: Q = {}\nlet named: {ref waves: Int} = q.f(waves.two)\n"}, false},
	{"a view's field", map[string]string{capturedD: capturedLen + "record Q {\n  solo: ref waves = two\n}\nlet named: Q = {}\nview Q {\n  title \"{len({ @solo: 1 })}\"\n}\n"}, false},
	{"a check's message", map[string]string{capturedD: capturedLen + "record Q {\n  solo: ref waves = two\n  check c: solo.n == 0 else \"{len({ @solo: 1 })}\"\n}\nlet named: Q = {}\n"}, false},
	{"another package's layer", map[string]string{capturedE: "record Q { ms: [{ref d.waves: Int}] = [] }\nlet ws: [ref d.waves] = [d.waves.two]\nlet named: Q = {}\n",
		"e/dev.layer.canon": "amend named {\n  ms: [{ @solo: 1 } for solo in ws]\n}\n"}, false},
	{"another package's translation", map[string]string{capturedE: "fn len(m: {ref d.waves: Int}) -> Int { return m.len() }\nrecord Q {\n  solo: ref d.waves = d.waves.two\n  check c: solo.n == 0 else \"x\"\n}\nlet named: Q = {}\n",
		"e/fr.canon": "Q.check.c \"{len({ @solo: 1 })}\"\n"}, false},
	{"another package's translation, a binder", map[string]string{capturedE: "fn len(m: {ref d.waves: Int}) -> Int { return m.len() }\nlet ws: [ref d.waves] = [d.waves.two]\nrecord Q {\n  n: Int = 0\n  check c: n == 0 else \"x\"\n}\nlet named: Q = {}\n",
		"e/fr.canon": "Q.check.c \"{ws.map(solo => len({ @solo: 1 })).len()}\"\n"}, false},
	{"another package's comprehension", map[string]string{capturedE: "let ws: [ref d.waves] = [d.waves.two]\nlet named: [{ref d.waves: Int}] = [{ @solo: 1 } for solo in ws]\n"}, false},
	{"another package's test", map[string]string{capturedE: "test \"t\" {\n  let solo: ref d.waves = d.waves.two\n  let m: {ref d.waves: Int} = { @solo: 1 }\n  expect m.len() == 1\n}\n"}, false},
	{"another package's check", map[string]string{capturedE: "let ws: [ref d.waves] = [d.waves.two]\ncheck {\n  for solo in ws {\n    let m: {ref d.waves: Int} = { @solo: 1 }\n    if m.len() > 1 {\n      fail(m, \"x\")\n    }\n  }\n}\n"}, false},
}

// project is c's files, waves holding entries more, and the place of @solo in them as a refusal names it.
func (c capturedProject) project(t *testing.T, more string) (map[string]string, string) {
	t.Helper()
	files, want := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n", capturedD: capturedWaves + more + "}\n"}, ""
	for name, text := range c.files { //canon:unordered one file holds the mark
		switch {
		case name == capturedD:
			text = capturedWaves + more + "}\n\n" + text
		default:
			text = capturedHeads[name] + text
		}
		if at := strings.Index(text, "@solo"); at >= 0 {
			before := text[:at]
			text, want = before+text[at+1:], fmt.Sprintf("%s:%d:%d would name the entry d:waves.solo", name, strings.Count(before, "\n")+1, at-strings.LastIndex(before, "\n"))
		}
		files[name] = text
	}
	if want == "" {
		t.Fatalf("%s: no word is marked", c.name)
	}
	return files, want
}

// analyzes checks that c's project, its entry solo there, builds with no error: nothing hides its word from the edit.
func (c capturedProject) analyzes(t *testing.T, files map[string]string) {
	t.Helper()
	p, _ := openLaw(t, files)
	r, err := p.Check(context.Background())
	if err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
	for _, f := range r.Findings {
		if f.Severity == canon.SeverityError {
			t.Errorf("%s: %s %s:%d:%d %s", c.name, f.Code, f.File, f.Line, f.Col, f.Message)
		}
	}
}

// TYPES.md 4.1, 3.3, API.md E3, E11, E22; DECISIONS 798: the word is one the new key takes whatever type its value has where a
// key read at its leaf or a branch of a computed type takes it, and whatever binds it, in a source, a layer or a translation, of
// the table's package or of one importing it; and it is what an entry taken away hides.
func TestEditKeyCapturesBoundName(t *testing.T) {
	t.Parallel()
	for _, c := range slices.Concat(capturedKeys, capturedBinders) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files, want := c.project(t, "")
			c.analyzes(t, files)
			for _, op := range []canon.Op{
				canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}),
				canon.Rename("d:waves.one", canon.Key("solo")),
				canon.Set("d:waves", canon.Source("{ one {}, two {}, solo {} }")),
			} {
				capturedRefused(t, c.name, files, op, want)
			}
			if c.lone {
				return
			}
			files, want = c.project(t, "  solo {}\n")
			c.analyzes(t, files)
			for _, op := range []canon.Op{canon.Remove("d:waves.solo"), canon.Set("d:waves", canon.Source("{ one {}, two {} }"))} {
				capturedRefused(t, c.name, files, op, want+" its Undo brings back")
			}
		})
	}
}

// API.md E17a, E3; DECISIONS 798: what the edit answers is the same whether or not the project read the importing package before.
func TestEditKeyCapturesReadOrNot(t *testing.T) {
	t.Parallel()
	for _, c := range capturedBinders {
		files, want := c.project(t, "")
		if files[capturedE] == "" {
			continue
		}
		fresh, _ := openLaw(t, files)
		read, _ := openLaw(t, files)
		if _, err := read.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		for i, p := range []*canon.Project{fresh, read} {
			_, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})}})
			if pe, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok || pe.Detail != want {
				t.Errorf("API.md E3, %s, read %d times before: %v, want ErrNameClash, %q", c.name, i, err, want)
			}
		}
	}
}

// API.md E22; DECISIONS 798: an edit that takes away the entry a bound word names is refused, or written with an Undo the project
// takes, which gives every file back: never written with one it refuses, nor failed for want of one.
func TestEditUncoversBoundNameUndone(t *testing.T) {
	t.Parallel()
	for _, c := range slices.Concat(capturedKeys, capturedBinders) {
		files, _ := c.project(t, "  solo {}\n")
		remove, add := canon.Remove("d:waves.solo"), canon.AddEntry("d:waves", canon.Key("four"), canon.Obj{})
		for _, ops := range [][]canon.Op{{remove}, {remove, add}, {add, remove}} {
			if fault := undoFault(t, files, canon.Edit{Ops: ops}); fault != "" {
				t.Errorf("API.md E22, %s, %d operations: %s", c.name, len(ops), fault)
			}
			if fault := undoFault(t, files, canon.Edit{Ops: ops, AllowErrors: true}); fault != "" {
				t.Errorf("API.md E22, %s, %d operations, AllowErrors: %s", c.name, len(ops), fault)
			}
		}
	}
}

// undoFault is what is wrong with e on a project of files: it fails otherwise than refused, or its Undo does not give every file back.
func undoFault(t *testing.T, files map[string]string, e canon.Edit) string {
	t.Helper()
	p, opts := openLaw(t, files)
	m, _ := opts.FS.(*memFS)
	before := sources(m)
	res, err := p.Edit(context.Background(), e)
	switch {
	case errors.Is(err, canon.ErrNameClash), errors.Is(err, canon.ErrRejected):
		return ""
	case err != nil:
		return err.Error()
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo, AllowErrors: true}); err != nil {
		return "its Undo is refused: " + err.Error()
	}
	if !maps.Equal(before, sources(m)) {
		return "its Undo does not give every file back"
	}
	return ""
}

// DECISIONS 496, TYPES.md 3.3, 4.1; API.md E11: a renamed key is written as a string wherever a name of its word is in scope,
// whatever binds it: a loaded table's keys come after the names in scope, so the bare word would be that name.
func TestEditRenamePrintsBesideBinder(t *testing.T) {
	t.Parallel()
	const items = "let items: table Wave = load(\"items.json\")\nfn size(m: {ref items: Int}) -> Int { return m.len() }\nlet xs: [ref items] = [items.x]\n"
	const checked = "  check c: n == 0 else \"x\"\n}\nlet named: Q = {}\n"
	for _, c := range []struct{ name, body, file, text string }{
		{"a comprehension's variable", "let named: [Int] = [size({ y: 1 }) for solo in xs]\n", "", ""},
		{"a comprehension's let", "let named: [Int] = [size({ y: 1 }) for w in xs let solo = w]\n", "", ""},
		{"a map comprehension's variable", "let named: {String: Int} = { \"a\": size({ y: 1 }) for solo in xs }\n", "", ""},
		{"a test's let", "test \"t\" {\n  let solo: ref items = items.x\n  expect size({ y: 1 }) == 1\n}\n", "", ""},
		{"a check's for", "check {\n  for solo in xs {\n    if size({ y: 1 }) > 1 {\n      fail(xs, \"x\")\n    }\n  }\n}\n", "", ""},
		{"a layer's comprehension", "record Q {\n  ms: [{ref items: Int}] = []\n}\nlet named: Q = {}\n", capturedLayer, "amend named {\n  ms: [{ y: 1 } for solo in xs]\n}\n"},
		{"a translation's lambda", "record Q {\n  n: Int = 0\n" + checked, "d/fr.canon", "Q.check.c \"{xs.map(solo => size({ y: 1 })).len()}\"\n"},
		{"a translation of a record's check", "record Q {\n  n: Int = 0\n  solo: Int = 0\n" + checked, "d/fr.canon", "Q.check.c \"{size({ y: 1 })}\"\n"},
	} {
		files := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n", "d/items.json": "{\n  \"x\": {},\n  \"y\": {}\n}\n", capturedD: capturedWaves + "}\n\n" + items + c.body}
		if c.file != "" {
			files[c.file] = capturedHeads[c.file] + c.text
		}
		p, opts := openLaw(t, files)
		if _, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename("d:items.y", canon.Key("solo"))}}); err != nil {
			t.Errorf("DECISIONS 496, %s: %v", c.name, err)
			continue
		}
		m, _ := opts.FS.(*memFS)
		if all := strings.Join(slices.Collect(maps.Values(sources(m))), ""); !strings.Contains(all, "{ \"solo\": 1 }") {
			t.Errorf("DECISIONS 496, %s: no { \"solo\": 1 } in\n%s", c.name, all)
		}
	}
}

// API.md M9, E21; DECISIONS 485: an edit of a file that does not parse is refused with the file's syntax error, at its place, and
// not by a check of the Undo it would have.
func TestEditUnparsedKeepsSyntaxError(t *testing.T) {
	t.Parallel()
	names := "  solo {}\n}\n\n" + capturedSolo + "let named: ref waves = solo\n\n/// Bad.\nlet bad: Int =\n"
	files := map[string]string{"project.canon": editLaw["project.canon"], capturedD: capturedWaves + names}
	for _, ops := range [][]canon.Op{
		{canon.Remove("d:waves.solo")},
		{canon.Set("d:waves", canon.Source("{ one {}, two {} }"))},
		{canon.Remove("d:waves.solo"), canon.Remove("d:waves.one")},
	} {
		p, opts := openLaw(t, files)
		m, _ := opts.FS.(*memFS)
		before := sources(m)
		_, err := p.Edit(context.Background(), canon.Edit{Ops: ops, AllowErrors: true})
		var se *canon.SyntaxError
		if !errors.As(err, &se) || !errors.Is(err, canon.ErrSyntax) || len(se.Findings) == 0 || se.Findings[0].File != capturedD {
			t.Errorf("API.md M9, E21, %d operations, %s: %v, want the syntax error of %s", len(ops), ops[0].Kind, err, capturedD)
		}
		if !maps.Equal(before, sources(m)) {
			t.Errorf("API.md E21, %d operations, %s: a refused edit wrote a file", len(ops), ops[0].Kind)
		}
	}
}
