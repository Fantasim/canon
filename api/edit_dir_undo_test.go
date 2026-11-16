package canon_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// duAt is the load.dir reading d/ts at `t`; duGood, duSeven and duBad entry files under it: v 1,
// v 7, and v no Int (E7110), which leaves p:ts without a value (R6).
const (
	duAt    = "let ts: table T = load.dir(\"ts/*.json\", at: \"t\")\n"
	duGood  = "{\n  \"t\": {\n    \"v\": 1\n  }\n}\n"
	duSeven = "{\n  \"t\": {\n    \"v\": 7\n  }\n}\n"
	duBad   = "{\n  \"t\": {\n    \"v\": \"x\"\n  }\n}\n"
)

// duLaw is package d whose table a load.dir reads at `t`, b.json holding b.
func duLaw(b string) map[string]string {
	return map[string]string{"d/d.canon": dirRecord + duAt, "d/ts/a.json": duGood, "d/ts/b.json": b}
}

// API.md E19, E22, E23, N5, N6; DECISIONS 562: a load.dir with `at:` and no value is planned from
// each file's object at that path; a Remove deletes the file whatever it holds, and a new element
// is written nested so the load reads it back.
func TestEditPoisonedDirAt(t *testing.T) {
	law := duLaw(duBad)
	rows := []repairRow{
		{"Remove b", law, canon.Remove("d:ts.b"), false, map[string]string{"d/ts/b.json": lockNone}, nil},
		{"Set b.v", law, canon.Set("d:ts.b.v", canon.Int(5)), false, map[string]string{"d/ts/b.json": "{\n  \"t\": {\n    \"v\": 5\n  }\n}\n"}, nil},
		{"Set a.v", law, canon.Set("d:ts.a.v", canon.Int(5)), true, map[string]string{"d/ts/a.json": "{\n  \"t\": {\n    \"v\": 5\n  }\n}\n"},
			[]canon.Op{canon.Set("d:ts.a.v", canon.Source("1"))}},
		{"Set a", law, canon.Set("d:ts.a", canon.Obj{"v": canon.Int(7)}), true, map[string]string{"d/ts/a.json": duSeven},
			[]canon.Op{canon.Set("d:ts.a", canon.Source("{ v: 1 }"))}},
		{"Remove a", law, canon.Remove("d:ts.a"), true, map[string]string{"d/ts/a.json": lockNone},
			[]canon.Op{canon.AddEntry("d:ts", canon.Key("a"), canon.Source("{ v: 1 }"))}},
		{"AddEntry c", law, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), true,
			map[string]string{"d/ts/c.json": duSeven}, []canon.Op{canon.Remove("d:ts.c")}},
	}
	for _, r := range rows {
		repaired(t, "API.md E19", r)
	}
	// A file whose `at:` node is missing or no object, holding nothing else: Remove deletes it; a
	// field Set keeps the root's error.
	for _, b := range []string{"{}\n", "{\n  \"t\": 5\n}\n"} {
		repaired(t, "API.md N6", repairRow{"Remove, no object at t: " + b, duLaw(b), canon.Remove("d:ts.b"), false, map[string]string{"d/ts/b.json": lockNone}, nil})
		refusedTree(t, "API.md E19", duLaw(b), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Set("d:ts.b.v", canon.Int(5))}}, canon.ErrNoValue)
	}
	// Holding anything else, the Remove would lose it, which no Undo gives back: NotEditable
	// `format` naming it, nothing written (7.2). No valued twin has such a file.
	for _, c := range []struct{ b, detail string }{{"{\n  \"v\": 1\n}\n", "d/ts/b.json#/v"}, {"{\n  \"t\": 5,\n  \"x\": 1\n}\n", "d/ts/b.json#/x"}} {
		b, detail := c.b, c.detail
		p, m := openEdit(t, duLaw(b))
		before := pfTree(m)
		_, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Remove("d:ts.b")}})
		if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); !ok || ne.Reason != canon.ReasonFormat || ne.Detail != detail {
			t.Errorf("API.md 7.2, b %q: Remove: %v, want NotEditable format %s", b, err, detail)
		}
		sameTree(t, "API.md 7.2: nothing written", m, before)
	}
}

