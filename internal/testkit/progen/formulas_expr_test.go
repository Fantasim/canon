package progen_test

import (
	"fmt"
	"slices"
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
		fkInt:    {prodLeaf, prodArith, prodArith, prodNeg, prodAbs, prodMinMax, prodClamp, prodToInt, prodIf, prodCall, prodOptional},
		fkFloat:  {prodLeaf, prodArith, prodArith, prodNeg, prodAbs, prodMinMax, prodClamp, prodToFloat, prodRatio, prodIf, prodCall, prodOptional},
		fkBool:   {prodLeaf, prodCompare, prodCompare, prodLogic, prodNot, prodCall, prodOptional, prodIs, prodRange},
		fkDur:    {prodLeaf, prodArith, prodScale, prodNeg, prodAbs, prodMinMax, prodClamp, prodIf, prodCall, prodOptional},
		fkString: {prodLeaf, prodTemplate, prodTemplate, prodIf, prodCall, prodOptional},
		fkEnum:   {prodLeaf, prodIf, prodCall, prodOptional},
	}
	safeProds = map[fkind][]fprod{
		fkInt:  {prodLeaf, prodSafeArith, prodAbs, prodMinMax, prodIf},
		fkBool: {prodLeaf, prodCompare, prodLogic, prodNot},
		fkEnum: {prodLeaf, prodIf},
	}
}

