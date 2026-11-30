package gogen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
)

// varFns: `var`, assignment and compound assignment on Int and Float, assigned in branches, never read (CONFORMANCE.md §2.2, DECISIONS 521).
func (c *ctl) varFns() []spec {
	a, b, d := prm(0, intT), prm(1, intT), prm(3, intT)
	f := func(name string) *ir.LocalRef { return &ir.LocalRef{T: fltT, Name: name} }
	setF := func(op ir.Op, x ir.PExpr) *ir.AssignStmt {
		return &ir.AssignStmt{Name: "f", T: fltT, Value: bin(op, fltT, f("f"), x)}
	}
	return []spec{
		{
			name: "accum", params: params(intT, "a", "b", "c", "d"), result: intT,
			body: blk(
				intVar("x", a), setVar("x", bin(ir.OpSub, intT, lcl("x"), b)), setVar("x", bin(ir.OpMul, intT, lcl("x"), prm(2, intT))),
				setVar("x", bin(ir.OpDiv, intT, lcl("x"), d)), ret(lcl("x")),
			),
			vecs: []vec{
				ok(nil, num(9), num(10), num(4), num(3), num(2)), fails(nil, eDivZero, num(10), num(4), num(3), num(0)),
				fails(nil, eOverflow, num(math.MaxInt64), num(0), num(2), num(1)), ok(nil, num(-9), num(-10), num(-4), num(3), num(2)),
			},
		},
		{
			name: "faccum", params: params(fltT, "a", "b", "c", "d"), result: fltT,
			body: blk(
				&ir.VarStmt{Name: "f", T: fltT, Value: prm(0, fltT)}, setF(ir.OpAdd, prm(1, fltT)), setF(ir.OpMul, prm(2, fltT)),
				setF(ir.OpDiv, prm(3, fltT)), ret(f("f")),
			),
			vecs: []vec{ok(nil, flt(3), flt(1.5), flt(0.5), flt(3), flt(2)), fails(nil, eNotFinite, flt(1), flt(1), flt(1), flt(0))},
		},
		{
			name: "halves", params: params(intT, "n"), result: fltT,
			body: blk(
				&ir.VarStmt{Name: "f", T: fltT, Value: lit(fltT, flt(0))},
				forTo("i", lit0(0), a, setF(ir.OpAdd, lit(fltT, flt(0.5)))),
				ret(f("f")),
			),
			vecs: []vec{ok(nil, flt(2), num(4)), ok(nil, flt(0), num(0)), ok(nil, flt(0), num(-2))},
		},
		{
			name: "branchy", params: params(intT, "n"), result: intT,
			body: blk(
				intVar("r", lit0(0)),
				&ir.IfStmt{Cond: gt(a, lit0(0)), Then: blk(setVar("r", lit0(1))), Else: blk(ifThen(gt(lit0(0), a), setVar("r", lit0(-1))))},
				ret(lcl("r")),
			),
			vecs: []vec{ok(nil, num(1), num(5)), ok(nil, num(-1), num(-5)), ok(nil, num(0), num(0))},
		},
		{
			// var x = 1; x = n: x is never read, so Go would reject it without `_ = x`.
			name: "unreadVar", params: params(intT, "n"), result: intT,
			body: blk(intVar("x", lit0(1)), setVar("x", a), ret(a)),
			vecs: []vec{ok(nil, num(7), num(7))},
		},
		{
			// var x = n; x = x: Go vet rejects `x = x`, so the store is `_ = x`.
			name: "selfas", params: params(intT, "n"), result: intT,
			body: blk(intVar("x", a), setVar("x", lcl("x")), ret(lcl("x"))),
			vecs: []vec{ok(nil, num(5), num(5))},
		},
		{
			// locals named like a package fn their own initializer calls, a predeclared name, an import alias: `var incr = incr(n)`, `var int64 = 0`, parameters `rt` and `len`.
			name: "names", params: params(intT, "n", "rt", "len"), result: intT,
			body: blk(
				intVar("incr", &ir.CallFn{T: intT, Fn: c.incr, Args: []ir.PExpr{a}}), intVar("int64", lit0(0)), plus("int64", lcl("incr")),
				&ir.LetStmt{Name: "string", Value: add(lcl("int64"), b)}, &ir.LetStmt{Name: "nil", Value: add(lcl("string"), prm(2, intT))},
				ret(lcl("nil")),
			),
			vecs: []vec{ok(nil, num(112), num(1), num(10), num(100))},
		},
		{
			name: "shadowed", params: params(intT, "a", "b"), result: intT,
			body: blk(
				&ir.LetStmt{Name: "z", Value: a},
				ifThen(gt(b, lit0(0)), &ir.LetStmt{Name: "z", Value: add(lcl("z"), b)}, ret(lcl("z"))),
				ret(lcl("z")),
			),
			vecs: []vec{ok(nil, num(8), num(5), num(3)), ok(nil, num(5), num(5), num(-3)), fails(nil, eOverflow, num(math.MaxInt64), num(1))},
		},
	}
}

