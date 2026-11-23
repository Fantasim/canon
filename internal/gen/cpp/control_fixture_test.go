package cppgen_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const controlPkg = "demo.control"

// controlTypes are the enum and the variant the control fixture matches on.
type controlTypes struct {
	highBound *ir.ExportFn // built before the fns that call it
	tone      *ir.Enum
	loot      *ir.Variant
	chest     *ir.Record
}

func (c *controlTypes) toneT() ir.TypeRef { return ir.TypeRef{Kind: types.Enum, Named: c.tone} }
func (c *controlTypes) lootT() ir.TypeRef { return ir.TypeRef{Kind: types.Variant, Named: c.loot} }

func newControlTypes() *controlTypes {
	c := &controlTypes{tone: enumOf("Tone", "soft", "loud", "mid")}
	c.tone.Pkg = controlPkg
	c.loot = &ir.Variant{Pkg: controlPkg, Name: "Loot", Tag: "kind", Cases: []*ir.Case{
		{Name: "coin", Wire: "coin", Fields: []*ir.Field{field("amount", "amount", "", tInt)}},
		{Name: "gem", Wire: "gem", Fields: []*ir.Field{field("carats", "carats", "", tInt)}},
		{Name: "key", Wire: "key", Fields: []*ir.Field{field("door", "door", "", tInt)}},
	}}
	c.chest = &ir.Record{Pkg: controlPkg, Name: "Chest", Fields: []*ir.Field{field("loot", "loot", "", c.lootT())}}
	return c
}

// memberOf and kind are a vector's enum member and variant case kind.
func memberOf(i int) value.Value { return &value.Member{Index: i} }
func kind(i int) value.Value     { return &value.CaseKind{Index: i} }

// controlPackage is demo.control: every control construct of CONFORMANCE.md §2.5 in a translated fn, each with vectors.
func controlPackage() *ir.Package {
	c := newControlTypes()
	var fns []*ir.ExportFn
	bounds := boundFns()
	c.highBound = bounds[1]
	for _, group := range [][]fnSpec{c.loopFns(), c.varFns(), c.matchFns(), c.nestedFns(), c.namedFns()} {
		for _, f := range group {
			fns = append(fns, f.build())
		}
	}
	fns = append(bounds, fns...)
	c.chest.Methods = c.chestMethods()
	emit := &ir.Emit{Target: ir.TargetCpp, Out: "out/", Dir: "demo/control/out", Mode: ir.ModeData, Namespace: "demo::control"}
	return &ir.Package{
		Name: controlPkg, Dir: "demo/control", Types: []ir.Type{c.tone, c.loot, c.chest}, Fns: fns, Emits: []*ir.Emit{emit},
	}
}

func asg(name string, t ir.TypeRef, v ir.PExpr) *ir.AssignStmt {
	return &ir.AssignStmt{Name: name, T: t, Value: v}
}

func vr(name string, t ir.TypeRef, v ir.PExpr) *ir.VarStmt {
	return &ir.VarStmt{Name: name, T: t, Value: v}
}

func ref(name string) *ir.LocalRef { return local(name) }

func add(x, y ir.PExpr) ir.PExpr { return bin(ir.OpAdd, tInt, x, y) }

func intLit(v int64) *ir.Lit { return lit(tInt, num(v)) }

func compare(op ir.Op, x, y ir.PExpr) ir.PExpr { return bin(op, tBool, x, y) }

// ifThen is `if c { stmts }`.
func ifThen(c ir.PExpr, stmts ...ir.Stmt) *ir.IfStmt {
	return &ir.IfStmt{Cond: c, Then: block(stmts...)}
}

// accumulate is `name = name + v`, `x += v`.
func accumulate(name string, v ir.PExpr) *ir.AssignStmt { return asg(name, tInt, add(ref(name), v)) }

// tally runs body for i in 0..hi.
func tally(v string, hi ir.PExpr, body ...ir.Stmt) *ir.ForRange {
	return &ir.ForRange{Var: v, Lo: intLit(0), Hi: hi, Body: block(body...)}
}

// arm is a statement match arm over members.
func arm(body *ir.Block, members ...int) *ir.MatchArm {
	return &ir.MatchArm{Members: members, Body: body}
}

// dflt is the `_` arm.
func dflt(body *ir.Block) *ir.MatchArm { return &ir.MatchArm{Default: true, Body: body} }

// exprArm is an expression match arm over members.
func exprArm(x ir.PExpr, members ...int) *ir.MatchArm { return &ir.MatchArm{Members: members, X: x} }

// exprDflt is the `_` arm of a match expression.
func exprDflt(x ir.PExpr) *ir.MatchArm { return &ir.MatchArm{Default: true, X: x} }

