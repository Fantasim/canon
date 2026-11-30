package ir

// chain is a flat chain of one operator being folded: its operands so far, no fold applying among them, and the
// positions of those that are not fault-free, in order.
type chain struct {
	t    *translator
	op   Op
	ty   TypeRef
	ops  []PExpr
	hard []int
}

// foldChain is n's chain read flat and folded, n's left one already folded, in O(N²) checks; n when nothing folds (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func (t *translator) foldChain(n *Binary) PExpr {
	c := &chain{t: t, op: n.Op, ty: n.T}
	for _, o := range chainOf(n.X, n.Op, nil) {
		c.push(o)
	}
	folded := false
	for _, o := range chainOf(n.Y, n.Op, nil) {
		folded = c.add(o) || folded
	}
	if !folded {
		return n
	}
	out := c.ops[0]
	for _, o := range c.ops[1:] {
		out = &Binary{T: n.T, Op: n.Op, X: out, Y: o}
	}
	return out
}

// chainOf appends the operands of n's chain of op to out, in evaluation order.
func chainOf(n PExpr, op Op, out []PExpr) []PExpr {
	b, isChain := n.(*Binary)
	if !isChain || b.Op != op {
		return append(out, n)
	}
	return chainOf(b.Y, op, chainOf(b.X, op, out))
}

// push appends o unfolded.
func (c *chain) push(o PExpr) {
	if !c.t.faultFree(o) {
		c.hard = append(c.hard, len(c.ops))
	}
	c.ops = append(c.ops, o)
}

// cut keeps the first n operands.
func (c *chain) cut(n int) {
	c.ops = c.ops[:n]
	for len(c.hard) > 0 && c.hard[len(c.hard)-1] >= n {
		c.hard = c.hard[:len(c.hard)-1]
	}
}

// faultFreeBefore reports every operand before position n fault-free.
func (c *chain) faultFreeBefore(n int) bool { return len(c.hard) == 0 || c.hard[0] >= n }

// add appends o, folding it with the operands before it, and reports a fold: an absorbing literal (`true` in an
// `or`) ends the chain, an identity literal (`false` in an `or`) drops, an operand the same as an earlier one
// across fault-free operands drops, and two deciding it make the first one the value and end the chain.
func (c *chain) add(o PExpr) bool {
	absorbing := c.op == OpOr
	if v, isLit := boolValue(c.last()); isLit && v == absorbing {
		return true // `true or o`: o is never evaluated
	}
	if v, isLit := boolValue(o); isLit && v != absorbing {
		return true // `e or false` is e
	}
	if v, isLit := boolValue(c.last()); isLit && v != absorbing && len(c.ops) == 1 {
		c.cut(0) // `false or o` is o
		c.push(o)
		return true
	}
	if _, isLit := boolValue(o); isLit {
		return c.end(len(c.ops), o)
	}
	return c.meet(o)
}

// meet folds o with each operand after the last that is not fault-free, else appends it.
func (c *chain) meet(o PExpr) bool {
	from := 0
	if len(c.hard) > 0 {
		from = c.hard[len(c.hard)-1] + 1
	}
	for i := from; i < len(c.ops); i++ {
		c.t.pairs++
		switch {
		case c.t.same(c.ops[i], o):
			return true
		case c.t.decides(c.op, c.ops[i], o):
			return c.end(i, boolLit(c.ty, c.op == OpOr))
		}
	}
	c.push(o)
	return false
}

// end writes the absorbing literal lit at position n and drops what follows; the whole chain is lit when every
// operand before it is fault-free. It reports a fold unless lit is merely appended.
func (c *chain) end(n int, lit PExpr) bool {
	folded := n < len(c.ops)
	if c.faultFreeBefore(n) {
		folded = folded || n > 0
		n = 0
	}
	c.cut(n)
	c.push(lit)
	return folded
}

// last is the chain's last operand, nil when it has none.
func (c *chain) last() PExpr {
	if len(c.ops) == 0 {
		return nil
	}
	return c.ops[len(c.ops)-1]
}

// decides reports a and b deciding a chain of op: one the negation of the other, fault-free, or two comparisons or variant tests of one read whose values cover every value (`or`) or share none (`and`).
func (t *translator) decides(op Op, a, b PExpr) bool {
	return t.negates(a, b) || t.negates(b, a) || t.overlap(op, a, b)
}

// negates reports b `not e` for e the same as a.
func (t *translator) negates(a, b PExpr) bool {
	u, isNot := b.(*Unary)
	return isNot && u.Op == OpNot && t.same(a, u.X)
}