// checkedFns: a written type converts the value as a storage point does (EVALUATION.md §4.3): E3201 on a typed let, E3204 on a typed var's initializer and each assignment, and on a var that keeps its initializer's refinement.
func (c *ctl) checkedFns() []spec {
	i8 := i8T
	x := prm(0, intT)
	return []spec{
		{
			name: "narrow", params: params(intT, "n"), result: intT,
			body: blk(&ir.LetStmt{Name: "x", Value: x, Check: &i8}, ret(lcl("x"))),
			vecs: []vec{ok(nil, num(100), num(100)), fails(nil, eWidth, num(200)), fails(nil, eWidth, num(-129)), ok(nil, num(-128), num(-128))},
		},
		{
			// let y: Int8 = n; return n: the store is checked although y is never read.
			name: "narrowUnread", params: params(intT, "n"), result: intT,
			body: blk(&ir.LetStmt{Name: "y", Value: x, Check: &i8}, ret(x)),
			vecs: []vec{ok(nil, num(3), num(3)), fails(nil, eWidth, num(200))},
		},
		{
			name: "bump", params: params(intT, "n", "k"), result: intT,
			body: blk(
				&ir.VarStmt{Name: "x", T: c.ranged, Value: x, Check: &c.ranged},
				&ir.AssignStmt{Name: "x", T: c.ranged, Value: add(lcl("x"), prm(1, intT))},
				ret(lcl("x")),
			),
			vecs: []vec{
				ok(nil, num(7), num(3), num(4)), fails(nil, eRange, num(3), num(8)), fails(nil, eRange, num(11), num(0)),
				fails(nil, eOverflow, num(3), num(math.MaxInt64)), ok(nil, num(10), num(0), num(10)),
			},
		},
		{
			// n: Int(0..=10); var x = n; x = x - 1: x keeps n's refinement without a written type.
			name: "drift", params: []*ir.Param{{Name: "n", Type: c.ranged, Range: c.ranged.Range}}, result: intT,
			body: blk(
				&ir.VarStmt{Name: "x", T: c.ranged, Value: x},
				&ir.AssignStmt{Name: "x", T: c.ranged, Value: bin(ir.OpSub, intT, lcl("x"), lit0(1))},
				ret(lcl("x")),
			),
			vecs: []vec{ok(nil, num(4), num(5)), fails(nil, eRange, num(0)), fails(nil, eRange, num(11))},
		},
		c.optSelf("optSelf", false), c.optSelf("optSelfNarrowed", true),
	}
}

// optSelf is `var o = if c { d + d } else { none }`, then `o = o`, narrowed present first when narrowed: a self-assignment whose
// store checks is written as its check alone, the Duration range when present (E3201), never `o, oOk = o, oOk`, which vet
// refuses (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func (c *ctl) optSelf(name string, narrowed bool) spec {
	od := optT(durT)
	o := &ir.LocalRef{T: od, Name: "o"}
	sum := &ir.If{T: od, Cond: prm(1, boolT), Then: &ir.Wrap{T: od, X: bin(ir.OpAdd, durT, prm(0, durT), prm(0, durT))}, Else: &ir.NoneLit{T: od}}
	var self ir.Stmt = &ir.AssignStmt{Name: "o", T: od, Value: o}
	if narrowed {
		self = ifThen(&ir.Unary{T: boolT, Op: ir.OpNot, X: &ir.IsNone{T: boolT, X: o}},
			&ir.AssignStmt{Name: "o", T: od, Value: &ir.Wrap{T: od, X: &ir.Unwrap{T: durT, X: o}}})
	}
	ps := []*ir.Param{{Name: "d", Type: durT}, {Name: "c", Type: boolT}}
	return spec{
		name: name, params: ps, result: intT,
		body: blk(&ir.VarStmt{Name: "o", T: od, Value: sum}, self, ret(lit0(1))),
		vecs: []vec{
			ok(nil, num(1), ms(1000), yes(true)), ok(nil, num(1), ms(durMax), yes(false)),
			fails(nil, eWidth, ms(durMax), yes(true)), fails(nil, eWidth, ms(-durMax), yes(true)),
		},
	}
}
