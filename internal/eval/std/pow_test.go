package std_test

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// e4104 is the outcome of a call that reports the code for a NaN or infinite float.
var e4104 = string(diag.E4104.Def().Code)

// powHost is countingHost, keeping the code of each hard error a built-in reports.
type powHost struct {
	countingHost
	codes []diag.Code
}

func (h *powHost) Fail(b *diag.Builder) {
	bag := diag.NewBag(&source.FileSet{}, "")
	b.Report(bag)
	for _, f := range bag.Findings() {
		h.codes = append(h.codes, f.Code)
	}
}

func flt(v float64) value.Value   { return &value.Float{V: v, T: types.FloatType} }
func flt32(v float32) value.Value { return &value.Float{V: float64(v), T: types.Float32Type} }
func integer(v int64) value.Value { return &value.Int{V: v, T: types.IntType} }

// callFree runs free function name on args at static result type res: the result's bits as
// %016x, or the code it reports; a result of another type than want is reported as such.
func callFree(name string, res types.Type, args ...value.Value) string {
	h := &powHost{}
	v, ok := std.Free(h, &std.Call{Name: name, Args: args, Result: res})
	if !ok {
		if len(h.codes) != 1 {
			return fmt.Sprintf("failed with %v", h.codes)
		}
		return string(h.codes[0])
	}
	f, isFloat := v.(*value.Float)
	if !isFloat || f.T != res {
		return fmt.Sprintf("%v of type %v", v, v.Type())
	}
	return fmt.Sprintf("%016x", math.Float64bits(f.V))
}

// callPow is pow(x, y): a Float, by the row of y's dynamic type.
func callPow(x, y value.Value) string { return callFree("pow", types.FloatType, x, y) }

// powCase is pow(x, y) and its expected bits (or code), derived from the algorithm's
// definition: D-POWINT's steps replayed in binary64 outside Go, and for a real exponent the
// exact value at 100 decimal digits rounded once to binary64.
type powCase struct {
	name string
	x, y value.Value
	want string
}

// powIntCases are STDLIB.md §2.2's integer form; rows marked "math.Pow differs" fail on v0.3's math.Pow.
var powIntCases = []powCase{
	{"0^0 is 1", flt(0), integer(0), "3ff0000000000000"},
	{"-0^0 is 1", flt(math.Copysign(0, -1)), integer(0), "3ff0000000000000"},
	{"max^0 is 1", flt(math.MaxFloat64), integer(0), "3ff0000000000000"},
	{"-0^3 keeps the sign", flt(math.Copysign(0, -1)), integer(3), "8000000000000000"},
	{"-0^-1 is a pole", flt(math.Copysign(0, -1)), integer(-1), e4104},
	{"0^-1 is a pole", flt(0), integer(-1), e4104},
	{"1e200^-2 underflows on the way", flt(1e200), integer(-2), "0000000000000000"},
	{"2^MIN: |MIN| is 2^63", flt(2), integer(math.MinInt64), "0000000000000000"},
	{"0.5^MIN overflows", flt(0.5), integer(math.MinInt64), e4104},
	{"-1^MIN is 1", flt(-1), integer(math.MinInt64), "3ff0000000000000"},
	{"-1^MAX is -1 (math.Pow differs)", flt(-1), integer(math.MaxInt64), "bff0000000000000"},
	{"1.0000001^MAX overflows", flt(1.0000001), integer(math.MaxInt64), e4104},
	{"10^309 overflows", flt(10), integer(309), e4104},
	{"1.1^100", flt(1.1), integer(100), "40caea4e6126bb8c"},
	{"-1.5^-7", flt(-1.5), integer(-7), "bfadf75680feb65f"},
	{"0.1^3", flt(0.1), integer(3), "3f50624dd2f1a9fd"},
	{"-2^3", flt(-2), integer(3), "c020000000000000"},
	{"a subnormal power, inverted (math.Pow differs)", flt(-0.002982215265734935), integer(-122), "7fe6bbedf5875295"},
	{"2^1023 is the largest power of two", flt(2), integer(1023), "7fe0000000000000"},
	{"2^1024 overflows", flt(2), integer(1024), e4104},
	{"2^-1022 is the smallest normal", flt(2), integer(-1022), "0010000000000000"},
	{"2^-1024: the power overflows on the way, so 0 (math.Pow differs)", flt(2), integer(-1024), "0000000000000000"},
	{"2^-1074: the power overflows on the way, so 0 (math.Pow differs)", flt(2), integer(-1074), "0000000000000000"},
	{"0.5^1074 is the smallest subnormal", flt(0.5), integer(1074), "0000000000000001"},
	{"0.5^1075 rounds to 0", flt(0.5), integer(1075), "0000000000000000"},
	{"a subnormal base", flt(5e-324), integer(1), "0000000000000001"},
	{"a subnormal base inverted overflows", flt(5e-324), integer(-1), e4104},
	{"a subnormal square", flt(1e-160), integer(2), "00000000000007e8"},
	{"3^-700: the power overflows, so 0", flt(3), integer(-700), "0000000000000000"},
	{"a Float32 base is widened exactly", flt32(1.1), integer(2), "3ff35c2903d70a40"},
	{"a Float32 base, negative exponent", flt32(1.1), integer(-3), "3fe80ac53c21a447"},
}