// expr is an expression of t's kind; a literal at its top, or in a branch, fits t's refinement.
func (g *fgen) expr(t ftype, depth int) *fnode {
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
// every operand's declared refinement, into which refit draws their literals.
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
	return kids, t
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
	if refined(t) {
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

// prodArith is a binary operator on two operands of t's kind, one of them typed by itself.
func prodArith(g *fgen, t ftype, depth int) *fnode {
	op := progen.Pick(g.r, arithOps[t.kind])
	a, b := g.expr(t.base(), depth-1), g.expr(t.base(), depth-1)
	if !a.anchored && !b.anchored {
		b = g.anchor(b)
	}
	return g.node(t, op.tag, "("+op.format+")", a, b)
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
	return typed(g.node(t, tagNeg, "(-%s)", kid), kid.decl)
}

func prodAbs(g *fgen, t ftype, depth int) *fnode {
	kid := g.anchor(g.expr(t.base(), depth-1))
	return typed(g.node(t, tagAbs, "abs(%s)", kid), kid.decl)
}

// prodMinMax is min or max of two or three operands, the first typed by itself.
func prodMinMax(g *fgen, t ftype, depth int) *fnode {
	name := progen.Pick(g.r, []string{tagMin, tagMax})
	kids, jt := g.joined(t, depth, 2+g.r.Intn(2), true)
	return join(g.node(t, name, name+"("+strings.Repeat("%s, ", len(kids)-1)+"%s)", kids...), 0, jt)
}

func prodClamp(g *fgen, t ftype, depth int) *fnode {
	kids, jt := g.joined(t, depth, 3, true)
	return join(g.node(t, tagClamp, "clamp(%s, %s, %s)", kids...), 0, jt)
}

// prodToInt is Int(f), floor, ceil or round of a Float.
func prodToInt(g *fgen, t ftype, depth int) *fnode {
	name := progen.Pick(g.r, intConversions)
	return g.node(t, name, name+"(%s)", g.anchor(g.expr(floatType, depth-1)))
}

func prodToFloat(g *fgen, t ftype, depth int) *fnode {
	return g.node(t, tagToFloat, "Float(%s)", g.anchor(g.expr(intType, depth-1)))
}

// prodIf is an if-expression; both branches meet t, its refinement included.
func prodIf(g *fgen, t ftype, depth int) *fnode {
	cond := g.expr(boolType, depth-1)
	kids, jt := g.joined(t, depth, 2, false)
	return join(g.node(t, tagIfExpr, "(if %s { %s } else { %s })", append([]*fnode{cond}, kids...)...), 1, jt)
}

// prodCompare compares two operands of a kind some variable has, never an operand with itself,
// which g++ -Wall refuses (-Wtautological-compare); a Bool is compareBools'.
func prodCompare(g *fgen, t ftype, depth int) *fnode {
	v := progen.Pick(g.r, g.scope)
	if v.ty.kind == fkBool {
		return g.compareBools(t, depth)
	}
	return g.compareOf(t, v, depth)
}

// compareOf compares two operands of v's kind, the first typed by itself.
func (g *fgen) compareOf(t ftype, v fvar, depth int) *fnode {
	ops := equalityOps
	if v.ty.kind == fkInt || v.ty.kind == fkFloat || v.ty.kind == fkDur || v.ty.kind == fkEnum && g.p.enums[v.ty.enum].ordered {
		ops = cmpOps
	}
	a, b := g.anchor(g.expr(v.ty.base(), depth-1)), g.expr(v.ty.base(), depth-1)
	if keep := g.p.all(); a.text(keep) == b.text(keep) {
		b = leaf(v.ty, g.literal(narrow(v.ty.base(), a.decl)), false)
	}
	n := g.node(t, tagCompare, "(%s "+progen.Pick(g.r, ops)+" %s)", a, b)
	if len(a.kids) == 0 && len(b.kids) == 0 && !b.anchored {
		n.bounds = []string{a.format}
	}
	if g.r.OneIn(2) {
		n.kids[0], n.kids[1] = b, a
	}
	return n
}

// compareBools is `y == x` or `y != x` for a Bool variable x and y another one or a comparison
// of other operands (`(a < b) == flag`), never x and a form of x g++ calls a self-comparison
// (`(b != false) != (false != b)`); nil without a Bool variable.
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
	if len(flags) == 1 || len(others) > 0 && g.r.OneIn(2) {
		b = g.compareOf(boolType, progen.Pick(g.r, others), depth)
	}
	return g.node(t, tagBoolCompare, "(%s "+progen.Pick(g.r, equalityOps)+" %s)", b, leaf(boolType, flags[i].name, true))
}

// prodRange is a numeric variable inside or outside a non-empty range, `(x >= lo and x < hi)`
// or `(x < lo or x >= hi)`, its bounds inside the variable's refinement: neither always true
// nor always false, which clang -Wall would refuse.
func prodRange(g *fgen, t ftype, _ int) *fnode {
	var nums []fvar
	for _, v := range g.scope {
		if v.ty.kind == fkInt || v.ty.kind == fkFloat || v.ty.kind == fkDur {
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
	x := leaf(v.ty, v.name, true)
	format := "((%s >= %s) and (%s < %s))"
	if g.r.OneIn(2) {
		format = "((%s < %s) or (%s >= %s))"
	}
	n := g.node(t, tagRange, format, x, lo, x, hi)
	n.bounds = []string{v.name}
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

// prodLogic joins two conditions that read the scope, sharing no operand of their chains (nor
// its negation) and bounding no variable alike: go vet, which `go test` runs, refuses
// `(x || y) || (y || z)` and `x != 1 || x != 2`, and clang -Wall `x || !x` and `x > 5 || x < 9`.
func prodLogic(g *fgen, t ftype, depth int) *fnode {
	op := progen.Pick(g.r, []string{tagAnd, tagOr})
	a, b := g.anchor(g.expr(t, depth-1)), g.anchor(g.expr(t, depth-1))
	keep := g.p.all()
	ta, tb := a.terms(op, keep), b.terms(op, keep)
	meets := func(xs, ys []string) bool {
		return slices.ContainsFunc(xs, func(x string) bool { return slices.Contains(ys, x) || slices.Contains(ys, "(not "+x+")") })
	}
	if meets(ta, tb) || meets(tb, ta) || slices.ContainsFunc(a.bounds, func(v string) bool { return slices.Contains(b.bounds, v) }) {
		return a
	}
	n := g.node(t, op, "(%s "+op+" %s)", a, b)
	n.bounds, n.logic = append(slices.Clone(a.bounds), b.bounds...), op
	return n
}

// terms are the operands of n's chain of op (`a or b or c`), as written; n alone otherwise.
func (n *fnode) terms(op string, keep []bool) []string {
	if n.logic != op {
		return []string{n.text(keep)}
	}
	return append(n.kids[0].terms(op, keep), n.kids[1].terms(op, keep)...)
}

func prodNot(g *fgen, t ftype, depth int) *fnode {
	kid := g.anchor(g.expr(t, depth-1))
	n := g.node(t, tagNot, "(not %s)", kid)
	n.bounds = kid.bounds
	return n
}

// prodTemplate interpolates one to three values of the scope (String, integer, enum,
// Duration) between fixed fragments.
func prodTemplate(g *fgen, t ftype, depth int) *fnode {
	var kids []*fnode
	format := progen.Pick(g.r, templateFrags)
	for range 1 + g.r.Intn(maxInterpolations) {
		k := progen.Pick(g.r, templateKinds)
		if k == fkEnum && len(g.p.enums) == 0 {
			continue
		}
		pt := ftype{kind: k}
		if k == fkEnum {
			pt.enum = g.r.Intn(len(g.p.enums))
		}
		part := g.varOf(pt)
		if part == nil && k != fkString {
			part = g.anchor(g.expr(pt, depth-1))
		}
		if part != nil {
			kids = append(kids, part)
			format += "{%s}" + progen.Pick(g.r, templateFrags)
		}
	}
	if len(kids) == 0 {
		return nil
	}
	return g.node(t, tagTemplate, `"`+format+`"`, kids...)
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
	k := progen.Pick(g.r, cands)
	f := g.p.fns[k]
	args := make([]*fnode, len(f.params))
	for i, p := range f.params {
		args[i] = g.expr(p.ty, depth-1)
	}
	g.fn.callees = append(g.fn.callees, k)
	tag := tagCall
	if f.lookup {
		tag = tagLookupCall
	}
	return typed(g.node(t, tag, f.name+"("+strings.TrimSuffix(strings.Repeat("%s, ", len(args)), ", ")+")", args...), f.result)
}
