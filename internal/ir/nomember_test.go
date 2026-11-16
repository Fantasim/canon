package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// TestNoMemberTypeName: E8304's typ is the enum's qualified name, and Kind(<qualified name>) for a variant's case kind (CODEGEN.md §5.10; ERRORS.md E8304).
func TestNoMemberTypeName(t *testing.T) {
	tests := []struct {
		name string
		ref  ir.TypeRef
		want string
	}{
		{"enum", ir.TypeRef{Kind: types.Enum, Named: &ir.Enum{Pkg: "ctl", Name: "Tone"}}, "ctl.Tone"},
		{"variant", ir.TypeRef{Kind: types.Variant, Named: &ir.Variant{Pkg: "ctl", Name: "Shape"}}, "Kind(ctl.Shape)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ir.NoMemberTypeName(tc.ref); got != tc.want {
				t.Errorf("NoMemberTypeName = %q, want %q", got, tc.want)
			}
		})
	}
}
