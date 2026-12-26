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
	"github.com/fantasim/canonlang/internal/diag"
)

// capturedWaves is package d's head, up to the entries of waves, which hold no solo.
const capturedWaves = "/// D.\npackage d\n\n/// Wave.\nrecord Wave {\n  /// N.\n  n: Int = 0\n}\n\n/// Waves.\nlet waves: table Wave = {\n  one {}\n  two {}\n"

// capturedPlace is a project whose word solo, where @ stands, names a value of its scope: the declarations after waves,
// the lines of a layer, and the declarations of a package importing d.
type capturedPlace struct{ name, decls, layer, other string }

const (
	capturedSolo = "let solo: ref waves = two\n"
	capturedKind = "enum Kind { wave, count }\ntype Aim(k: Kind) = match k {\n  wave => ref waves\n  count => Int\n}\nrecord Q {\n  k: Kind\n  aim: Aim(k)\n}\n"
)

var capturedPlaces = []capturedPlace{
	{"a let", capturedSolo + "let named: ref waves = @solo\n", "", ""},
	{"a let, an entry's copy in scope", "let solo: Wave = waves.two\nlet named: ref waves = @solo\n", "", ""},
	{"an optional", capturedSolo + "let named: ref waves? = @solo\n", "", ""},
	{"a union", capturedSolo + "let named: ref waves | \"all\" = @solo\n", "", ""},
	{"a list", capturedSolo + "let named: [ref waves] = [one, @solo]\n", "", ""},
	{"a map's key", capturedSolo + "let named: {ref waves: Int} = { @solo: 1 }\n", "", ""},
	{"a map's value", capturedSolo + "let named: {String: ref waves} = { \"a\": @solo }\n", "", ""},
	{"a field", "record Q { w: ref waves }\n" + capturedSolo + "let named: Q = { w: @solo }\n", "", ""},
	{"a computed type", capturedKind + capturedSolo + "let named: Q = { k: wave, aim: @solo }\n", "", ""},
	{"a comparison", capturedSolo + "let x: ref waves = two\nlet named: Bool = x == @solo\n", "", ""},
	{"a membership", capturedSolo + "let xs: [ref waves] = [two]\nlet named: Bool = @solo in xs\n", "", ""},
	{"a function's body", capturedSolo + "fn f(n: Int) -> ref waves { return @solo }\nlet named: ref waves = f(1)\n", "", ""},
	{"a layer's value", capturedSolo + "let named: [ref waves] = [one]\n", "amend named {\n  [0]: @solo\n}\n", ""},
	{"a layer's key", capturedSolo + "let named: {ref waves: Int} = { two: 5 }\n", "amend named {\n  [@solo]: 7\n}\n", ""},
	{"another package", "", "", "let solo: ref d.waves = two\nlet named: ref d.waves = @solo\n"},
	{"another package, an entry's copy in scope", "", "", "let solo: d.Wave = d.waves.two\nlet named: ref d.waves = @solo\n"},
	{"another package's map's key, a parameter", "", "", "fn f(solo: ref d.waves) -> {ref d.waves: Int} { return { @solo: 1 } }\nlet named: {ref d.waves: Int} = f(d.waves.two)\n"},
	{"an imported name", "let solo: ref waves = two\n", "", "import d { solo }\n\nlet named: ref d.waves = @solo\n"},
	{"another package's optional parameter", "", "", "fn f(solo: ref d.waves?, x: ref d.waves) -> Bool { return x == @solo }\nlet named: Bool = f(d.waves.two, d.waves.two)\n"},
	{"an optional parameter compared", "fn f(solo: ref waves?, x: ref waves) -> Bool { return x == @solo }\nlet named: Bool = f(two, two)\n", "", ""},
	{"an optional field compared", "record Q {\n  solo: ref waves? = two\n  x: ref waves = two\n  fn same(self) -> Bool { return x == @solo }\n}\nlet q: Q = {}\nlet named: Bool = q.same()\n", "", ""},
	{"a map's key, a field in scope", "record Q {\n  solo: ref waves = two\n  m: {ref waves: Int} = { @solo: 1 }\n}\nlet named: Q = {}\n", "", ""},
	{"a map's key, a parameter in scope", "fn f(solo: ref waves) -> {ref waves: Int} { return { @solo: 1 } }\nlet named: {ref waves: Int} = f(waves.two)\n", "", ""},
	{"a map's key, a local in scope", "fn f(n: Int) -> {ref waves: Int} {\n  let solo: ref waves = waves.two\n  return { @solo: 1 }\n}\nlet named: {ref waves: Int} = f(1)\n", "", ""},
	{"a union's name in scope", "let solo: ref waves | \"all\" = \"all\"\nlet named: ref waves | \"all\" = @solo\n", "", ""},
}

