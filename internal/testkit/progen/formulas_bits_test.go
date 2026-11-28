package progen_test

import (
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// prodBits is bitAnd, bitOr or bitXor of two or three Ints, the first typed by itself (STDLIB.md §2.5).
func prodBits(g *fgen, t ftype, depth int) *fnode {
	return g.bitsOf(t, progen.Pick(g.r, bitFns), depth)
}

func (g *fgen) bitsOf(t ftype, name string, depth int) *fnode {
	kids := make([]*fnode, 2+g.r.Intn(2))
	for i := range kids {
		kids[i] = g.expr(intType, depth-1)
	}
	kids[0] = g.anchor(kids[0])
	return g.node(t, name, name+"("+strings.Repeat("%s, ", len(kids)-1)+"%s)", kids...)
}

func prodBitNot(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagBitNot, "bitNot(%s)", g.anchor(g.expr(intType, depth-1)))
}

// prodShift is shiftLeft or shiftRight; a count written as a literal is in 0..63, which the
// checker otherwise refuses (E4109), and any other count is checked when it runs.
func prodShift(g *fgen, t ftype, depth int) *fnode {
	name := progen.Pick(g.r, []string{tagShiftLeft, tagShiftRight})
	x := g.anchor(g.expr(intType, depth-1))
	n := g.expr(intType, depth-1)
	if len(n.kids) == 0 && !n.anchored {
		n = leaf(intType, strconv.Itoa(g.r.Intn(maxShift+1)), false)
	}
	return g.node(t, name, name+"(%s, %s)", x, n)
}
