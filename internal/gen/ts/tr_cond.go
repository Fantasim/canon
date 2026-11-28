package tsgen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// cond is the TypeScript condition of an `if`. tsc's binder reads a `true` or `false` keyword reaching a condition through `!`, `&&`, `||` and parentheses as constant flow, so `if (true) { return … }` makes the code after the `if` unreachable and types its names `never`, where Canon reaches it (DECISIONS 320; CODEGEN.md §6). Such a condition is cast to `boolean`, which the binder does not look through; any other condition is written as is.
func (t *tr) cond(c ir.PExpr) string {
	text := t.expr(c)
	if !holdsBoolLit(c) {
		return text
	}
	if _, ok := c.(*ir.Lit); ok {
		return text + asKw + tsBoolean
	}
	return lparen + text + rparen + asKw + tsBoolean
}

// holdsBoolLit reports whether a Bool literal sits in the skeleton of logical operators n is built from.
func holdsBoolLit(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.Lit:
		return x.T.Kind == types.Bool
	case *ir.Unary:
		return x.Op == ir.OpNot && holdsBoolLit(x.X)
	case *ir.Binary:
		return (x.Op == ir.OpAnd || x.Op == ir.OpOr) && (holdsBoolLit(x.X) || holdsBoolLit(x.Y))
	}
	return false
}
