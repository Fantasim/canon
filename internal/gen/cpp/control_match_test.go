package cppgen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
)

var tIntRef = []*ir.Param{{Name: "x", Type: tInt}}

// varFns: `var`, assignment and compound assignment on Int and Float, typed `let` and `var`, unread locals (CONFORMANCE.md §2.2).
func (c *controlTypes) varFns() []fnSpec {
	narrow := within(tInt, bound(0, 10))
	pn, pd := param(0, tInt), param(1, tInt)
	typedLet := func(name string, t ir.TypeRef, v ir.PExpr) *ir.LetStmt {
		return &ir.LetStmt{Name: name, Value: v, Check: &t}
	}
	typedVar := func(name string, t ir.TypeRef, v ir.PExpr) *ir.VarStmt {
		return &ir.VarStmt{Name: name, T: t, Value: v, Check: &t}
	}
	op := func(o ir.Op, name string, v ir.PExpr) ir.Stmt { return asg(name, tInt, bin(o, tInt, ref(name), v)) }
	return []fnSpec{
		// x += y, x -= 1, x *= 3, x /= y: never `op=`, so every one is checked
		specOf("compound", params(tInt, "x", "y"), tInt, block(
			vr("a", tInt, pn), op(ir.OpAdd, "a", pd), op(ir.OpSub, "a", intLit(1)), op(ir.OpMul, "a", intLit(3)), op(ir.OpDiv, "a", pd),
			ret(ref("a")),
		), good(num(4), num(2), num(7)), fails(codeDivZero, num(4), num(0)), fails(codeOverflow, num(math.MaxInt64), num(1)),
			fails(codeOverflow, num(math.MinInt64), num(-1)), good(num(0), num(5), num(2))),
		// an untyped var keeps its initializer's refinement: every assignment is a checked store (E3204)
		specOf("narrowed", []*ir.Param{{Name: "n", Type: tInt, Range: bound(0, 10)}, {Name: "d", Type: tInt}}, tInt, block(
			vr("x", narrow, &ir.ParamRef{T: narrow, Index: 0}),
			asg("x", narrow, add(&ir.LocalRef{T: narrow, Name: "x"}, pd)),
			ret(&ir.LocalRef{T: narrow, Name: "x"}),
		), good(num(3), num(4), num(7)), fails(codeRange, num(3), num(8)), good(num(10), num(0), num(10)),
			fails(codeRange, num(0), num(-1)), fails(codeOverflow, num(3), num(math.MaxInt64))),
		// a typed let and a typed var store checked; the unread var is marked read and still checks
		specOf("typed", tIntRef, tInt, block(
			typedVar("unused", tInt32, pn),
			typedLet("small", tInt8, add(pn, intLit(1))),
			ret(ref("small")),
		), good(num(5), num(6)), good(num(126), num(127)), fails(codeWidth, num(127)), fails(codeWidth, num(3_000_000_000)),
			fails(codeWidth, num(math.MaxInt64))),
		specOf("typedAssign", tIntRef, tInt, block(
			typedVar("k", within(tInt, bound(0, 9)), intLit(0)),
			asg("k", within(tInt, bound(0, 9)), bin(ir.OpMul, tInt, ref("k"), pn)),
			asg("k", within(tInt, bound(0, 9)), add(ref("k"), pn)),
			ret(ref("k")),
		), good(num(7), num(7)), fails(codeRange, num(10)), good(num(0), num(0))),
		// a let and a var nothing reads, a var assigned and never read
		specOf("quiet", tIntRef, tInt, block(
			&ir.LetStmt{Name: "a", Value: bin(ir.OpMul, tInt, pn, intLit(2))},
			vr("b", tInt, pn), asg("b", tInt, add(ref("b"), intLit(1))),
			ret(pn),
		), good(num(3), num(3)), fails(codeOverflow, num(math.MaxInt64))),
		// Float compound assignment is the checked helper, never `op=`
		specOf("floats", []*ir.Param{{Name: "x", Type: tFloat}, {Name: "n", Type: tInt, Range: bound(0, 5)}}, tFloat, block(
			vr("acc", tFloat, lit(tFloat, flt(0))),
			tally("i", param(1, tInt),
				asg("acc", tFloat, bin(ir.OpAdd, tFloat, &ir.LocalRef{T: tFloat, Name: "acc"}, param(0, tFloat))),
				asg("acc", tFloat, bin(ir.OpMul, tFloat, &ir.LocalRef{T: tFloat, Name: "acc"}, lit(tFloat, flt(2)))),
			),
			vr("h", tFloat, &ir.LocalRef{T: tFloat, Name: "acc"}),
			asg("h", tFloat, bin(ir.OpDiv, tFloat, &ir.LocalRef{T: tFloat, Name: "h"}, lit(tFloat, flt(4)))),
			asg("h", tFloat, bin(ir.OpSub, tFloat, &ir.LocalRef{T: tFloat, Name: "h"}, lit(tFloat, flt(1)))),
			ret(&ir.LocalRef{T: tFloat, Name: "h"}),
		), good(flt(0.5), num(3), flt(0.75)), good(flt(1), num(0), flt(-1)), fails(codeNotFinite, flt(1e308), num(2))),
	}
}

