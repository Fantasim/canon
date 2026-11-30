package ir

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/value"
)

// realSpan is the reals from lo to hi, an end excluded when open; an infinite end is open.
type realSpan struct {
	lo, hi         float64
	loOpen, hiOpen bool
}

// realDecides reports two float comparisons deciding a chain of op as exact values, never NaN (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func realDecides(op Op, a, b against) bool {
	sa, sb := realForms[a.op](a.c.(*value.Float).V), realForms[b.op](b.c.(*value.Float).V)
	if op == OpOr {
		return realCovers(append(sa, sb...))
	}
	for _, x := range sa {
		for _, y := range sb {
			if !x.meet(y).empty() {
				return false
			}
		}
	}
	return true
}

// realCovers reports ss holding every real.
func realCovers(ss []realSpan) bool {
	slices.SortFunc(ss, func(a, b realSpan) int {
		return cmp.Or(cmp.Compare(a.lo, b.lo), cmp.Compare(openRank(a.loOpen), openRank(b.loOpen)))
	})
	reach, reached := math.Inf(-1), true // every real below reach is held, reach itself when reached
	for _, s := range ss {
		if s.lo > reach || s.lo == reach && s.loOpen && !reached {
			return false
		}
		switch {
		case s.hi > reach:
			reach, reached = s.hi, !s.hiOpen
		case s.hi == reach:
			reached = reached || !s.hiOpen
		}
	}
	return math.IsInf(reach, 1)
}

// belowReal is the reals below c, c itself unless open.
func belowReal(c float64, open bool) realSpan {
	return realSpan{lo: math.Inf(-1), hi: c, loOpen: true, hiOpen: open}
}

// aboveReal is the reals above c, c itself unless open.
func aboveReal(c float64, open bool) realSpan {
	return realSpan{lo: c, hi: math.Inf(1), loOpen: open, hiOpen: true}
}

// openRank orders a closed end before an open one.
func openRank(open bool) int {
	if open {
		return 1
	}
	return 0
}

// meet is the reals in both a and b.
func (a realSpan) meet(b realSpan) realSpan {
	out := a
	if b.lo > out.lo || b.lo == out.lo && b.loOpen {
		out.lo, out.loOpen = b.lo, b.loOpen
	}
	if b.hi < out.hi || b.hi == out.hi && b.hiOpen {
		out.hi, out.hiOpen = b.hi, b.hiOpen
	}
	return out
}

// empty reports a span holding no real.
func (a realSpan) empty() bool {
	return a.lo > a.hi || a.lo == a.hi && (a.loOpen || a.hiOpen)
}
