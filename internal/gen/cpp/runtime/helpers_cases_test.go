package cppruntime

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The helper corpus's seed and size, and the edges it always holds.
const (
	helperSeed  = 517
	randomCalls = 3000
	maxExponent = 1100
	maxCount    = 70
	maxIndex    = 5
)

var (
	edgeFloats = []float64{0, math.Copysign(0, -1), 1, -1, 0.5, 2, 3, 0.1, 1.0 / 3, 1e308, -1e308, 1e-308,
		math.SmallestNonzeroFloat64, math.MaxFloat64, math.MaxFloat32, f32Limit, math.Nextafter(f32Limit, 0), 3.5e38,
		1e-45, 1.401298464324817e-45, 7e-46, -4}
	edgeExponents = []int64{math.MinInt64, -maxExponent, -1075, -2, -1, 0, 1, 2, 3, 7, 1023, 1024, maxExponent, math.MaxInt64}
	edgeInts      = []int64{math.MinInt64, math.MaxInt64, 0, 1, -1, 0x5555555555555555, -0x5555555555555556, 1 << 62}
	edgeCounts    = []int64{math.MinInt64, -1, 0, 1, 31, 32, 63, 64, maxCount}
)

// helperCalls are the edge cases of every helper, then random ones from a fixed seed.
func helperCalls() *calls {
	c := &calls{}
	for i, x := range edgeFloats {
		for j, y := range edgeFloats {
			c.floats(x, y, edgeExponents[(i+j)%len(edgeExponents)])
		}
	}
	for i, a := range edgeInts {
		for j, b := range edgeInts {
			c.ints(a, b, edgeCounts[(i+j)%len(edgeCounts)])
		}
	}
	for i := -maxIndex; i <= maxIndex; i++ {
		c.lists(int64(i))
	}
	c.lists(math.MinInt64)
	c.lists(math.MaxInt64)
	c.add("key", 0, 0, fault("0", diag.E4002.Def()))
	c.add("range", 0, 0, fault("0", diag.E3204.Def()))
	c.add("width", 0, 0, fault("0", diag.E3201.Def()))
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		c.add("arg32", uint64(math.Float32bits(bad)), 0, fault(f32(0), diag.E4104.Def()))
	}
	c.zeroPowers()
	r := rand.New(rand.NewPCG(helperSeed, helperSeed))
	for range randomCalls {
		x, y := math.Float64frombits(r.Uint64()), math.Float64frombits(r.Uint64())
		if !math.IsNaN(x) && !math.IsInf(x, 0) && !math.IsNaN(y) && !math.IsInf(y, 0) {
			c.floats(x, y, r.Int64N(2*maxExponent)-maxExponent)
		}
		c.ints(int64(r.Uint64()), int64(r.Uint64()), r.Int64N(maxCount+2)-1)
	}
	return c
}

// zeroPowers are the pow calls whose last step would divide by a zero r: E4104 before the division.
func (c *calls) zeroPowers() {
	for _, p := range []struct {
		x float64
		n int64
	}{{0, -1}, {math.Copysign(0, -1), -1}, {1e-200, -2}, {0, math.MinInt64}} {
		c.add("pow", math.Float64bits(p.x), uint64(p.n), fault(f64(0), diag.E4104.Def()))
	}
}

// sanitizeDivision makes a floating-point division by zero, undefined in C++, stop the driver.
var sanitizeDivision = []string{"-fsanitize=float-divide-by-zero", "-fno-sanitize-recover=float-divide-by-zero"}

// CONFORMANCE.md §3, §5, STDLIB.md §2.2 (DECISIONS 532): PowFloat with a negative exponent whose r is zero (pow(0.0, -1), pow(1e-200, -2)) signals E4104 before dividing, so the division-by-zero sanitizer stays silent; a row that cannot link that sanitizer is lost (DECISIONS 718).
func TestPowFloatNeverDividesByZero(t *testing.T) {
	t.Parallel()
	c := &calls{}
	c.zeroPowers()
	dir := scratch(t, Header, helpersMain)
	for _, cc := range compilers(t) {
		t.Run(name(cc), func(t *testing.T) {
			linksWith(t, cc, sanitizeDivision)
			exe := build(t, dir, cc, helpersMain, append(append([]string{std17, optFlag}, sanitizeDivision...), strict...)...)
			compareOutput(t, name(cc), exe, c.cases)
		})
	}
}

// CONFORMANCE.md §3, §5, STDLIB.md §2.2 (pow), §2.5 (bits), §4.1 (xs[i]) (DECISIONS 517 (D-FPCONTRACT), 526, 530, 531, 532, 534, 537): DivFloat, MulFloat, SqrtFloat, PowFloat, the Float32 helpers, the bit helpers, At, KeyNotFound, RangeFault and WidthFault give the spec's result bit for bit, and its code with the zero on a returning handler, at C++17, C++20 and, on an FMA CPU, the fusing flags.
func TestFormulaHelpers(t *testing.T) {
	t.Parallel()
	c := helperCalls()
	dir := scratch(t, Header, helpersMain)
	for _, cc := range compilers(t) {
		builds := [][]string{{std17, optFlag}, {std20, optFlag}}
		if cxx.V3Host() {
			builds = append(builds, append([]string{std17}, exactness()...))
		}
		for _, flags := range builds {
			exe := build(t, dir, cc, helpersMain, append(flags, strict...)...)
			compareOutput(t, name(cc)+strings.Join(flags, " "), exe, c.cases)
		}
	}
}