// matchFns: a match as a statement and an expression, with and without `_`, arms that return (CONFORMANCE.md §2.5).
func (c *controlTypes) matchFns() []fnSpec {
	tone := c.toneT()
	t, x := param(0, tone), param(1, tInt)
	pt := []*ir.Param{{Name: "t", Type: tone}, {Name: "x", Type: tInt}}
	ordered := bin(ir.OpAdd, tInt, &ir.Match{T: tInt, X: t, Arms: []*ir.MatchArm{
		exprArm(bin(ir.OpMul, tInt, x, x), 0), exprDflt(intLit(1)),
	}}, bin(ir.OpDiv, tInt, intLit(10), param(2, tInt)))
	return []fnSpec{
		// every arm returns: the default (E8304) is the end of the function
		specOf("graded", pt, tInt, block(&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
			arm(block(ret(x)), 0), arm(block(ret(bin(ir.OpMul, tInt, x, intLit(2)))), 1, 2),
		}}), good(memberOf(0), num(5), num(5)), good(memberOf(1), num(5), num(10)), good(memberOf(2), num(5), num(10)),
			fails(codeOverflow, memberOf(2), num(math.MaxInt64))),
		// a match expression returning an enum, a String, and nested
		specOf("next", []*ir.Param{{Name: "t", Type: tone}}, tone, &ir.Match{T: tone, X: t, Arms: []*ir.MatchArm{
			exprArm(lit(tone, memberOf(1)), 0), exprArm(lit(tone, memberOf(2)), 1), exprDflt(lit(tone, memberOf(0))),
		}}, good(memberOf(0), memberOf(1)), good(memberOf(1), memberOf(2)), good(memberOf(2), memberOf(0))),
		specOf("label", []*ir.Param{{Name: "t", Type: tone}, {Name: "n", Type: tInt}}, tString, block(
			&ir.LetStmt{Name: "name", Value: &ir.Match{T: tString, X: t, Arms: []*ir.MatchArm{
				exprArm(lit(tString, str("quiet")), 0), exprDflt(&ir.Template{T: tString, Parts: []ir.TemplatePart{{Text: "tone ", X: param(1, tInt)}}}),
			}}},
			ret(&ir.Template{T: tString, Parts: []ir.TemplatePart{{X: &ir.LocalRef{T: tString, Name: "name"}}, {Text: "!"}}}),
		), good(memberOf(0), num(3), str("quiet!")), good(memberOf(2), num(3), str("tone 3!"))),
		specOf("nestedExpr", pt, tInt, &ir.Match{T: tInt, X: t, Arms: []*ir.MatchArm{
			exprArm(&ir.Match{T: tInt, X: param(0, tone), Arms: []*ir.MatchArm{exprArm(intLit(1), 0), exprDflt(intLit(2))}}, 0),
			exprDflt(intLit(3)),
		}}, good(memberOf(0), num(0), num(1)), good(memberOf(1), num(0), num(3))),
		// operands: a match expression that can signal is ordered before the division on its right
		specOf("ordered", []*ir.Param{{Name: "t", Type: tone}, {Name: "x", Type: tInt}, {Name: "y", Type: tInt}}, tInt, ordered,
			good(memberOf(0), num(3), num(5), num(11)), good(memberOf(1), num(3), num(5), num(3)),
			fails(codeOverflow, memberOf(0), num(math.MaxInt64), num(0)), fails(codeDivZero, memberOf(1), num(1), num(0))),
		specOf("early", []*ir.Param{{Name: "t", Type: tone}, {Name: "n", Type: tInt, Range: bound(0, 9)}}, tInt, block(
			tally("i", param(1, tInt), &ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
				arm(block(ret(ref("i"))), 0), arm(block(&ir.ContinueStmt{}), 1), arm(block(&ir.BreakStmt{}), 2),
			}}),
			ret(intLit(-1)),
		), good(memberOf(0), num(5), num(0)), good(memberOf(1), num(5), num(-1)), good(memberOf(2), num(5), num(-1)), good(memberOf(0), num(0), num(-1))),
		// Bool match is an if (the IR's form of it): statement and expression
		specOf("sign", tIntRef, tInt, block(
			vr("s", tInt, intLit(0)),
			&ir.IfStmt{Cond: compare(ir.OpGt, pn0(), intLit(0)), Then: block(asg("s", tInt, intLit(1))), Else: block(asg("s", tInt, intLit(-1)))},
			ret(add(ref("s"), &ir.If{T: tInt, Cond: compare(ir.OpEq, pn0(), intLit(0)), Then: intLit(100), Else: intLit(0)})),
		), good(num(4), num(1)), good(num(-4), num(-1)), good(num(0), num(99))),
	}
}

