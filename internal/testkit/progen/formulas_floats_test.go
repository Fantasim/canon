package progen_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// storeExpr is an expression stored at type t (a typed let or var, an assignment, a return, an
// argument): of t's kind, or now and then a Float where a Float32 is expected, which the store
// rounds; f32RangedExpr's at a ranged Float32.
func (g *fgen) storeExpr(t ftype, depth int) *fnode {
	if t.f32r > 0 {
		return g.f32RangedExpr(t, formF32Any, depth)
	}
	if t.kind != fkF32 || t.list || !g.r.OneIn(f32StoreOneIn) {
		return g.expr(t, depth)
	}
	return g.forcedStore(depth)
}

// forcedStore is a Float expression a Float32 store rounds.
func (g *fgen) forcedStore(depth int) *fnode {
	return &fnode{unit: -1, tag: tagF32Store, ty: f32Type, format: "%s", kids: []*fnode{g.floatIn32(depth)}, anchored: true}
}

// floatIn32 is a Float expression typed by itself where a Float32 is expected: that expectation
// reaches the literals of its if, match and ?? branches, which then hold no value past binary32.
func (g *fgen) floatIn32(depth int) *fnode {
	was := g.in32
	g.in32 = true
	defer func() { g.in32 = was }()
	return g.anchor(g.expr(floatType, depth))
}

// suffixed is a builtin's construct, told apart on Float32, which the targets lower otherwise.
func suffixed(tag string, t ftype) string {
	if t.kind == fkF32 {
		return tag + kindTags[fkF32]
	}
	return tag
}

// prodToF32 is Float32 of an Int (nearest, ties to even) or of a Float (E4104 past binary32).
func prodToF32(g *fgen, t ftype, depth int) *fnode { return g.toF32(t, g.r.OneIn(2), depth) }

func (g *fgen) toF32(t ftype, fromInt bool, depth int) *fnode {
	if fromInt {
		return g.node(t, tagF32OfInt, "Float32(%s)", g.anchor(g.expr(intType, depth-1)))
	}
	return g.node(t, tagF32OfFloat, "Float32(%s)", g.floatIn32(depth-1))
}

// prodSqrt is sqrt of a Float or a Float32, E4104 below zero.
func prodSqrt(g *fgen, t ftype, depth int) *fnode {
	kid := g.anchor(g.expr(t.base(), depth-1))
	return g.node(t, suffixed(tagSqrt, t), "sqrt(%s)", kid)
}

// prodPow is pow(x, n) with an Int n, a small literal or now and then any Int (STDLIB.md §2.2).
func prodPow(g *fgen, t ftype, depth int) *fnode { return g.pow(t, g.r.OneIn(powVarOneIn), depth) }

func (g *fgen) pow(t ftype, anyExp bool, depth int) *fnode {
	base := floatType
	if g.r.OneIn(powF32OneIn) {
		base = ftype{kind: fkF32}
	}
	x := g.anchor(g.expr(base, depth-1))
	if anyExp {
		return g.node(t, tagPowVar, "pow(%s, %s)", x, g.anchor(g.expr(intType, depth-1)))
	}
	n := g.r.Intn(powExpSpan) + powExpMin
	return g.node(t, tagPow, "pow(%s, "+fmt.Sprint(n)+")", x)
}

// prodWiden is Float of a Float32, exact.
func prodWiden(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagWiden, "Float(%s)", g.anchor(g.expr(ftype{kind: fkF32}, depth-1)))
}

// prodMixed is an arithmetic operator on a Float32 and a Float, either side first, computed in
// Float; both operands are typed by themselves, since a literal beside a Float32 would be one.
func prodMixed(g *fgen, t ftype, depth int) *fnode {
	op := progen.Pick(g.r, arithOps[fkFloat])
	a, b := g.anchor(g.expr(ftype{kind: fkF32}, depth-1)), g.floatIn32(depth-1)
	if g.r.OneIn(2) {
		a, b = b, a
	}
	return g.node(t, tagMixed, "("+op.format+")", a, b)
}
