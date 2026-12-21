package cgen_test

import (
	"strings"
	"testing"
)

// DECISIONS 750 (2), CODEGEN.md §8a.5 CS-14: Begin and Next exist for lists of non-optional elements and maps of non-optional values only; [T?] and {K: V?} are read through At and ValueAt.
func TestCursorsNonOptional(t *testing.T) {
	p := bakedOf(t, "basic")
	h := fileOf(t, generate(t, subject{p, cEmit(p)}), ".gen.h")
	for _, c := range []struct {
		name string
		want bool
	}{
		{"basic_Shop_Prices_Begin(", true}, {"basic_Shop_Prices_Next(", true}, {"basic_Shop_ByName_Begin(", true},
		{"basic_Shop_Bits_Begin(", true}, {"basic_Shop_Odds_At(", true}, {"basic_Shop_Ages_ValueAt(", true},
		{"basic_Shop_Odds_Begin(", false}, {"basic_Shop_Odds_Next(", false},
		{"basic_Shop_Ages_Begin(", false}, {"basic_Shop_Ages_Next(", false},
	} {
		if got := strings.Contains(h, c.name); got != c.want {
			t.Errorf("%s declared: %v, want %v", c.name, got, c.want)
		}
	}
}
