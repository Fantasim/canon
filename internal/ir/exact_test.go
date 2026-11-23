package ir_test

import (
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// DECISIONS 534, 535, EVALUATION.md §6.2: a float slot holds a finite value of its width; at binary32 exactly a binary32 value, the overflow threshold 3.4028235677973366e38 (FLT_MAX plus half its last unit) and anything past it refused before a narrowing.
func TestExactAt(t *testing.T) {
	threshold := 3.4028235677973366e38
	for _, c := range []struct {
		f    float64
		bits int
		want bool
	}{
		{math.Copysign(0, -1), 32, true}, {math.SmallestNonzeroFloat32, 32, true}, {math.MaxFloat32, 32, true},
		{-math.MaxFloat32, 32, true}, {float64(float32(0.1)), 32, true},
		{0.1, 32, false}, {1e39, 32, false}, {-1e39, 32, false}, {threshold, 32, false}, {-threshold, 32, false},
		{math.Nextafter(threshold, 0), 32, false}, {math.SmallestNonzeroFloat64, 32, false},
		{math.NaN(), 32, false}, {math.Inf(1), 32, false}, {math.Inf(-1), 32, false},
		{0.1, 64, true}, {1e39, 64, true}, {math.MaxFloat64, 64, true}, {math.Copysign(0, -1), 64, true},
		{math.NaN(), 64, false}, {math.Inf(1), 64, false}, {math.Inf(-1), 64, false},
	} {
		if got := ir.ExactAt(c.f, c.bits); got != c.want {
			t.Errorf("ExactAt(%v, %d) = %v, want %v", c.f, c.bits, got, c.want)
		}
	}
}
