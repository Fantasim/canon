package bindiff_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// BINARY.md §4.1, §6.2, §6.3 (ADR-0028 §9.6 Decision 3): the set of some sample holds a file for each fault at the edge of a check, under the variant its check gives: a text with a surrogate or a code point past U+10FFFF, a single chunk shorter than its row ends, an integer at the first value past an upper bound.
func TestHostileEdges(t *testing.T) {
	all := hostileOf(t)
	met := map[string][]string{}
	for _, s := range samples(t) {
		for _, c := range all[s.name] {
			met[c.Name] = append(met[c.Name], s.name)
		}
	}
	for _, name := range []string{"utf8.surrogate", "utf8.pastUnicode", "rowEnd.chunkShort"} {
		if len(met[name]) == 0 {
			t.Errorf("no sample's set holds %s", name)
		}
	}
	if len(met["value.pastUpper"]) == 0 {
		t.Error("no sample's set holds value.pastUpper")
	}
	var past []string
	for name := range met {
		if _, typ, ok := strings.Cut(name, "intRange.pastUpper."); ok && !strings.Contains(typ, ".") {
			past = append(past, typ)
		}
	}
	slices.Sort(past)
	if want := []string{"Int32", "Int8", "UInt16", "UInt64", "UInt8"}; !slices.Equal(past, want) {
		t.Errorf("integers past their type: %v, want %v; %v", past, want, slices.Sorted(maps.Keys(met)))
	}
}
