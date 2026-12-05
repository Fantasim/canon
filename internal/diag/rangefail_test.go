package diag

import "testing"

// CODEGEN.md §5.15, ADR-0028 §9.2 Decision 2: the three refinement prefixes are the old decoder texts byte for byte, trailing space included; an unknown variant has none.
func TestRangeFailPrefix(t *testing.T) {
	for _, c := range []struct{ variant, want string }{
		{"value", "expected a value in "},
		{"byteLength", "expected a byte length in "},
		{"elementCount", "expected an element count in "},
		{"domain", ""},
		{"notData", ""},
		{"nope", ""},
		{"", ""},
	} {
		if got := RangeFailPrefix(c.variant); got != c.want {
			t.Errorf("RangeFailPrefix(%q) = %q, want %q", c.variant, got, c.want)
		}
	}
}