// API.md N6, 7.2; DECISIONS 562: a scalar standing where the `at:` path must go on is data a Remove
// would lose: NotEditable `format` naming it, nothing written; a file holding only the path, null,
// an empty container or the `at:` node itself, whatever it is, is deleted.
func TestEditPoisonedDirAtStray(t *testing.T) {
	law := func(at, b string) map[string]string {
		return map[string]string{"d/d.canon": dirRecord + "let ts: table T = load.dir(\"ts/*.json\", at: \"" + at + "\")\n", "d/ts/b.json": b}
	}
	for _, c := range []struct{ at, b, detail string }{
		{"t", "5\n", "d/ts/b.json#"}, {"t", "\"hello\"\n", "d/ts/b.json#"}, {"t.u", "{\n  \"t\": 5\n}\n", "d/ts/b.json#/t"},
	} {
		p, m := openEdit(t, law(c.at, c.b))
		before := pfTree(m)
		_, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Remove("d:ts.b")}})
		if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); !ok || ne.Reason != canon.ReasonFormat || ne.Detail != c.detail {
			t.Errorf("API.md 7.2, at %s, b %q: Remove: %v, want NotEditable format %s", c.at, c.b, err, c.detail)
		}
		sameTree(t, "API.md 7.2: nothing written", m, before)
	}
	for _, c := range []struct{ at, b string }{
		{"t", "null\n"}, {"t", "[]\n"}, {"t", "{\n  \"t\": null\n}\n"}, {"t", "{\n  \"t\": [\n    5\n  ]\n}\n"},
		{"t.u", "{\n  \"t\": {}\n}\n"}, {"t[0]", "{\n  \"t\": []\n}\n"}, {"t", "{\n  \"t\": \n"},
	} {
		repaired(t, "API.md N6", repairRow{"Remove, at " + c.at + ", b " + c.b, law(c.at, c.b), canon.Remove("d:ts.b"), false, map[string]string{"d/ts/b.json": lockNone}, nil})
	}
}

// API.md E19, N6, 7.2; DECISIONS 562: a Remove under `at:` that would delete data its file holds
// beside the `at:` object is NotEditable `format` naming that datum, writing nothing, as on the
// valued path; every other op writes inside the object and keeps that data (pins).
func TestEditPoisonedDirBeside(t *testing.T) {
	keep := ",\n  \"keep\": [\n    1,\n    2\n  ]"
	law := func(b string) map[string]string {
		l := duLaw(b)
		l["d/ts/a.json"] = duNested("{\n  \"v\": 1\n}", keep)
		return l
	}
	p, m := openEdit(t, law(duBad))
	before := pfTree(m)
	_, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Remove("d:ts.a")}})
	if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); !ok || ne.Reason != canon.ReasonFormat || ne.Detail != "d/ts/a.json#/keep" {
		t.Errorf("API.md 7.2: Remove a: %v, want NotEditable format d/ts/a.json#/keep", err)
	}
	sameTree(t, "API.md 7.2: nothing written", m, before)
	rows := []repairRow{
		{"Set a", law(duBad), canon.Set("d:ts.a", canon.Obj{"v": canon.Int(7)}), true,
			map[string]string{"d/ts/a.json": duNested("{\n  \"v\": 7\n}", keep)}, []canon.Op{canon.Set("d:ts.a", canon.Source("{ v: 1 }"))}},
		{"Set a.v", law(duBad), canon.Set("d:ts.a.v", canon.Int(7)), true,
			map[string]string{"d/ts/a.json": duNested("{\n  \"v\": 7\n}", keep)}, []canon.Op{canon.Set("d:ts.a.v", canon.Source("1"))}},
		{"Retire a", duStable(law)(duBad), canon.Retire("d:ts.a"), true,
			map[string]string{"d/ts/a.json": duNested("{\n  \"$retired\": true,\n  \"v\": 1\n}", keep)}, nil},
	}
	for _, r := range rows {
		repaired(t, "API.md E19", r)
	}
}