// capturedFiles is place c's project, waves holding entries more, and where @solo stands in it.
func capturedFiles(t *testing.T, c capturedPlace, more string) (map[string]string, string) {
	t.Helper()
	files := map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": strings.TrimRight(capturedWaves+more+"}\n\n"+c.decls, "\n") + "\n"}
	if c.layer != "" {
		files["d/dev.layer.canon"] = "package d\nlayer dev\n\n" + c.layer
	}
	if c.other != "" {
		files["e/e.canon"] = "/// E.\npackage e\n\nimport d\n\n" + c.other
	}
	for name, text := range files { //canon:unordered one file holds the mark
		if at := strings.Index(text, "@solo"); at >= 0 {
			files[name] = strings.Replace(text, "@", "", 1)
			before := text[:at]
			return files, fmt.Sprintf("%s:%d:%d would name the entry d:waves.solo", name, strings.Count(before, "\n")+1, at-strings.LastIndex(before, "\n"))
		}
	}
	t.Fatalf("%s: no word is marked", c.name)
	return nil, ""
}

// capturedRefused checks that op on files is refused for the word want names, nothing written, with AllowErrors or not.
func capturedRefused(t *testing.T, name string, files map[string]string, op canon.Op, want string) {
	t.Helper()
	for _, allow := range []bool{false, true} {
		p, opts := openLaw(t, files)
		m, _ := opts.FS.(*memFS)
		before := sources(m)
		_, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{op}, AllowErrors: allow})
		if pe, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok || pe.Op != 0 || pe.Path != op.Path || pe.Detail != want {
			t.Errorf("API.md E3, E35, DECISIONS 798, %s, %s, AllowErrors %v: %v, want ErrNameClash at operation 0, %q", name, op.Kind, allow, err, want)
		}
		if !maps.Equal(before, sources(m)) {
			t.Errorf("API.md E35, %s, %s: a refused edit wrote a file", name, op.Kind)
		}
	}
}

// TYPES.md 4.1 step 1, API.md E3, E11, E35; DECISIONS 798: a bare word where a ref is expected names an entry of static key
// before a name in scope, so an operation that brings a key of a word read as such a name would change a value in silence: an
// AddEntry, a Rename and a Set of the table are refused, naming the word's place, wherever it stands.
func TestEditKeyCapturesName(t *testing.T) {
	t.Parallel()
	for _, c := range capturedPlaces {
		files, want := capturedFiles(t, c, "")
		for _, op := range []canon.Op{
			canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}),
			canon.Rename("d:waves.one", canon.Key("solo")),
			canon.Set("d:waves", canon.Source("{ one {}, two {}, solo {} }")),
		} {
			capturedRefused(t, c.name, files, op, want)
		}
	}
}

// API.md E22, E11; DECISIONS 798: an edit whose own Undo would be refused is refused, so one that takes away an entry a word
// names, where a name of its scope has that word too, is: the word would name the other value, and the Undo take it back.
func TestEditKeyUncoversName(t *testing.T) {
	t.Parallel()
	for _, c := range capturedPlaces {
		files, want := capturedFiles(t, c, "  solo {}\n")
		for _, op := range []canon.Op{canon.Remove("d:waves.solo"), canon.Set("d:waves", canon.Source("{ one {}, two {} }"))} {
			capturedRefused(t, c.name, files, op, want+" its Undo brings back")
		}
	}
}

