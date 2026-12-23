package cgen_test

import "testing"

// DECISIONS 780 (3), CODEGEN.md §8a.5 CS-14, §8a.6 CS-20: the ReadAt of an absent element of a [T?] of records or variants, and the ReadValueAt of a {K: V?}, returns false and leaves *out as Read leaves the member of an absent field of that type; a present one returns true and leaves it as the element's Read does; in both header modes.
func TestCAbsentElements(t *testing.T) {
	c := drivenNamed(t, "out/c/nils")
	for _, header := range bothHeaders {
		e := *c.outs[c.at].e
		e.CHeader = header
		dir := writeFiles(t, generate(t, subject{c.outs[c.at].view, &e}), map[string]string{"absent_at.c": driver(t, "absent_at.c", "nils.gen.h")})
		for _, row := range hostedC99(t) {
			if got, want := run(t, dir, row, "absent_at.c", "nils.gen.c"), "9 right\n"; got != want {
				t.Errorf("%s%s:\n%s\nwant %s", row.Name, headerNames[header], got, want)
			}
		}
	}
}

// DECISIONS 780 (1), (3), CODEGEN.md §8a.11 CT-03: a presence reader without an out, or a ReadAt of an optional element, that reports the wrong presence stops the driver of the viewless fixture, in both header modes.
func TestCPresenceEqualsGetters(t *testing.T) {
	t.Parallel()
	c := drivenNamed(t, "out/c/nils")
	for _, m := range []mutation{
		{"return (view->has_[0] & 1u) != 0u; }", "return (view->has_[0] & 1u) == 0u; }", "!Rone", "nils_BitsView_GetOne("},
		{"return (view->has_[0] & 2u) != 0u; }", "return (view->has_[0] & 1u) != 0u; }", "!Rgap", "nils_EarlyView_GetGap("},
		{"        return false;", "        return true;", "!Rnils_Rows_Lates_ReadAt", "bool nils_Rows_Lates_ReadAt("},
		{"        return false;", "        return true;", "!Rnils_Rows_ByShape_ReadValueAt", "bool nils_Rows_ByShape_ReadValueAt("},
	} {
		for _, header := range bothHeaders {
			t.Run(m.at+headerNames[header], func(t *testing.T) {
				t.Parallel()
				mutated(t, c, header, m)
			})
		}
	}
}
