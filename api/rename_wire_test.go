package canon_test

import (
	"context"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// wireHead opens every file of the wire cases.
const wireHead = "/// A.\npackage a\n\n"

// wireRecord is a record of one field `count`, loaded or emitted by the text after it.
func wireRecord(field, rest string) string {
	return wireHead + "/// R.\nrecord R {\n  /// C.\n  " + field + "\n}\n\n" + rest
}

// wireText is a `@text` fn c writing c.json from a value of type result, with an `emit text` when emit.
func wireText(result, value string, emit bool) string {
	fn := "/// C.\n@text(\"c.json\")\nexport fn c() -> " + result + " {\n  return " + value + "\n}\n"
	if !emit {
		return fn
	}
	return fn + "\nemit text { out: \"out\" }\n"
}

// roundTrip renames name to newName in a project of files, returns a/a.canon as written, and
// fails unless the Undo gives every file back byte for byte (API.md E37).
func roundTrip(t *testing.T, files map[string]string, name, newName string) string {
	after, _ := roundTripUndo(t, files, name, newName)
	return after
}

// roundTripUndo is roundTrip, with the name the Undo renamed back.
func roundTripUndo(t *testing.T, files map[string]string, name, newName string) (string, string) {
	t.Helper()
	files["project.canon"] = "project acme {\n  canon: \"0.2\"\n}\n"
	opts := project(files)
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	m, _ := opts.FS.(*memFS)
	res, err := renameOnce(p, name, newName)
	if err != nil {
		var found []canon.Finding
		if res != nil {
			found = res.Findings
		}
		t.Fatalf("%s -> %s: %v %+v", name, newName, err, found)
	}
	after := read(t, m, "a/a.canon")
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatalf("undo of %s: %v", name, err)
	}
	for f, text := range files { //canon:unordered each file is compared alone
		if got := read(t, m, f); got != text {
			t.Errorf("API.md E37, undo of %s: %s is %q, was %q", name, f, got, text)
		}
	}
	return after, res.Undo[0].Path
}

// API.md E34: the old wire name, merged first into an existing `@json(…)`, when a load (load.dir, load.csv), a
// data emit (json; ts embedded or types, not baked) or a `@text` result, with or without `emit text`
// (DECISIONS 549 (D-E34TEXT)), reaches the record, never through a ref, never beside `path:`; a String reaches none.
func TestRenameNameWireReach(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"merged", map[string]string{"a/a.canon": wireRecord("count: Duration @json(unit: s)", "/// V.\nlet v: R = load(\"v.json\")\n"), "a/v.json": "{\n  \"count\": 1\n}\n"}, "  total: Duration @json(\"count\", unit: s)\n"},
		{"load.dir", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: table R = load.dir(\"v/*.json\")\n"), "a/v/x.json": "{\n  \"count\": 1\n}\n"}, "  total: Int @json(\"count\")\n"},
		{"load.csv", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: [R] = load.csv(\"v.csv\", header: true)\n"), "a/v.csv": "count\n1\n"}, "  total: Int @json(\"count\")\n"},
		{"ts embedded", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: R = { count: 1 }\n\nemit ts { out: \"out/a.ts\", mode: embedded }\n")}, "  total: Int @json(\"count\")\n"},
		{"ts types", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: R = { count: 1 }\n\nemit ts { out: \"out/a.ts\", mode: types }\n")}, "  total: Int @json(\"count\")\n"},
		{"ts baked", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: R = { count: 1 }\n\nemit ts { out: \"out/a.ts\" }\n")}, "  total: Int\n"},
		{"through a ref", map[string]string{"a/a.canon": wireRecord("count: Int", "/// V.\nlet v: table R = { x { count: 1 } }\n\n/// H.\nrecord H {\n  /// P.\n  p: ref v\n}\n\n/// The h.\nlet h: H = load(\"h.json\")\n"), "a/h.json": "{\n  \"p\": \"x\"\n}\n"}, "  total: Int\n"},
		{"path", map[string]string{"a/a.canon": wireRecord("count: Int @json(path: \"a.b\")", "/// V.\nlet v: R = load(\"v.json\")\n"), "a/v.json": "{\n  \"a\": {\n    \"b\": 1\n  }\n}\n"}, "  total: Int @json(path: \"a.b\")\n"},
		// DECISIONS 549 (D-E34TEXT): the result type of a `@text` fn reaches as a load does.
		{"text record", map[string]string{"a/a.canon": wireRecord("count: Int", wireText("R", "{ count: 1 }", true))}, "  total: Int @json(\"count\")\n"},
		{"text list", map[string]string{"a/a.canon": wireRecord("count: Int", wireText("[R]", "[{ count: 1 }]", true))}, "  total: Int @json(\"count\")\n"},
		{"text optional", map[string]string{"a/a.canon": wireRecord("count: Int", wireText("R?", "{ count: 1 }", true))}, "  total: Int @json(\"count\")\n"},
		{"text without emit text", map[string]string{"a/a.canon": wireRecord("count: Int", wireText("R", "{ count: 1 }", false))}, "  total: Int @json(\"count\")\n"},
		{"text String", map[string]string{"a/a.canon": wireRecord("count: Int", wireText("String", "\"1\"", true))}, "  total: Int\n"},
	}
	for _, c := range cases {
		if got := roundTrip(t, c.files, "a:R.count", "total"); !strings.Contains(got, c.want) {
			t.Errorf("API.md E34, %s: no %q in\n%s", c.name, c.want, got)
		}
	}
}