// API.md E3, E11, E19; TYPES.md 4.1: a key no word would name in place of another value is brought as before: a word that names
// it by its table, or is of no ref, a word in error, which the key repairs, a table whose keys are no static ones, a map's key.
func TestEditKeyCapturesNoName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, decls string
		op          canon.Op
		root, want  string
	}{
		{"a qualified name", capturedSolo + "let named: ref waves = waves.two\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named", "two"},
		{"an Int's name", "const solo = 4\nlet named: Int = solo\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named", "4"},
		{"an index", "let solo: String = \"two\"\nlet named: ref waves? = if waves.hasKey(solo) { two } else { none }\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named", "two"},
		{"a word naming nothing", "let named: ref waves = solo\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named", "solo"},
		{"a name of another type", "let solo: Int = 3\nlet named: ref waves = solo\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named", "solo"},
		{"a name of a computed type", capturedKind + "record Z {\n  k: Kind\n  solo: Aim(k)\n  aim: Aim(k) = solo\n}\nlet named: Z = { k: wave, solo: two }\n", canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), "d:named.aim", "two"},
		{"a keyed list", "record K { id: String }\nlet ks: [K] keyed by id = [{ id: \"two\" }]\nlet solo: ref ks = two\nlet named: ref ks = solo\n", canon.Add("d:ks", canon.Obj{"id": canon.Str("solo")}), "d:named", "two"},
		{"a map's member key", "enum Rar { solo, lone }\nlet named: {Rar: Int} = { lone: 1 }\n", canon.AddEntry("d:named", canon.Member("solo"), canon.Int(2)), "d:named", "{lone: 1, solo: 2}"},
		{"a map's key, a name in scope", capturedSolo + "let named: {String: ref waves} = { \"a\": two }\n", canon.AddEntry("d:named", canon.Str("solo"), canon.Key("one")), "d:named", "{\"a\": two, \"solo\": one}"},
	} {
		p, _ := openLaw(t, map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": capturedWaves + "}\n\n" + c.decls})
		res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{c.op}})
		if err != nil {
			t.Errorf("API.md E3, %s: %v, want it written", c.name, err)
			continue
		}
		if got := valueText(t, p, c.root); got != c.want {
			t.Errorf("API.md E3, %s: %s is %s, want %s", c.name, c.root, got, c.want)
		}
		if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo, AllowErrors: true}); err != nil {
			t.Errorf("API.md E22, %s: its Undo: %v", c.name, err)
		}
	}
}

// API.md E3, E19, F7; DECISIONS 798, 800: a word in error is no name's value whatever MaxFindings cuts: the edits that find it
// so, before the key or with it, are made where the one finding kept is another's, and no key is refused for the word.
func TestEditKeyWordInErrorPastLimit(t *testing.T) {
	t.Parallel()
	add, remove := canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), canon.Remove("d:waves.solo")
	const param = "fn f(solo: ref waves) -> ref waves { return solo }\nlet named: Int = 1\n"
	for _, c := range []struct {
		name, more, decls string
		op                canon.Op
		wrong             string // the entries with which the word is in error
	}{
		{"a name of another type, a key that repairs it", "", "let solo: Int = 3\nlet named: ref waves = solo\n", add, ""},
		{"a parameter, a key that makes it ambiguous", "", param, add, "  solo {}\n"},
		{"an ambiguous parameter, its key taken away", "  solo {}\n", param, remove, "  solo {}\n"},
	} {
		files := func(more string) map[string]string {
			return cutFiles(map[string]string{"project.canon": editLaw["project.canon"], capturedD: capturedWaves + more + "}\n\n" + c.decls})
		}
		cutHides(t, c.name, files(c.wrong), nil, diag.E2101.Def().Code, diag.E3027.Def().Code)
		for _, max := range []int{0, 1} {
			p, m := openCut(t, files(c.more), nil, max)
			before := sources(m)
			res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{c.op}, AllowErrors: true})
			if err != nil {
				t.Errorf("DECISIONS 798, 800, %s, MaxFindings %d: %v, want it made", c.name, max, err)
				continue
			}
			if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo, AllowErrors: true}); err != nil || !maps.Equal(before, sources(m)) {
				t.Errorf("API.md E22, %s, MaxFindings %d: its Undo: %v", c.name, max, err)
			}
		}
	}
}