// STDLIB.md §2.2 (pow with an Int exponent), DECISIONS 532 (D-POWINT): the steps, an Int exponent at MinInt64, zeros, infinities and subnormals on the way.
func TestPowIntExponent(t *testing.T) {
	for _, c := range powIntCases {
		if got := callPow(c.x, c.y); got != c.want {
			t.Errorf("%s: pow(%s, %s) = %s, want %s", c.name, c.x.CanonText(), c.y.CanonText(), got, c.want)
		}
	}
}

// STDLIB.md §2.2, DECISIONS 532 (D-POWINT): pow(x, 1) is x and pow(x, -1) is 1.0 / x, bit for bit.
func TestPowIntExponentOneAndMinusOne(t *testing.T) {
	for _, x := range []float64{1.1, -1.1, 3, 1e-300, -5e-324, math.MaxFloat64, 0.1, math.Copysign(0, -1), 2.5e-308} {
		if got, want := callPow(flt(x), integer(1)), fmt.Sprintf("%016x", math.Float64bits(x)); got != want {
			t.Errorf("pow(%v, 1) = %s, want %s", x, got, want)
		}
		want := fmt.Sprintf("%016x", math.Float64bits(1/x))
		if math.IsInf(1/x, 0) {
			want = e4104
		}
		if got := callPow(flt(x), integer(-1)); got != want {
			t.Errorf("pow(%v, -1) = %s, want %s", x, got, want)
		}
	}
}

