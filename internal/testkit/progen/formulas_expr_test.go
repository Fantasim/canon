package progen_test

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fprod is one production of an expression of type t, nested at most depth deep; nil when it
// does not apply (no fn to call, no var of a kind).
type fprod func(g *fgen, t ftype, depth int) *fnode

// formulaProds are the productions of each kind; a lookup's body uses safeProds only, which
// cannot fail over its small domain. init sets both: the productions call expr, which reads them.
var formulaProds, safeProds map[fkind][]fprod

func init() {
	formulaProds = map[fkind][]fprod{
		fkInt: {prodLeaf, prodArith, prodArith, prodNeg, prodAbs, prodMinMax, prodClamp, prodToInt, prodIf, prodCall, prodOptional,
			prodBits, prodBitNot, prodShift, prodMatch, prodKeyRead, prodListLen, prodListIndex},
		fkFloat: {prodLeaf, prodArith, prodArith, prodNeg, prodAbs, prodMinMax, prodClamp, prodToFloat, prodRatio, prodIf, prodCall, prodOptional,
			prodSqrt, prodPow, prodWiden, prodMixed, prodMatch, prodKeyRead, prodListIndex},
		fkF32: {prodLeaf, prodArith, prodArith, prodNeg, prodAbs, prodMinMax, prodClamp, prodToF32, prodSqrt, prodIf, prodCall, prodOptional,
			prodMatch, prodKeyRead, prodListIndex},
		fkBool:   {prodLeaf, prodCompare, prodCompare, prodLogic, prodNot, prodCall, prodOptional, prodIs, prodRange, prodKeyHas, prodMatch, prodListIndex},
		fkDur:    {prodLeaf, prodArith, prodScale, prodNeg, prodAbs, prodMinMax, prodClamp, prodIf, prodCall, prodOptional, prodMatch, prodKeyRead, prodListIndex},
		fkString: {prodLeaf, prodTemplate, prodTemplate, prodIf, prodCall, prodOptional, prodMatch, prodKeyRead, prodListIndex},
		fkEnum:   {prodLeaf, prodIf, prodCall, prodOptional, prodMatch, prodKeyRead, prodListIndex},
	}
	safeProds = map[fkind][]fprod{
		fkInt:  {prodLeaf, prodSafeArith, prodAbs, prodMinMax, prodIf},
		fkBool: {prodLeaf, prodCompare, prodLogic, prodNot},
		fkEnum: {prodLeaf, prodIf},
	}
}

// expr is an expression of t's kind; a literal at its top, or in a branch, fits t's refinement.
// A list is a list variable of its type, nil without one: a translated body has no list literal.
func (g *fgen) expr(t ftype, depth int) *fnode {
	if t.list {
		return g.listOf(t)
	}
	prods := formulaProds[t.kind]
	if g.safe {
		prods = safeProds[t.kind]
	}
	for depth > 0 {
		if n := progen.Pick(g.r, prods)(g, t, depth); n != nil {
			return n
		}
	}
	return prodLeaf(g, t, depth)
}

func leaf(t ftype, text string, anchored bool) *fnode {
	return &fnode{unit: -1, ty: t.base(), format: text, anchored: anchored}
}

// node is a compound expression, a shrink unit whose alternative is its first kid of its own
// type, else a literal of that type.
func (g *fgen) node(t ftype, tag, format string, kids ...*fnode) *fnode {
	n := &fnode{unit: g.unit(), tag: tag, ty: t.base(), format: format, kids: kids, anchored: true}
	for _, k := range kids {
		if k.ty == n.ty {
			n.alt = k
			return n
		}
	}
	n.alt = leaf(t, g.literal(t), false)
	return n
}

// varOf is a name in scope of t's kind, or nil.
func (g *fgen) varOf(t ftype) *fnode {
	var vars []fvar
	for _, v := range g.scope {
		if v.ty.base() == t.base() {
			vars = append(vars, v)
		}
	}
	if len(vars) == 0 {
		return nil
	}
	v := progen.Pick(g.r, vars)
	n := leaf(t, v.name, true)
	n.decl, n.tag = v.ty, v.tag
	return n
}

// joined are n operands a join types alike (an if-expression's branches, min, max, clamp), the
// first typed by itself when anchorFirst, and their join type: the destination's narrowed by
// every operand's declared refinement, into which refit (unrange: a Float32's) draws their literals.
func (g *fgen) joined(t ftype, depth, n int, anchorFirst bool) ([]*fnode, ftype) {
	kids := make([]*fnode, n)
	for i := range kids {
		kids[i] = g.expr(t, depth-1)
		if i == 0 && anchorFirst {
			kids[i] = g.anchor(kids[i])
		}
	}
	for _, k := range kids {
		t = narrow(t, k.decl)
	}
	for _, k := range kids {
		g.refit(k, t)
	}
	return kids, unrange(kids, t)
}

