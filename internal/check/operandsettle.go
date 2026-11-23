package check

import (
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// opPos is a float position of an operand: its path of element (`[]`) and value (`{}`) steps, and whether a leaf there is a `??`'s optional left side.
type opPos struct {
	path string
	opt  bool
}

// opLeaf is a leaf of an operand at a position.
type opLeaf struct {
	e   syntax.Expr
	pos opPos
}

// settleOperand gives operand e, checked against want, its type from its leaves' own widths: at each float position a literal takes
// the join of its non-literal float siblings, the other side's width when it has none (DECISIONS 534, 572).
func (c *checker) settleOperand(e syntax.Expr, want types.Type) types.Type {
	var leaves []opLeaf
	operandLeaves(e, want, opPos{}, &leaves)
	return c.settleAt(c.literalTargets(leaves), e, want, opPos{})
}

// operandLeaves collects the leaves of e by position, through lists, maps, branches and `??`.
func operandLeaves(e syntax.Expr, want types.Type, p opPos, out *[]opLeaf) {
	kids, ok := operandKids(e, want, p)
	if !ok {
		*out = append(*out, opLeaf{e: e, pos: p})
		return
	}
	for _, k := range kids {
		operandLeaves(k.e, k.want, k.pos, out)
	}
}

// opKid is a part of an operand node: its expression, the type it is checked against, its position.
type opKid struct {
	e    syntax.Expr
	want types.Type
	pos  opPos
}

// operandKids are the parts of a list, a map, a branching node; false for a leaf.
func operandKids(e syntax.Expr, want types.Type, p opPos) ([]opKid, bool) {
	switch x := inner(e).(type) {
	case *syntax.ListLit:
		if l, ok := unwrap(want).(*types.ListType); ok {
			return kidsAt(x.Elems, l.Elem, opPos{path: p.path + emptyArray}), true
		}
	case *syntax.BraceLit:
		if m, ok := unwrap(want).(*types.MapType); ok {
			return kidsAt(mapValues(x), m.Value, opPos{path: p.path + emptyObject}), true
		}
	}
	if !isBranching(inner(e)) {
		return nil, false
	}
	parts, opts := branchParts(inner(e))
	kids := make([]opKid, len(parts))
	for i, r := range parts {
		kids[i] = opKid{e: r, want: want, pos: opPos{path: p.path, opt: p.opt || opts[i]}}
	}
	return kids, true
}

// kidsAt are es, each checked against want at position p.
func kidsAt(es []syntax.Expr, want types.Type, p opPos) []opKid {
	kids := make([]opKid, len(es))
	for i, x := range es {
		kids[i] = opKid{e: x, want: want, pos: p}
	}
	return kids
}

// literalTargets are the joins of the non-literal float leaves at each position.
func (c *checker) literalTargets(leaves []opLeaf) map[string]types.Type {
	out := map[string]types.Type{}
	for _, l := range leaves {
		t := c.info.Types[inner(l.e)]
		if t == nil || isLiteralArith(l.e) || optBase(t).Kind() != types.Float {
			continue
		}
		out[l.pos.path] = c.joinArg(out[l.pos.path], floatWidth(optBase(t)))
	}
	return out
}

// settleAt is e's settled type at position p.
func (c *checker) settleAt(targets map[string]types.Type, e syntax.Expr, want types.Type, p opPos) types.Type {
	switch x := inner(e).(type) {
	case *syntax.ListLit:
		if l, ok := unwrap(want).(*types.ListType); ok {
			ts := c.settleAll(targets, x.Elems, l.Elem, opPos{path: p.path + emptyArray})
			return c.setType(e, listWith(l, c.joinParts(x.Elems, ts, nil, l.Elem)))
		}
	case *syntax.BraceLit:
		if m, ok := unwrap(want).(*types.MapType); ok {
			vals := mapValues(x)
			ts := c.settleAll(targets, vals, m.Value, opPos{path: p.path + emptyObject})
			return c.setType(e, mapWith(m, c.joinParts(vals, ts, nil, m.Value)))
		}
	case *syntax.IfExpr, *syntax.MatchExpr, *syntax.BinaryExpr:
		if isBranching(x) {
			return c.settleBranches(targets, e, want, p)
		}
	}
	return c.settleLeaf(targets[p.path], e, want)
}

// settleAll settles each of es at position p.
func (c *checker) settleAll(targets map[string]types.Type, es []syntax.Expr, want types.Type, p opPos) []types.Type {
	ts := make([]types.Type, len(es))
	for i, x := range es {
		ts[i] = c.settleAt(targets, x, want, p)
	}
	return ts
}

// settleBranches settles an if, a match or a `??`: its type is its results' join, the left side of `??` present.
func (c *checker) settleBranches(targets map[string]types.Type, e syntax.Expr, want types.Type, p opPos) types.Type {
	parts, opts := branchParts(inner(e))
	ts := make([]types.Type, len(parts))
	wants := make([]types.Type, len(parts))
	for i, x := range parts {
		wants[i] = want
		if opts[i] {
			wants[i] = optionalOf(want)
		}
		ts[i] = c.settleAt(targets, x, wants[i], opPos{path: p.path, opt: p.opt || opts[i]})
	}
	j := c.joinParts(parts, ts, wants, want)
	t := orError(c.info.Types[inner(e)])
	if j == want {
		return t
	}
	return c.setType(e, rewidth(t, j))
}

// joinParts is the join of parts' own widths against base, each part narrower than it widened to it; base itself when they agree.
func (c *checker) joinParts(parts []syntax.Expr, ts, wants []types.Type, base types.Type) types.Type {
	own := make([]types.Type, len(ts))
	var j types.Type
	for i, t := range ts {
		if t != nil && t.Kind() != types.Error {
			own[i] = rewidth(base, t)
			j = c.joinArg(j, own[i])
		}
	}
	if j == nil {
		return base
	}
	for i, x := range parts {
		if own[i] != nil && !widthsAgree(own[i], j) {
			c.widenPart(x, ts[i], partWant(wants, i, base), j)
		}
	}
	if widthsAgree(j, base) {
		return base
	}
	return j
}

// partWant is the type part i was checked against.
func partWant(wants []types.Type, i int, base types.Type) types.Type {
	if wants == nil {
		return base
	}
	return wants[i]
}

// widenPart records the exact widening of part x, typed t against want, to the join j.
func (c *checker) widenPart(x syntax.Expr, t, want, j types.Type) {
	if conv, ok := c.convert(t, rewidth(want, j)); ok && conv != nil {
		c.info.Conv[inner(x)] = conv
	}
}

// settleLeaf is a leaf's type: a numeric literal, or arithmetic of literals, takes its position's non-literal join when there is one.
func (c *checker) settleLeaf(target types.Type, e syntax.Expr, want types.Type) types.Type {
	if isLiteralArith(e) {
		return c.settleLiteral(e, want, target)
	}
	return orError(c.info.Types[inner(e)])
}

// convTo is the type e's conversion gives it, t when it has none.
func (c *checker) convTo(e syntax.Expr, t types.Type) types.Type {
	if conv := c.info.Conv[inner(e)]; conv != nil {
		return conv.To
	}
	return t
}

// setConv records the conversion of e from s to want, none when there is none.
func (c *checker) setConv(e syntax.Expr, s, want types.Type) {
	if conv, _ := c.convert(s, want); conv != nil {
		c.info.Conv[e] = conv
		return
	}
	delete(c.info.Conv, e)
}

// setType records t for e and its parentheses, and returns it.
func (c *checker) setType(e syntax.Expr, t types.Type) types.Type {
	for x := e; ; x = x.(*syntax.ParenExpr).X {
		c.info.Types[x] = t
		if _, isParen := x.(*syntax.ParenExpr); !isParen {
			return t
		}
	}
}

// branchParts are the results of an if or a match, or a `??`'s two sides, the left one optional.
func branchParts(e syntax.Expr) ([]syntax.Expr, []bool) {
	var parts []syntax.Expr
	switch x := e.(type) {
	case *syntax.IfExpr:
		parts = append(parts, x.Then.X)
		if x.Else != nil {
			parts = append(parts, x.Else.X)
		} else if x.ElseIf != nil {
			parts = append(parts, x.ElseIf)
		}
	case *syntax.MatchExpr:
		for _, a := range x.Arms {
			parts = append(parts, a.Body)
		}
	case *syntax.BinaryExpr:
		return []syntax.Expr{x.X, x.Y}, []bool{true, false}
	}
	return parts, make([]bool, len(parts))
}

// mapValues are the values of a map literal's items.
func mapValues(b *syntax.BraceLit) []syntax.Expr {
	var out []syntax.Expr
	for _, it := range b.Items {
		switch m := it.(type) {
		case *syntax.MapItem:
			out = append(out, m.Value)
		case *syntax.FieldItem:
			out = append(out, m.Value)
		}
	}
	return out
}

// isLiteralArith reports a numeric literal, or arithmetic and negations of literals only, which take their context's type.
func isLiteralArith(e syntax.Expr) bool {
	switch x := inner(e).(type) {
	case *syntax.IntLit, *syntax.FloatLit:
		return true
	case *syntax.UnaryExpr:
		return x.Op == syntax.TokMinus && isLiteralArith(x.X)
	case *syntax.BinaryExpr:
		return allArith[x.Op] && isLiteralArith(x.X) && isLiteralArith(x.Y)
	}
	return false
}

// listWith is l with element type elem.
func listWith(l *types.ListType, elem types.Type) types.Type {
	if elem == l.Elem {
		return l
	}
	return &types.ListType{Elem: elem}
}

// mapWith is m with value type v.
func mapWith(m *types.MapType, v types.Type) types.Type {
	if v == m.Value {
		return m
	}
	return &types.MapType{Key: m.Key, Value: v}
}