// API.md M9, E22, E23; DECISIONS 258, 562: a file in CRLF, normalized by the edit, is read at the
// spans its parse gives: each op applies on a table with no value, carries the old value the file
// states (12, never bytes a CR shifts), and its Undo gives back the normalized bytes.
func TestEditPoisonedCRLF(t *testing.T) {
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	aLF := "{\n  \"v\": 12,\n  \"w\": 4\n}\n"
	dir := dirLaw(dirBroken[1].content)
	dir["d/ts/a.json"] = crlf(aLF)
	fileLF := pfFile("  \"a\": {\n    \"v\": 12,\n    \"w\": 4\n  }", pfBX)
	file := pfLaw(crlf(fileLF))
	old := canon.Source("{ v: 12, w: 4 }")
	rows := []struct {
		law      map[string]string
		name, lf string
		op       canon.Op
		undo     []canon.Op
	}{
		{dir, "d/ts/a.json", aLF, canon.Set("d:ts.a.v", canon.Int(5)), []canon.Op{canon.Set("d:ts.a.v", canon.Source("12"))}},
		{dir, "d/ts/a.json", aLF, canon.Reset("d:ts.a.w"), []canon.Op{canon.Set("d:ts.a.w", canon.Source("4"))}},
		{dir, "d/ts/a.json", aLF, canon.Set("d:ts.a", canon.Obj{"v": canon.Int(9)}), []canon.Op{canon.Set("d:ts.a", old)}},
		{dir, "d/ts/a.json", aLF, canon.Remove("d:ts.a"), []canon.Op{canon.AddEntry("d:ts", canon.Key("a"), old)}},
		{file, "d/ts.json", fileLF, canon.Set("d:ts.a.v", canon.Int(5)), []canon.Op{canon.Set("d:ts.a.v", canon.Source("12"))}},
		{file, "d/ts.json", fileLF, canon.Set("d:ts.a", canon.Obj{"v": canon.Int(9)}), []canon.Op{canon.Set("d:ts.a", old)}},
		{file, "d/ts.json", fileLF, canon.Remove("d:ts.a"), []canon.Op{canon.AddEntry("d:ts", canon.Key("a"), old), canon.Move("d:ts.a", 0)}},
	}
	for _, r := range rows {
		why := "API.md M9, " + string(r.op.Kind) + " " + r.op.Path + " in " + r.name
		p, m := openEdit(t, r.law)
		normalized := edited(pfTree(m), map[string]string{r.name: r.lf})
		res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Normalize: true, Ops: []canon.Op{r.op}})
		if err != nil || !res.Applied {
			t.Errorf("%s: %+v, %v", why, res, err)
			continue
		}
		sameUndo(t, why, res.Undo, r.undo)
		if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: true, Ops: res.Undo}); err != nil {
			t.Errorf("%s: the Undo: %v", why, err)
		}
		sameTree(t, why+": after the Undo", m, normalized)
	}
	refusedTree(t, "API.md M9", dir, canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Set("d:ts.a.v", canon.Int(5))}}, canon.ErrNotCanonical)
}

// API.md E19, W2; DECISIONS 562: entries declared beside a JSON load keep the root's error on both
// routes, a load.dir's and a single file's: no op, AddEntry of a declared key included, is planned
// from the files alone.
func TestEditPoisonedEntryBeside(t *testing.T) {
	x := "package d\n\nentry ts.x { v: 3 }\n"
	dir := dirLaw(dirBroken[1].content)
	dir["d/x.canon"] = x
	file := pfLaw(pfBad)
	file["d/x.canon"] = x
	for _, law := range []map[string]string{dir, file} {
		for _, op := range []canon.Op{
			canon.AddEntry("d:ts", canon.Key("x"), canon.Obj{"v": canon.Int(4)}), canon.Set("d:ts.a.v", canon.Int(5)), canon.Remove("d:ts.a"),
		} {
			refusedTree(t, "API.md E19", law, canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
		}
	}
}

// API.md E23; DECISIONS 508, 562: under `at:`, an old value comes back in one form whether the
// table has a value or not.
func TestEditPoisonedDirAtUndoForm(t *testing.T) {
	for _, op := range []canon.Op{canon.Remove("d:ts.a"), canon.Set("d:ts.a.v", canon.Int(5)), canon.Set("d:ts.a", canon.Obj{"v": canon.Int(4)})} {
		e := canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}
		want, werr := undoOf(t, duLaw("{\n  \"t\": {\n    \"v\": 2\n  }\n}\n"), e)
		got, gerr := undoOf(t, duLaw(duBad), e)
		if werr != nil || gerr != nil || got != want {
			t.Errorf("API.md E23, %s %s: poisoned Undo %s (%v), valued %s (%v)", op.Kind, op.Path, got, gerr, want, werr)
		}
	}
}

