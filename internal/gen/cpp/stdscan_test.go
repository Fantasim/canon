package cppgen

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// stdWantWords are the word counts of std_headers.txt's rows, in order (ADR-0028 §13.2, test 1).
var stdWantWords = []int{2, 1, 1, 1, 1, 2, 1, 8, 8, 3, 1, 1, 2, 1, 4, 2, 1, 2, 1, 2, 3, 1}

// regexpIncludes is the standard headers as the table's regexps choose them: the reference stdIncludes must equal.
func regexpIncludes(t testing.TB, text string) []string {
	t.Helper()
	code := cppruntime.Code(text)
	var out []string
	for l := range strings.SplitSeq(strings.TrimSuffix(stdHeadersText, newline), newline) {
		pattern, header, _ := strings.Cut(l, space)
		if regexp.MustCompile(pattern).MatchString(code) {
			out = append(out, header)
		}
	}
	return out
}

// ADR-0028 §13.2 test 1, CODEGEN.md §2.7: every row expands, to the counted word sets.
func TestStdHeadersExpand(t *testing.T) {
	if _, err := parseStdUses(stdHeadersText); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(stdHeadersText, newline), newline)
	if len(rows) != len(stdWantWords) || len(stdUses) != len(rows) {
		t.Fatalf("%d rows, %d uses, want %d", len(rows), len(stdUses), len(stdWantWords))
	}
	for i, l := range rows {
		pattern, _, _ := strings.Cut(l, space)
		words, err := expandPattern(pattern)
		if err != nil || len(words) != stdWantWords[i] {
			t.Errorf("%s: %d words, %v, want %d", pattern, len(words), err, stdWantWords[i])
		}
	}
}

// ADR-0028 §13.2: a pattern outside literals, (?:|) groups and one optional character is refused.
func TestStdHeadersRefuseOtherConstructs(t *testing.T) {
	for _, p := range []string{`std::a+`, `\bstd::[ab]\b`, `\bstd::a.b\b`, `std::a`, `\bstd::(?:a|b\b`, `\b?a\b`, `\bstd::(?:a|b)?\b`, `\bstd::(a|b)\b`, `\bstd::a*\b`} {
		if words, err := expandPattern(p); err == nil {
			t.Errorf("%s expanded to %q", p, words)
		}
	}
}

// goldenTexts are every *.h and *.cpp under examples/**/expected and testdata/golden.
func goldenTexts(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, root := range []string{filepath.Join("..", "..", "..", "examples"), filepath.Join("testdata", "golden")} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.Contains(filepath.ToSlash(p), "expected/") && !strings.Contains(filepath.ToSlash(p), "testdata/golden/") {
				return err
			}
			if ext := filepath.Ext(p); ext != ".h" && ext != ".cpp" {
				return nil
			}
			b, err := os.ReadFile(p)
			out = append(out, string(b))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func sameStrings(a, b []string) bool {
	return strings.Join(a, space) == strings.Join(b, space)
}

// mutated is a text of one to three table words, each between chosen neighbours (a word character, a colon, a space or nothing).
func mutated(r *rand.Rand, words []string) string {
	fill := []string{"", "_", "0", "a", ":", " ", "(", "\n", "// ", "\"", "Z"}
	var b strings.Builder
	for range 1 + r.IntN(3) {
		b.WriteString(fill[r.IntN(len(fill))])
		b.WriteString(words[r.IntN(len(words))])
		b.WriteString(fill[r.IntN(len(fill))])
		b.WriteString(" ")
	}
	return b.String()
}

// ADR-0028 §13.2 test 2, CODEGEN.md §2.7, DECISIONS 423: the literal search chooses the includes the regexps choose, on every golden and 2,000 mutated texts.
func TestStdIncludesEqualsTheRegexps(t *testing.T) {
	texts := goldenTexts(t)
	if len(texts) < 100 {
		t.Fatalf("%d golden texts", len(texts))
	}
	var words []string
	for _, u := range stdUses {
		words = append(words, u.words...)
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		texts = append(texts, mutated(r, words))
	}
	for i, text := range texts {
		if got, want := stdIncludes(text), regexpIncludes(t, text); !sameStrings(got, want) {
			t.Fatalf("text %d: includes %v, regexps %v:\n%s", i, got, want, text)
		}
	}
}

// ADR-0028 §13.2 test 4: the fuzz target.
func FuzzStdIncludesMatchesRegexps(f *testing.F) {
	for _, s := range []string{"", "std::string", "x_std::vector", "std::vectorz", "std::snprintf(", "uint8_t_", "0int8_t", "// std::map\nsize_t", "\"std::hash\"", "std::s", "errno", "DBL_MIN:"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if got, want := stdIncludes(text), regexpIncludes(t, text); !sameStrings(got, want) {
			t.Fatalf("includes %v, regexps %v", got, want)
		}
	})
}
