package std

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// The reference of the real form: root-and-power at refBits, sharing no series with powCtx.
const (
	refBits    = 768
	refCheck   = -640 // the reference is within 2^-640 of x^y (k square roots, then ±p products)
	refSamples = 3_000
	refExpSpan = 2_098 // x = (1 + u) × 2^e, e in -1074..1023
	refYBits   = 27    // |y| = (1 + u) × 2^j, j in -20..6
	refYLow    = 20
	refNearOne = 400   // x = 1 - j × 2^-53, |y| = n + 0.5 with n in [2^51, 2^52): the bound's worst case
	refNearJ   = 1_400 // j in 1..1400: x^y from about e^-700 to e^700
	refNearLow = 1 << 51
)

// rootPowRef is x^y for y = ±p / 2^k: k square roots of x, raised to p by binary powering, at refBits.
func rootPowRef(x, y float64) *big.Float {
	yv := new(big.Float).SetFloat64(math.Abs(y))
	k := 0
	for !yv.IsInt() {
		yv.SetMantExp(yv, 1)
		k++
	}
	p, _ := yv.Int(nil)
	r := new(big.Float).SetPrec(refBits).SetFloat64(x)
	for range k {
		r.Sqrt(r)
	}
	acc := new(big.Float).SetPrec(refBits).SetInt64(1)
	for i := p.BitLen() - 1; i >= 0; i-- {
		acc.Mul(acc, acc)
		if p.Bit(i) == 1 {
			acc.Mul(acc, r)
		}
	}
	if y < 0 {
		acc.Quo(new(big.Float).SetPrec(refBits).SetInt64(1), acc)
	}
	return acc
}

// refRound is the binary64 nearest r when r's ±2^refCheck interval rounds to one value; false near a tie.
func refRound(r *big.Float) (float64, bool) {
	d := new(big.Float).SetMantExp(r, refCheck)
	lo, _ := new(big.Float).SetPrec(refBits).Sub(r, d).Float64()
	hi, _ := new(big.Float).SetPrec(refBits).Add(r, d).Float64()
	return lo, lo == hi
}

// refSample is a seeded (x, y): x over every binade, subnormals included, y non-integral of either sign.
func refSample(rng *rand.Rand) (x, y float64) {
	x = math.Ldexp(1+float64(rng.Float64()), rng.IntN(refExpSpan)-1074)
	y = math.Ldexp(1+float64(rng.Float64()), rng.IntN(refYBits)-refYLow)
	if rng.IntN(2) == 0 {
		y = -y
	}
	return x, y
}

// refInputs is refSamples seeded refSample pairs, then refNearOne pairs of x a hair below 1 and |y| near 2^52.
func refInputs(seed1, seed2 uint64) [][2]float64 {
	rng := rand.New(rand.NewPCG(seed1, seed2))
	var in [][2]float64
	for range refSamples {
		x, y := refSample(rng)
		in = append(in, [2]float64{x, y})
	}
	for range refNearOne {
		x := 1 - math.Ldexp(float64(rng.IntN(refNearJ)+1), -mantBits)
		y := float64(rng.Int64N(refNearLow)+refNearLow) + powHalf
		if rng.IntN(2) == 0 {
			y = -y
		}
		in = append(in, [2]float64{x, y})
	}
	return in
}

// STDLIB.md §2.2, DECISIONS 533 (D-REALPOW): pow is the binary64 nearest x^y, against root-and-power at 768 bits.
func TestPowFloatMatchesReference(t *testing.T) {
	in := refInputs(3, 4)
	checked := 0
	for _, c := range in {
		x, y := c[0], c[1]
		if math.Trunc(y) == y {
			continue
		}
		want, sure := refRound(rootPowRef(x, y))
		got, ok := powFloat(x, y)
		if !ok || !sure {
			t.Errorf("pow(%v, %v): ok %v, reference sure %v", x, y, ok, sure)
			continue
		}
		checked++
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("pow(%v, %v) = %v (%016x), want %v (%016x)", x, y, got, math.Float64bits(got), want, math.Float64bits(want))
		}
	}
	if checked < len(in)*9/10 {
		t.Errorf("only %d of %d samples checked", checked, len(in))
	}
}

