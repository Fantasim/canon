package gogen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
)

// forFns: bounded `for` over `..` and `..=` (CONFORMANCE.md §2.5, DECISIONS 522): empty and reversed ranges, bounds evaluated once and in order, `..=` to the largest Int, nested loops, a loop variable named like a parameter.
func (c *ctl) forFns() []spec {
	n := prm(0, intT)
	call := func(fn *ir.ExportFn, x ir.PExpr) *ir.CallFn { return &ir.CallFn{T: intT, Fn: fn, Args: []ir.PExpr{x}} }
	return []spec{
		{
			name: "sumThrough", params: params(intT, "n"), result: intT,
			body: blk(intVar("total", lit0(0)), forThrough("i", lit0(0), n, plus("total", lcl("i"))), ret(lcl("total"))),
			vecs: []vec{
				ok(nil, num(10), num(4)), ok(nil, num(0), num(0)), ok(nil, num(0), num(-1)), fails(nil, eOverflow, num(math.MaxInt64)),
			},
		},
		{
			name: "sumBelow", params: params(intT, "n"), result: intT,
			body: blk(intVar("total", lit0(0)), forTo("i", lit0(0), n, plus("total", lcl("i"))), ret(lcl("total"))),
			vecs: []vec{ok(nil, num(10), num(5)), ok(nil, num(0), num(0)), ok(nil, num(0), num(-3)), ok(nil, num(0), num(1))},
		},
		{
			// a literal inclusive bound: 3..=5 and a reversed 5..=3.
			name: "literals", params: params(intT, "n"), result: intT,
			body: blk(
				intVar("s", lit0(0)), forThrough("i", lit0(3), lit0(5), plus("s", lcl("i"))),
				forThrough("j", lit0(5), lit0(3), plus("s", lit0(1000))), ret(lcl("s")),
			),
			vecs: []vec{ok(nil, num(12), num(0))},
		},
		{
			// var m = n; for i in 0..m { m += 1; c += 1 }: the bound is read once, so the loop runs n times.
			name: "snapshot", params: params(intT, "n"), result: intT,
			body: blk(
				intVar("m", n), intVar("c", lit0(0)),
				forTo("i", lit0(0), lcl("m"), plus("m", lit0(1)), plus("c", lit0(1))), ret(add(lcl("c"), lcl("m"))),
			),
			vecs: []vec{ok(nil, num(9), num(3)), ok(nil, num(0), num(0))},
		},
		{
			// var m = 2; for i in m..5 { m += 10; s += i }: the first bound is read once too.
			name: "snapshotLo", params: params(intT, "n"), result: intT,
			body: blk(
				intVar("m", lit0(2)), intVar("s", lit0(0)),
				forTo("i", lcl("m"), lit0(5), plus("m", lit0(10)), plus("s", lcl("i"))), ret(add(lcl("s"), lcl("m"))),
			),
			vecs: []vec{ok(nil, num(41), num(0))},
		},
		{
			// for i in incr(a)..ten(b): the first bound fails before the second runs.
			name: "calls", params: params(intT, "a", "b"), result: intT,
			body: blk(
				intVar("s", lit0(0)),
				forTo("i", call(c.incr, n), call(c.ten, prm(1, intT)), plus("s", lcl("i"))), ret(lcl("s")),
			),
			vecs: []vec{
				ok(nil, num(9), num(1), num(2)), fails(nil, eOverflow, num(math.MaxInt64), num(0)), fails(nil, eDivZero, num(1), num(0)),
				ok(nil, num(0), num(5), num(3)),
			},
		},
		{
			// `..=` of a call: the first bound is a call, the second adds one to a call.
			name: "callsThrough", params: params(intT, "a", "b"), result: intT,
			body: blk(
				intVar("s", lit0(0)),
				forThrough("i", call(c.incr, n), call(c.ten, prm(1, intT)), plus("s", lcl("i"))), ret(lcl("s")),
			),
			vecs: []vec{ok(nil, num(14), num(1), num(2)), fails(nil, eOverflow, num(math.MaxInt64), num(0)), fails(nil, eDivZero, num(1), num(0))},
		},
		c.shadowFns()[0], c.shadowFns()[1], c.gridFn(), c.unnamedFn(),
	}
}

// shadowFns: a loop variable named like the parameter its bounds read, `for n in 0..n`.
func (c *ctl) shadowFns() []spec {
	n := prm(0, intT)
	return []spec{
		{
			name: "shadowHi", params: params(intT, "n"), result: intT,
			body: blk(intVar("total", lit0(0)), forTo("n", lit0(0), n, plus("total", lcl("n"))), ret(add(lcl("total"), n))),
			vecs: []vec{ok(nil, num(10), num(4)), ok(nil, num(0), num(0))},
		},
		{
			name: "shadowLo", params: params(intT, "n"), result: intT,
			body: blk(intVar("total", lit0(0)), forTo("n", n, add(n, lit0(3)), plus("total", lcl("n"))), ret(lcl("total"))),
			vecs: []vec{ok(nil, num(9), num(2)), fails(nil, eOverflow, num(math.MaxInt64))},
		},
	}
}

// gridFn: nested loops.
func (c *ctl) gridFn() spec {
	return spec{
		name: "grid", params: params(intT, "n", "m"), result: intT,
		body: blk(
			intVar("c", lit0(0)),
			forTo("i", lit0(0), prm(0, intT), forTo("j", lit0(0), prm(1, intT), plus("c", bin(ir.OpMul, intT, lcl("i"), lcl("j"))))),
			ret(lcl("c")),
		),
		vecs: []vec{ok(nil, num(18), num(3), num(4)), ok(nil, num(0), num(0), num(4)), ok(nil, num(0), num(4), num(-1))},
	}
}

// unnamedFn: `for _ in 0..n` binds nothing.
func (c *ctl) unnamedFn() spec {
	return spec{
		name: "count", params: params(intT, "n"), result: intT,
		body: blk(intVar("c", lit0(0)), forTo("", lit0(0), prm(0, intT), plus("c", lit0(1))), ret(lcl("c"))),
		vecs: []vec{ok(nil, num(3), num(3)), ok(nil, num(0), num(-2))},
	}
}
