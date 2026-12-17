package progen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// TestAtLowIsABound draws atLowDraws values of each range; the least one is drawn at least atLowOften of them where it
// is a bound (about half, a draw in binHalf and a share of inRange's), at most atLowRarely where it is not.
const (
	atLowDraws  = 600
	atLowOften  = 240
	atLowRarely = 150
)

// ADR-0028 §9.6 (owed 162; log-2026-12-15 21:55 NIT 2): atLow draws a range's least value half of the time only where that value is a bound: a closed range's `lo`, the first of `(..=hi)` (0 for a length) but not its `hi - width` past the width. It fails when the least value of a wide `(..=hi)` is drawn about half of the time.
func TestAtLowIsABound(t *testing.T) {
	cases := []struct {
		name     string
		r        brange
		leastMin int // the least a value the range admits is drawn at least this often, of atLowDraws
		leastMax int // and at most this often
	}{
		{"closed", brange{lo: 3, hi: 9, width: binRefLen, form: 0}, atLowOften, atLowDraws},
		{"open high", brange{lo: 3, hi: 9, width: binRefLen, form: binRefOpenHi}, atLowOften, atLowDraws},
		{"open low within its width", brange{hi: 5, width: binRefLen, form: binRefOpenLo}, atLowOften, atLowDraws},
		{"open low past its width", brange{hi: 11, width: binRefLen, form: binRefOpenLo}, 0, atLowRarely},
	}
	for _, c := range cases {
		g := &bgen{r: progen.NewRand(1)}
		lo, _ := c.r.span()
		got := 0
		for range atLowDraws {
			if g.atLow(c.r) == lo {
				got++
			}
		}
		if got < c.leastMin || got > c.leastMax {
			t.Errorf("%s: the least value %d is drawn %d times of %d, want %d to %d", c.name, lo, got, atLowDraws, c.leastMin, c.leastMax)
		}
	}
}
