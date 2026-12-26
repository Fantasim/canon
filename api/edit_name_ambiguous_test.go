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

// What the projects of ambiguousPlaces declare: place is 1 for the entry two alone.
const (
	ambiguousPlaceFn = "fn place(r: ref waves) -> Int { return if r == waves.two { 1 } else { 0 } }\n"
	ambiguousImport  = "fn place(r: ref d.waves) -> Int { return if r == d.waves.two { 1 } else { 0 } }\nlet ws: [ref d.waves] = [d.waves.two]\n"
	ambiguousTexts   = "let texts: [String] = [\"one\"]\n"
)

// ambiguousPlaces are words, where @ stands, that a parameter, a local or a field gives a value, and that an entry solo makes
// ambiguous (TYPES.md 4.2); named holds what that value gives.
var ambiguousPlaces = []capturedProject{
	{"a comprehension's variable, a String key", map[string]string{capturedD: capturedRooms + ambiguousTexts + "let named: [Int] = [rooms.get(@solo)?.n ?? 9 for solo in texts]\n"}, false},
	{"a comprehension's variable, a ref", map[string]string{capturedD: capturedWs + ambiguousPlaceFn + "let named: [Int] = [place(@solo) for solo in ws]\n"}, false},
	{"a lambda's parameter", map[string]string{capturedD: capturedWs + ambiguousPlaceFn + "let named: [Int] = ws.map(solo => place(@solo))\n"}, false},
	{"a function's parameter", map[string]string{capturedD: ambiguousPlaceFn + "fn f(solo: ref waves) -> Int { return place(@solo) }\nlet named: Int = f(waves.two)\n"}, false},
	{"a local", map[string]string{capturedD: ambiguousPlaceFn + "fn f(n: Int) -> Int {\n  let solo: ref waves = waves.two\n  return n + place(@solo)\n}\nlet named: Int = f(1)\n"}, false},
	{"a field", map[string]string{capturedD: ambiguousPlaceFn + "record Q {\n  solo: ref waves\n  fn f(self) -> Int { return place(@solo) }\n}\nlet q: Q = { solo: two }\nlet named: Int = q.f()\n"}, false},
	{"a view's field", map[string]string{capturedD: ambiguousPlaceFn + "record Q {\n  solo: ref waves = two\n}\nlet named: Q = {}\nview Q {\n  title \"{place(@solo)}\"\n}\n"}, false},
	{"a check's message", map[string]string{capturedD: capturedWs + ambiguousPlaceFn + "record Q {\n  n: Int = 0\n  check c: n == 0 else \"{ws.map(solo => place(@solo)).len()}\"\n}\nlet named: Q = {}\n"}, false},
	{"a test's let", map[string]string{capturedD: ambiguousPlaceFn + "let named: Int = 1\ntest \"t\" {\n  let solo: ref waves = waves.two\n  expect place(@solo) == named\n}\n"}, false},
	{"a check's for", map[string]string{capturedD: capturedWs + ambiguousPlaceFn + "let named: Int = 1\ncheck {\n  for solo in ws {\n    if place(@solo) > 1 {\n      fail(ws, \"x\")\n    }\n  }\n}\n"}, false},
	{"a layer", map[string]string{capturedD: capturedWs + ambiguousPlaceFn + "record Q {\n  ns: [Int] = []\n}\nlet named: Q = {}\n", capturedLayer: "amend named {\n  ns: [place(@solo) for solo in ws]\n}\n"}, false},
	{"another package", map[string]string{capturedE: ambiguousImport + "let named: [Int] = [place(@solo) for solo in ws]\n"}, false},
	{"another package's layer", map[string]string{capturedE: ambiguousImport + "record Q {\n  ns: [Int] = []\n}\nlet named: Q = {}\n",
		"e/dev.layer.canon": "amend named {\n  ns: [place(@solo) for solo in ws]\n}\n"}, false},
	{"another package's translation", map[string]string{capturedE: ambiguousImport + "record Q {\n  n: Int = 0\n  check c: n == 0 else \"x\"\n}\nlet named: Q = {}\n",
		"e/fr.canon": "Q.check.c \"{ws.map(solo => place(@solo)).len()}\"\n"}, false},
	{"another package's translation, a field", map[string]string{capturedE: ambiguousImport + "record Q {\n  solo: ref d.waves = d.waves.two\n  check c: solo.n == 0 else \"x\"\n}\nlet named: Q = {}\n",
		"e/fr.canon": "Q.check.c \"{place(@solo)}\"\n"}, false},
}