// API.md E17a, TYPES.md 4.1: a loaded table's keys are no static ones, nor an entry an edit layer adds: a name in scope of the
// word comes first, so neither changes what it names. An operation refused is at its own index in the request. Where the word
// names a parameter, the key makes it ambiguous, an error and no silent change (4.2).
func TestEditKeyCapturesByRequest(t *testing.T) {
	t.Parallel()
	add := canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})
	names := capturedSolo + "let named: ref waves = solo\n"
	loaded := strings.Replace(capturedWaves, "{\n  one {}\n  two {}\n", "load(\"w.json\")\n\n", 1) + names
	p, _ := openLaw(t, map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": loaded, "d/w.json": "{\n  \"two\": {}\n}\n"})
	if _, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{add}}); err != nil || valueText(t, p, "d:named") != "two" {
		t.Errorf("TYPES.md §4.1, a loaded table: %v, d:named is %s, want two", err, valueText(t, p, "d:named"))
	}
	files := map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": capturedWaves + "}\n\n" + names, "d/dev.layer.canon": "package d\nlayer dev\n"}
	opts := project(files)
	opts.Layers, opts.EditLayer = []string{"dev"}, "dev"
	lp, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lp.Close() })
	if _, err := lp.Edit(context.Background(), canon.Edit{Ops: []canon.Op{add}}); err != nil || valueText(t, lp, "d:named") != "two" {
		t.Errorf("TYPES.md §4.1, an edit layer: %v, d:named is %s, want two", err, valueText(t, lp, "d:named"))
	}
	p, _ = openLaw(t, files)
	_, err = p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.AddEntry("d:waves", canon.Key("free"), canon.Obj{}), add}})
	if !errors.Is(err, canon.ErrNameClash) || opOf(err) != 1 {
		t.Errorf("API.md E3, two operations: %v, want ErrNameClash at operation 1", err)
	}
	p, _ = openLaw(t, map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": capturedWaves + "}\n\nfn f(solo: ref waves) -> ref waves { return solo }\n"})
	_, err = p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{add}})
	if rejected, ok := isErr[*canon.RejectedError](err, canon.ErrRejected); !ok || !slices.ContainsFunc(rejected.Findings, isCode(diag.E2101.Def().Code)) {
		t.Errorf("TYPES.md §4.2, a parameter's name: %v, want the re-check's ambiguous name", err)
	}
}

// API.md E3, E22, V13; TYPES.md 4.1: a key is static whatever states its entry: a declaration beside the table, which a Rename
// or a Remove rewrites, or a file of its own; a draft that brings one is refused as the edit it stands for.
func TestEditKeyCapturesWhereStated(t *testing.T) {
	t.Parallel()
	names := "}\n\n" + capturedSolo + "let named: ref waves = solo\n"
	add := canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})
	inFiles := strings.Replace(capturedWaves, "let waves", "@files(\"waves/{id}.canon\")\nlet waves", 1)
	for _, c := range []struct {
		name, src, want string
		op              canon.Op
	}{
		{"an entry declaration renamed", capturedWaves + names + "entry waves.three {}\n", "", canon.Rename("d:waves.three", canon.Key("solo"))},
		{"an entry declaration removed", capturedWaves + names + "entry waves.solo {}\n", " its Undo brings back", canon.Remove("d:waves.solo")},
		{"a file of its own", inFiles + names, "", add},
	} {
		files := map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": c.src}
		at := strings.Count(c.src[:strings.Index(c.src, "named")], "\n") + 1
		capturedRefused(t, c.name, files, c.op, fmt.Sprintf("d/d.canon:%d:24 would name the entry d:waves.solo%s", at, c.want))
	}
	p, _ := openLaw(t, map[string]string{"project.canon": editLaw["project.canon"], "d/d.canon": capturedWaves + names})
	if _, err := p.Evaluate(context.Background(), canon.EvalRequest{Path: "d:named", Draft: []canon.Op{add}}); !errors.Is(err, canon.ErrNameClash) {
		t.Errorf("API.md V13, a draft: %v, want ErrNameClash", err)
	}
}

