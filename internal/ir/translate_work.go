package ir

import (
	"math"
	"math/big"
	"math/bits"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// bigOp is an arithmetic operation of math/big, which interval arithmetic applies at a span's ends.
type bigOp = func(z, x, y *big.Int) *big.Int

// spanOps are the operators whose span interval arithmetic gives (CONFORMANCE.md §2.5); another's is its type's.
var spanOps = map[Op]bigOp{OpAdd: (*big.Int).Add, OpSub: (*big.Int).Sub, OpMul: (*big.Int).Mul}

// spanCalls are the built-ins whose span interval arithmetic gives (CONFORMANCE.md §2.5).
var spanCalls = map[Builtin]func([]span) span{BuiltinMin: minSpan, BuiltinMax: maxSpan, BuiltinClamp: clampSpan}

// span is the least and the largest value an Int expression can take, both included; none when lo > hi.
type span struct{ lo, hi int64 }

// wholeInt is int64's span: an unrefined Int's, and an overflow's.
func wholeInt() span { return span{lo: math.MinInt64, hi: math.MaxInt64} }

// noValue is the span of an expression that takes no value.
func noValue() span { return span{lo: 1} }

func (a span) empty() bool { return a.lo > a.hi }

// union is the span of a value of a or of b.
func union(a, b span) span {
	switch {
	case a.empty():
		return b
	case b.empty():
		return a
	}
	return span{lo: min(a.lo, b.lo), hi: max(a.hi, b.hi)}
}

// meet is the span of a value of both a and b.
func meet(a, b span) span { return span{lo: max(a.lo, b.lo), hi: min(a.hi, b.hi)} }

// typeSpan is the span of a type: a sized integer's range intersected with its range refinement,
// an optional's value's, int64's for anything else.
func typeSpan(t TypeRef) span {
	if t.Kind == types.Optional && t.Elem != nil {
		return typeSpan(*t.Elem)
	}
	if t.Kind != types.Int || t.Bits <= 0 || t.Bits > types.IntType.Bits {
		return wholeInt()
	}
	lo, hi, _ := types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.Limits()
	return refined(span{lo: lo, hi: hi}, t.Range)
}

// refined is s within the integer range refinement r, if any.
func refined(s span, r *types.Bound) span {
	if r != nil && r.HasLo {
		s.lo = max(s.lo, r.Lo.I)
	}
	if r != nil && r.HasHi {
		s = meet(s, upTo(r.Hi.I, r.HiIncluded))
	}
	return s
}

// lenSpan is the span of a list's length (CONFORMANCE.md §2.5): its element-count refinement, else 0 to int64's largest.
func lenSpan(t TypeRef) span {
	return refined(span{hi: math.MaxInt64}, t.Range)
}

// upTo is the span of the integers up to end, end included when included.
func upTo(end int64, included bool) span {
	switch {
	case included:
		return span{lo: math.MinInt64, hi: end}
	case end == math.MinInt64:
		return noValue()
	}
	return span{lo: math.MinInt64, hi: end - 1}
}

// cornerSpan is op over a and b by interval arithmetic: the least and the largest of op at
// their ends, which bound +, - and *; an overflow spans int64.
func cornerSpan(op bigOp, a, b span) span {
	if a.empty() || b.empty() {
		return noValue()
	}
	out := noValue()
	for _, x := range [...]int64{a.lo, a.hi} {
		for _, y := range [...]int64{b.lo, b.hi} {
			z := op(new(big.Int), big.NewInt(x), big.NewInt(y))
			if !z.IsInt64() {
				return wholeInt()
			}
			out = union(out, span{lo: z.Int64(), hi: z.Int64()})
		}
	}
	return out
}

// minSpan is the span of min over its arguments'.
func minSpan(args []span) span {
	return foldSpans(args, func(a, b span) span { return span{lo: min(a.lo, b.lo), hi: min(a.hi, b.hi)} })
}

// maxSpan is the span of max over its arguments'.
func maxSpan(args []span) span {
	return foldSpans(args, func(a, b span) span { return span{lo: max(a.lo, b.lo), hi: max(a.hi, b.hi)} })
}

// clampSpan is the span of clamp(x, lo, hi): min(max(x, lo), hi), as the evaluator computes it
// when lo <= hi (E4108 otherwise).
func clampSpan(args []span) span {
	if len(args) != clampArity {
		return wholeInt()
	}
	return minSpan([]span{maxSpan(args[:len(args)-1]), args[len(args)-1]})
}

// foldSpans combines spans with f; none when one takes none.
func foldSpans(args []span, f func(a, b span) span) span {
	if len(args) == 0 || slices.ContainsFunc(args, span.empty) {
		return noValue()
	}
	out := args[0]
	for _, a := range args[1:] {
		out = f(out, a)
	}
	return out
}

// loopCount is how many times a range from lo's least value up to hi's largest runs its body:
// max(0, hi − lo), one more for `..=`, saturating.
func loopCount(lo, hi span, inclusive bool) uint64 {
	if lo.empty() || hi.empty() || hi.hi < lo.lo {
		return 0
	}
	n := new(big.Int).Sub(big.NewInt(hi.hi), big.NewInt(lo.lo)).Uint64() // hi.hi >= lo.lo: below 2^64
	if inclusive {
		return satAdd(n, 1)
	}
	return n
}

// loopSpan is the span of the variable of a range loop that runs count times.
func loopSpan(lo, hi span, inclusive bool, count uint64) span {
	if count == 0 {
		return noValue()
	}
	return meet(span{lo: lo.lo, hi: hi.hi}, upTo(hi.hi, inclusive))
}

// satAdd is + on work, saturating at the largest uint64.
func satAdd(a, b uint64) uint64 {
	s, carry := bits.Add64(a, b, 0)
	if carry != 0 {
		return math.MaxUint64
	}
	return s
}

// satMul is * on work, saturating at the largest uint64.
func satMul(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi != 0 {
		return math.MaxUint64
	}
	return lo
}

// workWalk sums the work of a translated body as CONFORMANCE.md §2.5 counts it (DECISIONS 522 (D-CTLFOR)).
type workWalk struct {
	scopes []map[string]span      // the span of each let, var and loop variable in scope, innermost last
	open   map[*ForRange]bool     // the loops over an open range
	callee func(*ExportFn) uint64 // a called translated fn's whole work
	over   func(Stmt, uint64)     // when set, gets each loop no other loop encloses, with its work
	depth  int                    // how many loops enclose the walk
}

// body is the work of a fn's Body: a Block, or the value of a lone `return`.
func (w *workWalk) body(n PExpr) uint64 {
	if b, isBlock := n.(*Block); isBlock {
		return w.block(b)
	}
	return w.expr(n)
}

func (w *workWalk) block(b *Block) uint64 {
	if b == nil {
		return 0
	}
	w.scopes = append(w.scopes, map[string]span{})
	var sum uint64
	for _, s := range b.Stmts {
		sum = satAdd(sum, w.stmt(s))
	}
	w.scopes = w.scopes[:len(w.scopes)-1]
	return sum
}

func (w *workWalk) stmt(s Stmt) uint64 {
	switch x := s.(type) {
	case *LetStmt:
		return w.local(x.Name, w.letSpan(x), x.Value)
	case *VarStmt:
		return w.local(x.Name, w.varSpan(x), x.Value)
	case *AssignStmt:
		return w.expr(x.Value)
	case *ReturnStmt:
		return w.expr(x.X)
	case *IfStmt:
		return satAdd(w.expr(x.Cond), w.branches(x.Then, x.Else))
	case *MatchStmt:
		return satAdd(w.expr(x.X), w.armBlocks(x.Arms))
	case *ForRange:
		return w.forRange(x)
	case *ForList:
		return w.forList(x)
	}
	return 0 // break, continue
}

// letSpan is a let's span: its value's, within its written type.
func (w *workWalk) letSpan(x *LetStmt) span {
	v := w.spanOf(x.Value)
	if x.Check != nil {
		v = meet(v, typeSpan(*x.Check))
	}
	return v
}

// varSpan is a var's type's span, every assignment being checked, joined with its unchecked initializer's (DECISIONS 578).
func (w *workWalk) varSpan(x *VarStmt) span {
	if x.Check != nil {
		return typeSpan(x.T)
	}
	return union(typeSpan(x.T), w.spanOf(x.Value))
}

// local is the work of a declaration's value, which then binds name to v for the rest of its block.
func (w *workWalk) local(name string, v span, value PExpr) uint64 {
	n := w.expr(value)
	w.bind(name, v)
	return n
}

func (w *workWalk) bind(name string, v span) {
	if name != "" && len(w.scopes) > 0 {
		w.scopes[len(w.scopes)-1][name] = v
	}
}

// branches is the larger work of two blocks, a block both share counted once.
func (w *workWalk) branches(a, b *Block) uint64 {
	n := w.block(a)
	if b != a {
		n = max(n, w.block(b))
	}
	return n
}

func (w *workWalk) armBlocks(arms []*MatchArm) uint64 {
	var n uint64
	for _, a := range arms {
		n = max(n, w.block(a.Body))
	}
	return n
}

// forRange is a range loop's work: its bounds', then its count times one plus its body's; an
// open range runs without end.
func (w *workWalk) forRange(x *ForRange) uint64 {
	lo, hi := w.spanOf(x.Lo), w.spanOf(x.Hi)
	n := loopCount(lo, hi, x.Inclusive)
	v := loopSpan(lo, hi, x.Inclusive, n)
	if w.open[x] {
		n, v = math.MaxUint64, span{lo: lo.lo, hi: math.MaxInt64}
	}
	return w.judge(x, satAdd(satAdd(w.expr(x.Lo), w.expr(x.Hi)), w.loop(x.Var, v, n, x.Body)))
}

// forList is a list loop's work: its list's, then one plus its body's (its length is the input's);
// a refused list runs none and its variable takes no value.
func (w *workWalk) forList(x *ForList) uint64 {
	if x.List == nil {
		return w.judge(x, w.loop(x.Var, noValue(), 0, x.Body))
	}
	v := wholeInt()
	if elem := x.List.Type().Elem; elem != nil {
		v = typeSpan(*elem)
	}
	return w.judge(x, satAdd(w.expr(x.List), w.loop(x.Var, v, 1, x.Body)))
}

// loop is count times one plus body's work, name bound to v in body.
func (w *workWalk) loop(name string, v span, count uint64, body *Block) uint64 {
	w.depth++
	w.scopes = append(w.scopes, map[string]span{})
	w.bind(name, v)
	work := satMul(count, satAdd(1, w.block(body)))
	w.scopes = w.scopes[:len(w.scopes)-1]
	w.depth--
	return work
}

// judge gives over a loop no other encloses with its whole work, its bounds' included; it returns work.
func (w *workWalk) judge(s Stmt, work uint64) uint64 {
	if w.depth == 0 && w.over != nil {
		w.over(s, work)
	}
	return work
}

// expr is the work of an expression: the calls of translated fns it makes, the larger branch of
// an `if` or a `match`.
func (w *workWalk) expr(n PExpr) uint64 {
	var sum uint64
	Inspect(n, func(m PExpr) bool {
		switch x := m.(type) {
		case *CallFn:
			if w.callee != nil {
				sum = satAdd(sum, w.callee(x.Fn))
			}
		case *If:
			sum = satAdd(sum, satAdd(w.expr(x.Cond), w.either(x.Then, x.Else)))
			return false
		case *Match:
			sum = satAdd(sum, satAdd(w.expr(x.X), w.armValues(x.Arms)))
			return false
		}
		return true
	})
	return sum
}

// either is the larger work of two expressions, one both share counted once.
func (w *workWalk) either(a, b PExpr) uint64 {
	n := w.expr(a)
	if b != a {
		n = max(n, w.expr(b))
	}
	return n
}

func (w *workWalk) armValues(arms []*MatchArm) uint64 {
	var n uint64
	for _, a := range arms {
		n = max(n, w.expr(a.X))
	}
	return n
}

// spanOf is the span of an Int expression as CONFORMANCE.md §2.5 gives it; a node a refusal left out takes none.
func (w *workWalk) spanOf(n PExpr) span {
	switch x := n.(type) {
	case nil:
		return noValue()
	case *Lit:
		if i, isInt := x.V.(*value.Int); isInt {
			return span{lo: i.V, hi: i.V}
		}
	case *LocalRef:
		return w.localSpan(x)
	case *Unary:
		if x.Op == OpNeg {
			return cornerSpan((*big.Int).Sub, span{}, w.spanOf(x.X))
		}
	case *Binary:
		if op := spanOps[x.Op]; op != nil {
			return cornerSpan(op, w.spanOf(x.X), w.spanOf(x.Y))
		}
	case *Call:
		if f := spanCalls[x.Fn]; f != nil {
			return f(w.spans(x.Args))
		}
	case *If:
		return w.joined(x.Then, x.Else)
	case *Match:
		return w.armSpans(x.Arms)
	case *Coalesce:
		return union(w.spanOf(x.X), w.spanOf(x.Y))
	case *Let:
		return w.letBodySpan(x)
	case *Unwrap:
		return w.spanOf(x.X)
	case *Wrap:
		return w.spanOf(x.X)
	case *Len:
		return lenSpan(x.X.Type())
	case *NoneLit:
		return noValue()
	}
	return typeSpan(n.Type())
}

// letBodySpan is the span of a Let's Body, its Name bound to its Value's span.
func (w *workWalk) letBodySpan(x *Let) span {
	w.scopes = append(w.scopes, map[string]span{x.Name: w.spanOf(x.Value)})
	s := w.spanOf(x.Body)
	w.scopes = w.scopes[:len(w.scopes)-1]
	return s
}

// joined is the span of a value of a or of b, a node both share (a match on a Bool whose one arm
// covers both values) walked once.
func (w *workWalk) joined(a, b PExpr) span {
	s := w.spanOf(a)
	if b != a {
		s = union(s, w.spanOf(b))
	}
	return s
}

func (w *workWalk) spans(ns []PExpr) []span {
	out := make([]span, len(ns))
	for i, n := range ns {
		out[i] = w.spanOf(n)
	}
	return out
}

func (w *workWalk) armSpans(arms []*MatchArm) span {
	out := noValue()
	for _, a := range arms {
		out = union(out, w.spanOf(a.X))
	}
	return out
}

// localSpan is the span the innermost binding of a local holds, else its type's (a var's).
func (w *workWalk) localSpan(x *LocalRef) span {
	for _, sc := range slices.Backward(w.scopes) {
		if v, bound := sc[x.Name]; bound {
			return v
		}
	}
	return typeSpan(x.T)
}
