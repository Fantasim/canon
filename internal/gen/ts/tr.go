package tsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// node is the TypeScript expression of n as n holds its integers (holdsBig).
func (t *tr) node(n ir.PExpr) string {
	switch x := n.(type) {
	case *ir.Lit:
		return t.lit(x, t.fn.BigInt)
	case *ir.ParamRef:
		return t.paramInput(x.Index)
	case *ir.ReadRef:
		return t.input(x.Index)
	case *ir.LocalRef:
		return t.localName(x.Name)
	case *ir.Unary:
		return t.unary(x)
	case *ir.Binary:
		return t.binary(x)
	case *ir.Call:
		return t.call(x)
	case *ir.CallFn:
		return t.callFn(x)
	case *ir.If:
		return fmt.Sprintf(condFormat, t.operand(x.Cond), t.operand(x.Then), t.operand(x.Else))
	case *ir.Template:
		return t.template(x)
	case *ir.IsCase:
		return t.isCase(x)
	case *ir.Coalesce:
		return t.coalesce(x)
	case *ir.Convert:
		return t.convert(x)
	case *ir.Match:
		return t.matchExpr(x)
	}
	return t.structExpr(n)
}

// operand is expr, parenthesized when the node is a compound expression of native operators.
func (t *tr) operand(n ir.PExpr) string {
	switch c := n.(type) {
	case *ir.Convert:
		if !rounds(c) {
			return t.operand(c.X)
		}
	case *ir.Wrap:
		return t.operand(c.X)
	case *ir.Call: // before the text is built: it is written as its argument (CONFORMANCE.md §2.2), so as that operand, once
		if c.Fn == ir.BuiltinFloat && len(c.Args) > 0 && (!t.fn.BigInt || c.Args[0].Type().Kind == types.Float) {
			return t.operand(c.Args[0])
		}
	}
	text := t.expr(n)
	switch x := n.(type) {
	case *ir.Binary:
		if _, native := nativeOps[x.Op]; native {
			return lparen + text + rparen
		}
	case *ir.If, *ir.Coalesce, *ir.Template, *ir.IsCase, *ir.IsNone:
		return lparen + text + rparen
	case *ir.Unary:
		if x.Op == ir.OpNot {
			return lparen + text + rparen
		}
	}
	return text
}

// input is the name of the pure function's i-th parameter.
func (t *tr) input(i int) string {
	if i < 0 || i >= len(t.inputs) {
		t.g.failf(ErrMalformed, malformedExpr, i, t.g.at)
		return tsUndefined
	}
	return t.inputs[i].name
}

// lit is a literal of the pure types: a Duration its milliseconds, an enum member its wire, a ref its key; an integer or a Duration a bigint literal with big (`5n`, ADR-0027 §11.1).
func (t *tr) lit(x *ir.Lit, big bool) string {
	switch x.T.Kind {
	case types.Duration:
		return t.g.intLit(as[value.Dur](t.g, x.V).Ms, big)
	case types.Ref:
		return t.g.keyLit(x.T, as[value.Ref](t.g, x.V).Key, bigAt(x.T, false))
	default:
		return t.g.lit(x.T, x.V, big)
	}
}