// powRealCases are STDLIB.md §2.2's real form; rows marked "math.Pow differs" fail on v0.3's math.Pow.
var powRealCases = []powCase{
	{"2^1.2 (math.Pow differs with FMA)", flt(2), flt(1.2), "4002611186bae674"},
	{"5^1.2 (math.Pow differs without FMA)", flt(5), flt(1.2), "401b98374309f0fe"},
	{"14^1.2 (math.Pow differs with FMA)", flt(14), flt(1.2), "4037bba97b70eb82"},
	{"1.5^-0.25 (math.Pow differs)", flt(1.5), flt(-0.25), "3fecea4ebfc356e6"},
	{"0.75^-3.5", flt(0.75), flt(-3.5), "4005e583e0aae73e"},
	{"7^-1.1", flt(7), flt(-1.1), "3fbe1ac3b46a543a"},
	{"2^0.25", flt(2), flt(0.25), "3ff306fe0a31b715"},
	{"1^0.3 is 1", flt(1), flt(0.3), "3ff0000000000000"},
	{"a subnormal base", flt(5e-324), flt(0.25), "2f26a09e667f3bcd"},
	{"a subnormal result", flt(1e-300), flt(1.03), "0000b8157268fdab"},
	{"just below the largest Float", flt(math.MaxFloat64), flt(0.9999999999999999), "7feffffffffffd39"},
	{"just past the largest Float", flt(math.MaxFloat64), flt(1.0000000000000002), e4104},
	{"1e300^2.5 overflows", flt(1e300), flt(2.5), e4104},
	{"1e-300^-1.5 overflows", flt(1e-300), flt(-1.5), e4104},
	{"1e-300^1.5 underflows to 0", flt(1e-300), flt(1.5), "0000000000000000"},
	{"a Float32 base is widened exactly", flt32(1.1), flt(1.2), "3ff1f04f515817cf"},
	{"a Float32 exponent is widened exactly", flt(2), flt32(1.2), "4002611190ebf1b8"},
	{"integral y takes the steps: -0^3.0", flt(math.Copysign(0, -1)), flt(3), "8000000000000000"},
	{"integral y takes the steps: -2^3.0", flt(-2), flt(3), "c020000000000000"},
	{"integral y takes the steps: 2^-1074.0 (math.Pow differs)", flt(2), flt(-1074), "0000000000000000"},
	{"integral y takes the steps: 10^400.0", flt(10), flt(400), e4104},
	{"integral y takes the steps: 0^-1.0", flt(0), flt(-1), e4104},
	{"integral y takes the steps: -1^(2^52+1)", flt(-1), flt(4503599627370497), "bff0000000000000"},
	{"|y| >= 2^63: 0.5^-1e19", flt(0.5), flt(-1e19), e4104},
	{"|y| >= 2^63: 2^-1e19", flt(2), flt(-1e19), "0000000000000000"},
	{"|y| >= 2^63: 0^-1e19", flt(0), flt(-1e19), e4104},
	{"|y| >= 2^63: -1^1e19", flt(-1), flt(1e19), "3ff0000000000000"},
	{"|y| >= 2^63: -1^-2^63", flt(-1), flt(-9223372036854775808), "3ff0000000000000"},
	{"|y| >= 2^63: 0.5^1e19", flt(0.5), flt(1e19), "0000000000000000"},
	{"|y| >= 2^63: -0.5^1e19", flt(-0.5), flt(1e19), "0000000000000000"},
	{"|y| >= 2^63: 2^1e19", flt(2), flt(1e19), e4104},
	{"|y| >= 2^63: -2^-1e19", flt(-2), flt(-1e19), "0000000000000000"},
	{"x = 0 before y = 0.5: -0^0.5 is +0", flt(math.Copysign(0, -1)), flt(0.5), "0000000000000000"},
	{"x = 0: -0^1.5 is +0", flt(math.Copysign(0, -1)), flt(1.5), "0000000000000000"},
	{"x = 0: 0^2.5 is +0", flt(0), flt(2.5), "0000000000000000"},
	{"x = 0: -0^-0.5 is a pole", flt(math.Copysign(0, -1)), flt(-0.5), e4104},
	{"x < 0, non-integral y: -8^0.5", flt(-8), flt(0.5), e4104},
	{"x < 0, non-integral y: -2^1.5", flt(-2), flt(1.5), e4104},
	{"y = 0.5 is sqrt", flt(2), flt(0.5), "3ff6a09e667f3bcd"},
	{"y = 0.5 of a subnormal", flt(5e-324), flt(0.5), "1e60000000000000"},
	{"y = -0.5 of 4 is exact", flt(4), flt(-0.5), "3fe0000000000000"},
	{"y = -0.5 of 2, correctly rounded (1 / sqrt differs)", flt(2), flt(-0.5), "3fe6a09e667f3bcd"},
	{"y = -0.5 of 3, correctly rounded (1 / sqrt differs)", flt(3), flt(-0.5), "3fe279a74590331c"},
	{"y = -0.5 of 7, correctly rounded (1 / sqrt differs)", flt(7), flt(-0.5), "3fd83091e6a7f7e7"},
	{"y = -0.5 of 1.5, correctly rounded (1 / sqrt differs)", flt(1.5), flt(-0.5), "3fea20bd700c2c3e"},
	{"y = -0.5 of 6, correctly rounded (1 / sqrt differs)", flt(6), flt(-0.5), "3fda20bd700c2c3e"},
	{"|y| = 2^63 is past the steps: 2^(2^63) overflows", flt(2), flt(9223372036854775808), e4104},
	{"x^y a hair under the largest Float", flt(math.MaxFloat64), flt(0.9999999990686774), "7feffffe9d1bd7bf"},
	{"the smallest subnormal to 1 + ulp", flt(5e-324), flt(1.0000000000000002), "0000000000000001"},
	{"the smallest subnormal to 1 - ulp", flt(5e-324), flt(0.9999999999999999), "0000000000000001"},
	{"(2^-430)^2.5 = 2^-1075 exactly, a tie to even: 0", fltBits("2510000000000000"), flt(2.5), "0000000000000000"},
	{"(2^-860)^1.25 = 2^-1075 exactly, a tie to even: 0", fltBits("0a30000000000000"), flt(1.25), "0000000000000000"},
	{"just above 2^-1075 rounds to the smallest subnormal", fltBits("2510000000000001"), flt(2.5), "0000000000000001"},
	{"just below 2^-1075 rounds to 0", fltBits("250fffffffffffff"), flt(2.5), "0000000000000000"},
	{"(2^682)^1.5 = 2^1023 exactly", fltBits("6a90000000000000"), flt(1.5), "7fe0000000000000"},
	{"just below 2^1023", fltBits("6a8fffffffffffff"), flt(1.5), "7fdfffffffffffff"},
	{"just above 2^1023", fltBits("6a90000000000001"), flt(1.5), "7fe0000000000002"},
}

