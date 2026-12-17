package cppgen

import (
	"maps"
	"slices"
	"testing"
)

// CODEGEN.md §3.4, §5.10: a label is a name after the word `goto` or, at a statement's start, before one `:`; every other name, a digit separator's neighbour included, is written bare.
func TestBareNamesTokens(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"goto label", "goto loop1;", []string{"goto"}},
		{"goto at a longer name's end", "const Ergoto Omega = x;", []string{"Ergoto", "Omega", "const", "x"}},
		{"label definition", "loop1:;", []string{}},
		{"label after a block", "{ loop2:; }", []string{}},
		{"ternary with a bare colon", "c?Alpha:Beta", []string{"Alpha", "Beta", "c"}},
		{"case label with a brace", "case Alpha: {", []string{"Alpha", "case"}},
		{"digit separator", "1'000 + After", []string{"After"}},
		{"hex digit separator", "0xFF'FF + After", []string{"After"}},
		{"character literal", "'a' + After", []string{"After"}},
		{"scope label", "A::B", []string{"A"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := slices.Sorted(maps.Keys(bareNames([]string{tc.line})))
			if !slices.Equal(got, slices.Sorted(slices.Values(tc.want))) {
				t.Errorf("bareNames(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}
