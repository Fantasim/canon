package cppruntime

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The text corpus: its driver, its seed and its sizes, and how a line writes a case.
const (
	textMain     = "text_main.cpp"
	textSeed     = 20261115
	randomFloats = 10000
	shortFloats  = 5000
	randomF32s   = 5000
	randomInts   = 3000
	randomDurs   = 2000
	maxShort     = 1000000
	shortScale   = 9
	maxDecimals  = 20
	maxReported  = 10
	caseFormat   = "%c %s %d %d %d %d %d %d\n"
	kindDouble   = 'd'
	kindFloat    = 'f'
	kindInt      = 'i'
	kindDuration = 't'
	hexLower     = 'x'
	hexUpper     = 'X'
	float32Bits  = 32
	float64Bits  = 64
	hexBase      = 16
	decimalBase  = 10
)

// The `.N` values and widths a random spec draws from (STDLIB.md §9.5: N ≤ 20).
var (
	specDecimals = []int{syntax.NoDecimals, 0, 1, 2, 3, 5, 10, 15, 17, 20}
	specWidths   = []int{0, 0, 5, 12, 30}
	tieOdds      = []float64{1, 3, 5, 7, 9, 11, 99, 101, 12345, 999999}
)

// corpus builds the text cases from r (a value and its spec as text_main.cpp reads them, and the evaluator's text): each value written canonically and with a random spec.
type corpus struct {
	r     *rand.Rand
	cases []probeCase
}