// powTieCases are exact binary64 midpoints x^y = c^p × 2^n, rounded to even; each failed on the
// 128-bit approximation of the first EVAL-POW (one ulp, the tie decided by its error). Expected
// bits: the exact rational value (Python fractions) rounded half to even.
var powTieCases = []struct{ x, y, want string }{
	{"3601d02000000000", "400c000000000000", "1d3079005ddc1aa0"},
	{"3c9a5123a4400000", "3ffc000000000000", "3a1b070fcd6ba952"},
	{"5aa12d6b2291c200", "3ff4000000000000", "614d6800a7ee065c"},
	{"3a9b5becb0400000", "3ffc000000000000", "369ceda3d67a8c58"},
	{"696c6fd95cc20000", "3ff8000000000000", "7e2ace9937aeba78"},
	{"3e4f3c7e3bf20000", "3ff8000000000000", "3d7edc7f12ff4606"},
	{"46272b823f220000", "3ff8000000000000", "4943b739fb8408a4"},
	{"2660bbe880000000", "4004000000000000", "000ca800e0fdadb4"},
	{"3265cb6ac9587420", "3ff2000000000000", "30b4c5e1c7e84eae"},
	{"2de2912000000000", "400c000000000000", "00c30b6cbc24b5e6"},
	{"2568800000000000", "4004000000000000", "00000000000020d4"},
	{"1804fb72dd420000", "3ff8000000000000", "0410fd8748255648"},
	{"0c46e75dc4880000", "3ff4000000000000", "000001dcaf4f8a4e"},
	{"0be36fcf82000000", "3ff4000000000000", "000000022516a618"},
	{"45c3ba2000000000", "400c000000000000", "54578b930be5fe5c"},
	{"32e8255480000000", "4004000000000000", "1f5fa7137c049452"},
	{"2654370100000000", "4004000000000000", "000396a49f3acb40"},
	{"2d6c3648a437c020", "3ff2000000000000", "2b1bc56f81a6e120"},
	{"502b4995dae20000", "3ff8000000000000", "584932bc49e304c4"},
	{"51a1a711aa8fe200", "3ff4000000000000", "560e6d37333c804a"},
	{"4c9c6e8e50400000", "3ffc000000000000", "561ef142265b6958"},
	{"37597e0c969bc400", "3ff4000000000000", "353440834025fed6"},
	{"5aae7aeba0920000", "3ff8000000000000", "680dbf5dc22e359e"},
	{"2248bf6eda320000", "3ff8000000000000", "1375c3774aebc8fe"},
}

// STDLIB.md §2.2, DECISIONS 533 (D-REALPOW): an exact midpoint of the real form rounds to even, subnormal results included.
func TestPowFloatExactTies(t *testing.T) {
	for _, c := range powTieCases {
		if got := callPow(fltBits(c.x), fltBits(c.y)); got != c.want {
			t.Errorf("pow(%s, %s) = %s, want %s", c.x, c.y, got, c.want)
		}
	}
}

// STDLIB.md §2.2, DECISIONS 533 (D-REALPOW): correct rounding keeps pow monotone in y at y = -0.5.
func TestPowMonotoneAtMinusHalf(t *testing.T) {
	at, next := callPow(flt(1.5), flt(-0.5)), callPow(flt(1.5), flt(-0.4999999999999999))
	if at != "3fea20bd700c2c3e" || next != "3fea20bd700c2c3e" {
		t.Errorf("pow(1.5, -0.5) = %s and pow(1.5, -0.4999999999999999) = %s, want both 3fea20bd700c2c3e", at, next)
	}
}

// fltBits is the Float of a binary64 bit pattern in hexadecimal.
func fltBits(h string) value.Value {
	u, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		panic(err)
	}
	return flt(math.Float64frombits(u))
}

// STDLIB.md §2.2 (pow with a Float exponent), DECISIONS 533 (D-REALPOW): the order of the cases and pinned bits.
func TestPowFloatExponent(t *testing.T) {
	for _, c := range powRealCases {
		if got := callPow(c.x, c.y); got != c.want {
			t.Errorf("%s: pow(%s, %s) = %s, want %s", c.name, c.x.CanonText(), c.y.CanonText(), got, c.want)
		}
	}
}

