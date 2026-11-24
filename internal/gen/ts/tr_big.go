package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// intOpsBig are a @ts(bigint) fn's checked helpers of Int and Duration arithmetic: exact, E4101 outside the Int range (CONFORMANCE.md §3, §4; ADR-0027 §9.5).
var intOpsBig = map[ir.Op]string{
	ir.OpAdd: canonAddBigName, ir.OpSub: "canonSubBig", ir.OpMul: "canonMulBig", ir.OpDiv: "canonDivBig", ir.OpMod: "canonModBig",
}

// builtinBig are a @ts(bigint) fn's helpers of the built-ins over integers and Durations, and of those that make an Int of a Float; pow takes its exponent as a bigint (ADR-0027 §9.5, §11.1).
var builtinBig = map[ir.Builtin]string{
	ir.BuiltinMin: "canonMinBig", ir.BuiltinMax: "canonMaxBig", ir.BuiltinAbs: "canonAbsBig", ir.BuiltinClamp: "canonClampBig",
	ir.BuiltinFloor: "canonFloorBig", ir.BuiltinCeil: "canonCeilBig", ir.BuiltinRound: "canonRoundBig", ir.BuiltinInt: "canonToIntBig",
	ir.BuiltinPow: "canonPowBig", ir.BuiltinShiftLeft: "canonShiftLeftBig", ir.BuiltinShiftRight: "canonShiftRightBig",
}

// typeOf is the TypeScript type of a value of t in this fn: its integers and Durations bigints in a @ts(bigint) fn (CODEGEN.md §5.10).
func (t *tr) typeOf(typ ir.TypeRef) string { return t.g.pureTypeAs(typ, t.fn.BigInt) }

// expr is the TypeScript expression of n as this fn holds it: in a @ts(bigint) fn, its integers and Durations bigints.
func (t *tr) expr(n ir.PExpr) string { return t.exprAs(n, t.fn.BigInt) }

// exprAs is n with its integers and Durations held as bigints (big) or as numbers: a literal is written so, a value held the other way is converted where it crosses (cross; CONFORMANCE.md §4; DECISIONS 540 (D-TSBIGFN), 597).
func (t *tr) exprAs(n ir.PExpr, big bool) string {
	switch x := n.(type) {
	case *ir.Lit:
		return t.lit(x, big)
	case *ir.NoneLit:
		return tsNull
	case *ir.Wrap:
		return t.exprAs(x.X, big)
	}
	text := t.node(n)
	if !intish(n.Type()) || t.holdsBig(n) == big {
		return text
	}
	return t.g.cross(text, n.Type(), big)
}

// holdsBig reports a node whose integers and Durations node writes as bigints: in a @ts(bigint) fn every node but a read of a number field or method, a local of a number list's loop, a number fn's result, a key read of a number field, an element of a number list; elsewhere only a @ts(bigint) fn's result.
func (t *tr) holdsBig(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.ReadRef:
		return x.Index >= 0 && x.Index < len(t.inputs) && t.inputs[x.Index].big
	case *ir.LocalRef:
		b, ok := t.lookup(x.Name)
		return t.fn.BigInt && (!ok || !b.number)
	case *ir.CallFn:
		return x.Fn != nil && x.Fn.BigInt
	case *ir.KeyRead:
		return keyResultBig(x)
	case *ir.Index:
		return t.holdsBig(x.X)
	}
	return t.fn.BigInt
}

// keyText is a key read's key as its helper takes it: a bigint for a keyed list keyed by a @ts(bigint) field, else `Number(k)` from a @ts(bigint) fn, never checked: an unsafe key matches no safe one (CONFORMANCE.md §4; DECISIONS 595, 597).
func (t *tr) keyText(x *ir.KeyRead) string {
	if big := t.g.keyBig(x); big || !t.fn.BigInt || !intish(x.Key.Type()) {
		return t.exprAs(x.Key, big)
	}
	return fmt.Sprintf(toNumberFormat, t.expr(x.Key))
}

// indexText is a list index as canonAt takes it: a number, `Number(i)` in a @ts(bigint) fn, so an index past the safe range is E4002 as any other outside the list.
func (t *tr) indexText(i ir.PExpr) string {
	if t.fn.BigInt {
		return fmt.Sprintf(toNumberFormat, t.expr(i))
	}
	return t.expr(i)
}

// bigCall is a built-in in a @ts(bigint) fn whose integers are bigints: the …Big helpers, JavaScript's exact `&`, `|`, `^`, `~` on bigints, `Number(i)` for Float(i) (nearest, ties to even), canonF32OfBig for Float32(i) (rounded once, CONFORMANCE.md §3); false for a built-in written as in number code (sqrt, and the Float overloads) (ADR-0027 §11.1).
func (t *tr) bigCall(x *ir.Call) (string, bool) {
	if !t.fn.BigInt {
		return "", false
	}
	intArg := x.Args[0].Type().Kind != types.Float
	switch {
	case x.Fn == ir.BuiltinFloat && intArg:
		return fmt.Sprintf(toNumberFormat, t.expr(x.Args[0])), true
	case x.Fn == ir.BuiltinFloat32 && intArg:
		return fmt.Sprintf(callFormat, t.g.helper(canonF32OfBigName), t.expr(x.Args[0])), true
	case bitOperators[x.Fn] != "" && builtinBig[x.Fn] == "":
		return t.bitForm(x, bitOperators[x.Fn]), true // exact on bigints holding Int values (ADR-0027 §11.1)
	case !intArg && (builtinFloat[x.Fn] != "" || x.Fn == ir.BuiltinAbs):
		return "", false
	}
	name := builtinBig[x.Fn]
	if name == "" {
		return "", false
	}
	args := make([]string, len(x.Args))
	for i, a := range x.Args {
		args[i] = t.expr(a)
	}
	return fmt.Sprintf(callFormat, t.g.helper(name), strings.Join(args, listSep)), true
}
