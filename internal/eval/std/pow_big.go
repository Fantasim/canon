package std

import (
	"math"
	"math/big"
	"sync"
)

// powZiv is x^y for x > 0, correctly rounded by Ziv's loop: v = e^(y × ln x) at an accuracy of
// powBits, doubled until v's error interval rounds to one binary64. It ends because powDyadic
// took every value that is a binary64 or a midpoint; false past powMaxBits.
func powZiv(x, y float64) (f float64, accuracy int, ok bool) {
	_, e := math.Frexp(x)
	g := powGuard(y, e-1)
	for acc := powBits; acc <= powMaxBits; acc *= zivGrowth {
		if f, ok := newPowCtx(acc+g).round(x, y, g); ok {
			return f, acc, true
		}
	}
	return 0, 0, false
}

// powGuard is bitlen(⌈|y|⌉ + 820) + bitlen(|e| + 2) + 1, e the exponent ln reduces x by.
func powGuard(y float64, e int) int {
	ceilY := int64(math.Ceil(math.Abs(y))) + powYSlack
	absE := int64(math.Abs(float64(e))) + powESlack
	return big.NewInt(ceilY).BitLen() + big.NewInt(absE).BitLen() + 1
}

// powCtx is the big arithmetic of e^(y × ln x) at prec bits, rounding to nearest even.
type powCtx struct {
	prec  int
	cut   int
	ln2   *big.Float
	limit *big.Float
}

func newPowCtx(prec int) *powCtx {
	p := basePowCtx(prec)
	if prec <= powLn2Bits {
		p.ln2 = p.num(0).Set(powLn2())
	} else {
		p.ln2 = p.lnMant(p.num(lnTwo))
	}
	return p
}

// basePowCtx is a context without ln 2; a series stops at a term at most 2^-(prec + powCutGuard) of its sum.
func basePowCtx(prec int) *powCtx {
	p := &powCtx{prec: prec, cut: -prec - powCutGuard}
	p.limit = p.num(powExpLimit)
	return p
}

// powLn2 is ln 2 by the atanh series at powLn2Bits, once per process; a context rounds it to its precision.
var powLn2 = sync.OnceValue(func() *big.Float {
	p := basePowCtx(powLn2Bits)
	return p.lnMant(p.num(lnTwo))
})

// num is v at the context's precision.
func (p *powCtx) num(v int64) *big.Float {
	return new(big.Float).SetPrec(uint(p.prec)).SetInt64(v)
}

// round is x^y if both ends of v ± 2^errExp × v round to one binary64.
func (p *powCtx) round(x, y float64, g int) (float64, bool) {
	v := p.approx(x, y)
	if v.IsInf() || v.Sign() == 0 {
		f, _ := v.Float64()
		return f, true
	}
	d := new(big.Float).SetMantExp(v, p.errExp(g))
	lo, _ := p.num(0).SetMode(big.ToNegativeInf).Sub(v, d).Float64()
	hi, _ := p.num(0).SetMode(big.ToPositiveInf).Add(v, d).Float64()
	return lo, lo == hi
}

// approx is v = e^(y × ln x); +Inf or 0 when |y × ln x| > powExpLimit, far past the range.
func (p *powCtx) approx(x, y float64) *big.Float {
	t := p.ln(x)
	t.Mul(t, p.num(0).SetFloat64(y))
	switch {
	case p.num(0).Abs(t).Cmp(p.limit) <= 0:
		return p.exp(t)
	case t.Sign() > 0:
		return p.num(0).SetInf(false)
	}
	return p.num(0)
}

// errExp is log2 of the interval's half-width over v: 2ε with ε = 2^(g + bitlen(prec + 14) − prec).
func (p *powCtx) errExp(g int) int {
	return g + big.NewInt(int64(p.prec)+powWSlack).BitLen() + 1 - p.prec
}

// ln reduces x to m × 2^e with m in [1, 2): e × ln 2 + ln m.
func (p *powCtx) ln(x float64) *big.Float {
	m := p.num(0)
	e := p.num(0).SetFloat64(x).MantExp(m) - 1
	l := p.lnMant(m.SetMantExp(m, 1))
	return l.Add(l, p.num(0).Mul(p.num(int64(e)), p.ln2))
}

// lnMant is ln m = 2 × atanh(s), s = (m − 1) / (m + 1): the sum of s^(2j+1) / (2j+1).
func (p *powCtx) lnMant(m *big.Float) *big.Float {
	one := p.num(1)
	s := p.num(0).Quo(p.num(0).Sub(m, one), p.num(0).Add(m, one))
	s2, power := p.num(0).Mul(s, s), p.num(0).Set(s)
	odd, step := p.num(1), p.num(atanhStep)
	sum := p.series(p.num(0).Set(s), func(term *big.Float) {
		power.Mul(power, s2)
		odd.Add(odd, step)
		term.Quo(power, odd)
	})
	return sum.SetMantExp(sum, 1)
}

// exp is e^t: t = n × ln 2 + r with n = t / ln 2 truncated, the Taylor series of e^r, then 2^n.
func (p *powCtx) exp(t *big.Float) *big.Float {
	n, _ := p.num(0).Quo(t, p.ln2).Int64()
	r := p.num(0).Sub(t, p.num(0).Mul(p.num(n), p.ln2))
	one, k := p.num(1), p.num(0)
	sum := p.series(p.num(1), func(term *big.Float) {
		k.Add(k, one)
		term.Quo(term.Mul(term, r), k)
	})
	return sum.SetMantExp(sum, int(n))
}

// series sums term and its successors from next, up to the first at most 2^cut times the sum (DECISIONS 580).
func (p *powCtx) series(term *big.Float, next func(term *big.Float)) *big.Float {
	sum, bound, mag := p.num(0), p.num(0), p.num(0)
	for {
		bound.SetMantExp(bound.Abs(sum), p.cut)
		if mag.Abs(term).Cmp(bound) <= 0 {
			return sum
		}
		sum.Add(sum, term)
		next(term)
	}
}
