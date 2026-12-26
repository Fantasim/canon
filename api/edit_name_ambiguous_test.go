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

// textFault is a project whose translated text has an error of its own, typo, beside the word solo, which names the entry there: no
// value of its type is in the text's scope, only a name the text cannot read, or a let.
var textFault = []struct{ name, decls, text, want string }{
	{"a parameter of another method", "record R {\n  n: Int = 0\n  fn m(self, solo: ref waves) -> Int { return 1 }\n  check ck: true else \"Bad\"\n}\n", "R.check.ck \"Faux {place(solo) + typo}\"", "R.check.ck \"Faux {place(duo) + typo}\""},
	{"a field of another type", "record R {\n  solo: Int = 0\n  check ck: true else \"Bad\"\n}\n", "R.check.ck \"Faux {place(solo) + typo}\"", "R.check.ck \"Faux {place(duo) + typo}\""},
	{"a field of another case", "variant V {\n  box {\n    solo: ref waves\n  }\n  dot {\n    n: Int = 0\n    check ck: true else \"Bad\"\n  }\n}\n", "V.dot.check.ck \"Faux {place(solo) + typo}\"", "V.dot.check.ck \"Faux {place(duo) + typo}\""},
	{"an ambiguous word beside", "record R {\n  n: Int = 0\n  check ck: true else \"Bad\"\n}\n", "R.check.ck \"Faux {ws.map(solo => place(solo)).len() + place(solo) + typo}\"", "R.check.ck \"Faux {ws.map(solo => place(solo)).len() + place(duo) + typo}\""},
}

// API.md E11, I18N.md T2; DECISIONS 800: in a translated text, too, only the word reported ambiguous stays: a valid word beside an
// error, another's or an ambiguous one, is rewritten with the entry, and does not become the let of its word in silence.
func TestEditRenameRewritesBesideTextError(t *testing.T) {
	t.Parallel()
	const lets = capturedWs + "let solo: ref waves = \"one\"\n" + ambiguousPlaceFn
	for _, c := range textFault {
		files := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n",
			capturedD: capturedWaves + "  solo {}\n}\n\n" + lets + c.decls, "d/fr.canon": capturedHeads["d/fr.canon"] + c.text + "\n"}
		p, m := openLayers(t, files, nil)
		start := sources(m)
		undo := ambiguousApply(t, p, c.name, canon.Edit{Ops: []canon.Op{canon.Rename("d:waves.solo", canon.Key("duo"))}}, true)
		if !strings.Contains(strings.Join(slices.Collect(maps.Values(sources(m))), ""), c.want) {
			t.Errorf("DECISIONS 800, %s: want %s in\n%s", c.name, c.want, sources(m))
		}
		ambiguousApply(t, p, c.name+", its Undo", undo, true)
		if diff := filesUnlike(start, sources(m)); diff != "" && !strings.Contains(diff, "place(\"solo\")") { // a name in scope has the word: DECISIONS 496
			t.Errorf("API.md E22, DECISIONS 800, %s, undone:%s", c.name, diff)
		}
	}
}

// API.md E3; DECISIONS 798, I18N.md T2: a word of a translated text that names a value is refused to a new key whatever error
// stands beside it, for the error does not say what the word names.
func TestEditKeyCapturesBesideTextError(t *testing.T) {
	t.Parallel()
	const decls = capturedSolo + ambiguousPlaceFn + "record R {\n  n: Int = 0\n  check ck: true else \"Bad\"\n}\n"
	files := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n",
		capturedD: capturedWaves + "}\n\n" + decls, "d/fr.canon": capturedHeads["d/fr.canon"] + "R.check.ck \"Faux {place(solo) + typo}\"\n"}
	for _, op := range []canon.Op{canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{}), canon.Rename("d:waves.one", canon.Key("solo"))} {
		capturedRefused(t, "a translated text in error", files, op, "d/fr.canon:4:25 would name the entry d:waves.solo")
	}
	files[capturedD] = capturedWaves + "  solo {}\n}\n\n" + decls
	capturedRefused(t, "a translated text in error", files, canon.Remove("d:waves.solo"), "d/fr.canon:4:25 would name the entry d:waves.solo its Undo brings back")
}

// textUnions are texts naming the entry solo beside a literal "duo", whose bare word duo no name of their scope takes, but where
// taken: a string would be the literal (DECISIONS 790).
var textUnions = []struct {
	name, decls, text string
	taken             bool
}{
	{"a parameter of a method", "record R {\n  n: Int = 0\n  fn m(self, duo: Int) -> Int { return duo }\n  check ck: true else \"Bad\"\n}\n", "R.check.ck \"Faux {pick(solo)}\"\n", false},
	{"a parameter of a method, a view", "record R {\n  n: Int = 0\n  fn m(self, duo: Int) -> Int { return duo }\n}\nview R {\n  title \"{pick(solo)}\"\n}\n", "", false},
	{"another case's field", "variant V {\n  box {\n    duo: Int = 0\n  }\n  dot {\n    n: Int = 0\n    check ck: true else \"Bad\"\n  }\n}\n", "V.dot.check.ck \"Faux {pick(solo)}\"\n", false},
	{"another case's field, a view", "variant V {\n  box {\n    duo: Int = 0\n  }\n  dot {\n    n: Int = 0\n  }\n}\nview V.dot {\n  title \"{pick(solo)}\"\n}\n", "", false},
	{"the case's field", "variant V {\n  box {\n    n: Int = 0\n  }\n  dot {\n    duo: Int = 0\n    check ck: true else \"Bad\"\n  }\n}\n", "V.dot.check.ck \"Faux {pick(solo)}\"\n", true},
	{"the case's field, a view", "variant V {\n  dot {\n    duo: Int = 0\n  }\n}\nview V.dot {\n  title \"{pick(solo)}\"\n}\n", "", true},
	{"a method", "record R {\n  n: Int = 0\n  fn duo(self) -> Int { return n }\n  check ck: true else \"Bad\"\n}\n", "R.check.ck \"Faux {pick(solo)}\"\n", true},
}