// refit draws again each literal of n's join, nested joins included, inside t, which checks it;
// with t empty (refinements that share no value), it writes a conversion no check reads.
func (g *fgen) refit(n *fnode, t ftype) {
	switch {
	case n.joinAt > 0:
		for _, k := range n.kids[n.joinAt-1:] {
			g.refit(k, t)
		}
		n.decl = t
	case len(n.kids) > 0 || n.anchored || !refined(t):
	case t.lo > t.hi:
		n.format, n.anchored = "Int("+g.literal(intType)+".0)", true
	default:
		n.format = g.literal(t)
	}
}

// join marks n's kids from the from-th on as a join of type t.
func join(n *fnode, from int, t ftype) *fnode {
	n.joinAt = from + 1
	if refined(t) || t.f32r > 0 {
		n.decl = t
	}
	return n
}

// typed is n with its static type's refinement (the declared type an untyped let takes).
func typed(n *fnode, t ftype) *fnode {
	if refined(t) {
		n.decl = t
	}
	return n
}

// refined tells an integer type a storage point checks: sized or range-refined.
func refined(t ftype) bool { return t.sized != "" || t.ranged }

// narrow is t limited to the range of decl, a declared type; an empty range when they share no
// value.
func narrow(t, decl ftype) ftype {
	switch {
	case !refined(decl):
		return t
	case !refined(t):
		return decl
	}
	return ftype{kind: t.kind, ranged: true, lo: max(t.lo, decl.lo), hi: min(t.hi, decl.hi)}
}

// anchor is n when it is typed by itself, else a variable of its kind, else an if-expression
// over some variable of the scope: an operator needs one such operand (E3008).
func (g *fgen) anchor(n *fnode) *fnode {
	if n.anchored {
		return n
	}
	if v := g.varOf(n.ty); v != nil {
		return v
	}
	if n.ty.kind == fkF32 {
		return leaf(n.ty, f32Call+g.literal(n.ty)+")", true)
	}
	v := progen.Pick(g.r, g.scope)
	cond := leaf(boolType, v.name, true)
	if v.ty.kind != fkBool {
		cond = leaf(boolType, fmt.Sprintf("%s != %s", v.name, g.literal(v.ty)), true)
	}
	return &fnode{unit: -1, ty: n.ty, format: "(if %s { %s } else { %s })", kids: []*fnode{cond, n, leaf(n.ty, g.literal(n.ty), false)}, anchored: true, joinAt: 2}
}

func prodLeaf(g *fgen, t ftype, _ int) *fnode {
	if v := g.varOf(t); v != nil && !g.r.OneIn(literalOneIn) {
		return v
	}
	return leaf(t, g.literal(t), false)
}

// prodArith is a binary operator on two operands of t's kind, one of them typed by itself: on two
// Float32s it computes in binary32.
func prodArith(g *fgen, t ftype, depth int) *fnode {
	return g.arithOf(t, progen.Pick(g.r, arithOps[t.kind]), depth)
}

func (g *fgen) arithOf(t ftype, op arithOp, depth int) *fnode {
	a, b := g.expr(t.base(), depth-1), g.expr(t.base(), depth-1)
	if !a.anchored && !b.anchored {
		b = g.anchor(b)
	}
	return g.node(t, suffixed(op.tag, t), "("+op.format+")", a, b)
}

// prodSafeArith is + - * only, for a lookup's body.
func prodSafeArith(g *fgen, t ftype, depth int) *fnode {
	op := progen.Pick(g.r, arithOps[fkInt][:safeArithOps])
	a, b := g.expr(t.base(), depth-1), g.expr(t.base(), depth-1)
	if !a.anchored && !b.anchored {
		b = g.anchor(b)
	}
	return g.node(t, op.tag, "("+op.format+")", a, b)
}

// prodScale is a Duration times or divided by an Int, either side first for `*`.
func prodScale(g *fgen, t ftype, depth int) *fnode {
	d, n := g.anchor(g.expr(durType, depth-1)), g.expr(intType, depth-1)
	switch g.r.Intn(scaleForms) {
	case 0:
		return g.node(t, tagScale, "(%s * %s)", d, n)
	case 1:
		return g.node(t, tagScale, "(%s * %s)", n, d)
	}
	return g.node(t, tagScale, "(%s / %s)", d, n)
}

