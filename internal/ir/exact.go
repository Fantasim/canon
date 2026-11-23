package ir

import (
	"math"

	"github.com/fantasim/canonlang/internal/types"
)

// ExactAt reports f a finite value of the float width bits, as a generator writes one at a float slot (a literal, a bound, a bound constant, a range side, a vector value): at binary64 any finite value; at binary32 one narrowing keeps (-0.0 and subnormals included), the magnitude judged against the largest binary32 before any narrowing, since Go leaves float32 of an out-of-range value to the implementation. Every float from there up to the overflow threshold 3.4028235677973366e38 rounds to the largest binary32 and is no binary32 value, so this refuses exactly what the threshold and the narrowing together refuse (EVALUATION.md §6.2; DECISIONS 534, 535; ADR-0027 §8.4).
func ExactAt(f float64, bits int) bool {
	if bits == types.Float32Type.Bits {
		return math.Abs(f) <= math.MaxFloat32 && float64(float32(f)) == f
	}
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