// I18N.md T1, TYPES.md 3.3; DECISIONS 496, 790: only a name the text reads keeps an entry's word from being bare there: a rename to
// one of another method or case writes the word, and a rename to one the text reads is refused.
func TestEditRenameTextScope(t *testing.T) {
	t.Parallel()
	const head = capturedWaves + "  solo {}\n}\n\nfn pick(r: ref waves | \"duo\" | \"no\") -> Int { return if r == \"no\" { 1 } else { 0 } }\n"
	for _, c := range textUnions {
		files := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n", capturedD: head + c.decls}
		if c.text != "" {
			files["d/fr.canon"] = capturedHeads["d/fr.canon"] + c.text
		}
		capturedProject{name: c.name}.analyzes(t, files)
		p, m := openLayers(t, files, nil)
		_, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename("d:waves.solo", canon.Key("duo"))}})
		if c.taken {
			if _, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok {
				t.Errorf("API.md E35, DECISIONS 790, %s: %v, want ErrNameClash", c.name, err)
			}
			continue
		}
		if err != nil || !strings.Contains(strings.Join(slices.Collect(maps.Values(sources(m))), ""), "{pick(duo)}") {
			t.Errorf("DECISIONS 496, 790, %s: %v, want pick(duo) in\n%s", c.name, err, sources(m))
		}
	}
}

// mendedWords are expressions over solo, a value a new key solo would take the word of: refused at source in a source and at text
// in a translated text, "" where every such word is in error, so that none changes in silence.
var mendedWords = []struct{ name, solo, expr, source, text string }{
	{"a value", "let solo: Int = 3\n", "place(solo)", "", ""},
	{"a map's key", "let solo: Int = 3\n", "len({ solo: 1 })", "", ""},
	{"an optional", "let solo: ref waves? = one\n", "place(solo)", "", ""},
	{"an optional, a map's key", "let solo: ref waves? = one\n", "len({ solo: 1 })", "", ""},
	{"a key", "let solo: Bool = true\n", "rooms.get(solo)?.n ?? 0", "", ""},
	{"a valid word beside", "let solo: String = \"one\"\n", "rooms.hasKey(solo).str() + place(solo).str()", "d/d.canon:26:42", "d/fr.canon:4:32"},
	{"one finding for two words", "let solo: Int = 3\n", "place(solo) + len({ solo: 1 })", "", "d/fr.canon:4:25"}, // its message the same (F7): refused, as one may have none
}

// API.md E19, I18N.md T2; DECISIONS 798: a word in error is no silent change to a new key that gives it a meaning, in a translated
// text as in a source; one that had no error beside it is.
func TestEditKeyMendsWordInError(t *testing.T) {
	t.Parallel()
	const roomsOf = "record Room {\n  wave: ref waves\n  n: Int = 0\n}\nlet rooms: [Room] keyed by wave = [{ wave: one }]\n"
	const check = "record R {\n  n: Int = 0\n  check ck: true else \"Bad%s\"\n}\n"
	for _, c := range mendedWords {
		head := capturedWaves + "}\n\n" + ambiguousPlaceFn + capturedLen + roomsOf + c.solo
		mendedWord(t, c.name+", a source", c.source, map[string]string{capturedD: head + fmt.Sprintf(check, " {"+c.expr+"}")})
		mendedWord(t, c.name+", a text", c.text, map[string]string{capturedD: head + fmt.Sprintf(check, ""), "d/fr.canon": capturedHeads["d/fr.canon"] + "R.check.ck \"Faux {" + c.expr + "}\"\n"})
	}
}

// mendedWord adds the entry solo to files, whose words in error it mends, or is refused for the one at the place at.
func mendedWord(t *testing.T, name, at string, files map[string]string) {
	t.Helper()
	files["project.canon"] = "project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n"
	p, _ := openLayers(t, files, nil)
	r, err := p.Check(context.Background())
	if err != nil || !slices.ContainsFunc(r.Findings, func(f canon.Finding) bool { return f.Severity == canon.SeverityError }) {
		t.Fatalf("%s: %v, want its word in error", name, err)
	}
	_, err = p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.AddEntry("d:waves", canon.Key("solo"), canon.Obj{})}})
	if at == "" {
		if err != nil {
			t.Errorf("DECISIONS 798, %s: %v, want it mended", name, err)
		}
		return
	}
	want := at + " would name the entry d:waves.solo"
	if pe, ok := isErr[*canon.PathError](err, canon.ErrNameClash); !ok || pe.Detail != want {
		t.Errorf("DECISIONS 798, %s: %v, want ErrNameClash, %q", name, err, want)
	}
}