// prodRatio is a Duration divided by a Duration, a Float.
func prodRatio(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagRatio, "(%s / %s)", g.anchor(g.expr(durType, depth-1)), g.expr(durType, depth-1))
}

// prodNeg and prodAbs keep their operand's declared type, as unary `-` does (TYPES.md §7.1).
func prodNeg(g *fgen, t ftype, depth int) *fnode {
	kid := g.anchor(g.expr(t.base(), depth-1))
	return typed(g.node(t, suffixed(tagNeg, t), "(-%s)", kid), kid.decl)
}

func prodAbs(g *fgen, t ftype, depth int) *fnode {
	kid := g.anchor(g.expr(t.base(), depth-1))
	return typed(g.node(t, suffixed(tagAbs, t), "abs(%s)", kid), kid.decl)
}

// prodMinMax is min or max of two or three operands, the first typed by itself.
func prodMinMax(g *fgen, t ftype, depth int) *fnode {
	return g.minMaxOf(t, progen.Pick(g.r, []string{tagMin, tagMax}), depth)
}

func (g *fgen) minMaxOf(t ftype, name string, depth int) *fnode {
	kids, jt := g.joined(t, depth, 2+g.r.Intn(2), true)
	return join(g.node(t, suffixed(name, t), name+"("+strings.Repeat("%s, ", len(kids)-1)+"%s)", kids...), 0, jt)
}

func prodClamp(g *fgen, t ftype, depth int) *fnode {
	kids, jt := g.joined(t, depth, 3, true)
	return join(g.node(t, suffixed(tagClamp, t), "clamp(%s, %s, %s)", kids...), 0, jt)
}

// prodToInt is Int(f), floor, ceil or round of a Float, or of a Float32, widened.
func prodToInt(g *fgen, t ftype, depth int) *fnode {
	name := progen.Pick(g.r, intConversions)
	from := floatType
	if g.r.OneIn(f32SourceOneIn) {
		from = ftype{kind: fkF32}
	}
	return g.toIntOf(t, name, from, depth)
}

func (g *fgen) toIntOf(t ftype, name string, from ftype, depth int) *fnode {
	return g.node(t, name, name+"(%s)", g.anchor(g.expr(from, depth-1)))
}

func prodToFloat(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagToFloat, "Float(%s)", g.anchor(g.expr(intType, depth-1)))
}

// prodIf is an if-expression; both branches meet t, its refinement included.
func prodIf(g *fgen, t ftype, depth int) *fnode {
	cond := g.expr(boolType, depth-1)
	kids, jt := g.joined(t, depth, 2, t.kind == fkF32)
	return join(g.node(t, tagIfExpr, "(if %s { %s } else { %s })", append([]*fnode{cond}, kids...)...), 1, jt)
}

// prodCompare compares two operands of a kind some variable has (GEN-TAUTOLOGY); a Bool is compareBools'.
func prodCompare(g *fgen, t ftype, depth int) *fnode {
	v := progen.Pick(g.r, g.scope)
	if v.ty.kind == fkBool {
		return g.compareBools(t, depth)
	}
	return g.compareOf(t, v, depth)
}

// compareOf compares two operands of v's kind, the first typed by itself; one in selfCompareOneIn
// compares a variable with itself.
func (g *fgen) compareOf(t ftype, v fvar, depth int) *fnode {
	ops := equalityOps
	if numeric(v.ty) || v.ty.kind == fkEnum && g.p.enums[v.ty.enum].ordered {
		ops = cmpOps
	}
	a, b := g.anchor(g.expr(v.ty.base(), depth-1)), g.expr(v.ty.base(), depth-1)
	if g.r.OneIn(selfCompareOneIn) && len(a.kids) == 0 && a.anchored {
		b = a
	}
	op := progen.Pick(g.r, ops)
	n := g.node(t, tagCompare, "(%s "+op+" %s)", a, b)
	if g.r.OneIn(2) {
		n.kids[0], n.kids[1] = b, a
	}
	return n
}

