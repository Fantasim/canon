package bindiff

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
)

// Coverage counts, by E8154 variant, the files of a corpus that a reader refuses first with it (ADR-0028 §9.6 Decision 3).
type Coverage map[string]int

// Add counts one file refused first with variant; "" (an accepted file) counts nothing.
func (c Coverage) Add(variant string) {
	if variant != "" {
		c[variant]++
	}
}

// Missing are the E8154 variants, in ERRORS.md's order, that no file of the corpus gives first, but those except
// names: a run whose corpus misses one fails (TestHostileCoverage).
func (c Coverage) Missing(except ...string) []string {
	var out []string
	for _, v := range diag.E8154.Def().Variants {
		if c[v.Name] == 0 && !slices.Contains(except, v.Name) {
			out = append(out, v.Name)
		}
	}
	return out
}

// Reading is a reader's verdict on a case's file.
type Reading func(c Case) Result

// Unexposed are the variants, of those given, whose planted reader — the reader with that variant's check removed, plant(variant) — agrees with ref on every case: a check whose removal no file exposes (ADR-0028 §9.6 Decision 4, TestPlantedCheck).
func Unexposed(cases []Case, variants []string, ref Reading, plant func(variant string) Reading) []string {
	want := make([]Result, len(cases))
	for i, c := range cases {
		want[i] = ref(c)
	}
	var out []string
	for _, v := range variants {
		if !exposes(plant(v), cases, want) {
			out = append(out, v)
		}
	}
	return out
}

// exposes reports a reader whose verdict on some case differs from want's.
func exposes(planted Reading, cases []Case, want []Result) bool {
	for i, c := range cases {
		if !Agree(planted(c), want[i]) {
			return true
		}
	}
	return false
}
