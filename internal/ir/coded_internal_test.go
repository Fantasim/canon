package ir

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TestCodedDefineLines proves CODEGEN.md §7.9 (DECISIONS 390, 619, 681): a coded table's defines are its keys as written, in any order, following its let's place among the package's declarations, and inside it the codes ascending, never entry order (a written key the value lacks, tin, last); its keys take the member rule of the prefix.
func TestCodedDefineLines(t *testing.T) {
	set := &IDSet{Table: "a.tiers", Keys: []string{"gold", "T_bronze", "silver"}, Codes: []int64{9, 5, 3}, Retired: []bool{false, true, false}}
	set.defines = letDefines{prefix: "T_", present: true, keys: []string{"silver", "gold", "T_bronze", "T_tin"}, order: 1}
	p := &Package{
		Name:   "a",
		Types:  []Type{&Enum{Pkg: "a", Name: "Kind", Members: []*EnumMember{{Name: "ONE"}}, CppDefines: "K_", HasCppDefines: true, Order: 2}},
		Consts: []*Const{{Name: "MAX", Type: TypeRef{Kind: types.Int}, CppDefines: "", HasCppDefines: true, Order: 0}},
		Values: []*Value{{Name: "tiers", Type: TypeRef{Kind: types.Table, Coded: set}}, {Name: "plain", Type: TypeRef{Kind: types.Table}}},
	}
	var got []string
	for _, d := range CppDefineLines(p) {
		got = append(got, d.Name)
	}
	if want := []string{"MAX", "T_silver", "T_bronze", "T_gold", "T_tin", "K_ONE"}; !slices.Equal(got, want) {
		t.Errorf("CppDefineLines = %v, want %v", got, want)
	}
	if got := CppDefineNames(p); !slices.Equal(got, []string{"K_ONE", "MAX", "T_bronze", "T_gold", "T_silver", "T_tin"}) {
		t.Errorf("CppDefineNames = %v", got)
	}
}
