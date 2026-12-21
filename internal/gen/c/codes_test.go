package cgen_test

import (
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// DECISIONS 751 (4), 737, CL-14, CL-18: a @codes enum column is never dictionary-coded; it holds positions and reads its code through the composed step of a coded ref, the enum's code table last.
func TestCodesEnumNeverDict(t *testing.T) {
	want := map[string][]string{
		"dict": {"dict.byNumber|value"}, "items": {"items.stock|key", "items.effects|buff.element"},
		"effects": {"effects|buff.element"}, "element": {"element|"},
		"shop": {"shop|effect.buff.element", "shop|maybe.buff.element"},
	}
	for _, v := range layoutOf(t, bakedOf(t, "basic")).Values {
		for _, at := range want[v.Name] {
			cols := valueColumns(v, at)
			if len(cols) == 0 {
				t.Errorf("%s %s: no column", v.Name, at)
			}
			if i := slices.IndexFunc(cols, dictCoded); i >= 0 {
				t.Errorf("%s %s: elem %d coding %d", v.Name, at, cols[i].Elem, cols[i].Coding)
			}
		}
	}
}

// dictCoded reports a column read otherwise than as a coded ref's composed step, or dictionary-coded.
func dictCoded(c *clayout.Column) bool {
	return c.Elem != clayout.ElemCodedRef || c.Coding == clayout.CodingDict
}

// valueColumns are v's value columns at "segment position|path".
func valueColumns(v *clayout.Value, at string) []*clayout.Column {
	var out []*clayout.Column
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			if s.Position+"|"+c.Path == at && c.Role == clayout.RoleValue {
				out = append(out, c)
			}
		}
	}
	return out
}
