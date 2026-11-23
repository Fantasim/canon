package std_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// TYPES.md §7.1, §7.3: unary minus takes its width from the static type of the negation, never from the operand's tag (DECISIONS 534).
func TestNegTakesStaticWidth(t *testing.T) {
	for _, tc := range []struct {
		tag, static, want types.Type
	}{
		{types.Float32Type, types.FloatType, types.FloatType},
		{types.FloatType, types.Float32Type, types.Float32Type},
		{types.Float32Type, types.Float32Type, types.Float32Type},
	} {
		v, ok := std.Neg(&countingHost{}, &value.Float{V: 0.5, T: tc.tag}, tc.static, nil)
		f, isFloat := v.(*value.Float)
		if !ok || !isFloat || f.V != -0.5 || f.T != tc.want {
			t.Errorf("-(0.5 tagged %v) at %v = %v, want -0.5 tagged %v", tc.tag, tc.static, v, tc.want)
		}
	}
}
