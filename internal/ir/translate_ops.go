package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// unarySpec is a unary operator of the portable subset and the kinds of its operand.
type unarySpec struct {
	op    Op
	kinds map[types.Kind]bool
}

// present reports that every node is there: a missing one was refused or broken, already noted.
func present(ns ...PExpr) bool {
	for _, n := range ns {
		if n == nil {
			return false
		}
	}
	return true
}

// unary is `-x` on a number or duration, `not x` on a Bool (CONFORMANCE.md §2.2).
func (t *translator) unary(e syntax.Expr) PExpr {
	x := e.(*syntax.UnaryExpr)
	spec, ok := unaryOps[x.Op]
	if !ok || !spec.kinds[t.kind(x.X)] {
		t.refuseScan(x, x.X)
		return nil
	}
	operand := t.expr(x.X)
	if !present(operand) {
		return nil
	}
	return &Unary{T: t.computed(t.typ(x)), Op: spec.op, X: operand}
}

// binary is arithmetic, a comparison, `and`, `or`, `??` on the kinds CONFORMANCE.md §2.2 allows, or `k in m` on a map read by key (keyIn, DECISIONS 531 (D-KEYREAD)); any other refuses the whole expression.
func (t *translator) binary(e syntax.Expr) PExpr {
	x := e.(*syntax.BinaryExpr)
	t.markCompared(x)
	if x.Op == syntax.TokCoalesce {
		return t.coalesce(x)
	}
	if n, isKey := t.keyIn(x); isKey {
		return n
	}
	if n, isNone := t.noneCompare(x); isNone {
		return n
	}
	op, ok := binaryOps[x.Op]
	if !ok || !t.operandsFit(op, x.X, x.Y) {
		t.refuseScanAs(x, t.operandsRefusal(x.X, x.Y), x.X, x.Y)
		return nil
	}
	a, b := t.expr(x.X), t.expr(x.Y)
	if !present(a, b) {
		return nil
	}
	ty := t.typ(x)
	if arithmetic(op) {
		ty = t.computed(ty)
	}
	a, b = t.widened(a, b)
	return t.selfEvident(&Binary{T: ty, Op: op, X: a, Y: b})
}

// operandsFit reports operands op accepts: numbers and durations for arithmetic, Bools for `and`
// and `or`, scalars for `==` and `!=`, numbers, durations and ordered enums for an ordering.
func (t *translator) operandsFit(op Op, x, y syntax.Expr) bool {
	kx, ky := t.kind(x), t.kind(y)
	switch {
	case arithmetic(op):
		return numericKinds[kx] && numericKinds[ky]
	case logical(op):
		return kx == types.Bool && ky == types.Bool
	case op == OpEq || op == OpNe:
		return scalarKinds[kx] && scalarKinds[ky]
	case numericKinds[kx] && numericKinds[ky]:
		return true
	}
	return kx == types.Enum && ky == types.Enum && t.ordered(x) && t.ordered(y)
}

// operandsRefusal is the E9001 variant an operator's refusal takes: `list` on a list (`xs + ys`, `x in xs`), `record` on a record, variant or ref value compared (DECISIONS 524 (D-STRUCTPARAM), 526 (D-LISTPARAM)), else `construct`.
func (t *translator) operandsRefusal(x, y syntax.Expr) func(span, construct source.Span, fn string) *diag.Builder {
	switch {
	case t.listOperand(x, y):
		return diag.E9001.AtList
	case t.valueOperand(x) || t.valueOperand(y):
		return diag.E9001.AtRecord
	}
	return diag.E9001.AtConstruct
}

// valueOperand reports an operand that is a record, variant or ref value, read only through its fields.
func (t *translator) valueOperand(e syntax.Expr) bool {
	ty := t.s.info.Types[syntax.Unparen(e)]
	if ty == nil {
		return false
	}
	inner, _ := unwrapOptional(ty)
	return recordValueKinds[inner.Base().Kind()]
}

// arithmetic reports `+ - * / %`, the operators before OpNeg.
func arithmetic(op Op) bool { return op < OpNeg }

