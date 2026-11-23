package cppgen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// specOf is a fnSpec of the given vectors, each a vecCase.
func specOf(name string, ps []*ir.Param, result ir.TypeRef, body ir.PExpr, vs ...vecCase) fnSpec {
	f := fnSpec{name: name, params: ps, result: result, body: body}
	for _, v := range vs {
		f.vectors = append(f.vectors, v.vals)
		f.codes = append(f.codes, v.code)
	}
	return f
}

// vecCase is one vector of a spec.
type vecCase struct {
	vals []value.Value
	code diag.Code
}

func good(vs ...value.Value) vecCase { return vecCase{vals: vs} }

func fails(code diag.Code, vs ...value.Value) vecCase {
	return vecCase{vals: append(vs, nil), code: code}
}

// loopFns: `for` over `..` and `..=`, a loop variable named like a parameter, empty and reversed ranges (CONFORMANCE.md §2.5).
func (c *controlTypes) loopFns() []fnSpec {
	pn := param(0, tInt)
	return []fnSpec{
		// `for n in 0..n`: the bound is read before the loop variable exists
		specOf("shadow", params(tInt, "n"), tInt, block(
			vr("total", tInt, intLit(0)),
			tally("n", pn, accumulate("total", ref("n"))),
			ret(ref("total")),
		), good(num(5), num(10)), good(num(0), num(0)), good(num(-3), num(0)), good(num(1), num(0)), good(num(2), num(1))),
		specOf("exclusive", params(tInt, "a", "b"), tInt, block(
			vr("total", tInt, intLit(0)),
			&ir.ForRange{Var: "i", Lo: param(0, tInt), Hi: param(1, tInt), Body: block(accumulate("total", intLit(1)))},
			ret(ref("total")),
		), good(num(5), num(8), num(3)), good(num(5), num(5), num(0)), good(num(5), num(4), num(0)),
			good(num(math.MinInt64), num(math.MinInt64+2), num(2)), good(num(math.MaxInt64-2), num(math.MaxInt64), num(2))),
		specOf("inclusive", params(tInt, "a", "b"), tInt, block(
			vr("total", tInt, intLit(0)),
			&ir.ForRange{Var: "i", Lo: param(0, tInt), Hi: param(1, tInt), Inclusive: true, Body: block(accumulate("total", intLit(1)))},
			ret(ref("total")),
		), good(num(5), num(7), num(3)), good(num(5), num(5), num(1)), good(num(5), num(4), num(0)),
			good(num(math.MaxInt64-1), num(math.MaxInt64-1), num(1)),
			fails(codeOverflow, num(5), num(math.MaxInt64))),
		// `_` binds none; literal bounds are written in the header
		specOf("blank", params(tInt, "x"), tInt, block(
			vr("total", tInt, pn),
			&ir.ForRange{Lo: intLit(0), Hi: intLit(3), Body: block(accumulate("total", intLit(1)))},
			&ir.ForRange{Lo: intLit(-2), Hi: intLit(0), Inclusive: true, Body: block(accumulate("total", intLit(10)))},
			ret(ref("total")),
		), good(num(1), num(34)), fails(codeOverflow, num(math.MaxInt64))),
		specOf("grid", []*ir.Param{{Name: "k", Type: tInt, Range: bound(0, 10)}, {Name: "x", Type: tInt}}, tInt, block(
			vr("total", tInt, param(1, tInt)),
			&ir.ForRange{Var: "i", Lo: intLit(1), Hi: pn, Inclusive: true, Body: block(
				tally("j", ref("i"), accumulate("total", ref("j"))),
			)},
			tally("", intLit(3), accumulate("total", intLit(1))),
			ret(ref("total")),
		), good(num(3), num(0), num(7)), good(num(0), num(5), num(8)), good(num(10), num(0), num(168)),
			fails(codeOverflow, num(1), num(math.MaxInt64)), fails(codeRange, num(11), num(0))),
		// a return inside a loop, and a continue / break
		specOf("firstOver", params(tInt, "n"), tInt, block(
			tally("i", intLit(50), ifThen(compare(ir.OpGt, bin(ir.OpMul, tInt, ref("i"), ref("i")), pn), ret(ref("i")))),
			ret(intLit(-1)),
		), good(num(10), num(4)), good(num(0), num(1)), good(num(5000), num(-1))),
		specOf("skip", params(tInt, "n"), tInt, block(
			vr("total", tInt, intLit(0)),
			tally("i", intLit(10),
				ifThen(compare(ir.OpEq, bin(ir.OpMod, tInt, ref("i"), intLit(2)), intLit(0)), &ir.ContinueStmt{}),
				ifThen(compare(ir.OpGt, ref("i"), pn), &ir.BreakStmt{}),
				accumulate("total", ref("i")),
			),
			ret(ref("total")),
		), good(num(100), num(25)), good(num(4), num(4)), good(num(0), num(0))),
		// a local shadowing a local, a parameter, and a loop bound a body changes (the initializer reads the outer name)
		specOf("shadowLet", params(tInt, "x"), tInt, block(
			vr("total", tInt, pn),
			ifThen(compare(ir.OpGt, pn, intLit(0)),
				&ir.LetStmt{Name: "total", Value: add(ref("total"), intLit(1))},
				ret(bin(ir.OpMul, tInt, ref("total"), intLit(10)))),
			ret(ref("total")),
		), good(num(3), num(40)), good(num(-2), num(-2)), fails(codeOverflow, num(math.MaxInt64))),
		specOf("shadowParam", params(tInt, "n"), tInt, block(
			ifThen(compare(ir.OpGt, pn, intLit(0)),
				&ir.LetStmt{Name: "n", Value: add(pn, intLit(1))},
				ret(bin(ir.OpMul, tInt, ref("n"), ref("n")))),
			ret(pn),
		), good(num(2), num(9)), good(num(-4), num(-4))),
		specOf("movingBound", params(tInt, "n"), tInt, block(
			vr("m", tInt, pn), vr("total", tInt, intLit(0)),
			tally("i", ref("m"), accumulate("total", intLit(1)), accumulate("m", intLit(1))),
			ret(add(ref("total"), ref("m"))),
		), good(num(3), num(9)), good(num(0), num(0)), good(num(-2), num(-2))),
	}
}