// STDLIB.md §2.2, DECISIONS 533 (D-REALPOW): Resource's pow(16.0, Float(digits)) keeps its value, 16^d.
func TestPowSixteenToTheDigits(t *testing.T) {
	for d := int64(1); d <= 8; d++ {
		want := fmt.Sprintf("%016x", math.Float64bits(float64(int64(1)<<(4*d))))
		if got := callPow(flt(16), flt(float64(d))); got != want {
			t.Errorf("pow(16.0, %d.0) = %s, want %s", d, got, want)
		}
	}
}

// The re-executed run of TestPowSameBitsWithoutFMA.
const (
	powChildEnv   = "CANON_POW_CHILD"
	powNoFMA      = "GODEBUG=cpu.fma=off"
	powHashPrefix = "pow-hash "
	powSamples    = 100_000
	// powHashWant compares machines: a GOAMD64=v3 or arm64 binary cannot switch FMA off in its child
	powHashWant = "a0aa987faa0251251fb9bf24fd729b17db19f6c46a8f067a1531eef765bfa435"
)

// STDLIB.md §2.2, DECISIONS 533 (D-REALPOW), 518 (D-FPEVAL): 100,000 seeded pow results hash the same under GODEBUG=cpu.fma=off.
func TestPowSameBitsWithoutFMA(t *testing.T) {
	sum := powHash()
	if os.Getenv(powChildEnv) != "" {
		fmt.Println(powHashPrefix + sum)
		return
	}
	if sum != powHashWant {
		t.Errorf("pow results hash %s, want %s", sum, powHashWant)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPowSameBitsWithoutFMA$")
	cmd.Env = append(os.Environ(), powNoFMA, powChildEnv+"=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("re-run under %s: %v\n%s", powNoFMA, err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if other, ok := strings.CutPrefix(line, powHashPrefix); ok {
			if other != sum {
				t.Errorf("pow results differ under %s: hash %s, want %s", powNoFMA, other, sum)
			}
			return
		}
	}
	t.Fatalf("no hash in the re-run's output:\n%s", out)
}

// powHash hashes the outcomes of powSamples seeded calls: fractional and integral real
// exponents and Int exponents, over bases built by exact operations only, so both runs see
// the same inputs.
func powHash() string {
	rng := rand.New(rand.NewPCG(1, 2))
	h := sha256.New()
	for i := range powSamples {
		x := math.Ldexp(1+float64(rng.Float64()), rng.IntN(81)-40)
		if i%7 == 0 {
			x = -x
		}
		var y value.Value
		switch i % 4 {
		case 0:
			y = integer(rng.Int64N(401) - 200)
		case 1:
			y = flt(float64(rng.Int64N(41) - 20))
		default:
			y = flt(float64(rng.Float64()*16) - 8) // conversions forbid a fused product (CONFORMANCE.md §5)
		}
		out := callPow(flt(x), y)
		h.Write([]byte(out))
		h.Write(binary.LittleEndian.AppendUint64(nil, uint64(i)))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// sqrtCases are STDLIB.md §2.2's sqrt row: correctly rounded, -0.0 kept, a Float32 rounded once to binary32.
var sqrtCases = []struct {
	x    value.Value
	res  types.Type
	want string
}{
	{flt(2), types.FloatType, "3ff6a09e667f3bcd"},
	{flt(math.Copysign(0, -1)), types.FloatType, "8000000000000000"},
	{flt(0), types.FloatType, "0000000000000000"},
	{flt(5e-324), types.FloatType, "1e60000000000000"},
	{flt(math.MaxFloat64), types.FloatType, "5fefffffffffffff"},
	{flt(-0.5), types.FloatType, e4104},
	{flt(-5e-324), types.FloatType, e4104},
	{flt32(2), types.Float32Type, fmt.Sprintf("%016x", math.Float64bits(float64(float32(math.Sqrt(2)))))},
	{flt32(-1), types.Float32Type, e4104},
}

// STDLIB.md §2.2 (sqrt), DECISIONS 532 (D-POWINT): a pin of the evaluator's sqrt, which §7.1 leaves unchanged.
func TestSqrtRow(t *testing.T) {
	for _, c := range sqrtCases {
		if got := callFree("sqrt", c.res, c.x); got != c.want {
			t.Errorf("sqrt(%s) = %s, want %s", c.x.CanonText(), got, c.want)
		}
	}
}