// API.md N5, E22, E23; DECISIONS 562: in a table with a value read at `at:`, a new element file
// is nested in one object per name and one array per `[0]`, so the load reads it back and the
// edit checks clean; a Remove's Undo re-adds the file byte for byte.
func TestEditDirAtNested(t *testing.T) {
	two := "{\n  \"t\": {\n    \"v\": 2\n  }\n}\n"
	law := duLaw(two)
	repaired(t, "API.md N5", repairRow{"AddEntry c", law, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), false,
		map[string]string{"d/ts/c.json": duSeven}, []canon.Op{canon.Remove("d:ts.c")}})
	repaired(t, "API.md E23", repairRow{"Remove a", law, canon.Remove("d:ts.a"), false,
		map[string]string{"d/ts/a.json": lockNone}, []canon.Op{canon.AddEntry("d:ts", canon.Key("a"), canon.Source("{ v: 1 }"))}})
	deep := map[string]string{
		"d/d.canon":   dirRecord + "let ts: table T = load.dir(\"ts/*.json\", at: \"t.u[0]\")\n",
		"d/ts/a.json": "{\n  \"t\": {\n    \"u\": [\n      {\n        \"v\": 1\n      }\n    ]\n  }\n}\n",
	}
	repaired(t, "API.md N5", repairRow{"AddEntry under t.u[0]", deep, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), false,
		map[string]string{"d/ts/c.json": "{\n  \"t\": {\n    \"u\": [\n      {\n        \"v\": 7\n      }\n    ]\n  }\n}\n"}, []canon.Op{canon.Remove("d:ts.c")}})
	repaired(t, "API.md E23", repairRow{"Remove under t.u[0]", deep, canon.Remove("d:ts.a"), false,
		map[string]string{"d/ts/a.json": lockNone}, []canon.Op{canon.AddEntry("d:ts", canon.Key("a"), canon.Source("{ v: 1 }"))}})
}

// API.md N5; DECISIONS 562: a new element file cannot hold an element alone at an index other
// than 0, so that AddEntry is NotEditable `format`, writing nothing.
func TestEditDirAtIndexRefused(t *testing.T) {
	law := map[string]string{
		"d/d.canon":   dirRecord + "let ts: table T = load.dir(\"ts/*.json\", at: \"t[1]\")\n",
		"d/ts/a.json": "{\n  \"t\": [\n    {\n      \"v\": 0\n    },\n    {\n      \"v\": 1\n    }\n  ]\n}\n",
	}
	e := canon.Edit{Ops: []canon.Op{canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})}}
	refusedTree(t, "API.md N5", law, e, canon.ErrNotEditable)
	p, _ := openEdit(t, law)
	_, err := p.Edit(t.Context(), e)
	if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); !ok || ne.Reason != canon.ReasonFormat {
		t.Errorf("API.md N5: %v, want NotEditable format", err)
	}
}

// twin is a shape of a table with no value and of its valued twin: its law given b's text, bad
// for the table with no value, good for its twin; how b reads in the file (shown, nil for as
// given); a's path segment (key, "" for `.a`); and the layers the project is opened with.
type twin struct {
	name      string
	law       func(b string) map[string]string
	bad, good string
	shown     func(string) string
	key       string
	layers    []string
}

// text is b as it reads in sh's file.
func (sh twin) text(b string) string {
	if sh.shown == nil {
		return b
	}
	return sh.shown(b)
}

// path is the path of entry a in sh's table, with rest after it.
func (sh twin) path(rest string) string {
	if sh.key == "" {
		return "d:ts.a" + rest
	}
	return "d:ts" + sh.key + rest
}

