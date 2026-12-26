package check_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// ambiguousHead declares the table whose entry solo the words of ambiguousTexts spell.
const ambiguousHead = "package a\n\nlocal record Wave {\n  n: Int = 0\n}\n\nlocal let waves: table Wave = {\n  one {}\n  solo {}\n}\n\n" +
	"local let ws: [ref waves] = [one]\n\nlocal fn place(r: ref waves) -> Int { return r.n }\n\n"

// ambiguousTexts are what follows ambiguousHead in a source, and a translation of its package: @ stands before each word reported
// ambiguous, and before no other.
var ambiguousTexts = []struct{ name, source, text string }{
	{"a comprehension's variable", "local let n: [Int] = [place(@solo) + place(waves.solo) for solo in ws]\nlocal let m: Int = place(solo)\n", ""},
	{"a parameter", "local fn f(solo: ref waves) -> Int { return place(@solo) }\n", ""},
	{"a parameter of another type", "local fn f(solo: Int) -> Int { return place(solo) + solo }\n", ""},
	{"a field", "local record R {\n  solo: ref waves\n  fn m(self) -> Int { return place(@solo) }\n}\n", ""},
	{"a map's key", "local fn f(solo: ref waves) -> {ref waves: Int} { return { (@solo): 1, one: place(@solo) } }\n", ""},
	{"a key", "local record S {\n  item: ref waves\n}\nlocal let ts: [S] keyed by item = [{ item: one }]\nlocal fn f(solo: String) -> S { return ts[@solo] }\n", ""},
	{"a computed type", "local enum K { ka, kb }\nlocal type P(k: K) = match k {\n  ka => ref waves\n  kb => Int\n}\nlocal record D {\n  k: K\n  p: P(k)\n  m: {P(k): Int} = {}\n}\n" +
		"local fn f(solo: ref waves) -> D { return { k: ka, p: @solo, m: { @solo: 1 } } }\n", ""},
	{"beside another error", "local fn f(solo: ref waves) -> Int { return place(@solo) + typo + place(one) }\n", ""},
	{"a let inferred", "local let n = [place(@solo) for solo in ws]\nlocal let m = n.len()\n", ""},
	{"a translated text", "record R {\n  solo: ref waves = one\n  check ck: true else \"Bad\"\n}\nrecord Q {\n  n: Int = 0\n  check ck: true else \"Bad\"\n}\n",
		"R.check.ck \"Faux {place(@solo) + place(one)}\"\nQ.check.ck \"Faux {ws.map(solo => place(@solo)).len() + place(solo)} {place(solo) + typo}\"\n"},
}

// TYPES.md 4.2, I18N.md T2; DECISIONS 800: Info.Ambiguous holds the words reported ambiguous, E2101 or a translated text's E1703,
// and no other word of an expression in error.
func TestAmbiguousWords(t *testing.T) {
	t.Parallel()
	for _, c := range ambiguousTexts {
		files := map[string]string{"a/a.canon": ambiguousHead + c.source}
		if c.text != "" {
			files["a/a.fr.canon"] = "package a\ntranslation fr\n\n" + c.text
		}
		var want []string
		for path, text := range files { //canon:unordered sorted below
			files[path] = strings.ReplaceAll(text, "@", "")
			want = append(want, marked(path, text)...)
		}
		slices.Sort(want)
		prog, parsed := checkFiles(t, files)
		if got := ambiguousAt(prog, parsed); !slices.Equal(got, want) {
			t.Errorf("DECISIONS 800, %s: ambiguous at %v, want %v", c.name, got, want)
		}
	}
}

// marked are the places in path of the words text has a @ before, once every @ is taken out.
func marked(path, text string) []string {
	var out []string
	for i, line := range strings.Split(text, "\n") {
		for before, rest, ok := strings.Cut(line, "@"); ok; before, rest, ok = strings.Cut(line, "@") {
			out, line = append(out, fmt.Sprintf("%s:%d:%d", path, i+1, len(before)+1)), before+rest
		}
	}
	return out
}

// ambiguousAt are the places of the words prog records ambiguous in files, sorted.
func ambiguousAt(prog *check.Program, files map[string]*syntax.File) []string {
	var out []string
	for path, f := range files { //canon:unordered sorted below
		syntax.Inspect(f, func(n syntax.Node) bool {
			if n != nil && prog.Info.Ambiguous[n] {
				line, col := f.Src.Position(f.Span(n).Start)
				out = append(out, fmt.Sprintf("%s:%d:%d", path, line, col))
			}
			return true
		})
	}
	slices.Sort(out)
	return out
}

// TYPES.md 10.2, 4.2; DECISIONS 800: a let whose type is a cycle, E3008, loses its other findings, and the record of their words.
func TestAmbiguousWordOfDroppedFinding(t *testing.T) {
	t.Parallel()
	const cycle = "local record Status {\n  n: Int\n  next: [ref Status]\n}\nlocal let statuses: table Status = {\n  open { n: 1, next: [open] }\n}\n" +
		"local let u = [place(solo) for solo in ws].len() + statuses.open.next[0].n\n"
	prog, _, out := checkFile(t, ambiguousHead+cycle)
	if strings.Contains(out, string(diag.E2101.Def().Code)) || !strings.Contains(out, string(diag.E3008.Def().Code)) {
		t.Fatalf("want a cycle alone:\n%s", out)
	}
	if n := len(prog.Info.Ambiguous); n != 0 {
		t.Errorf("DECISIONS 800: %d words ambiguous, want none", n)
	}
}

// IMPLEMENTATION-PLAN 7.6, NFR-02; DECISIONS 800: a Recheck records the ambiguous words a cold Check does, of the files edited and
// kept, and leaves the record of the program it starts from.
func TestRecheckAmbiguousWords(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{
		"a/a.canon": ambiguousHead + "local fn f(solo: ref waves) -> Int { return place(solo) }\n",
		"a/b.canon": "package a\n\nlocal let n: [Int] = [place(solo) for solo in ws]\n",
	})
	prog, s, _ := w.session()
	first := maps.Clone(prog.Info.Ambiguous)
	if len(first) != 2 {
		t.Fatalf("%d words ambiguous, want that of f and that of n", len(first))
	}
	for _, st := range []step{
		{"a/b.canon", "place(solo)", "place(waves.solo)", true},
		{"a/b.canon", "place(waves.solo)", "place(solo)", true},
	} {
		s = w.step(s, st)
		if !maps.Equal(prog.Info.Ambiguous, first) {
			t.Errorf("NFR-02, %q: the first program has %d words ambiguous, want its %d", st.new, len(prog.Info.Ambiguous), len(first))
		}
	}
}