func pn0() ir.PExpr { return param(0, tInt) }

// nestedFns: a match inside a match, every arm returning; the inner one with and without `_`.
func (c *controlTypes) nestedFns() []fnSpec {
	tone := c.toneT()
	t, u, x := param(0, tone), param(1, tone), param(2, tInt)
	pt := []*ir.Param{{Name: "t", Type: tone}, {Name: "u", Type: tone}, {Name: "x", Type: tInt}}
	inner := func(arms ...*ir.MatchArm) ir.Stmt { return &ir.MatchStmt{X: u, Arms: arms} }
	rets := func(v int64) *ir.Block { return block(ret(intLit(v))) }
	return []fnSpec{
		specOf("pair", pt, tInt, block(&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
			arm(block(inner(arm(block(ret(x)), 0), dflt(block(ret(add(x, intLit(1))))))), 0),
			arm(block(inner(arm(rets(10), 1), arm(rets(20), 2), arm(rets(30), 0))), 1),
			arm(block(vr("r", tInt, intLit(0)), inner(arm(block(asg("r", tInt, intLit(1))), 0), dflt(block(asg("r", tInt, intLit(2))))), ret(ref("r"))), 2),
		}}),
			good(memberOf(0), memberOf(0), num(5), num(5)), good(memberOf(0), memberOf(1), num(5), num(6)),
			good(memberOf(1), memberOf(1), num(5), num(10)), good(memberOf(1), memberOf(2), num(5), num(20)), good(memberOf(1), memberOf(0), num(5), num(30)),
			good(memberOf(2), memberOf(0), num(5), num(1)), good(memberOf(2), memberOf(2), num(5), num(2))),
		// a labelled break in an inner loop and one in the outer, in a match in each
		specOf("nest", []*ir.Param{{Name: "t", Type: tone}, {Name: "n", Type: tInt, Range: bound(0, 6)}}, tInt, block(
			vr("total", tInt, intLit(0)),
			tally("i", param(1, tInt),
				tally("j", param(1, tInt), &ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
					arm(block(ifThen(compare(ir.OpEq, ref("j"), intLit(2)), &ir.BreakStmt{}), accumulate("total", intLit(1))), 0),
					arm(block(ifThen(compare(ir.OpEq, ref("i"), intLit(2)), &ir.BreakStmt{}), accumulate("total", intLit(10))), 1),
					arm(block(accumulate("total", intLit(100))), 2),
				}}),
				&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
					arm(block(ifThen(compare(ir.OpEq, ref("i"), intLit(3)), &ir.BreakStmt{})), 1),
					dflt(block(accumulate("total", intLit(1)))),
				}},
				accumulate("total", intLit(1000)),
			),
			ret(ref("total")),
		), good(memberOf(0), num(4), num(4012)), good(memberOf(0), num(1), num(1002)), good(memberOf(1), num(5), num(3150)),
			good(memberOf(2), num(3), num(3903)), good(memberOf(1), num(2), num(2040)), good(memberOf(0), num(0), num(0))),
	}
}