// duRefusals are the errors an outcome names a refusal by.
var duRefusals = []error{canon.ErrNoValue, canon.ErrBadOp, canon.ErrNoPath, canon.ErrKeyExists, canon.ErrStableKey,
	canon.ErrNotCanonical, canon.ErrRejected, canon.ErrBadValue, canon.ErrInternal}

// openTwin opens editLaw with law's files beside it and layers active.
func openTwin(t *testing.T, law map[string]string, layers []string) (*canon.Project, *memFS) {
	t.Helper()
	files := maps.Clone(editLaw)
	maps.Copy(files, law)
	opts := project(files)
	opts.Layers = layers
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	m, _ := opts.FS.(*memFS)
	return p, m
}

// twinOutcome is what op does with AllowErrors to sh opened with b: the files of package d it
// leaves, bad read as good, and its Undo; or its refusal, with a NotEditable's reason and Detail.
func twinOutcome(t *testing.T, sh twin, b string, op canon.Op) string {
	t.Helper()
	p, m := openTwin(t, sh.law(b), sh.layers)
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{op}})
	if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); ok {
		return fmt.Sprintf("NotEditable %s %q", ne.Reason, ne.Detail)
	}
	if err != nil {
		if i := slices.IndexFunc(duRefusals, func(r error) bool { return errors.Is(err, r) }); i >= 0 {
			return "refused: " + duRefusals[i].Error()
		}
		return "error: " + err.Error()
	}
	var out strings.Builder
	tree := pfTree(m)
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		if strings.HasPrefix(name, "/law/d/") {
			fmt.Fprintf(&out, "%s = %q\n", name, strings.ReplaceAll(tree[name], sh.text(sh.bad), sh.text(sh.good)))
		}
	}
	undo, err := json.Marshal(res.Undo)
	return out.String() + string(undo) + fmt.Sprint(err)
}

// duWide is an entry object whose w is written: v 1, w 4.
const duWide = "{\n  \"v\": 1,\n  \"w\": 4\n}"

// duDir is package d whose table the load.dir call reads in dir, its files named by ext: a.json
// holding a, b.json its argument.
func duDir(call, dir, ext, a string) func(string) map[string]string {
	return func(b string) map[string]string {
		return map[string]string{"d/d.canon": dirRecord + "let ts: table T = " + call + "\n", "d/" + dir + "/a" + ext: a, "d/" + dir + "/b" + ext: b}
	}
}

// duNested is the object v nested at `t`, beside more members of its file.
func duNested(v, beside string) string {
	return "{\n  \"t\": " + strings.ReplaceAll(v, "\n", "\n  ") + beside + "\n}\n"
}

// nestKey is v, a JSON text, as the only member of an object, key.
func nestKey(key, v string) string {
	return "{\n  \"" + key + "\": " + strings.ReplaceAll(v, "\n", "\n  ") + "\n}"
}

// indent is s with every line indented by pad.
func indent(s, pad string) string { return pad + strings.ReplaceAll(s, "\n", "\n"+pad) }

// duStable is law made a stable table's, the lock holding a and b.
func duStable(law func(string) map[string]string) func(string) map[string]string {
	return func(b string) map[string]string {
		l := law(b)
		l["d/d.canon"] = strings.Replace(l["d/d.canon"], "let ts: table", "let ts: stable table", 1)
		l["d/canon.lock"] = "# canon.lock v1\ntable  d.ts  a\ntable  d.ts  b\n"
		return l
	}
}

// withoutLock is an outcome without its canon.lock line.
func withoutLock(o string) string {
	lines := strings.Split(o, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "/law/d/canon.lock = ") }), "\n")
}

// duFile is package d whose table a single file reads by call: name holding the object of a's
// member and the given b, laid out by wrap.
func duFile(call, name, a string, wrap func(string) string) func(string) map[string]string {
	return func(b string) map[string]string {
		return map[string]string{"d/d.canon": dirRecord + "let ts: table T = " + call + "\n", "d/" + name: wrap("{\n"+a+",\n"+b+"\n}") + "\n"}
	}
}

