package cppruntime

import (
	"fmt"
	"math"
	"strconv"

	"github.com/fantasim/canonlang/internal/diag"
)

// The helper corpus: its driver, and how a line writes a call and a result.
const (
	helpersMain  = "helpers_main.cpp"
	callFormat   = "%s %x %x\n"
	resultFormat = "%s %s"
	noCode       = "-"
	f32Limit     = 3.4028235677973366e+38
)

// result is what one helper call gives: its value as the driver prints it, and the code it signals.
type result struct{ value, code string }

// calls collects helper cases: a call as helpers_main.cpp reads it, and its result computed in Go from the spec's rule.
type calls struct{ cases []probeCase }

func (c *calls) add(op string, a, b uint64, r result) {
	c.cases = append(c.cases, probeCase{fmt.Sprintf(callFormat, op, a, b), fmt.Sprintf(resultFormat, r.value, r.code)})
}

func f64(x float64) string { return strconv.FormatUint(math.Float64bits(x), hexBase) }
func f32(x float32) string { return strconv.FormatUint(uint64(math.Float32bits(x)), hexBase) }
func i64(v int64) string   { return strconv.FormatUint(uint64(v), hexBase) }

// fault is a helper's result on a returning handler: zero, and the code signalled.
func fault(zero string, d *diag.Def) result { return result{zero, string(d.Code)} }

// finite is CheckFloat: a NaN or infinite result is E4104 and gives 0.
func finite(x float64) result {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return fault(f64(0), diag.E4104.Def())
	}
	return result{f64(x), noCode}
}

// pow is STDLIB.md §2.2's steps for an Int exponent, each product rounded.
func pow(x float64, n int64) result {
	m := uint64(n)
	if n < 0 {
		m = -m
	}
	r, b := 1.0, x
	for m != 0 {
		if m&1 == 1 {
			r = float64(r * b)
		}
		m >>= 1
		if m != 0 {
			b = float64(b * b)
		}
	}
	if n < 0 {
		r = 1 / r
	}
	return finite(r)
}

// narrow is Float32Of: E4104 unless |x| rounds to a finite binary32, then the nearest binary32.
func narrow(x float64) result {
	if !(math.Abs(x) < f32Limit) {
		return fault(f32(0), diag.E4104.Def())
	}
	return result{f32(float32(x)), noCode}
}

// guarded is E4104 with zeroText when the guard holds (a zero divisor, a non-finite argument), else r.
func guarded(zero bool, zeroText string, r func() result) result {
	if zero {
		return fault(zeroText, diag.E4104.Def())
	}
	return r()
}

// floats adds SqrtFloat, PowFloat, MulFloat, DivFloat and the Float32 helpers on x, y and n.
func (c *calls) floats(x, y float64, n int64) {
	ux, uy := math.Float64bits(x), math.Float64bits(y)
	c.add("pow", ux, uint64(n), pow(x, n))
	c.add("sqrt", ux, 0, finite(math.Sqrt(x)))
	c.add("mul", ux, uy, finite(float64(x*y)))
	c.add("div", ux, uy, guarded(y == 0, f64(0), func() result { return finite(x / y) }))
	c.add("f32of", ux, 0, narrow(x))
	a, b := float32(x), float32(y)
	ua, ub := uint64(math.Float32bits(a)), uint64(math.Float32bits(b))
	c.add("add32", ua, ub, narrow(float64(a)+float64(b)))
	c.add("sub32", ua, ub, narrow(float64(a)-float64(b)))
	c.add("mul32", ua, ub, narrow(float64(float64(a)*float64(b))))
	c.add("div32", ua, ub, guarded(b == 0, f32(0), func() result { return narrow(float64(a) / float64(b)) }))
	c.add("arg32", ua, 0, guarded(math.IsInf(float64(a), 0), f32(0), func() result { return result{f32(a), noCode} }))
}

// shift is ShiftLeft or ShiftRight: a count outside 0..63 is E4109 and gives 0.
func shift(n int64, r func() int64) result {
	if n < 0 || n > maxShiftCount {
		return fault(i64(0), diag.E4109.Def())
	}
	return result{i64(r()), noCode}
}

// ints adds the bit helpers on a, b and the shift count n.
func (c *calls) ints(a, b, n int64) {
	ua, ub := uint64(a), uint64(b)
	c.add("and", ua, ub, result{i64(a & b), noCode})
	c.add("or", ua, ub, result{i64(a | b), noCode})
	c.add("xor", ua, ub, result{i64(a ^ b), noCode})
	c.add("not", ua, 0, result{i64(^a), noCode})
	c.add("shl", ua, uint64(n), shift(n, func() int64 { return a << uint(n) }))
	c.add("shr", ua, uint64(n), shift(n, func() int64 { return a >> uint(n) }))
}

// at is xs[i] (STDLIB.md §4.1): element i, from the end when i < 0; E4002 outside -len..len-1, with the element type's zero.
func at[T any](xs []T, i int64, text func(T) string) result {
	n := int64(len(xs))
	if i < -n || i >= n {
		var zero T
		return fault(text(zero), diag.E4002.Def())
	}
	if i < 0 {
		i += n
	}
	return result{text(xs[i]), noCode}
}

// lists adds canon::At on a list of each element kind.
func (c *calls) lists(i int64) {
	c.add("at", uint64(i), 0, at(listInts, i, i64))
	c.add("atb", uint64(i), 0, at(listBools, i, func(b bool) string { return strconv.Itoa(b2i(b)) }))
	c.add("ats", uint64(i), 0, at(listStrings, i, strconv.Quote))
	c.add("atd", uint64(i), 0, at(listDoubles, i, f64))
	c.add("atf", uint64(i), 0, at(listFloats, i, f32))
	c.add("ati32", uint64(i), 0, at(listInt32s, i, func(v int32) string { return i64(int64(v)) }))
	c.add("atms", uint64(i), 0, at(listDurations, i, i64))
	c.add("ate", uint64(i), 0, at(listTones, i, i64))
}

// The lists of the driver's At calls; durations in ms, and tones as the ordinals of `enum class Tone { Low, Mid, High }`.
var (
	listInts      = []int64{10, 20, 30}
	listBools     = []bool{true, false, true}
	listStrings   = []string{"x", "yy"}
	listDoubles   = []float64{1.5, math.Copysign(0, -1), 2.25}
	listFloats    = []float32{0.5, 3.25}
	listInt32s    = []int32{-7, math.MaxInt32}
	listDurations = []int64{1500, -250}
	listTones     = []int64{2, 1}
)

// maxShiftCount is the largest count a shift takes (STDLIB.md §2.5).
const maxShiftCount = 63
