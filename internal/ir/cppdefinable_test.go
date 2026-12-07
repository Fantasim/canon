package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// tableOf is a table of one-field records, stable or not.
func tableOf(stable bool, field *types.Field) *types.TableType {
	return &types.TableType{Stable: stable, Elem: &types.RecordType{Name: "Row", Fields: []*types.Field{field}}}
}

// CODEGEN.md §7.9 (E8012 `cppDefine`), ADR-0028 §12.9: @cpp(defines:) fits an enum, a constant whose type has a C++ literal, and the let of a coded stable table; a list constant and a plain table do not.
func TestCppDefinable(t *testing.T) {
	enum := &types.EnumType{Name: "Kind"}
	cases := []struct {
		name string
		t    types.Type
		want bool
	}{
		{"an enum", enum, true},
		{"an Int constant", types.IntType, true},
		{"a Bool constant", types.BoolType, true},
		{"a String constant", types.StringType, true},
		{"a list constant", &types.ListType{Elem: types.IntType}, false},
		{"a Float constant", types.FloatType, false},
		{"a coded stable table's let", tableOf(true, &types.Field{Name: "id", Stable: true, Type: types.IntType}), true},
		{"a stable table without a code field", tableOf(true, &types.Field{Name: "id", Type: types.IntType}), false},
		{"a plain table's let", tableOf(false, &types.Field{Name: "id", Stable: true, Type: types.IntType}), false},
		{"no type", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ir.CppDefinable(c.t); got != c.want {
				t.Errorf("CppDefinable = %v, want %v", got, c.want)
			}
		})
	}
}