// duFileShapes are the single-file twins of TestEditPoisonedParity.
func duFileShapes() []twin {
	same := func(o string) string { return o }
	pad := func(p string) func(string) string { return func(s string) string { return indent(s, p) } }
	under := func(key string) func(string) string { return func(o string) string { return nestKey(key, o) } }
	items0 := func(o string) string { return "{\n  \"items\": [\n" + indent(o, "    ") + "\n  ]\n}" }
	two := func(o string) string {
		return strings.TrimSuffix(nestKey("x", o), "\n}") + ",\n  \"y\": {\n    \"z\": {\n      \"v\": 3\n    }\n  }\n}"
	}
	layered := func(b string) map[string]string {
		l := duFile("load(\"ts.json\")", "ts.json", pfA, same)(b)
		l["d/d.canon"] += "\n/// Cfg.\nlet cfg: T = { v: 1 }\n"
		l["d/dev.layer.canon"] = "package d\nlayer dev\n\namend cfg {\n  v: 2\n}\n"
		return l
	}
	twoLaw := func(b string) map[string]string {
		l := duFile("load(\"ts.json\", at: \"x\")", "ts.json", pfA, two)(b)
		l["d/d.canon"] += "\n/// Us.\nlet us: table T = load(\"ts.json\", at: \"y\")\n"
		return l
	}
	return []twin{
		{name: "file", law: duFile("load(\"ts.json\")", "ts.json", pfA, same)},
		{name: "file at items", law: duFile("load(\"ts.json\", at: \"items\")", "ts.json", pfA, under("items")), shown: pad("  ")},
		{name: "file at items[0]", law: duFile("load(\"ts.json\", at: \"items[0]\")", "ts.json", pfA, items0), shown: pad("    ")},
		{name: "file on a hidden path", law: duFile("load(\".h/ts.json\")", ".h/ts.json", pfA, same)},
		{name: "file named .JSON", law: duFile("load(\"ts.JSON\")", "ts.JSON", pfA, same)},
		{name: "file, key a/b", law: duFile("load(\"ts.json\")", "ts.json", strings.Replace(pfA, `"a"`, `"a/b"`, 1), same), key: `["a/b"]`},
		{name: "file, key é", law: duFile("load(\"ts.json\")", "ts.json", strings.Replace(pfA, `"a"`, `"é"`, 1), same), key: `["é"]`},
		{name: "two tables in one file", law: twoLaw, shown: pad("  ")},
		{name: "file, layer active", law: layered, layers: []string{"dev"}},
		{name: "file, stable", law: duStable(duFile("load(\"ts.json\")", "ts.json", pfA, same))},
		{name: "file at items, stable", law: duStable(duFile("load(\"ts.json\", at: \"items\")", "ts.json", pfA, under("items"))), shown: pad("  ")},
	}
}

// duShapes are the twins TestEditPoisonedParity compares, by the load reading them.
func duShapes() []twin {
	shapes := duFileShapes()
	for i := range shapes {
		shapes[i].bad, shapes[i].good = pfBX, "  \"b\": {\n    \"v\": 2\n  }"
	}
	goodB, goodT := "{\n  \"v\": 2\n}\n", duNested("{\n  \"v\": 2\n}", "")
	keep := ",\n  \"keep\": [\n    1,\n    2\n  ]"
	atT := duDir("load.dir(\"ts/*.json\", at: \"t\")", "ts", ".json", duNested(duWide, keep))
	xy := func(v string) string { return nestKey("x", nestKey("y", v)) + "\n" }
	tu0 := func(v string) string { return nestKey("t", nestKey("u", "[\n"+indent(v, "  ")+"\n]")) + "\n" }
	dir := duDir("load.dir(\"ts/*.json\")", "ts", ".json", duWide+"\n")
	bv, gv := "{\n  \"v\": \"x\"\n}", "{\n  \"v\": 2\n}"
	shapes = append(shapes, drShapes(dirBroken[1].content, goodB)...)
	return append(shapes,
		twin{name: "dir", law: dir, bad: dirBroken[1].content, good: goodB},
		twin{name: "dir at t", law: duDir("load.dir(\"ts/*.json\", at: \"t\")", "ts", ".json", duNested(duWide, "")), bad: duBad, good: goodT},
		twin{name: "dir at t, data beside", law: atT, bad: duBad, good: goodT},
		twin{name: "dir at x.y", law: duDir("load.dir(\"ts/*.json\", at: \"x.y\")", "ts", ".json", xy(duWide)), bad: xy(bv), good: xy(gv)},
		twin{name: "dir at t.u[0]", law: duDir("load.dir(\"ts/*.json\", at: \"t.u[0]\")", "ts", ".json", tu0(duWide)), bad: tu0(bv), good: tu0(gv)},
		twin{name: "dir on a hidden path", law: duDir("load.dir(\".ts/*.json\")", ".ts", ".json", duWide+"\n"), bad: dirBroken[1].content, good: goodB},
		twin{name: "dir named .JSON", law: duDir("load.dir(\"ts/*.JSON\")", "ts", ".JSON", duWide+"\n"), bad: dirBroken[1].content, good: goodB},
		twin{name: "dir, stable", law: duStable(dir), bad: dirBroken[1].content, good: goodB},
		twin{name: "dir at t, data beside, stable", law: duStable(atT), bad: duBad, good: goodT},
	)
}