// STDLIB.md §2.2: the error bound Ziv's loop trusts holds: |v − x^y| ≤ 2^errExp × v / 2 at its first precision.
func TestPowErrorBound(t *testing.T) {
	for _, c := range refInputs(5, 6) {
		x, y := c[0], c[1]
		_, e := math.Frexp(x)
		g := powGuard(y, e-1)
		p := newPowCtx(powBits + g)
		v := p.approx(x, y)
		if v.IsInf() || v.Sign() == 0 {
			continue
		}
		ref := rootPowRef(x, y)
		diff := new(big.Float).SetPrec(refBits).Sub(v, ref)
		bound := new(big.Float).SetMantExp(v, p.errExp(g)-1)
		if diff.Abs(diff).Cmp(bound) > 0 {
			t.Errorf("pow(%v, %v) at %d bits: error %s exceeds %s", x, y, p.prec, diff.Text('g', 5), bound.Text('g', 5))
		}
	}
}

// boundTerms is the error of v, term by term, in units of u = 2^-W, beside the product errExp
// encodes: (|y| + 820)(|e| + 2)(W + 14). Every big operation is within u of its exact result.
func boundTerms(y float64, e, w int) (terms, product float64) {
	absY, absE, fw := math.Abs(y), math.Abs(float64(e)), float64(w)
	atanhTerms := fw/3 + 4                                      // s <= 1/3: J terms before the cut at 2^-(W+8)
	eA := float64(2*atanhTerms) + 4                             // ln m and ln 2: J sums, 4j + 2 roundings in term j, the tail
	lnX := float64((absE + 1) * (eA + 2))                       // e ln 2 + ln m, |e| <= 1075
	t := float64(absY*lnX) + 800                                // y ln x, |t| <= 800 (past it Inf or 0)
	r := float64(810 * (eA + 2))                                // t - n ln 2, |n| <= 1156, |r| < 0.7
	expR := float64(4.2*(fw+10)) + 6                            // e^r: K <= W + 10 terms, 2k roundings in term k, sums >= 0.3
	product = float64(float64((absY+820)*(absE+2)) * (fw + 14)) // e^d - 1 <= 1.01d: errExp's extra bit
	return t + r + expR, product
}

// STDLIB.md §2.2: the terms of the error bound stay under the product powGuard and errExp encode.
func TestPowErrorBoundTerms(t *testing.T) {
	for _, y := range []float64{1e-12, 0.3, 1.5, 8, 1e3, 1e9, 4.5e15} {
		for _, e := range []int{0, 1, -1, 52, -1074, 1023} {
			for _, w := range []int{140, 300, 1 << 10, 1 << 16} {
				terms, product := boundTerms(y, e, w)
				assertBound(t, terms <= product, y, e, w)
			}
		}
	}
}

func assertBound(t *testing.T, holds bool, y float64, e, w int) {
	t.Helper()
	if !holds {
		t.Errorf("y %v, e %d, W %d: the error terms exceed the bound's product", y, e, w)
	}
}

// STDLIB.md §2.2: ln 2 by the atanh series is ln 2 to 300 bits at least.
func TestPowLn2(t *testing.T) {
	const (
		ln2Digits = "0.693147180559945309417232121458176568075500134360255254120680009493393621969694715605863326996418687542"
		tolerance = -300
	)
	want, _, err := big.ParseFloat(ln2Digits, 10, refBits, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	diff := new(big.Float).SetPrec(refBits).Sub(powLn2(), want)
	if bound := new(big.Float).SetMantExp(big.NewFloat(1), tolerance); diff.Abs(diff).Cmp(bound) > 0 {
		t.Errorf("ln 2 is %s from ln 2", diff.Text('g', 5))
	}
}
