package cruntime

import (
	"slices"
	"strings"
	"testing"
)

// DECISIONS 747 (8), 748 (6), CODEGEN.md §3.5 CN-08: the parameter, local and fixed view member words generated C writes are these, and every one is in Identifiers, so a define of that name is refused.
func TestCodeWords(t *testing.T) {
	want := strings.Fields("ev v row cells wire out code p i view lo hi probe at c seen as kind branch has_ l m key value id h cur r e i_ reserved_")
	if got := codeWords(); !slices.Equal(got, want) {
		t.Errorf("code words %v, want %v", got, want)
	}
	ids := Identifiers()
	for _, w := range want {
		if !slices.Contains(ids, w) {
			t.Errorf("%s is not in Identifiers", w)
		}
	}
	if !slices.IsSorted(ids) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
		t.Error("Identifiers are not sorted and distinct")
	}
}