func (c *corpus) add(kind byte, text string, v value.Value, s syntax.FormatSpec) {
	hex := 0
	switch s.Hex {
	case hexLower:
		hex = 1
	case hexUpper:
		hex = 2
	}
	want := std.Format(v, s)
	if kind == kindDuration {
		want = v.CanonText()
	}
	line := fmt.Sprintf(caseFormat, kind, text, s.Decimals, hex, b2i(s.Plus), b2i(s.Comma), b2i(s.Zero), s.Width)
	c.cases = append(c.cases, probeCase{line, want})
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// spec is a random format spec STDLIB.md §9.5 allows: `x`/`X` only on an integer, alone with flags and width.
func (c *corpus) spec(integer bool) syntax.FormatSpec {
	s := syntax.FormatSpec{Decimals: specDecimals[c.r.IntN(len(specDecimals))], Plus: c.r.IntN(2) == 0,
		Comma: c.r.IntN(2) == 0, Width: specWidths[c.r.IntN(len(specWidths))]}
	if integer && c.r.IntN(3) == 0 {
		s.Hex, s.Comma, s.Decimals = []byte{hexLower, hexUpper}[c.r.IntN(2)], false, syntax.NoDecimals
	}
	s.Zero = s.Width > 0 && !s.Comma && c.r.IntN(2) == 0
	return s
}

func (c *corpus) double(x float64, s syntax.FormatSpec) {
	text := strconv.FormatUint(math.Float64bits(x), hexBase)
	v := &value.Float{V: x, T: types.FloatType}
	c.add(kindDouble, text, v, syntax.FormatSpec{Decimals: syntax.NoDecimals})
	c.add(kindDouble, text, v, s)
}

func (c *corpus) float(x float32) {
	text := strconv.FormatUint(uint64(math.Float32bits(x)), hexBase)
	v := &value.Float{V: float64(x), T: types.Float32Type}
	c.add(kindFloat, text, v, syntax.FormatSpec{Decimals: syntax.NoDecimals})
	c.add(kindFloat, text, v, c.spec(false))
}

func (c *corpus) integer(n int64) {
	v := &value.Int{V: n, T: types.IntType}
	c.add(kindInt, strconv.FormatInt(n, decimalBase), v, c.spec(true))
	c.add(kindInt, strconv.FormatInt(n, decimalBase), v, c.spec(true))
	ms := &value.Dur{Ms: n}
	c.add(kindDuration, strconv.FormatInt(n, decimalBase), ms, syntax.FormatSpec{Decimals: syntax.NoDecimals})
}

// doubles are the edge list (±0, subnormals, every power of 2 and of 10 with its neighbours, the
// 1e21 and 1e-7 boundaries among them), exact ties for every N, random patterns and short decimals.
func (c *corpus) doubles() {
	around := func(x float64) {
		for _, y := range []float64{math.Nextafter(x, 0), x, math.Nextafter(x, math.MaxFloat64)} {
			c.double(y, c.spec(false))
			c.double(-y, c.spec(false))
		}
	}
	around(math.SmallestNonzeroFloat64)
	around(math.MaxFloat64)
	for e := -1074; e <= 1023; e++ {
		around(math.Ldexp(1, e))
	}
	for e := -323; e <= 308; e++ {
		x, _ := strconv.ParseFloat("1e"+strconv.Itoa(e), float64Bits)
		around(x)
	}
	for n := 0; n <= maxDecimals; n++ {
		for _, k := range tieOdds {
			x := math.Ldexp(k, -(n + 1))
			c.double(x, syntax.FormatSpec{Decimals: n})
			c.double(-x, syntax.FormatSpec{Decimals: n})
		}
	}
	for range randomFloats {
		if x := math.Float64frombits(c.r.Uint64()); !math.IsNaN(x) && !math.IsInf(x, 0) {
			c.double(x, c.spec(false))
		}
	}
	for range shortFloats {
		x := float64(c.r.IntN(2*maxShort)-maxShort) / math.Pow(decimalBase, float64(c.r.IntN(shortScale)))
		c.double(x, c.spec(false))
	}
}

// floats are every power of 2 of binary32 with its neighbours, the largest, the shortest-digit tie
// 2097152.25, random patterns and short decimals.
func (c *corpus) floats() {
	for e := -149; e <= 127; e++ {
		x := float32(math.Ldexp(1, e))
		for _, y := range []float32{math.Nextafter32(x, 0), x, math.Nextafter32(x, float32(math.Inf(1)))} {
			c.float(y)
			c.float(-y)
		}
	}
	c.float(math.MaxFloat32)
	c.float(float32(math.Ldexp(1, 21) + math.Ldexp(1, -2)))
	for range randomF32s {
		if x := math.Float32frombits(c.r.Uint32()); !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) {
			c.float(x)
		}
	}
	for range randomF32s {
		c.float(float32(float64(c.r.IntN(2*maxShort)-maxShort) / math.Pow(decimalBase, float64(c.r.IntN(shortScale)))))
	}
}

// integers are the Int edges and random values of every magnitude, as Ints and as Durations in ms.
func (c *corpus) integers() {
	for _, n := range []int64{math.MinInt64, math.MaxInt64, 0, 1, -1, 999, -999, 1000, -1000, 1234567, -1234567, 86400000} {
		c.integer(n)
	}
	for range randomInts + randomDurs {
		c.integer(int64(c.r.Uint64()) >> c.r.IntN(float64Bits))
	}
}

// STDLIB.md §9.1-§9.3, §9.5 (DECISIONS 539 (D-FPTEXT)): FloatText, FixedText, IntText, HexText, FormatSpec and DurationText write the evaluator's bytes on a seeded corpus (edges, exact ties at every N, random and short values, binary64 and binary32), with every compiler row, libc++ included.
func TestTextHelpersMatchTheEvaluator(t *testing.T) {
	t.Parallel()
	c := &corpus{r: rand.New(rand.NewPCG(textSeed, textSeed))}
	c.doubles()
	c.floats()
	c.integers()
	dir := scratch(t, Header, textMain)
	for _, cc := range compilers(t) {
		exe := build(t, dir, cc, textMain, append(append([]string{std17}, strict...), optFlag)...)
		compareOutput(t, name(cc), exe, c.cases)
	}
}
