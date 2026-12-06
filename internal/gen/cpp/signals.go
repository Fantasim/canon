package cppgen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// signals reports an expression whose evaluation can signal an evaluation error (CONFORMANCE.md §3).
func signals(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.Unary:
		return x.Op == ir.OpNeg && x.T.Kind != types.Float || signals(x.X)
	case *ir.Binary:
		return arithmetic(x.Op) || anySignals(x.X, x.Y)
	case *ir.Call:
		return callSignals(x) || anySignals(x.Args...)
	case *ir.CallFn:
		return true
	case *ir.If:
		return anySignals(x.Cond, x.Then, x.Else)
	case *ir.Template:
		return templateSignals(x)
	case *ir.IsCase:
		return signals(x.X)
	case *ir.Let:
		return anySignals(x.Value, x.Body)
	case *ir.Coalesce:
		return anySignals(x.X, x.Y)
	case *ir.Convert:
		return f32(x.T) || signals(x.X) // rounding to Float32 signals E3202 (DECISIONS 534)
	case *ir.Match:
		return true // its default signals E8304 (CONFORMANCE.md §2.3)
	default:
		return structuredSignals(n)
	}
}

// structuredSignals reports an optional, list or record node that can signal: an index (E4002), a record literal (its fields' checks), or one over an operand that can.
func structuredSignals(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.Index, *ir.RecordLit:
		return true
	case *ir.Wrap:
		return signals(x.X)
	case *ir.Unwrap:
		return signals(x.X)
	case *ir.IsNone:
		return signals(x.X)
	case *ir.Len:
		return signals(x.X)
	case *ir.KeyRead:
		return x.Form == ir.KeyIndex || signals(x.Key) // E4002 (DECISIONS 531)
	default:
		return false
	}
}

// callsPackageFn reports a translated body calling a package-level fn: it then needs prototypes.
func (g *gen) callsPackageFn() bool {
	return slices.ContainsFunc(g.bodies(), func(n ir.PExpr) bool { return anyNode(n, g.isPackageCall) })
}

// called reports a translated body calling fn.
func (g *gen) called(fn *ir.ExportFn) bool {
	calls := func(n ir.PExpr) bool {
		c, ok := n.(*ir.CallFn)
		return ok && c.Fn == fn
	}
	return slices.ContainsFunc(g.bodies(), func(n ir.PExpr) bool { return anyNode(n, calls) })
}

// bodies are the translated bodies this emit writes, the package fns' then the methods'.
func (g *gen) bodies() []ir.PExpr {
	out := make([]ir.PExpr, 0, len(g.pkgFns)+len(g.methods))
	for _, fn := range g.pkgFns {
		out = append(out, fn.Body)
	}
	for _, m := range g.methods {
		out = append(out, m.fn.Body)
	}
	return out
}

func (g *gen) isPackageCall(n ir.PExpr) bool {
	c, ok := n.(*ir.CallFn)
	return ok && (slices.Contains(g.pkgFns, c.Fn) || g.baked() && slices.Contains(g.p.Fns, c.Fn))
}

// anyNode reports a node of the tree n, its statements' expressions and blocks included, for which pred holds.
func anyNode(n ir.PExpr, pred func(ir.PExpr) bool) bool {
	found := false
	ir.Inspect(n, func(x ir.PExpr) bool {
		found = found || pred(x)
		return !found
	})
	return found
}

func anySignals(xs ...ir.PExpr) bool {
	for _, x := range xs {
		if signals(x) {
			return true
		}
	}
	return false
}

func templateSignals(x *ir.Template) bool {
	for _, p := range x.Parts {
		if p.X != nil && signals(p.X) {
			return true
		}
	}
	return false
}

// callSignals reports a built-in that can fail by itself: Int(f), floor, ceil, round, clamp, an integer abs, Float32 of a Float, sqrt, pow (E4104), shiftLeft, shiftRight (E4109).
func callSignals(c *ir.Call) bool {
	switch c.Fn {
	case ir.BuiltinInt, ir.BuiltinFloor, ir.BuiltinCeil, ir.BuiltinRound, ir.BuiltinClamp,
		ir.BuiltinSqrt, ir.BuiltinPow, ir.BuiltinShiftLeft, ir.BuiltinShiftRight:
		return true
	case ir.BuiltinFloat32:
		return len(c.Args) == 1 && c.Args[0].Type().Kind == types.Float
	case ir.BuiltinAbs:
		return c.T.Kind != types.Float
	default:
		return false
	}
}

func arithmetic(op ir.Op) bool { return op <= ir.OpMod }

// unparen drops the parentheses that wrap a whole expression, string literals skipped.
func unparen(s string) string {
	if len(s) < minParens || s[0] != '(' || s[len(s)-1] != ')' {
		return s
	}
	depth, inString := 0, false
	for i := 0; i < len(s)-1; i++ {
		switch c := s[i]; {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		if depth == 0 && !inString {
			return s
		}
	}
	return s[1 : len(s)-1]
}
