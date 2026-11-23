package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// markCompared exempts the unsafe literal of a comparison whose other operand is no such literal: a TypeScript value is always safe, so the rounded literal keeps the answer; two such literals compared stay refused (CONFORMANCE.md §4; DECISIONS 541 (D-TSLIT)).
func (t *translator) markCompared(x *syntax.BinaryExpr) {
	if op, ok := binaryOps[x.Op]; !ok || !comparison(op) {
		return
	}
	a, b := syntax.Unparen(x.X), syntax.Unparen(x.Y)
	switch ua, ub := unsafeLiteral(a), unsafeLiteral(b); {
	case ua && !ub:
		t.exemptLiteral(a)
	case ub && !ua:
		t.exemptLiteral(b)
	}
}

// tsWritten reports a ts emit of u whose mode is not refused.
func tsWritten(u *unit) bool {
	return slices.ContainsFunc(u.emits, func(es *emitSite) bool { return es.e.Target == TargetTS && !modeRefused(es.e) })
}

// comparison reports `==`, `!=`, `<`, `<=`, `>` and `>=`, whose operand a rounded literal leaves exact.
func comparison(op Op) bool {
	return op == OpEq || op == OpNe || op == OpLt || op == OpLe || op == OpGt || op == OpGe
}

// exemptLiteral keeps the literal e from E8101 `literal`.
func (t *translator) exemptLiteral(e syntax.Expr) {
	if t.safeLits == nil {
		t.safeLits = map[syntax.Expr]bool{}
	}
	t.safeLits[e] = true
}

// unsafeLiteral reports an integer literal outside ±(2^53 − 1), negated or not (the parser folds the sign).
func unsafeLiteral(e syntax.Expr) bool {
	l, ok := e.(*syntax.IntLit)
	return ok && l.Value != nil && (!l.Value.IsInt64() || outsideSafe(l.Value.Int64()))
}

// outsideSafe reports an integer TypeScript's number cannot hold exactly.
func outsideSafe(n int64) bool { return n > maxSafeInt || n < -maxSafeInt }

// tsLiteral is E8101 `literal` at an Int literal v of the body outside ±(2^53 − 1), in a package with a ts emit whose mode is not refused (one finding per cause, DECISIONS 213), unless the fn has @ts(bigint) or a comparison exempts it (markCompared); a literal adopting a float is no Int (CONFORMANCE.md §4; DECISIONS 541 (D-TSLIT)).
func (t *translator) tsLiteral(e syntax.Expr, v value.Value) {
	n, isInt := v.(*value.Int)
	if !isInt || !outsideSafe(n.V) || t.site.fn.BigInt || t.safeLits[e] || t.kind(e) != types.Int || !tsWritten(t.u) {
		return
	}
	t.u.report(diag.E8101.AtLiteral(t.file.Span(e), n, t.site.label))
}
