package types_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TYPES.md §7.2, STDLIB.md §1.1 (DECISIONS 702): Unrefined drops refinements and widths at any depth but a map key.
func TestUnrefined(t *testing.T) {
	for _, tc := range []struct {
		in   types.Type
		want string
	}{
		{types.UInt16Type, "Int"},
		{label, "String"},
		{list(types.Int32Type), "[Int]"},
		{&types.OptionalType{Elem: types.UInt64Type}, "Int?"},
		{&types.MapType{Key: types.UInt8Type, Value: list(types.Int8Type)}, "{UInt8: [Int]}"},
		{types.Float32Type, "Float32"},
		{types.DurationType, "Duration"},
	} {
		if got := types.Unrefined(tc.in).String(); got != tc.want {
			t.Errorf("Unrefined(%s) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