func (t *tr) unary(x *ir.Unary) string {
	switch x.Op {
	case ir.OpNot:
		return notOp + t.operand(x.X)
	case ir.OpNeg:
		if x.T.Kind == types.Float {
			return t.floatNeg(x.X)
		}
		neg := canonNegName
		if t.fn.BigInt {
			neg = canonNegBigName
		}
		return fmt.Sprintf(callFormat, t.g.helper(neg), t.expr(x.X))
	default:
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
}

// presenceJoin is the presence test of the optional Bool v joined by op to its value, read only when present, where TypeScript has narrowed it: `v !== null && v`, `v === null || v`.
func (t *tr) presenceJoin(op ir.Op, v ir.PExpr) string {
	opt := t.operand(v)
	tested := opt + notNullOp
	if op == ir.OpOr {
		tested = fmt.Sprintf(isNullFormat, opt)
	}
	return tested + space + nativeOps[op] + space + opt
}

// floatNeg is `-x` for a Float; an operand that itself starts with a minus is parenthesized, never `--x` (a decrement, CODEGEN.md §8, CONFORMANCE.md §2.2).
func (t *tr) floatNeg(n ir.PExpr) string {
	text := t.operand(n)
	if strings.HasPrefix(text, minus) {
		return minus + lparen + text + rparen
	}
	return minus + text
}

// binary is a checked helper or a native comparison; `and`, `or` short-circuit natively (CONFORMANCE.md §3), the presence test of an optional Bool joined to its value as `x !== null && x` and `x === null || x` (CODEGEN.md §5.10; DECISIONS 653).
func (t *tr) binary(x *ir.Binary) string {
	if v, joined := ir.JoinedPresence(x); joined {
		return t.presenceJoin(x.Op, v)
	}
	if op, native := nativeOps[x.Op]; native {
		if ordered(x) {
			return t.orderedCompare(x, op)
		}
		if x.Op == ir.OpEq || x.Op == ir.OpNe {
			return t.widened(x.X, true, isLit(x.X) && isLit(x.Y)) + space + op + space + t.widened(x.Y, true, false)
		}
		return t.operand(x.X) + space + op + space + t.operand(x.Y)
	}
	xk, yk := x.X.Type().Kind, x.Y.Type().Kind
	if xk == types.Float || yk == types.Float {
		return t.floatOp(x)
	}
	name, durations := intOps[x.Op], canonDivDurationName
	if t.fn.BigInt {
		name, durations = intOpsBig[x.Op], canonDivDurationBigName
	}
	if x.Op == ir.OpDiv && xk == types.Duration && yk == types.Duration {
		name = durations
	}
	if name == "" {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	return fmt.Sprintf(call2Format, t.g.helper(name), t.expr(x.X), t.expr(x.Y))
}

// floatOp is a Float operation: one IEEE operation whose result must be finite (E4104).
func (t *tr) floatOp(x *ir.Binary) string {
	op, ok := floatOps[x.Op]
	if !ok {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	helper := canonFName
	if x.T.Bits == float32Bits {
		helper = canonFroundName // one binary32 operation: rounded once, E4104 when not finite (DECISIONS 534, CONFORMANCE.md §3)
	}
	return fmt.Sprintf(callFormat, t.g.helper(helper), t.operand(x.X)+space+op+space+t.operand(x.Y))
}

// ordered reports a comparison of two enum values, which TypeScript compares through their private index.
func ordered(x *ir.Binary) bool {
	switch x.Op {
	case ir.OpLt, ir.OpLe, ir.OpGt, ir.OpGe:
		return x.X.Type().Kind == types.Enum
	default:
		return false
	}
}

// orderedCompare is `<E>Index[a] < <E>Index[b]` (CONFORMANCE.md §3, comparisons).
func (t *tr) orderedCompare(x *ir.Binary, op string) string {
	index := t.g.indexConst(x.X.Type().Named)
	return fmt.Sprintf(indexOfFormat, index, t.expr(x.X)) + space + op + space + fmt.Sprintf(indexOfFormat, index, t.expr(x.Y))
}

// call is a built-in of the portable subset (CONFORMANCE.md §3).
func (t *tr) call(x *ir.Call) string {
	if len(x.Args) == 0 {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	if text, ok := t.bits32(x); ok {
		return text
	}
	if text, ok := t.bigCall(x); ok {
		return text
	}
	float := x.Args[0].Type().Kind == types.Float
	args := make([]string, len(x.Args))
	for i, a := range x.Args {
		args[i] = t.expr(a)
	}
	switch {
	case x.Fn == ir.BuiltinFloat:
		return args[0]
	case x.Fn == ir.BuiltinFloat32:
		return t.float32Of(x.Args[0], args[0])
	case (x.Fn == ir.BuiltinMin || x.Fn == ir.BuiltinMax) && float:
		return t.foldFloat(builtinFloat[x.Fn], args)
	case x.Fn == ir.BuiltinMin || x.Fn == ir.BuiltinMax:
		return mathCall(builtinInt[x.Fn], args)
	case x.Fn == ir.BuiltinAbs && float:
		return mathCall(mathAbs, args)
	case x.Fn == ir.BuiltinSqrt && x.Args[0].Type().Bits == float32Bits:
		return mathCall(mathFround, []string{fmt.Sprintf(callFormat, t.g.helper(builtinMath[x.Fn]), args[0])}) // the binary64 root rounded once to binary32 (STDLIB.md §2.2)
	}
	name := builtinInt[x.Fn]
	if float && builtinFloat[x.Fn] != "" {
		name = builtinFloat[x.Fn]
	}
	if m := builtinMath[x.Fn]; m != "" {
		name = m
	}
	if name == "" {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	return fmt.Sprintf(callFormat, t.g.helper(name), strings.Join(args, listSep))
}

// foldFloat nests a Float min or max left to right.
func (t *tr) foldFloat(name string, args []string) string {
	acc := args[0]
	for _, a := range args[1:] {
		acc = fmt.Sprintf(call2Format, t.g.helper(name), acc, a)
	}
	return acc
}

func mathCall(name string, args []string) string {
	return mathObject + dot + name + lparen + strings.Join(args, listSep) + rparen
}

// callFn calls a package fn: a translated one's pure function, or a lookup function (CONFORMANCE.md §2.2); each argument is converted to the callee's integers where it is written, before the next one: canonNum (E8303 unless safe) into a number fn from a @ts(bigint) one, BigInt into a @ts(bigint) fn from number code (CONFORMANCE.md §4; DECISIONS 587, 597).
func (t *tr) callFn(x *ir.CallFn) string {
	fn := x.Fn
	if fn == nil || !t.g.isPackageFn(fn) {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	args := make([]string, len(x.Args))
	for i, a := range x.Args {
		args[i] = t.exprAs(a, fn.BigInt)
	}
	return fmt.Sprintf(callFormat, fnName(fn), strings.Join(args, listSep))
}

// isPackageFn reports a package-level fn of this package.
func (g *gen) isPackageFn(fn *ir.ExportFn) bool { return slices.Contains(g.p.Fns, fn) }

// namesConst is the Names table of an enum, imported when another package's.
func (g *gen) namesConst(e ir.Type) string {
	name := typeName(e) + namesSuffix
	if pkg := ir.PkgOf(e); pkg != g.p.Name {
		return g.importValue(pkg, name)
	}
	return name
}

// isCase compares the kind the pure function receives with the case (CONFORMANCE.md §2.2).
func (t *tr) isCase(x *ir.IsCase) string {
	v, ok := t.g.unoptional(x.X.Type()).Named.(*ir.Variant)
	if !ok || x.Case < 0 || x.Case >= len(v.Cases) {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	return t.widened(x.X, true, false) + strictEq + quote(v.Cases[x.Case].Wire)
}

// widened is n written as its declared type T wherever TypeScript could give it a literal's or a narrowed type: `(x as T)` as an operand of `===` or `!==` (paren), `x as T` bare as a switch's subject. Every operand is widened but one TypeScript already types as T (keepsType) and a literal, which is widened only when lit is set: on a switch's subject, and on the left of a comparison whose right operand is a literal too. A literal then always meets a T, and nothing else is a literal or narrowed, so neither TS2367 nor TS2678 refuses a comparison Canon accepts (DECISIONS 520 (D-CTLMATCH), 521 (D-CTLVAR)).
func (t *tr) widened(n ir.PExpr, paren, lit bool) string {
	text := t.operand(n)
	if keepsType(n) || (isLit(n) && !lit) {
		return text
	}
	text += asKw + t.typeOf(n.Type())
	if paren {
		return lparen + text + rparen
	}
	return text
}

// keepsType reports an expression TypeScript types as its declared type, never as a literal's and never narrowed: a call (a package fn, a checked helper, a built-in but Float, which is written as its argument), a match's arrow function, a variant test (a `===`, so a boolean).
func keepsType(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.CallFn, *ir.Match, *ir.IsCase:
		return true
	case *ir.Convert:
		return rounds(x) || keepsType(x.X)
	case *ir.Call:
		return x.Fn != ir.BuiltinFloat
	case *ir.Unary:
		return x.Op == ir.OpNeg && x.T.Kind != types.Float
	case *ir.Binary:
		_, native := nativeOps[x.Op]
		return !native
	}
	return false
}

// isLit reports a literal.
func isLit(n ir.PExpr) bool {
	if c, ok := n.(*ir.Convert); ok && !rounds(c) {
		return isLit(c.X)
	}
	_, ok := n.(*ir.Lit)
	return ok
}
