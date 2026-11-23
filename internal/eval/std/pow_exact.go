package std

import (
	"math"
	"math/big"
)

// powDyadic is x^y for x > 0 and y = ±p / 2^k non-integral when it is a binary fraction, rounded
// once: x = a × 2^e with a odd is then c^(2^k) × 2^(q × 2^k), and x^y = c^(±p) × 2^(±q × p).
// Every exact tie is such a value; false leaves an irrational or non-dyadic x^y to powZiv.
func powDyadic(x, y float64) (float64, bool) {
	a, e := dyadic(x)
	p, ey := dyadic(y)
	k := -ey
	c, ok := oddRoot(a, k)
	if !ok || !twoPowerDivides(k, e) {
		return 0, false
	}
	if y < 0 {
		p = -p
	}
	num, ok := oddPower(c, p)
	if !ok {
		return 0, false
	}
	// a clamped |p| keeps every exponent past the binary64 range past it, on the same side
	return dyadicFloat(num, int64(e>>k)*max(min(p, powExactSpan), -powExactSpan)), true
}

// twoPowerDivides reports 2^k dividing e; |e| < 2^11, so a large k divides only e = 0.
func twoPowerDivides(k, e int) bool {
	return e == 0 || k < powMaxShift && e%(1<<k) == 0
}

// dyadic is |v| = odd × 2^exp for a finite nonzero v (Frexp and Ldexp only move the exponent).
func dyadic(v float64) (odd int64, exp int) {
	frac, e := math.Frexp(math.Abs(v))
	odd, exp = int64(math.Ldexp(frac, mantBits)), e-mantBits
	for odd&1 == 0 {
		odd >>= 1
		exp++
	}
	return odd, exp
}

// oddRoot is c with c^(2^k) = a for an odd a below 2^53: 1 for a = 1, else k ≤ powMaxRoot (3^64 > 2^53).
func oddRoot(a int64, k int) (int64, bool) {
	if a == 1 {
		return 1, true
	}
	if k > powMaxRoot {
		return 0, false
	}
	r := big.NewInt(a)
	for range k {
		r.Sqrt(r)
	}
	back := new(big.Int).Exp(r, big.NewInt(1<<k), nil)
	return r.Int64(), back.Cmp(big.NewInt(a)) == 0
}

// oddPower is c^p when it is an integer of at most powExactBits bits; a larger one is no binary64
// and no midpoint, and c^p for p < 0 and c > 1 is no binary fraction.
func oddPower(c, p int64) (*big.Int, bool) {
	bc := big.NewInt(c)
	switch {
	case c == 1:
		return bc, true
	case p < 0 || p*int64(bc.BitLen()) > powExactBits:
		return nil, false
	}
	return bc.Exp(bc, big.NewInt(p), nil), true
}

// dyadicFloat is num × 2^e rounded once to binary64, nearest even, subnormals and overflow included.
func dyadicFloat(num *big.Int, e int64) float64 {
	top := e + int64(num.BitLen())
	switch {
	case top > powTopExp:
		return math.Inf(1)
	case top < powBottomExp:
		return 0
	}
	f := new(big.Float).SetInt(num)
	r, _ := f.SetMantExp(f, int(e)).Float64()
	return r
}
