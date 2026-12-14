package progen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// The key positions of a keyed list, a table and a ref-keyed map are symbolic keys, which unknownName leaves alone.
func TestUnknownNameSkipsKeys(t *testing.T) {
	for _, tc := range []struct {
		rule, src string
		sites     func(target) []progen.Site
		want      []string // each site's focus text, in order
	}{
		{
			"TYPES.md §4.1, §1: no misspelled key of a keyed list: a symbolic key",
			"package m\nrecord P { id: Int }\nlet ps: [P] keyed by id = []\nfn f(k: Int) -> Int { return ps[k].id }\n",
			unknownName, []string{"zzps"},
		},
		{
			"TYPES.md §4.1, §1: no misspelled argument of a table's get",
			"package m\nrecord P { n: Int }\nlet ts: table P = {}\nfn f(k: String) -> Int { return ts.get(k)?.n ?? 0 }\n",
			unknownName, []string{"zzts"},
		},
		{
			"TYPES.md §4.1: the index of a plain list is a value, still misspelled",
			"package m\nfn f(xs: [Int], i: Int) -> Int { return xs[i] }\n",
			unknownName, []string{"zzxs", "zzi"},
		},
		{
			"TYPES.md §4.1: the index of a map of a named scalar key is a value, still misspelled",
			"package m\nfn f(m: {String: Int}, s: String) -> Int { return m[s] }\n",
			unknownName, []string{"zzm", "zzs"},
		},
		{
			"TYPES.md §4.1: a map keyed by a ref reads its index as a key: a symbolic key",
			"package m\nrecord P { id: Int }\nlet ps: [P] keyed by id = []\nfn f(m: {ref ps: Int}, r: ref ps) -> Int { return m[r] }\n",
			unknownName, []string{"zzm"},
		},
	} {
		var got []string
		for _, s := range tc.sites(fixtureTarget(tc.src)) {
			got = append(got, editTexts(s)[s.Focus])
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s: focus texts %q, want %q", tc.rule, got, tc.want)
		}
	}
}
