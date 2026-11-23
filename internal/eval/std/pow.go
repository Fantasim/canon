package std

import (
	"math"

	"github.com/fantasim/canonlang/internal/value"
)

// mathPow dispatches on y's dynamic type before floatOf widens an Int (DECISIONS 532 (D-POWINT), 533 (D-REALPOW)).
func mathPow(h Host, c *Call) (value.Value, bool) {
	x := floatOf(c.arg(0))
	if n, ok := c.arg(1).(*value.Int); ok {
		return floatResult(h, powInt(x, n.V), c.Prov)
	}
	f, ok := powFloat(x, floatOf(c.arg(1)))
	if !ok {
		return nil, false
	}
	return floatResult(h, f, c.Prov)
}

// powInt is STDLIB.md §2.2's steps, each product rounded by its conversion (CONFORMANCE.md §5).
func powInt(x float64, y int64) float64 {
	r, b := 1.0, x
	// m keeps y's sign, so |MinInt64| needs no unsigned type; truncating division halves |m|
	for m := y; m != 0; {
		if m&1 != 0 {
			r = float64(r * b)
		}
		m /= powHalving
		if m != 0 {
			b = float64(b * b)
		}
	}
	if y < 0 {
		return 1.0 / r
	}
	return r
}

// powFloat is STDLIB.md §2.2's real form in its order, Inf or NaN for E4104; false only past powMaxBits.
func powFloat(x, y float64) (float64, bool) {
	switch {
	case math.Trunc(y) == y:
		return powIntegral(x, y), true
	case x == 0:
		return powOfZero(y), true
	case x < 0:
		return math.NaN(), true
	case y == powHalf:
		// IEEE squareRoot is correctly rounded, so it is the correctly rounded x^0.5
		return math.Sqrt(x), true
	}
	if f, ok := powDyadic(x, y); ok {
		return f, true
	}
	f, _, ok := powZiv(x, y)
	return f, ok
}

// powIntegral is an integral y: the steps on its Int value when |y| < 2^63; past it (an even
// integer) 1.0 when |x| = 1, 0.0 when |x| < 1 and y > 0 or |x| > 1 and y < 0, else E4104.
func powIntegral(x, y float64) float64 {
	if math.Abs(y) < maxIntFloat {
		return powInt(x, int64(y))
	}
	ax := math.Abs(x)
	switch {
	case ax == 1:
		return 1.0
	case (ax < 1) == (y > 0):
		return 0
	}
	return math.Inf(1)
}

// powOfZero is x = 0 (either sign) with a non-integral y: +0.0 for y > 0, E4104 for y < 0.
func powOfZero(y float64) float64 {
	if y > 0 {
		return 0
	}
	return math.Inf(1)
}