// uncoveredRooms is a project where solo names a const in three places and a new key of waves takes the last two alone.
const uncoveredRooms = "const solo = \"one\"\nrecord Room {\n  wave: ref waves\n}\nlet rooms: [Room] keyed by wave = [{ wave: one }, { wave: two }]\n"

// API.md E3, E22, W5; DECISIONS 798: a refusal names the word whose value the edit would change, at its place in the files the
// edit found, whichever words of its spelling stand before it, on a project read before or not.
func TestEditKeyUncoveredNamesTheWord(t *testing.T) {
	t.Parallel()
	const lines = "let a: ref waves = solo\n\nlet b: Bool = rooms.hasKey(solo)\n"
	const other = "let c: ref d.waves = d.waves.one\n\nlet solo: String = \"one\"\n\nlet a: String = solo\n\nlet b: Bool = d.rooms.hasKey(solo)\n"
	remove := canon.Remove("d:waves.solo")
	for _, c := range []struct {
		name, decls, other, want string
		ops                      []canon.Op
	}{
		{"in the table's package", uncoveredRooms + "\n" + lines, "", "d/d.canon:25:28", []canon.Op{remove}},
		{"beside an entry taken out with the word", uncoveredRooms + "\nlet texts: table Text = {\n  x { s: solo }\n  y {}\n}\nrecord Text {\n  s: String = \"\"\n}\n" + lines, "", "d/d.canon:32:28",
			[]canon.Op{canon.Remove("d:texts.x"), remove}},
		{"in an entry renamed", uncoveredRooms + "\nlet oks: table Ok = {\n  x { ok: rooms.hasKey(solo) }\n}\nrecord Ok {\n  ok: Bool\n}\n", "", "d/d.canon:24:24",
			[]canon.Op{canon.Rename("d:oks.x", canon.Key("z")), remove}},
		{"beside an item taken out with the word, where the edit leaves it", uncoveredRooms + "\nrecord Pair {\n  s: String = \"\"\n  ok: Bool = true\n}\nlet pairs: [Pair] = [\n  { s: solo },\n  { ok: rooms.hasKey(solo) },\n]\n", "", "d/d.canon:26:41",
			[]canon.Op{canon.Remove("d:pairs[0]"), remove}},
		{"in an importer", uncoveredRooms, other, "e/e.canon:12:30", []canon.Op{remove}},
	} {
		files := map[string]string{"project.canon": editLaw["project.canon"], capturedD: strings.TrimRight(capturedWaves+"  solo {}\n}\n\n"+c.decls, "\n") + "\n"}
		if c.other != "" {
			files[capturedE] = capturedHeads[capturedE] + c.other
		}
		for _, read := range []bool{false, true} {
			p, _ := openLaw(t, files)
			if read {
				_, _ = p.Check(context.Background()) // only what it leaves read counts
			}
			_, err := p.Edit(context.Background(), canon.Edit{Ops: c.ops})
			want := c.want + " would name the entry d:waves.solo its Undo brings back"
			if pe, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok || pe.Detail != want {
				t.Errorf("API.md E3, E22, %s, read %v: %v, want ErrNameClash, %q", c.name, read, err, want)
			}
		}
	}
}