// ordered reports an expression of an `ordered` enum type.
func (t *translator) ordered(e syntax.Expr) bool {
	ty := t.checked(e)
	if ty == nil {
		return false
	}
	en, ok := ty.Base().(*types.EnumType)
	return ok && en.Ordered
}

// isExpr is `x is c` on a variant-typed path of self: the pure function receives its case kind (CONFORMANCE.md §2.2).
func (t *translator) isExpr(e syntax.Expr) PExpr {
	x := e.(*syntax.IsExpr)
	c := t.caseOf(x)
	if c == nil {
		t.refuseScan(x, x.X)
		return nil
	}
	read, isRead := t.rootRead(syntax.Unparen(x.X), ctxIs)
	if !isRead {
		t.refuseScan(x, x.X)
		return nil
	}
	if !present(read) {
		return nil
	}
	return &IsCase{T: t.s.ref(types.BoolType), X: read, Case: c.Index}
}

// caseOf is the variant case an `is` names, nil for anything else.
func (t *translator) caseOf(x *syntax.IsExpr) *types.CaseType {
	if x.Target == nil || len(x.Target.Parts) == 0 {
		return nil
	}
	o := t.s.info.NameUses[x.Target.Parts[len(x.Target.Parts)-1]]
	if o == nil || o.Kind() != check.ObjCase || o.Type() == nil {
		return nil
	}
	c, _ := o.Type().Base().(*types.CaseType)
	return c
}

// stringLit is a constant string, or a template of Strings, integers, enums, Bools, table refs, Floats of either width and Durations, each with its format spec (CONFORMANCE.md §2.2; DECISIONS 539 (D-FPTEXT), 646 (D-TPLBOOLREF)).
func (t *translator) stringLit(e syntax.Expr) PExpr {
	x := e.(*syntax.StringLit)
	if !hasInterp(x) {
		return t.literal(x)
	}
	out := &Template{T: t.typ(x)}
	text, ok := "", true
	for _, p := range x.Parts {
		if p.Interp == nil {
			text += p.Text
			continue
		}
		n := t.interpolated(p.Interp)
		ok = ok && n != nil
		out.Parts = append(out.Parts, TemplatePart{Text: text, X: n, Spec: formatSpec(p.Interp.Spec)})
		text = ""
	}
	if text != "" {
		out.Parts = append(out.Parts, TemplatePart{Text: text})
	}
	if !ok {
		return nil
	}
	return out
}

func hasInterp(x *syntax.StringLit) bool {
	for _, p := range x.Parts {
		if p.Interp != nil {
			return true
		}
	}
	return false
}

// interpolated is one `{x}` of a template: a value of a template kind, a ref only into a public table; any other E9001 (CONFORMANCE.md §2.2).
func (t *translator) interpolated(in *syntax.Interp) PExpr {
	ty := t.checked(in.X)
	switch {
	case ty == nil:
		return nil
	case !templateKinds[ty.Base().Kind()], ty.Base().Kind() == types.Ref && !t.tableKeyed(in.X):
		t.refuse(in.X)
		return nil
	}
	return t.expr(in.X)
}

// tableKeyed reports a ref into a public table, which a template writes by its key, a coded table's included; a ref into a keyed list, a `local let` table, a table a let path reaches, a load.defines table or a sibling table field (CollField) has no id type to write and is not (DECISIONS 646 (D-TPLBOOLREF)).
func (t *translator) tableKeyed(e syntax.Expr) bool {
	return IsTableRef(t.typ(e).Ref)
}

// formatSpec is an interpolation's spec as written, nil without one (STDLIB.md §9.5); the checker admits one only on an integer or a float.
func formatSpec(s *syntax.FormatSpec) *FormatSpec {
	if s == nil {
		return nil
	}
	return &FormatSpec{
		Plus: s.Plus, Comma: s.Comma, Zero: s.Zero, Hex: s.Hex != 0, Upper: s.Hex == syntax.HexUpper,
		Width: s.Width, Decimals: s.Decimals,
	}
}
