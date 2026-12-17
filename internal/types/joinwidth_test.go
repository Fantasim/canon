package types_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TYPES.md §6.4, §7.2, §7.3 (DECISIONS 702): a join drops a width at any depth but a map key; Float32 keeps its own.
func TestJoinDropsWidth(t *testing.T) {
	u8, i8, f32 := types.UInt8Type, types.Int8Type, types.Float32Type
	optU8 := &types.OptionalType{Elem: u8}
	mapOf := func(k, v types.Type) *types.MapType { return &types.MapType{Key: k, Value: v} }
	for _, tc := range []struct {
		name string
		a, b types.Type
		want string
	}{
		{"sized then Int", u8, types.IntType, "Int"},
		{"Int then sized", types.IntType, u8, "Int"},
		{"one sized type", u8, u8, "Int"},
		{"two widths", u8, i8, "Int"},
		{"refined sized", &types.Refined{Of: u8, Range: &types.Bound{HasLo: true, Lo: types.Limit{I: 1}}}, u8, "Int"},
		{"none and sized", types.NoneType, u8, "Int?"},
		{"sized and none", u8, types.NoneType, "Int?"},
		{"optional sized and Int", optU8, types.IntType, "Int?"},
		{"lists", list(u8), list(types.IntType), "[Int]"},
		{"lists of one width", list(u8), list(u8), "[Int]"},
		{"none and a list", types.NoneType, list(u8), "[Int]?"},
		{"map values", mapOf(types.StringType, u8), mapOf(types.StringType, types.IntType), "{String: Int}"},
		{"map keys keep their width", mapOf(u8, u8), mapOf(u8, u8), "{UInt8: Int}"},
		{"Float32 keeps its width", f32, f32, "Float32"},
		{"Float32 and Float", f32, types.FloatType, "Float"},
	} {
		got, ok := types.Join(tc.a, tc.b)
		text := ""
		if ok {
			text = got.String()
		}
		if text != tc.want {
			t.Errorf("%s: Join(%s, %s) = %q, want %q", tc.name, tc.a, tc.b, text, tc.want)
		}
	}
}
