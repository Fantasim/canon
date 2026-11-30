package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TestFieldLabels is ERRORS.md §1.3 for E8101's field argument (CODEGEN.md §4.1, DECISIONS 278, 456): a field of a record the finding's package declares is bare, one of another package's record is `pkg.Record.field`, an applied record is named by its record, a variant case by `Variant.Case`, and a collection whose element is no record names the bare field.
func TestFieldLabels(t *testing.T) {
	rec := &types.RecordType{Pkg: "b", Name: "Leaf"}
	own := &types.RecordType{Pkg: "a", Name: "Own"}
	variant := &types.VariantType{Pkg: "b", Name: "V"}
	cases := []struct {
		name string
		elem types.Type
		want string
	}{
		{"foreign record", rec, "b.Leaf.n"},
		{"same package record", own, "n"},
		{"foreign applied record", &types.AppliedRecord{Rec: rec}, "b.Leaf.n"},
		{"same package applied record", &types.AppliedRecord{Rec: own}, "n"},
		{"foreign variant case", &types.CaseType{Variant: variant, Name: "c"}, "b.V.c.n"},
		{"element that is no record", types.IntType, "n"},
	}
	for _, tc := range cases {
		c := &safeInts{u: &unit{p: &Package{Name: "a"}}}
		coll := &types.Collection{Elem: tc.elem, KeyedBy: &types.Field{Name: "n", Type: types.IntType}}
		if got := c.leafLabel(coll, coll.KeyedBy); got != tc.want {
			t.Errorf("%s: leafLabel = %q, want %q", tc.name, got, tc.want)
		}
	}
}