// API.md E3, E22; TYPES.md 11.4; DECISIONS 798: the refusal names the entry the word would name: where its type is computed, that
// of the branch its record takes, which may be another table's, a let path's included.
func TestEditKeyCapturesNamesTheEntry(t *testing.T) {
	t.Parallel()
	const decls = "enum Kind { ka, kb, kc }\nlet items: table Wave = load(\"items.json\")\nrecord Box {\n  own: table Wave = { solo {}, z {} }\n}\nlet box: Box = {}\n" +
		"type Pd(k: Kind) = match k {\n  ka => ref waves\n  kb => ref items\n  kc => ref box.own\n}\nrecord Dp {\n  k: Kind\n  p: Pd(k)? = none\n  m: {Pd(k): Int} = {}\n}\n"
	for _, c := range []struct{ kind, solo, field, entry string }{
		{"ka", "let solo: ref waves = waves.two\n", "p: @solo", "d:waves.solo"},
		{"kb", "let solo: ref items = items.x\n", "p: @solo", "d:items.solo"},
		{"kb", "let solo: ref items = items.x\n", "m: { @solo: 1 }", "d:items.solo"},
		{"kb", "let solo: ref items = items.x\n", "m: { (@solo): 1 }", "d:items.solo"},
		{"kc", "let solo: ref box.own = \"z\"\n", "p: @solo", "d:box.own.solo"},
	} {
		p := capturedProject{name: "the branch " + c.kind + ", " + c.field, files: map[string]string{"d/items.json": "{\n  \"x\": {},\n  \"solo\": {}\n}\n",
			capturedD: decls + c.solo + "let named: Dp = { k: " + c.kind + ", " + c.field + " }\n"}}
		named := func(want string) string { return strings.Replace(want, "d:waves.solo", c.entry, 1) }
		files, want := p.project(t, "")
		p.analyzes(t, files)
		for _, op := range []canon.Op{canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), canon.Rename("d:waves.one", canon.Key("solo")), canon.Set("d:waves", canon.Source("{ one {}, two {}, solo {} }"))} {
			capturedRefused(t, p.name, files, op, named(want))
		}
		files, want = p.project(t, "  solo {}\n")
		p.analyzes(t, files)
		for _, op := range []canon.Op{canon.Remove("d:waves.solo"), canon.Set("d:waves", canon.Source("{ one {}, two {} }"))} {
			capturedRefused(t, p.name, files, op, named(want)+" its Undo brings back")
		}
	}
}

// API.md E22, W5; DECISIONS 798: the refusal of an Undo is at the operation that takes the key away, wherever it stands in the request.
func TestEditKeyUncoveredNamesTheOperation(t *testing.T) {
	t.Parallel()
	files := map[string]string{"project.canon": editLaw["project.canon"], capturedD: capturedWaves + "  solo {}\n}\n\n" + capturedSolo + "let named: ref waves = solo\n"}
	rename, remove := canon.Rename("d:waves.one", canon.Key("uno")), canon.Remove("d:waves.solo")
	set, field := canon.Set("d:waves", canon.Source("{ uno {}, two {} }")), canon.Set("d:waves.solo.n", canon.Int(5))
	for _, c := range []struct {
		name string
		ops  []canon.Op
		at   int
	}{
		{"the first", []canon.Op{remove, rename}, 0},
		{"after another entry's", []canon.Op{rename, remove}, 1},
		{"after one of the same entry", []canon.Op{field, remove}, 1},
		{"a Set of the table", []canon.Op{rename, set}, 1},
	} {
		p, _ := openLaw(t, files)
		_, err := p.Edit(context.Background(), canon.Edit{Ops: c.ops})
		if pe, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok || pe.Op != c.at || pe.Path != c.ops[c.at].Path {
			t.Errorf("API.md E22, W5, %s: %v, want ErrNameClash at operation %d, %s", c.name, err, c.at, c.ops[c.at].Path)
		}
	}
}