// ambiguousComputed is a word of a computed type in a function's body, which Refs lists in no state, ambiguous or not: a gap,
// owed 66 (meta/owed-v053.md).
var ambiguousComputed = capturedProject{"a computed type", map[string]string{capturedD: capturedKind + "fn same(q: Q, r: Q) -> Int { return if q == r { 1 } else { 0 } }\n" +
	"fn f(solo: ref waves) -> Int { return same({ k: wave, aim: @solo }, { k: wave, aim: waves.two }) }\nlet named: Int = f(waves.two)\n"}, false}

// layerSets are the layers c's project is opened with: none, and its layer when it has one.
func (c capturedProject) layerSets() [][]string {
	for name := range c.files { //canon:unordered any layer file gives the same sets
		if strings.HasSuffix(name, ".layer.canon") {
			return [][]string{nil, {"dev"}}
		}
	}
	return [][]string{nil}
}

// openLayers opens files under layers, over a file system of its own.
func openLayers(t *testing.T, files map[string]string, layers []string) (*canon.Project, *memFS) {
	t.Helper()
	return openCut(t, files, layers, 0)
}

// openCut is openLayers with MaxFindings max, its default for 0.
func openCut(t *testing.T, files map[string]string, layers []string, max int) (*canon.Project, *memFS) {
	t.Helper()
	opts := project(files)
	opts.Layers, opts.MaxFindings = layers, max
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	m, _ := opts.FS.(*memFS)
	return p, m
}

// cutFiles is files, each package with a file before its others: its one finding is all that MaxFindings 1 keeps (API.md F2, F7).
func cutFiles(files map[string]string) map[string]string {
	out := maps.Clone(files)
	for _, pkg := range []string{"d", "e"} {
		if files[pkg+"/"+pkg+".canon"] != "" {
			out[pkg+"/a.canon"] = "package " + pkg + "\n\n/// Lost.\n\nlet first: Int = 1\n"
		}
	}
	return out
}

// cutHides checks that MaxFindings 1 leaves none of codes in what a Check of files reports, though their errors are counted.
func cutHides(t *testing.T, name string, files map[string]string, layers []string, codes ...diag.Code) {
	t.Helper()
	p, _ := openCut(t, files, layers, 1)
	r, err := p.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Summary.Errors == 0 || slices.ContainsFunc(r.Findings, func(f canon.Finding) bool { return slices.Contains(codes, diag.Code(f.Code)) }) {
		t.Errorf("API.md F7, %s: %d errors, %v kept, want the word's cut", name, r.Summary.Errors, r.Findings)
	}
}

// namedValue is what named holds in files under layers, and how many errors E2101 the project has, a translated text's in its E1703
// (I18N.md T2), any other error failing the test.
func namedValue(t *testing.T, files map[string]string, layers []string) (string, int) {
	t.Helper()
	p, _ := openLayers(t, files, layers)
	r, err := p.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ambiguous := 0
	for _, f := range r.Findings {
		switch {
		case f.Code == string(diag.E2101.Def().Code), f.Code == string(diag.E1703.Def().Code):
			ambiguous++
		case f.Severity == canon.SeverityError:
			t.Errorf("%s %s:%d:%d %s", f.Code, f.File, f.Line, f.Col, f.Message)
		}
	}
	root := "d:named"
	if files[capturedE] != "" {
		root = "e:named"
	}
	v, err := p.Value(context.Background(), root)
	if err != nil {
		return "", ambiguous
	}
	return v.Text, ambiguous
}