// API.md E34: a field `inline` on the wire, and a `pairs:` list, keep their text: no wire name.
func TestRenameNameWireExclusions(t *testing.T) {
	inline := wireHead + "/// K.\nvariant K {\n  /// A.\n  a {\n    /// N.\n    n: Int\n  }\n}\n\n/// R.\nrecord R {\n  /// K.\n  kind: K @json(inline)\n}\n\n/// V.\nlet v: R = load(\"v.json\")\n"
	if got := roundTrip(t, map[string]string{"a/a.canon": inline, "a/v.json": "{\n  \"kind\": \"a\",\n  \"n\": 1\n}\n"}, "a:R.kind", "sort"); !strings.Contains(got, "  sort: K @json(inline)\n") {
		t.Errorf("API.md E34, inline: %s", got)
	}
	pairs := wireHead + "/// P.\nrecord P {\n  /// K.\n  k: Int\n  /// W.\n  w: Int\n}\n\n/// R.\nrecord R {\n  /// Ps.\n  ps: [P](..=2) @json(pairs: [\"k{i}\", \"w{i}\"])\n}\n\n/// V.\nlet v: R = load(\"v.json\")\n"
	if got := roundTrip(t, map[string]string{"a/a.canon": pairs, "a/v.json": "{\n  \"k0\": 1,\n  \"w0\": 2\n}\n"}, "a:R.ps", "items"); !strings.Contains(got, "  items: [P](..=2) @json(pairs: [\"k{i}\", \"w{i}\"])\n") {
		t.Errorf("API.md E34, pairs: %s", got)
	}
}

// API.md E34, API.md E37: under `case: snake` a redundant `@json("max_players")` is kept by the
// rename, then dropped by the reverse rename, its default giving it back: the wire is unchanged.
func TestRenameNameRedundantWireName(t *testing.T) {
	src := wireHead + "/// S.\nrecord S @json(case: snake) {\n  /// Max.\n  maxPlayers: Int @json(\"max_players\")\n}\n\n/// The s.\nlet s: S = load(\"s.json\")\n"
	files := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n}\n", "a/a.canon": src, "a/s.json": "{\n  \"max_players\": 3\n}\n"}
	opts := project(files)
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	m, _ := opts.FS.(*memFS)
	ctx := context.Background()
	res, err := renameOnce(p, "a:S.maxPlayers", "cap")
	if err != nil || !strings.Contains(read(t, m, "a/a.canon"), "  cap: Int @json(\"max_players\")\n") {
		t.Fatalf("API.md E34: %v\n%s", err, read(t, m, "a/a.canon"))
	}
	if _, err := p.Edit(ctx, canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, m, "a/a.canon"); got != strings.Replace(src, " @json(\"max_players\")", "", 1) {
		t.Errorf("API.md E37: the redundant wire name is not dropped:\n%s", got)
	}
	v, err := p.Value(ctx, "a:s.maxPlayers")
	if err != nil || v.Text != "3" {
		t.Errorf("API.md E34: the wire reads %v, %v", v, err)
	}
}