// compareBools is `y == x` or `y != x` for a Bool variable x and y another one, x itself (one in
// selfCompareOneIn) or a comparison of other operands (`(a < b) == flag`); nil without a Bool variable.
func (g *fgen) compareBools(t ftype, depth int) *fnode {
	var flags, others []fvar
	for _, v := range g.scope {
		if v.ty.kind == fkBool {
			flags = append(flags, v)
		} else {
			others = append(others, v)
		}
	}
	if len(flags) == 0 || len(flags) == 1 && len(others) == 0 {
		return nil
	}
	i := g.r.Intn(len(flags))
	b := leaf(boolType, flags[(i+1+g.r.Intn(max(1, len(flags)-1)))%len(flags)].name, true)
	x := leaf(boolType, flags[i].name, true)
	x.tag = flags[i].tag
	switch {
	case g.r.OneIn(selfCompareOneIn):
		b = x
	case len(flags) == 1 || len(others) > 0 && g.r.OneIn(2):
		b = g.compareOf(boolType, progen.Pick(g.r, others), depth)
	}
	return g.node(t, tagBoolCompare, "(%s "+progen.Pick(g.r, equalityOps)+" %s)", b, x)
}

// prodRange is a numeric variable inside or outside a range, `(x >= lo and x < hi)` or `(x < lo
// or x >= hi)`, its bounds inside the variable's refinement, empty or full one time in two.
func prodRange(g *fgen, t ftype, _ int) *fnode {
	var nums []fvar
	for _, v := range g.scope {
		if numeric(v.ty) {
			nums = append(nums, v)
		}
	}
	if len(nums) == 0 {
		return nil
	}
	v := progen.Pick(g.r, nums)
	lo, hi, ok := g.rangeBounds(v.ty)
	if !ok {
		return nil
	}
	if g.r.OneIn(2) {
		lo, hi = hi, lo
	}
	x := leaf(v.ty, v.name, true)
	format := "((%s >= %s) and (%s < %s))"
	if g.r.OneIn(2) {
		format = "((%s < %s) or (%s >= %s))"
	}
	n := g.node(t, tagRange, format, x, lo, x, hi)
	return n
}

// rangeBounds are two literals of t, the first below the second; false when none are found.
func (g *fgen) rangeBounds(t ftype) (*fnode, *fnode, bool) {
	for range rangeTries {
		a, b := g.literal(t), g.literal(t)
		x, errA := strconv.ParseFloat(strings.TrimSuffix(a, durUnit), floatBits)
		y, errB := strconv.ParseFloat(strings.TrimSuffix(b, durUnit), floatBits)
		if errA == nil && errB == nil && x != y {
			if x > y {
				a, b = b, a
			}
			return leaf(t, a, false), leaf(t, b, false), true
		}
	}
	return nil, nil, false
}

// prodLogic joins two conditions that read the scope; one in evidentOneIn is evident's.
func prodLogic(g *fgen, t ftype, depth int) *fnode {
	op := progen.Pick(g.r, []string{tagAnd, tagOr})
	if g.r.OneIn(evidentOneIn) {
		if n := g.evident(t, op, depth); n != nil {
			return n
		}
	}
	a, b := g.anchor(g.expr(t, depth-1)), g.anchor(g.expr(t, depth-1))
	n := g.node(t, op, "(%s "+op+" %s)", a, b)
	n.logic = op
	return n
}

// evident is a shape over a plain variable that targets write as what it decides (GEN-TAUTOLOGY); nil without one.
func (g *fgen) evident(t ftype, op string, depth int) *fnode {
	var vars []fvar
	for _, v := range g.scope {
		if !v.ty.list && v.tag == "" {
			vars = append(vars, v)
		}
	}
	if len(vars) == 0 {
		return nil
	}
	v := progen.Pick(g.r, vars)
	x := leaf(v.ty, v.name, true)
	x.decl = v.ty
	n := progen.Pick(g.r, evidentShapes)(g, t, op, x, depth)
	if n != nil {
		n.logic = op
	}
	return n
}

// evidentShape builds one shape of evident over the variable x, nil when it does not apply.
type evidentShape func(g *fgen, t ftype, op string, x *fnode, depth int) *fnode

// faultFreeOf is x when a Bool, else x compared with a literal of its type: a fault-free condition.
func (g *fgen) faultFreeOf(x *fnode) *fnode {
	if x.ty.kind == fkBool && g.r.OneIn(2) {
		return x
	}
	return g.node(boolType, tagCompare, "(%s "+progen.Pick(g.r, equalityOps)+" %s)", x, leaf(x.ty, g.literal(x.decl), false))
}

// repeatedOf is `e op e`, or `e op m op e` across a fault-free m.
func repeatedOf(g *fgen, t ftype, op string, x *fnode, _ int) *fnode {
	e := g.faultFreeOf(x)
	if g.r.OneIn(2) {
		return g.node(t, op, "(%s "+op+" %s)", e, e)
	}
	return g.node(t, op, "((%s "+op+" %s) "+op+" %s)", e, g.faultFreeOf(x), e)
}

