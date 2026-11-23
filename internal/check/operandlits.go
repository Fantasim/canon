package check

import (
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// litCheck is a numeric literal's static check deferred to its operand's settling: the env it was checked in, and the type it was checked against.
type litCheck struct {
	env  *env
	want types.Type
}

// beginOperand opens an operand whose numeric literals' static checks wait for their settled width (TYPES.md §5.3).
func (c *checker) beginOperand() {
	c.litChecks = append(c.litChecks, map[syntax.Expr]litCheck{})
}

// endOperand runs the checks its settling left, keys and literals off a float position, at the type they were checked against, and closes it.
func (c *checker) endOperand() {
	top := len(c.litChecks) - 1
	pending := c.litChecks[top]
	es := slices.Collect(maps.Keys(pending))
	slices.SortFunc(es, func(a, b syntax.Expr) int { return int(pending[a].env.span(a).Start - pending[b].env.span(b).Start) })
	for _, e := range es {
		c.checkLiteral(pending[e].env, e, pending[e].want)
	}
	c.litChecks = c.litChecks[:top]
}

// deferLiteral keeps a numeric literal's static check, in an operand, for its settled width; false when it runs now.
func (c *checker) deferLiteral(env *env, e syntax.Expr, want types.Type) bool {
	if env.mode&modeOperand == 0 || len(c.litChecks) == 0 || !isNumValue(e) {
		return false
	}
	c.litChecks[len(c.litChecks)-1][e] = litCheck{env: env, want: want}
	return true
}

// isNumValue reports a numeric literal token or its negation, parenthesized or not.
func isNumValue(e syntax.Expr) bool {
	switch valueOf(e).(type) {
	case *syntax.IntLit, *syntax.FloatLit:
		return true
	}
	return false
}

// settleLiteral is the one place a literal leaf is retyped: at target's width, its checks run once at that width (TYPES.md §5.3).
func (c *checker) settleLiteral(e syntax.Expr, want, target types.Type) types.Type {
	t := c.info.Types[inner(e)]
	if target != nil && t != nil {
		w := floatWidth(target)
		c.retypeLiteral(e, w)
		t = c.literalTop(e, t, want, w)
	}
	c.settleChecks(e, target)
	if isIntLiteral(e) {
		return orError(c.convTo(e, t))
	}
	return orError(t)
}

// literalTop records the conversion of a retyped leaf to want: an integer literal's to want at w, a float's from w; it returns the leaf's type.
func (c *checker) literalTop(e syntax.Expr, t, want types.Type, w types.Type) types.Type {
	at := rewidth(want, w)
	if isIntLiteral(e) {
		c.info.Conv[inner(e)] = intToFloat(t, at)
		return t
	}
	c.setConv(inner(e), w, at)
	return w
}

// retypeLiteral types a literal or arithmetic of literals at w: its float nodes, and its integer literals' conversions.
func (c *checker) retypeLiteral(e syntax.Expr, w types.Type) {
	switch x := e.(type) {
	case *syntax.IntLit:
		if conv := c.info.Conv[x]; conv != nil && conv.Kind == ConvIntLitToFloat {
			c.info.Conv[x] = intToFloat(c.info.Types[x], w)
		}
		return
	case *syntax.ParenExpr:
		c.retypeLiteral(x.X, w)
	case *syntax.UnaryExpr:
		c.retypeLiteral(x.X, w)
	case *syntax.BinaryExpr:
		c.retypeLiteral(x.X, w)
		c.retypeLiteral(x.Y, w)
	}
	if t := c.info.Types[e]; t != nil && t.Base().Kind() == types.Float {
		c.info.Types[e] = w
	}
}

// settleChecks runs the deferred static checks of the literals of e, at target's width when there is one.
func (c *checker) settleChecks(e syntax.Expr, target types.Type) {
	if len(c.litChecks) == 0 {
		return
	}
	pending := c.litChecks[len(c.litChecks)-1]
	syntax.Inspect(e, func(n syntax.Node) bool {
		x, isExpr := n.(syntax.Expr)
		if lc, ok := pending[x]; isExpr && ok {
			delete(pending, x)
			c.checkLiteral(lc.env, x, atWidth(lc.want, target))
		}
		return true
	})
}

// atWidth is want with its float at target's width, its refinements kept, so a literal's range is judged at the width it is stored at.
func atWidth(want, target types.Type) types.Type {
	if target == nil {
		return want
	}
	switch x := want.(type) {
	case *types.Alias:
		return atWidth(x.Def, target)
	case *types.OptionalType:
		return &types.OptionalType{Elem: atWidth(x.Elem, target)}
	case *types.Refined:
		r := *x
		r.Of = atWidth(x.Of, target)
		return &r
	case types.Basic:
		if x.K == types.Float {
			return floatWidth(target)
		}
	}
	return want
}

// operandNode checks operand e against want in env; a collection literal, in the operand mode, is settled once checked (DECISIONS 534).
func (c *checker) operandNode(in *env, e syntax.Expr, want types.Type) types.Type {
	if in.mode&modeOperand == 0 {
		return orError(c.exprNode(in, e, want))
	}
	c.beginOperand()
	defer c.endOperand()
	t := orError(c.exprNode(in, e, want))
	if t.Kind() == types.Error || !settles(e, want) {
		return t
	}
	return c.settleOperand(e, want)
}

// settles reports an operand the settling pass types: a list literal against a list, a brace literal against a map, a branching node.
func settles(e syntax.Expr, want types.Type) bool {
	switch inner(e).(type) {
	case *syntax.ListLit:
		_, ok := unwrap(want).(*types.ListType)
		return ok
	case *syntax.BraceLit:
		_, ok := unwrap(want).(*types.MapType)
		return ok
	}
	return isBranching(inner(e))
}

// orError is t, the error type for none.
func orError(t types.Type) types.Type {
	if t == nil {
		return types.ErrorType
	}
	return t
}