// API.md E11, TYPES.md 4.2; DECISIONS 800: a word that a state of the edit, or of its Undo, reports ambiguous stays as it is
// written: once the entry has another key, it is the name in scope it was, and no value changes.
func TestEditRenameLeavesAmbiguousWord(t *testing.T) {
	t.Parallel()
	for _, c := range append(slices.Clone(ambiguousPlaces), ambiguousComputed) {
		none, solo, duo := c.ambiguousStates(t)
		for _, layers := range c.layerSets() {
			want, _ := namedValue(t, none, layers)
			if _, n := namedValue(t, solo, layers); n == 0 {
				t.Errorf("TYPES.md 4.2, %s: an entry solo makes no word ambiguous", c.name)
			}
			if got, n := namedValue(t, duo, layers); got != want || n > 0 {
				t.Errorf("DECISIONS 800, %s, layers %v: %s is named once the entry is duo, %d words ambiguous, want %s", c.name, layers, got, n, want)
			}
			for _, e := range ambiguousEdits(none, solo, duo) {
				ambiguousKept(t, c.name, layers, e)
			}
		}
	}
}

// API.md E11, F7; DECISIONS 800: a word is ambiguous whatever MaxFindings cuts: where the one finding kept is another's, the
// edits of TestEditRenameLeavesAmbiguousWord write the same, and so do their Undos.
func TestEditRenameLeavesAmbiguousWordPastLimit(t *testing.T) {
	t.Parallel()
	for _, c := range ambiguousPlaces {
		none, solo, duo := c.ambiguousStates(t)
		none, solo, duo = cutFiles(none), cutFiles(solo), cutFiles(duo)
		for _, layers := range c.layerSets() {
			cutHides(t, c.name, solo, layers, diag.E2101.Def().Code, diag.E1703.Def().Code)
			for _, e := range ambiguousEdits(none, solo, duo) {
				e.max = 1
				ambiguousKept(t, c.name, layers, e)
			}
		}
	}
}

// ambiguousStates are c's project without an entry solo, with it, and with it named duo.
func (c capturedProject) ambiguousStates(t *testing.T) (none, solo, duo map[string]string) {
	t.Helper()
	none, _ = c.project(t, "")
	solo, _ = c.project(t, "  solo {}\n")
	duo, _ = c.project(t, "  duo {}\n")
	return none, solo, duo
}

// ambiguousEdits are the edits that meet the ambiguous word in the states of ambiguousStates, each back by its Undo.
func ambiguousEdits(none, solo, duo map[string]string) []ambiguousEdit {
	add, away := canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), canon.Rename("d:waves.solo", canon.Key("duo"))
	one := maps.Clone(none)
	one[capturedD] = strings.NewReplacer("  one {}", "  solo {}", "wave: one", "wave: solo").Replace(one[capturedD])
	return []ambiguousEdit{
		{name: "an entry added, then renamed", before: none, after: duo, ops: []canon.Op{add, away}},
		{name: "an entry renamed to the word", before: none, after: one, ops: []canon.Op{canon.Rename("d:waves.one", canon.Key("solo"))}, allow: true},
		{name: "an entry renamed away", before: solo, after: duo, ops: []canon.Op{away}, undoAllow: true},
	}
}

// ambiguousEdit is an edit of the files before that gives the files after; allow and undoAllow are its AllowErrors and its Undo's,
// each needed: without it the call is ErrRejected; max is its MaxFindings, the default for 0.
type ambiguousEdit struct {
	name             string
	before, after    map[string]string
	ops              []canon.Op
	allow, undoAllow bool
	max              int
}

// ambiguousKept makes e under layers, on a project read before and on one that is not, then its Undo, and compares every file.
func ambiguousKept(t *testing.T, name string, layers []string, e ambiguousEdit) {
	t.Helper()
	name += ", " + e.name
	for _, read := range []bool{false, true} {
		p, m := openCut(t, e.before, layers, e.max)
		if read {
			_, _ = p.Check(context.Background()) // only what it leaves read counts
		}
		_, want := openLayers(t, e.after, layers)
		start := sources(m)
		undo := ambiguousApply(t, p, name, canon.Edit{Ops: e.ops}, e.allow)
		if diff := filesUnlike(sources(want), sources(m)); diff != "" {
			t.Errorf("DECISIONS 800, %s, layers %v, read %v:%s", name, layers, read, diff)
			continue
		}
		ambiguousApply(t, p, name+", its Undo", undo, e.undoAllow)
		if diff := filesUnlike(start, sources(m)); diff != "" {
			t.Errorf("API.md E22, DECISIONS 800, %s, layers %v, read %v, undone:%s", name, layers, read, diff)
		}
	}
}

