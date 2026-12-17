package types_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TYPES.md §6.4, §7.2, §7.3 (DECISIONS 702): a scalar or optional width drops; a component keeps one both hold, else Int; Float32 stays.
func TestJoinDropsWidth(t *testing.T) {
	u8, i8, i64, f32 := types.UInt8Type, types.Int8Type, types.IntType, types.Float32Type
	opt := func(e types.Type) *types.OptionalType { return &types.OptionalType{Elem: e} }
	mapOf := func(k, v types.Type) *types.MapType { return &types.MapType{Key: k, Value: v} }
	for _, tc := range []struct {
		name string
		a, b types.Type
		want string
	}{
		{"sized then Int", u8, i64, "Int"},
		{"Int then sized", i64, u8, "Int"},
		{"one sized type", u8, u8, "Int"},
		{"two widths", u8, i8, "Int"},
		{"refined sized", &types.Refined{Of: u8, Range: &types.Bound{HasLo: true, Lo: types.Limit{I: 1}}}, u8, "Int"},
		{"none and sized", types.NoneType, u8, "Int?"},
		{"sized and none", u8, types.NoneType, "Int?"},
		{"optional sized and Int", opt(u8), i64, "Int?"},
		{"two optional sized", opt(u8), opt(u8), "Int?"},
		{"lists of one width", list(u8), list(u8), "[UInt8]"},
		{"lists, sized first", list(u8), list(i64), "[Int]"},
		{"lists, Int first", list(i64), list(u8), "[Int]"},
		{"lists of two widths", list(u8), list(i8), "[Int]"},
		{"none and a list", types.NoneType, list(u8), "[UInt8]?"},
		{"nested lists of one width", list(list(u8)), list(list(u8)), "[[UInt8]]"},
		{"nested lists of two widths", list(list(i64)), list(list(u8)), "[[Int]]"},
		{"optionals in lists, one width", list(opt(u8)), list(opt(u8)), "[UInt8?]"},
		{"optionals in lists, two widths", list(opt(u8)), list(opt(i64)), "[Int?]"},
		{"map values of one width", mapOf(types.StringType, u8), mapOf(types.StringType, u8), "{String: UInt8}"},
		{"map values, sized first", mapOf(types.StringType, u8), mapOf(types.StringType, i64), "{String: Int}"},
		{"map values, Int first", mapOf(types.StringType, i64), mapOf(types.StringType, u8), "{String: Int}"},
		{"map keys of one width", mapOf(u8, i64), mapOf(u8, i64), "{UInt8: Int}"},
		{"map keys, sized first", mapOf(u8, i64), mapOf(i64, i64), "{Int: Int}"},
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