// duExcept are the rows where the routes differ, by shape and operation, turning the valued twin's
// outcome into the one with no value.
var duExcept = map[string]func(string) string{
	// E23: the new id was never locked (E20), so the inverse is a Remove, not a Retire.
	"file, stable/addEntry":                  neverLocked,
	"file at items, stable/addEntry":         neverLocked,
	"dir, stable/addEntry":                   neverLocked,
	"dir at t, data beside, stable/addEntry": neverLocked,
	// The valued path fails with ErrInternal on c.JSON (a bug outside DECISIONS 562, reported);
	// with no value, 474's Undo check meets that file's `format` refusal first.
	"dir named .JSON/addEntry": func(string) string { return "NotEditable format \"\"" },
	// The valued path writes a Remove of a key no AddEntry takes (not a word) with an Undo that
	// fails ErrBadValue (a bug outside DECISIONS 562, reported); with no value, 474 refuses it.
	"file, key a/b/remove": badKey,
	"file, key é/remove":   badKey,
}

// badKey is the refusal of an edit whose Undo would re-add a key that is no word (DECISIONS 474).
func badKey(string) string { return "refused: " + canon.ErrBadValue.Error() }

// neverLocked is an AddEntry's outcome with its Retire inverse a Remove (API.md E23).
func neverLocked(o string) string { return strings.Replace(o, `"op":"retire"`, `"op":"remove"`, 1) }

// noLockLine reports a row whose canon.lock is not compared: a Retire or AddEntry of a stable
// table, whose entry does not evaluate under AllowErrors and so gets no lock line (API.md E20;
// DECISIONS 508).
func noLockLine(sh twin, op canon.Op) bool {
	return strings.HasSuffix(sh.name, ", stable") && (op.Kind == canon.OpRetire || op.Kind == canon.OpAddEntry)
}

// API.md E19, E22, E23, N4, 7.2; DECISIONS 508, 562: an operation on a table with no value gives what
// it gives on its valued twin: the same files bar the poison, the same Undo, or the same refusal
// with the same Detail, but for the rows of duExcept and noLockLine.
func TestEditPoisonedParity(t *testing.T) {
	for _, sh := range duShapes() {
		ops := []canon.Op{
			canon.Remove(sh.path("")), canon.Set(sh.path(".v"), canon.Int(5)), canon.Set(sh.path(""), canon.Obj{"v": canon.Int(9)}),
			canon.Reset(sh.path(".w")), canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), canon.Move(sh.path(""), 1),
			canon.Retire(sh.path("")),
		}
		for _, op := range ops {
			want, got := twinOutcome(t, sh, sh.good, op), twinOutcome(t, sh, sh.bad, op)
			if noLockLine(sh, op) {
				want, got = withoutLock(want), withoutLock(got)
			}
			if ex, ok := duExcept[sh.name+"/"+string(op.Kind)]; ok {
				want = ex(want)
			}
			if got != want {
				t.Errorf("API.md E19, %s, %s %s:\npoisoned %s\nvalued   %s", sh.name, op.Kind, op.Path, got, want)
			}
		}
	}
}
