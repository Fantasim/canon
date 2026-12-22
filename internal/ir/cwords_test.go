package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// cWordsProgram is a package with one lookup, fn, over a record Pair, its emit C.
func cWordsProgram(fn string) string {
	return "package a\n\n/// A pair.\nrecord Pair {\n  /// Its number.\n  n: Int\n}\n\n" + fn + "\n\nemit c { out: \"@features/a/c\" }\n"
}

// CODEGEN.md §3.5 CN-08, §8a.7 CS-24-CS-26, DECISIONS 762: a package lookup's prototype writes out for an optional result, r for a row result and e for a collection handle, so only a parameter named by a word its shape writes is E8005 derived.
func TestCLookupWordsFollowShape(t *testing.T) {
	cases := []struct {
		name, fn string
		collides bool
	}{
		{"bool result writes none", "/// Agreement.\nexport fn agree(out: Bool, r: Bool, e: Bool) -> Bool {\n  return out == r and r == e\n}", false},
		{"row result writes r only", "/// A pair.\nexport fn pairOf(out: Bool, e: Bool) -> Pair {\n  if out { return { n: 1 } }\n  return { n: 2 }\n}", false},
		{"row result meets r", "/// A pair.\nexport fn pairOf(r: Bool) -> Pair {\n  if r { return { n: 1 } }\n  return { n: 2 }\n}", true},
		{"handle result writes e only", "/// Numbers.\nexport fn numbers(out: Bool, r: Bool) -> [Int] {\n  if out { return [1, 2] }\n  return [3]\n}", false},
		{"handle result meets e", "/// Numbers.\nexport fn numbers(e: Bool) -> [Int] {\n  if e { return [1, 2] }\n  return [3]\n}", true},
		{"optional result meets out", "/// Maybe.\nexport fn maybe(out: Bool) -> Int? {\n  if out { return 1 }\n  return none\n}", true},
		{"optional result writes out only", "/// Maybe.\nexport fn maybe(r: Bool, e: Bool) -> Int? {\n  if r { return 1 }\n  return none\n}", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(cWordsProgram(c.fn)))
			w.calls = w.fixtureCalls
			w.build(t)
			if got := strings.Contains(w.findings(t), "["+string(diag.E8005.Def().Code)+"]"); got != c.collides {
				t.Errorf("a name collision is %v, want %v:\n%s", got, c.collides, w.findings(t))
			}
		})
	}
}
