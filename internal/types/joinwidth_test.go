package types_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TYPES.md §6.4, §7.2, §7.3 (DECISIONS 704): two integers join to the first one's width, as canon 0.4.0 joined them.
func TestJoinKeepsFirstWidth(t *testing.T) {
	u8, i8, i64, f32 := types.UInt8Type, types.Int8Type, types.IntType, types.Float32Type
	opt := func(e types.Type) *types.OptionalType { return &types.OptionalType{Elem: e} }
	mapOf := func(k, v types.Type) *types.MapType { return &types.MapType{Key: k, Value: v} }
	for _, tc := range []struct {
		name string
		a, b types.Type
		want string
	}{
		{"sized then Int", u8, i64, "UInt8"},
		{"Int then sized", i64, u8, "Int"},
		{"one sized type", u8, u8, "UInt8"},
		{"two widths", u8, i8, "UInt8"},
		{"two widths, the other first", i8, u8, "Int8"},
		{"refined sized", &types.Refined{Of: u8, Range: &types.Bound{HasLo: true, Lo: types.Limit{I: 1}}}, u8, "UInt8"},
		{"none and sized", types.NoneType, u8, "UInt8?"},
		{"sized and none", u8, types.NoneType, "UInt8?"},
		{"optional sized and Int", opt(u8), i64, "UInt8?"},
		{"two optional sized", opt(u8), opt(u8), "UInt8?"},
		{"lists of one width", list(u8), list(u8), "[UInt8]"},
		{"lists, sized first", list(u8), list(i64), "[UInt8]"},
		{"lists, Int first", list(i64), list(u8), "[Int]"},
		{"lists of two widths", list(u8), list(i8), "[UInt8]"},
		{"none and a list", types.NoneType, list(u8), "[UInt8]?"},
		{"nested lists of one width", list(list(u8)), list(list(u8)), "[[UInt8]]"},
		{"nested lists, Int first", list(list(i64)), list(list(u8)), "[[Int]]"},
		{"nested lists, sized first", list(list(u8)), list(list(i64)), "[[UInt8]]"},
		{"optionals in lists, sized first", list(opt(u8)), list(opt(i64)), "[UInt8?]"},
		{"map values, sized first", mapOf(types.StringType, u8), mapOf(types.StringType, i64), "{String: UInt8}"},
		{"map values, Int first", mapOf(types.StringType, i64), mapOf(types.StringType, u8), "{String: Int}"},
		{"map keys, sized first", mapOf(u8, i64), mapOf(i64, i64), "{UInt8: Int}"},
		{"map keys, Int first", mapOf(i64, i64), mapOf(u8, i64), "{Int: Int}"},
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
