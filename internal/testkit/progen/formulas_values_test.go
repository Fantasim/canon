package progen_test

import (
	"math"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// literal is a literal of t written in a body: small values, inside t's refinement, never an
// integer TypeScript cannot hold (E8101).
func (g *fgen) literal(t ftype) string {
	switch t.kind {
	case fkInt:
		lo, hi := int64(-bodyIntMax), int64(bodyIntMax)
		if g.safe {
			lo = 0
		}
		if t.sized != "" || t.ranged {
			lo, hi = max(lo, t.lo), min(hi, t.hi)
		}
		if lo > hi {
			lo, hi = t.lo, t.lo
		}
		return strconv.FormatInt(lo+int64(g.r.Intn(int(hi-lo+1))), decimalBase)
	case fkFloat:
		return floatText(progen.Pick(g.r, bodyFloats))
	case fkDur:
		return durText(int64(g.r.Intn(2*bodyDurMax+1) - bodyDurMax))
	}
	return g.plain(t)
}

// plain is a literal of a kind with no magnitude: Bool, String, an enum member.
func (g *fgen) plain(t ftype) string {
	switch t.kind {
	case fkBool:
		return progen.Pick(g.r, []string{"true", "false"})
	case fkString:
		return strconv.Quote(progen.Pick(g.r, formulaStrings))
	}
	e := g.p.enums[t.enum]
	return e.name + "." + progen.Pick(g.r, e.members)
}

// value is a test argument or a receiver's field (DECISIONS 546 (D-FUZZFORMULAS)): refinement
// ranges, ±2^62, random doubles, k/100 decimals, near-integers and binary32-exact values.
func (g *fgen) value(t ftype) string {
	switch t.kind {
	case fkInt:
		return strconv.FormatInt(g.intValue(t), decimalBase)
	case fkFloat:
		return floatText(g.floatValue())
	case fkDur:
		return durText(g.durValue())
	}
	return g.plain(t)
}

func (g *fgen) intValue(t ftype) int64 {
	if t.sized != "" || t.ranged {
		span := uint64(t.hi - t.lo)
		return t.lo + int64(g.draw()%(span+1))
	}
	switch g.r.Intn(intValueForms) {
	case 0:
		return progen.Pick(g.r, []int64{1 << 62, -(1 << 62), math.MaxInt64, math.MinInt64, 1<<53 + 1})
	case 1:
		return int64(g.draw())
	}
	return int64(g.r.Intn(2*smallValue+1) - smallValue)
}

func (g *fgen) floatValue() float64 {
	switch g.r.Intn(floatValueForms) {
	case 0:
		f := math.Float64frombits(g.draw())
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f
	case 1:
		return float64(g.r.Intn(2*hundredths+1)-hundredths) / percent
	case 2:
		n := float64(g.r.Intn(2*smallValue+1) - smallValue)
		return math.Nextafter(n, progen.Pick(g.r, []float64{math.Inf(1), math.Inf(-1)}))
	case 3:
		return float64(float32(float64(g.r.Intn(2*hundredths+1)-hundredths) / percent))
	}
	return progen.Pick(g.r, bodyFloats)
}

// durValue is a Duration in milliseconds, within what a stored Duration holds (TYPES.md §7.2).
func (g *fgen) durValue() int64 {
	if g.r.OneIn(2) {
		return int64(g.r.Intn(2*bodyDurMax+1) - bodyDurMax)
	}
	return int64(g.draw()%(2*maxDurMs+1)) - maxDurMs
}

// draw is a uniform 64-bit draw, from two of Rand's 31-bit ones.
func (g *fgen) draw() uint64 {
	return uint64(g.r.Intn(math.MaxInt32))<<drawShift ^ uint64(g.r.Intn(math.MaxInt32))<<drawLow ^ uint64(g.r.Intn(math.MaxInt32))
}

// floatText is a Float literal: the shortest round-trip digits, with a fraction or an exponent.
func floatText(f float64) string {
	s := strconv.FormatFloat(f, 'g', -1, floatBits)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// durText is a Duration literal of ms milliseconds (GRAMMAR.md §2.5).
func durText(ms int64) string { return strconv.FormatInt(ms, decimalBase) + durUnit }