// ambiguousApply makes e on p and gives its Undo as an edit: with allow it is ErrRejected first, then made with AllowErrors.
func ambiguousApply(t *testing.T, p *canon.Project, name string, e canon.Edit, allow bool) canon.Edit {
	t.Helper()
	if allow {
		if _, err := p.Edit(context.Background(), e); !errors.Is(err, canon.ErrRejected) {
			t.Errorf("DECISIONS 800, %s, AllowErrors false: %v, want ErrRejected, its word ambiguous", name, err)
		}
		e.AllowErrors = true
	}
	res, err := p.Edit(context.Background(), e)
	if err != nil {
		t.Errorf("DECISIONS 800, %s, AllowErrors %v: %v", name, allow, err)
		return canon.Edit{}
	}
	return canon.Edit{Base: res.Revision, Ops: res.Undo}
}

// filesUnlike is each file of got that is not as want has it, both texts, "" for none.
func filesUnlike(want, got map[string]string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			fmt.Fprintf(&b, "\n%s is\n%s\nwant\n%s", name, got[name], want[name])
		}
	}
	if len(got) != len(want) {
		fmt.Fprintf(&b, "\n%d files, want %d", len(got), len(want))
	}
	return b.String()
}

// API.md E11, TYPES.md 4.2; DECISIONS 800, 496: only the ambiguous word stays: a name of the entry beside it, in its own
// comprehension or elsewhere, is rewritten, and its Undo gives the values back.
func TestEditRenameRewritesBesideAmbiguousWord(t *testing.T) {
	t.Parallel()
	head := strings.Replace(capturedWaves, "  two {}\n", "  two {}\n  %s {}\n", 1) + "}\n\n" + capturedWs + capturedLen + ambiguousPlaceFn
	const body = "let named: [Int] = [place(solo) + len({ %s: 1 }) + waves.%[1]s.n for solo in ws]\nlet other: ref waves = %[1]s\n"
	files := func(key, word string) map[string]string {
		return map[string]string{"project.canon": editLaw["project.canon"], capturedD: fmt.Sprintf(head, key) + strings.Replace(fmt.Sprintf(body, key), "{ "+key, "{ "+word, 1)}
	}
	p, m := openLayers(t, files("solo", "solo"), nil)
	undo := ambiguousApply(t, p, "words beside", canon.Edit{Ops: []canon.Op{canon.Rename("d:waves.solo", canon.Key("duo"))}}, false)
	_, want := openLayers(t, files("duo", "duo"), nil)
	if diff := filesUnlike(sources(want), sources(m)); diff != "" {
		t.Errorf("DECISIONS 800, words beside:%s", diff)
	}
	ambiguousApply(t, p, "words beside, its Undo", undo, true)
	_, want = openLayers(t, files("solo", "\"solo\""), nil) // a name in scope has the word: DECISIONS 496
	if diff := filesUnlike(sources(want), sources(m)); diff != "" {
		t.Errorf("API.md E22, DECISIONS 800, 496, words beside, undone:%s", diff)
	}
}

// API.md R7; DECISIONS 800: Refs lists the ambiguous word still, a place to look at; ambiguousComputed is left out, owed 66.
func TestRefsListAmbiguousWord(t *testing.T) {
	t.Parallel()
	for _, c := range ambiguousPlaces {
		files, want := c.project(t, "  solo {}\n")
		p, _ := openLayers(t, files, nil)
		res, err := p.Refs(context.Background(), "d:waves.solo")
		if err != nil {
			t.Errorf("API.md R7, %s: %v", c.name, err)
			continue
		}
		if !slices.ContainsFunc(res.Refs, func(r canon.Ref) bool {
			return want == fmt.Sprintf("%s:%d:%d would name the entry d:waves.solo", r.File, r.Line, r.Col)
		}) {
			t.Errorf("DECISIONS 800, %s: %+v lists no word at %s", c.name, res.Refs, want)
		}
	}
}
