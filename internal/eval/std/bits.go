package std

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/value"
)

// bitFold is bitAnd, bitOr or bitXor: op over every argument, left to right, never failing (STDLIB.md §2.5).
func bitFold(op func(a, b int64) int64) builtin {
	return func(_ Host, c *Call) (value.Value, bool) {
		xs, ok := intArgs(c)
		if !ok || len(xs) == 0 {
			return nil, false
		}
		acc := xs[0]
		for _, x := range xs[1:] {
			acc = op(acc, x)
		}
		return c.intv(acc), true
	}
}

// intArgs are the call's arguments, each an Int of any width (TYPES.md §7.2); false if one is not.
func intArgs(c *Call) ([]int64, bool) {
	out := make([]int64, len(c.Args))
	for i, a := range c.Args {
		x, ok := a.(*value.Int)
		if !ok {
			return nil, false
		}
		out[i] = x.V
	}
	return out, true
}

func bitAnd(a, b int64) int64 { return a & b }

func bitOr(a, b int64) int64 { return a | b }

func bitXor(a, b int64) int64 { return a ^ b }

// bitNot is the complement, −x − 1 (STDLIB.md §2.5).
func bitNot(_ Host, c *Call) (value.Value, bool) {
	x, ok := c.arg(0).(*value.Int)
	if !ok {
		return nil, false
	}
	return c.intv(^x.V), true
}

// shift checks the count first, as Go panics on a negative one: E4109 at the call unless 0 ≤ n ≤ 63 (STDLIB.md §2.5).
func shift(op func(x int64, n uint) int64) builtin {
	return func(h Host, c *Call) (value.Value, bool) {
		x, okX := c.arg(0).(*value.Int)
		n, okN := c.arg(1).(*value.Int)
		if !okX || !okN {
			return nil, false
		}
		if n.V < 0 || n.V > maxShift {
			h.Fail(diag.E4109.At(h.Site(), c.Name, n.V))
			return nil, false
		}
		return c.intv(op(x.V, uint(n.V))), true
	}
}

// shiftLeft drops the bits moved past bit 63: Go's signed shift wraps, x × 2^n modulo 2^64.
func shiftLeft(x int64, n uint) int64 { return x << n }

// shiftRight is arithmetic, ⌊x / 2^n⌋: Go shifts a signed value in copies of its sign bit.
func shiftRight(x int64, n uint) int64 { return x >> n }
