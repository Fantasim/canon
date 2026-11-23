package cppgen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
)

// namedFns: locals named like what the generated unit declares or writes unqualified, a nested match without `_` in a loop arm, loops after an error (CONFORMANCE.md §2.5; DECISIONS 586).
func (c *controlTypes) namedFns() []fnSpec {
	tone := c.toneT()
	t := param(0, tone)
	tref := func(name string) *ir.LocalRef { return &ir.LocalRef{T: tone, Name: name} }
	pt := []*ir.Param{{Name: "t", Type: tone}}
	stampLo, stampHi := int64(1700000000000), int64(1700000000100)
	return []fnSpec{
		// a local named like its enum type: `const Tone u = t;` and `-> Tone` would not compile
		specOf("typeNamed", pt, tone, block(
			&ir.LetStmt{Name: "Tone", Value: t},
			ret(&ir.Match{T: tone, X: tref("Tone"), Arms: []*ir.MatchArm{exprArm(lit(tone, memberOf(1)), 0), exprDflt(lit(tone, memberOf(0)))}}),
		), good(memberOf(0), memberOf(1)), good(memberOf(1), memberOf(0))),
		// a local named like the enum helper an interpolation calls
		specOf("helperNamed", pt, tString, block(
			&ir.LetStmt{Name: "ToName", Value: intLit(5)},
			ret(&ir.Template{T: tString, Parts: []ir.TemplatePart{{Text: "n=", X: ref("ToName")}, {Text: " t=", X: t}}}),
		), good(memberOf(0), str("n=5 t=soft")), good(memberOf(2), str("n=5 t=mid"))),
		// a loop variable named like a C++ type, and one like a package fn its body calls
		specOf("typedLoop", params(tInt, "x"), tInt, block(
			vr("total", tInt, param(0, tInt)),
			tally("int64_t", intLit(3), accumulate("total", ref("int64_t"))),
			ret(ref("total")),
		), good(num(10), num(13))),
		specOf("fnLoop", params(tInt, "x"), tInt, block(
			vr("total", tInt, intLit(0)),
			&ir.ForRange{Var: "HighBound", Lo: intLit(1), Hi: intLit(4), Body: block(
				accumulate("total", &ir.CallFn{T: tInt, Fn: c.highBound, Args: []ir.PExpr{ref("HighBound")}})),
			},
			ret(add(ref("total"), param(0, tInt))),
		), good(num(1), num(1834))),
		// a nested match without `_` in a loop arm completes (its default is `break;`), so the arm must not fall into the next
		specOf("fall", []*ir.Param{{Name: "t", Type: tone}, {Name: "u", Type: tone}, {Name: "n", Type: tInt, Range: bound(0, 9)}}, tInt, block(
			vr("total", tInt, intLit(0)),
			tally("i", param(2, tInt), &ir.MatchStmt{X: t, Arms: []*ir.MatchArm{
				arm(block(&ir.MatchStmt{X: param(1, tone), Arms: []*ir.MatchArm{
					arm(block(ret(intLit(1))), 0), arm(block(&ir.ContinueStmt{}), 1), arm(block(ret(intLit(2))), 2),
				}}), 0),
				arm(block(accumulate("total", intLit(10))), 1), arm(block(accumulate("total", intLit(100))), 2),
			}}),
			ret(ref("total")),
		), good(memberOf(0), memberOf(0), num(3), num(1)), good(memberOf(0), memberOf(1), num(3), num(0)),
			good(memberOf(0), memberOf(2), num(2), num(2)), good(memberOf(1), memberOf(0), num(3), num(30)),
			good(memberOf(2), memberOf(1), num(2), num(200)), good(memberOf(1), memberOf(1), num(0), num(0))),
		// after an error no loop starts: the entry check of t, and a failed typed store
		specOf("stamps", []*ir.Param{{Name: "t", Type: tInt, Range: bound(stampLo, stampHi)}}, tInt, block(
			vr("total", tInt, intLit(0)),
			&ir.ForRange{Var: "i", Lo: param(0, tInt), Hi: intLit(stampHi), Inclusive: true, Body: block(accumulate("total", intLit(1)))},
			ret(ref("total")),
		), good(num(stampHi), num(1)), good(num(stampHi-1), num(2)), fails(codeRange, num(0)), fails(codeRange, num(math.MinInt64))),
		specOf("afterStore", params(tInt, "n"), tInt, block(
			typedVarOf("x", within(tInt, bound(math.MaxInt64-7, math.MaxInt64)), param(0, tInt)),
			vr("total", tInt, intLit(0)),
			&ir.ForRange{Var: "i", Lo: ref("x"), Hi: intLit(math.MaxInt64), Body: block(accumulate("total", intLit(1)))},
			ret(ref("total")),
		), good(num(math.MaxInt64-3), num(3)), fails(codeRange, num(0)), fails(codeRange, num(5))),
	}
}

func typedVarOf(name string, t ir.TypeRef, v ir.PExpr) *ir.VarStmt {
	return &ir.VarStmt{Name: name, T: t, Value: v, Check: &t}
}
