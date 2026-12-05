package project

import "testing"

// GRAMMAR.md §7.1, DECISIONS 659: the `canon` key has no leading zero and 0.0 is no version.
func TestVersionPattern(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"0.1", true}, {"0.2", true}, {"0.10", true}, {"1.0", true}, {"1.2", true}, {"10.0", true},
		{"0.0", false}, {"0.02", false}, {"00.2", false}, {"01.0", false}, {"1.01", false},
		{"1", false}, {"1.2.3", false}, {"", false},
	}
	for _, c := range cases {
		if got := versionPattern.MatchString(c.text); got != c.want {
			t.Errorf("versionPattern(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}