// negationOf is `e op not e`, either order.
func negationOf(g *fgen, t ftype, op string, x *fnode, _ int) *fnode {
	e := g.faultFreeOf(x)
	not := g.node(t, tagNot, "(not %s)", e)
	if g.r.OneIn(2) {
		return g.node(t, op, "(%s "+op+" %s)", e, not)
	}
	return g.node(t, op, "(%s "+op+" %s)", not, e)
}

// pairOf compares x with two literals of its type, each comparison in either order, by order on
// a number or an ordered enum, else by `==` or `!=`: the pair may or may not decide.
func pairOf(g *fgen, t ftype, op string, x *fnode, _ int) *fnode {
	ops := equalityOps
	if numeric(x.ty) || x.ty.kind == fkEnum && g.p.enums[x.ty.enum].ordered {
		ops = cmpOps
	}
	sides := make([]*fnode, 0, len(pairSides))
	for range pairSides {
		lit := leaf(x.ty, g.literal(x.decl), false)
		c := g.node(boolType, tagCompare, "(%s "+progen.Pick(g.r, ops)+" %s)", x, lit)
		if g.r.OneIn(2) {
			c.kids[0], c.kids[1] = lit, x
		}
		sides = append(sides, c)
	}
	return g.node(t, op, "(%s "+op+" %s)", sides...)
}

// literalOf is a Bool literal operand of op, either side, beside any condition.
func literalOf(g *fgen, t ftype, op string, _ *fnode, depth int) *fnode {
	lit := leaf(boolType, g.plain(boolType), false)
	e := g.anchor(g.expr(t, depth-1))
	if g.r.OneIn(2) {
		return g.node(t, op, "(%s "+op+" %s)", lit, e)
	}
	return g.node(t, op, "(%s "+op+" %s)", e, lit)
}

func prodNot(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagNot, "(not %s)", g.anchor(g.expr(t, depth-1)))
}

// prodCall calls an earlier package-level fn returning t's kind: the calls form a DAG, since a
// translated fn may not recurse (E9001).
func prodCall(g *fgen, t ftype, depth int) *fnode {
	var cands []int
	for k, f := range g.p.fns {
		if !f.method && f.result.base() == t.base() {
			cands = append(cands, k)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	return g.callOf(progen.Pick(g.r, cands), t, depth)
}

// callOf calls fn k, of t's kind, its arguments at its parameters' types, clamped into a ranged
// one's range unless free; nil when its work is past the budget, when an unlooped fn would call a
// looped one, or when no list variable can stand for a list parameter.
func (g *fgen) callOf(k int, t ftype, depth int) *fnode {
	f := g.p.fns[k]
	if f.work > g.budget || g.unlooped && f.looped {
		return nil
	}
	free := g.free(f)
	g.budget -= f.work // reserved first: the arguments' own calls spend the rest
	args := make([]*fnode, len(f.params))
	for i, p := range f.params {
		if args[i] = g.storeExpr(p.ty, depth-1); args[i] == nil {
			g.budget += f.work
			return nil
		}
		if p.ty.ranged && !f.lookup && !free {
			args[i] = g.within(args[i], p.ty)
		}
	}
	g.fn.callees = append(g.fn.callees, k)
	g.fn.looped = g.fn.looped || f.looped
	tag := tagCall
	if f.lookup {
		tag = tagLookupCall
	}
	n := g.node(t, tag, f.name+"("+strings.TrimSuffix(strings.Repeat("%s, ", len(args)), ", ")+")", args...)
	n.callee, n.unclamped = f, free
	n.more = owedTags(f, free)
	return typed(n, f.result)
}

// numeric tells an ordered number: an integer, a float of either width, a Duration.
func numeric(t ftype) bool {
	return t.kind == fkInt || t.kind == fkFloat || t.kind == fkF32 || t.kind == fkDur
}

// within is argument a kept inside pt's range, which the callee's loops and work rely on: a
// literal is drawn inside already, a value whose type fits is kept, any other is clamped.
func (g *fgen) within(a *fnode, pt ftype) *fnode {
	r := narrow(pt, a.decl)
	switch {
	case len(a.kids) == 0 && !a.anchored, refined(a.decl) && a.decl.lo >= pt.lo && a.decl.hi <= pt.hi:
		return a
	case r.lo > r.hi:
		return leaf(pt, g.literal(pt), false)
	}
	n := &fnode{unit: -1, ty: intType, format: fmt.Sprintf("clamp(%%s, %d, %d)", r.lo, r.hi), kids: []*fnode{a}, anchored: true}
	n.decl = r
	return n
}