// boundFns are fns whose results are range bounds: lo(a) = a * 2^62, hi(b) = 1000 / b.
func boundFns() []*ir.ExportFn {
	lo := fnSpec{
		name: "lowBound", params: params(tInt, "a"), result: tInt, body: bin(ir.OpMul, tInt, param(0, tInt), intLit(1<<62)),
		vectors: [][]value.Value{vals(num(0), num(0))},
	}.build()
	hi := fnSpec{
		name: "highBound", params: params(tInt, "b"), result: tInt, body: bin(ir.OpDiv, tInt, intLit(1000), param(0, tInt)),
		vectors: [][]value.Value{vals(num(4), num(250))},
	}.build()
	call := func(f *ir.ExportFn, i int) ir.PExpr {
		return &ir.CallFn{T: tInt, Fn: f, Args: []ir.PExpr{param(i, tInt)}}
	}
	v := func(a, b, want int64, code diag.Code) []value.Value {
		if code != "" {
			return vals(num(a), num(b), nil)
		}
		return vals(num(a), num(b), num(want))
	}
	both := func(name string, inclusive bool) *ir.ExportFn {
		f := fnSpec{
			name: name, params: params(tInt, "a", "b"), result: tInt,
			body: block(
				vr("total", tInt, intLit(0)),
				&ir.ForRange{Var: "i", Lo: call(lo, 0), Hi: call(hi, 1), Inclusive: inclusive, Body: block(accumulate("total", ref("i")))},
				ret(ref("total")),
			),
		}
		sum := int64(249 * 250 / 2)
		if inclusive {
			sum += 250
		}
		f.vectors = [][]value.Value{
			v(0, 4, sum, ""), v(0, 0, 0, codeDivZero), v(2, 0, 0, codeOverflow), v(0, 1000, 0, ""), v(1, 4, 0, ""), v(2, 4, 0, codeOverflow),
		}
		f.codes = []diag.Code{"", codeDivZero, codeOverflow, "", "", codeOverflow}
		if inclusive {
			f.vectors[3] = v(0, 1000, 0+1, "") // 0..=1: i = 0 and 1 add 1
		}
		return f.build()
	}
	hide := func(name string, body ...ir.Stmt) *ir.ExportFn {
		return fnSpec{
			name: name, params: params(tInt, "a"), result: tInt, body: block(body...),
			vectors: [][]value.Value{vals(num(0), num(0)), vals(num(3), num(4611686018427387905))}, codes: []diag.Code{"", ""},
		}.build()
	}
	// a local named like the fn its own initializer calls, and one declared after a call of it
	shadowVar := hide("shadowFnVar", vr("LowBound", tInt, call(lo, 0)), ret(add(ref("LowBound"), intLit(1))))
	shadowFnLet := hide("shadowFnLet",
		&ir.LetStmt{Name: "r", Value: call(lo, 0)}, &ir.LetStmt{Name: "LowBound", Value: add(ref("r"), intLit(1))}, ret(ref("LowBound")))
	shadowVar.Vectors = []*ir.Vector{vec(nil, vals(num(0)), num(1), ""), vec(nil, vals(num(1)), num(1<<62+1), "")}
	shadowFnLet.Vectors = shadowVar.Vectors
	return []*ir.ExportFn{lo, hi, shadowVar, shadowFnLet, both("exclusiveBounds", false), both("inclusiveBounds", true)}
}

// chestMethods are the variant matches of Chest: a match expression, a statement match in a loop, a break inside a match.
func (c *controlTypes) chestMethods() []*ir.ExportFn {
	loot := &ir.ReadRef{T: c.lootT(), Index: 0}
	reads := []*ir.Read{{Name: "loot", Path: []string{"loot"}, Type: c.lootT()}}
	level := &ir.Param{Name: "level", Type: tInt, Range: bound(1, 20)}
	pLevel := &ir.ParamRef{T: tInt, Index: 0}
	method := func(name string, params []*ir.Param, body ir.PExpr, vs ...*ir.Vector) *ir.ExportFn {
		return &ir.ExportFn{Name: name, File: "control.canon", Kind: ir.FnTranslated, Result: tInt, Params: params, Reads: reads, Body: body, Vectors: vs}
	}
	rv := func(k int, arg, want int64, code diag.Code) *ir.Vector {
		var w value.Value = num(want)
		if code != "" {
			w = nil
		}
		return vec([]value.Value{kind(k)}, []value.Value{num(arg)}, w, code)
	}
	bonus := method("bonus", params(tInt, "x"), block(
		&ir.LetStmt{Name: "base", Value: &ir.Match{T: tInt, X: loot, Arms: []*ir.MatchArm{exprArm(intLit(1), 0), exprArm(intLit(2), 1, 2)}}},
		ret(add(ref("base"), param(0, tInt))),
	), rv(0, 5, 6, ""), rv(1, 5, 7, ""), rv(2, 5, 7, ""), rv(2, math.MaxInt64, 0, codeOverflow))
	perLevel := method("perLevel", []*ir.Param{level}, block(
		vr("total", tInt, intLit(0)),
		tally("i", pLevel, &ir.MatchStmt{X: loot, Arms: []*ir.MatchArm{
			arm(block(accumulate("total", ref("i"))), 0), dflt(block(accumulate("total", intLit(1)))),
		}}),
		ret(ref("total")),
	), rv(0, 4, 6, ""), rv(1, 4, 4, ""), rv(2, 4, 4, ""), rv(0, 21, 0, codeRange))
	scan := method("scan", []*ir.Param{level}, block(
		vr("total", tInt, intLit(0)),
		tally("i", pLevel,
			ifThen(compare(ir.OpEq, ref("i"), intLit(7)), &ir.BreakStmt{}),
			&ir.MatchStmt{X: loot, Arms: []*ir.MatchArm{
				arm(block(ifThen(compare(ir.OpEq, ref("i"), intLit(2)), &ir.BreakStmt{}), accumulate("total", intLit(10))), 2),
				dflt(block(accumulate("total", intLit(1)))),
			}},
		),
		ret(ref("total")),
	), rv(2, 10, 20, ""), rv(0, 10, 7, ""), rv(1, 3, 3, ""), rv(2, 1, 10, ""))
	return []*ir.ExportFn{bonus, perLevel, scan}
}