// API.md E34, E37, DECISIONS 549 (D-E34TEXT): a `@text` result, of this package or an importer's, reaches a record
// through a list in a record, a table, a variant's case and a dependent field; a field carrying `@json` gets the old
// wire name merged first; each Undo gives the bytes back.
func TestRenameNameTextReachDepth(t *testing.T) {
	importer, alone := "/// B.\npackage b\n\nimport a\n\n", strings.TrimSuffix(wireRecord("count: Int", ""), "\n")
	inCase := "/// K.\nvariant K {\n  /// A.\n  a {\n    /// R.\n    r: R\n  }\n  /// B.\n  b\n}\n\n"
	variant := "/// K.\nvariant K {\n  /// A.\n  a {\n    /// C.\n    count: Int\n  }\n  /// B.\n  b\n}\n\n"
	dependent := "/// E.\nenum E { num, off }\n\n/// Ev.\nrecord Ev {\n  /// K.\n  k: E\n}\n\n/// Box.\ntype Box(e: Ev) = match e.k {\n  num => R\n  _ => Never\n}\n\n/// H.\nrecord H {\n  /// Ev.\n  ev: Ev\n  /// Box.\n  box: Box(ev)\n}\n\n"
	nested := "/// H.\nrecord H {\n  /// Rows.\n  rows: [R]\n}\n\n"
	cases := []struct {
		name, path, src, want string
		b                     string // b/b.canon, when not empty
	}{
		{"importer", "a:R.count", alone, "  total: Int @json(\"count\")\n", importer + wireText("[a.R]", "[{ count: 1 }]", true)},
		{"importer without emit text", "a:R.count", alone, "  total: Int @json(\"count\")\n", importer + wireText("[a.R]", "[{ count: 1 }]", false)},
		{"table", "a:R.count", wireRecord("count: Int", wireText("table R", "{ x { count: 1 } }", true)), "  total: Int @json(\"count\")\n", ""},
		{"record in a case", "a:R.count", wireRecord("count: Int", inCase+wireText("K", "a { r: { count: 1 } }", true)), "  total: Int @json(\"count\")\n", ""},
		{"nested", "a:R.count", wireRecord("count: Int", nested+wireText("H", "{ rows: [{ count: 1 }] }", true)), "  total: Int @json(\"count\")\n", ""},
		{"variant case", "a:K.a.count", wireHead + variant + wireText("K", "a { count: 1 }", true), "    total: Int @json(\"count\")\n", ""},
		{"dependent", "a:R.count", wireRecord("count: Int", dependent+wireText("H", "{ ev: { k: E.num }, box: R { count: 1 } }", true)), "  total: Int @json(\"count\")\n", ""},
		{"merged", "a:R.count", wireRecord("count: Duration @json(unit: s)", wireText("R", "{ count: 1s }", true)), "  total: Duration @json(\"count\", unit: s)\n", ""},
	}
	for _, c := range cases {
		files := map[string]string{"a/a.canon": c.src}
		if c.b != "" {
			files["b/b.canon"] = c.b
		}
		if got := roundTrip(t, files, c.path, "total"); !strings.Contains(got, c.want) {
			t.Errorf("API.md E34, DECISIONS 549, %s: no %q in\n%s", c.name, c.want, got)
		}
	}
}

// DECISIONS 549 (D-E34TEXT), CODEGEN.md 2.9: the file a `@text` result writes is byte for byte the same after the
// rename of a field it holds, and after its Undo (API.md E34, E37): a ref-only reach adds no `@json`, and the converse
// rule drops `@json("total")` on the rename to total, its Undo writing it back.
func TestRenameNameKeepsTextFile(t *testing.T) {
	refOnly := "/// V.\nlet v: table R = { x { count: 1 } }\n\n/// H.\nrecord H {\n  /// P.\n  p: ref v\n}\n\n"
	cases := []struct {
		name, field, rest, want, key string
	}{
		{"list", "count: Int", wireText("[R]", "[{ count: 1 }]", false), "  total: Int @json(\"count\")\n", "\"count\": 1"},
		{"ref only", "count: Int", refOnly + wireText("H", "{ p: x }", false), "  total: Int\n", "\"p\": \"x\""},
		{"converse", "count: Int @json(\"total\")", wireText("[R]", "[{ count: 1 }]", false), "  total: Int\n", "\"total\": 1"},
	}
	for _, c := range cases {
		src := wireRecord(c.field, c.rest) + "\nemit text { out: \"@out/t\" }\n"
		keepsText(t, c.name, src, c.want, c.key)
	}
}

// keepsText renames a:R.count to total in a project of src, wants want in a/a.canon and key in c.json, and the same
// c.json after the rename and after its Undo, which gives src back.
func keepsText(t *testing.T, name, src, want, key string) {
	t.Helper()
	fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": []byte(src)})
	p := openTierProject(t, fsys)
	before := buildText(t, p, fsys)
	res, err := renameOnce(p, "a:R.count", "total")
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got := read(t, fsys, "a/a.canon"); !strings.Contains(got, want) || !strings.Contains(before, key) {
		t.Errorf("API.md E34, %s: no %q in\n%s\nor no %q in %q", name, want, got, key, before)
	}
	if got := buildText(t, p, fsys); got != before {
		t.Errorf("DECISIONS 549, %s: after the rename c.json is %q, was %q", name, got, before)
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got := read(t, fsys, "a/a.canon"); got != src {
		t.Errorf("API.md E37, %s: after the Undo a/a.canon is\n%s\nwas\n%s", name, got, src)
	}
	if got := buildText(t, p, fsys); got != before {
		t.Errorf("API.md E37, %s: after the Undo c.json is %q, was %q", name, got, before)
	}
}

// buildText builds p's text target and returns the c.json it writes.
func buildText(t *testing.T, p *canon.Project, fsys *memFS) string {
	t.Helper()
	if _, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetText}}); err != nil {
		t.Fatal(err)
	}
	return read(t, fsys, "out/t/c.json")
}
