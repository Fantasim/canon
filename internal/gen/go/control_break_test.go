package gogen_test

import (
	"github.com/fantasim/canonlang/internal/ir"
)

// breakFns: `break` and `continue` (CONFORMANCE.md §2.5, DECISIONS 522): directly in a loop, from a match arm (a `switch` would capture an unlabelled break), two loops labelled, a return from inside a loop.
func (c *ctl) breakFns() []spec {
	n, i := prm(0, intT), lcl("i")
	brk, cont := &ir.BreakStmt{}, &ir.ContinueStmt{}
	return []spec{
		{
			name: "firstOver", params: params(intT, "n", "limit"), result: intT,
			body: blk(intVar("s", lit0(0)), forTo("i", lit0(0), n, plus("s", i), ifThen(gt(lcl("s"), prm(1, intT)), brk)), ret(lcl("s"))),
			vecs: []vec{ok(nil, num(6), num(10), num(5)), ok(nil, num(3), num(3), num(100)), ok(nil, num(0), num(0), num(0))},
		},
		{
			name: "oddSum", params: params(intT, "n"), result: intT,
			body: blk(
				intVar("s", lit0(0)),
				forTo("i", lit0(0), n, ifThen(bin(ir.OpEq, boolT, bin(ir.OpMod, intT, i, lit0(2)), lit0(0)), cont), plus("s", i)),
				ret(lcl("s")),
			),
			vecs: []vec{ok(nil, num(9), num(6)), ok(nil, num(0), num(1))},
		},
		{
			name: "find", params: params(intT, "n", "target"), result: intT,
			body: blk(
				forTo("i", lit0(0), n, ifThen(bin(ir.OpGe, boolT, bin(ir.OpMul, intT, i, i), prm(1, intT)), ret(i))),
				ret(lit0(-1)),
			),
			vecs: []vec{ok(nil, num(5), num(10), num(17)), ok(nil, num(-1), num(3), num(100)), ok(nil, num(-1), num(0), num(1))},
		},
		c.toneLoop(), c.twoLoops(), c.deepBreak(), c.matchInLoop(),
	}
}

// toneLoop: continue and break from match arms, and code after the match that only a completed arm reaches.
func (c *ctl) toneLoop() spec {
	return spec{
		name: "toneLoop", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(
			intVar("s", lit0(0)),
			forTo("i", lit0(0), prm(1, intT),
				&ir.MatchStmt{X: prm(0, c.toneT), Arms: []*ir.MatchArm{
					armB(blk(&ir.ContinueStmt{}), 0), armB(blk(plus("s", lit0(1))), 1), armB(blk(&ir.BreakStmt{}), 2),
				}},
				plus("s", lit0(10))),
			ret(lcl("s")),
		),
		vecs: []vec{
			ok(nil, num(0), memb(0), num(3)), ok(nil, num(33), memb(1), num(3)), ok(nil, num(0), memb(2), num(3)), ok(nil, num(0), memb(1), num(0)),
		},
	}
}

// twoLoops: an inner loop and its outer one each break from a match; each loop has its own label.
func (c *ctl) twoLoops() spec {
	t, n := prm(0, c.toneT), prm(1, intT)
	return spec{
		name: "twoLoops", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(
			intVar("s", lit0(0)),
			forTo("i", lit0(0), n,
				forTo("j", lit0(0), n, &ir.MatchStmt{X: t, Arms: []*ir.MatchArm{armB(blk(&ir.BreakStmt{}), 2), wildB(blk(plus("s", lit0(1))))}}),
				&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{armB(blk(&ir.BreakStmt{}), 1), wildB(blk(plus("s", lit0(100))))}}),
			ret(lcl("s")),
		),
		vecs: []vec{ok(nil, num(200), memb(2), num(2)), ok(nil, num(2), memb(1), num(2)), ok(nil, num(204), memb(0), num(2))},
	}
}

// deepBreak: a break inside a match inside a match arm still leaves the loop.
func (c *ctl) deepBreak() spec {
	t, u := prm(0, c.toneT), prm(1, c.toneT)
	inner := &ir.MatchStmt{X: u, Arms: []*ir.MatchArm{armB(blk(&ir.BreakStmt{}), 2), wildB(blk(plus("s", lit0(1))))}}
	return spec{
		name: "deepBreak", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "u", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(
			intVar("s", lit0(0)),
			forTo("i", lit0(0), prm(2, intT), &ir.MatchStmt{X: t, Arms: []*ir.MatchArm{armB(blk(inner), 2), wildB(blk(plus("s", lit0(10))))}}),
			ret(lcl("s")),
		),
		vecs: []vec{ok(nil, num(0), memb(2), memb(2), num(5)), ok(nil, num(3), memb(2), memb(0), num(3)), ok(nil, num(30), memb(0), memb(2), num(3))},
	}
}

// matchInLoop: a match expression in a loop's accumulation.
func (c *ctl) matchInLoop() spec {
	weight := &ir.Match{T: intT, X: prm(0, c.toneT), Arms: []*ir.MatchArm{arm(lit0(1), 0), arm(lit0(2), 1, 2)}}
	return spec{
		name: "weighted", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(intVar("s", lit0(0)), forTo("i", lit0(0), prm(1, intT), plus("s", weight)), ret(lcl("s"))),
		vecs: []vec{ok(nil, num(6), memb(1), num(3)), ok(nil, num(3), memb(0), num(3)), ok(nil, num(0), memb(2), num(0))},
	}
}
