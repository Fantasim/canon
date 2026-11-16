package gogen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
)

// matchFns: match expressions (CONFORMANCE.md §2.5, DECISIONS 520): with and without `_`, an @codes enum, evaluation order against an earlier operand, arms only evaluated when selected.
func (c *ctl) matchFns() []spec {
	t, n := prm(0, c.toneT), prm(1, intT)
	return []spec{
		{
			name: "weight", params: []*ir.Param{{Name: "t", Type: c.toneT}}, result: intT,
			body: &ir.Match{T: intT, X: t, Arms: []*ir.MatchArm{arm(lit0(1), 0), arm(lit0(2), 1, 2)}},
			vecs: []vec{ok(nil, num(1), memb(0)), ok(nil, num(2), memb(1)), ok(nil, num(2), memb(2))},
		},
		{
			name: "scaled", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
			body: &ir.Match{T: intT, X: t, Arms: []*ir.MatchArm{arm(bin(ir.OpMul, intT, n, lit0(10)), 2), wild(n)}},
			vecs: []vec{
				ok(nil, num(4), memb(0), num(4)), ok(nil, num(40), memb(2), num(4)), fails(nil, eOverflow, memb(2), num(math.MaxInt64)),
				ok(nil, num(math.MaxInt64), memb(0), num(math.MaxInt64)), ok(nil, num(5), memb(1), num(5)),
			},
		},
		{
			name: "grading", params: []*ir.Param{{Name: "g", Type: c.gradeT}}, result: intT,
			body: &ir.Match{T: intT, X: prm(0, c.gradeT), Arms: []*ir.MatchArm{arm(lit0(10), 0), arm(lit0(20), 1)}},
			vecs: []vec{ok(nil, num(10), memb(0)), ok(nil, num(20), memb(1))},
		},
		{
			// a / d + match t { soft => a * a, _ => 1 }: the division fails before the arm runs.
			name: "ordered", params: []*ir.Param{{Name: "a", Type: intT}, {Name: "d", Type: intT}, {Name: "t", Type: c.toneT}}, result: intT,
			body: add(bin(ir.OpDiv, intT, prm(0, intT), prm(1, intT)), &ir.Match{T: intT, X: prm(2, c.toneT), Arms: []*ir.MatchArm{
				arm(bin(ir.OpMul, intT, prm(0, intT), prm(0, intT)), 0), wild(lit0(1)),
			}}),
			vecs: []vec{
				fails(nil, eDivZero, num(math.MaxInt64), num(0), memb(0)), fails(nil, eOverflow, num(math.MaxInt64), num(1), memb(0)),
				ok(nil, num(3), num(6), num(3), memb(1)), ok(nil, num(38), num(6), num(3), memb(0)),
			},
		},
		c.pickStmt(), c.describe(), c.tally(),
	}
}

// pickStmt: a statement match whose every arm returns ends the fn; an arm binds a local of its own.
func (c *ctl) pickStmt() spec {
	n := prm(1, intT)
	return spec{
		name: "pick", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(&ir.MatchStmt{X: prm(0, c.toneT), Arms: []*ir.MatchArm{
			armB(blk(ret(n)), 0),
			armB(blk(&ir.LetStmt{Name: "k", Value: add(n, lit0(1))}, ret(lcl("k"))), 1),
			armB(blk(ret(lit0(0))), 2),
		}}),
		vecs: []vec{
			ok(nil, num(5), memb(0), num(5)), ok(nil, num(6), memb(1), num(5)), ok(nil, num(0), memb(2), num(5)),
			fails(nil, eOverflow, memb(1), num(math.MaxInt64)),
		},
	}
}

// describe: a statement match with `_` and no code after it.
func (c *ctl) describe() spec {
	return spec{
		name: "describe", params: []*ir.Param{{Name: "t", Type: c.toneT}}, result: strT,
		body: blk(&ir.MatchStmt{X: prm(0, c.toneT), Arms: []*ir.MatchArm{
			armB(blk(ret(lit(strT, str("quiet")))), 0), wildB(blk(ret(lit(strT, str("noisy"))))),
		}}),
		vecs: []vec{ok(nil, str("quiet"), memb(0)), ok(nil, str("noisy"), memb(1)), ok(nil, str("noisy"), memb(2))},
	}
}

// tally: arms that assign a var and fall through to the code after the match.
func (c *ctl) tally() spec {
	return spec{
		name: "tally", params: []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "n", Type: intT}}, result: intT,
		body: blk(
			intVar("s", prm(1, intT)),
			&ir.MatchStmt{X: prm(0, c.toneT), Arms: []*ir.MatchArm{
				armB(blk(plus("s", lit0(1))), 0), wildB(blk(setVar("s", bin(ir.OpMul, intT, lcl("s"), lit0(2))))),
			}},
			ret(lcl("s")),
		),
		vecs: []vec{
			ok(nil, num(5), memb(0), num(4)), ok(nil, num(8), memb(1), num(4)), ok(nil, num(8), memb(2), num(4)),
			fails(nil, eOverflow, memb(2), num(math.MaxInt64)),
		},
	}
}

// nestedFns: a match inside a match arm, as an expression and as a statement.
func (c *ctl) nestedFns() []spec {
	t, u, n := prm(0, c.toneT), prm(1, c.toneT), prm(2, intT)
	params := []*ir.Param{{Name: "t", Type: c.toneT}, {Name: "u", Type: c.toneT}, {Name: "n", Type: intT}}
	inner := &ir.Match{T: intT, X: u, Arms: []*ir.MatchArm{arm(lit0(1), 0), wild(lit0(2))}}
	return []spec{
		{
			name: "nest", params: params, result: intT,
			body: &ir.Match{T: intT, X: t, Arms: []*ir.MatchArm{arm(inner, 0), wild(n)}},
			vecs: []vec{ok(nil, num(1), memb(0), memb(0), num(9)), ok(nil, num(2), memb(0), memb(2), num(9)), ok(nil, num(9), memb(1), memb(0), num(9))},
		},
		{
			name: "nestStmt", params: params, result: intT,
			body: blk(
				&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
					armB(blk(&ir.MatchStmt{X: u, Arms: []*ir.MatchArm{armB(blk(ret(lit0(1))), 0), wildB(blk(ret(n)))}}), 0),
					wildB(blk(ret(lit0(3)))),
				}},
			),
			vecs: []vec{
				ok(nil, num(1), memb(0), memb(0), num(9)), ok(nil, num(9), memb(0), memb(1), num(9)), ok(nil, num(3), memb(2), memb(0), num(9)),
			},
		},
	}
}
