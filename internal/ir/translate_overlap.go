package ir

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// against is a comparison of a plain read x with a literal or member c, x on the left.
type against struct {
	x  PExpr
	c  value.Value
	op Op
}

// overlap reports a and b comparing one plain read against literals or members whose sets of values cover every value (op `or`) or share none (`and`): `==` and `!=` on any type, every operator on an integer type, Duration, a float or an enum (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func (t *translator) overlap(op Op, a, b PExpr) bool {
	if x, y, ok := t.casePair(a, b); ok {
		return casesDecide(op, x, y)
	}
	ca, okA := t.againstOf(a)
	cb, okB := t.againstOf(b)
	if !okA || !okB || !t.sameRead(ca.x, cb.x) || !sameKind(ca.c, cb.c) {
		return false
	}
	if lo, hi, ok := ordinalDomain(ca.x.Type().Kind, ca.c); ok {
		sa, okSA := spansOf(ca, lo, hi)
		sb, okSB := spansOf(cb, lo, hi)
		if !okSA || !okSB {
			return false
		}
		if op == OpOr {
			return covers(append(sa, sb...), lo, hi)
		}
		return disjoint(sa, sb)
	}
	if _, isFloat := ca.c.(*value.Float); isFloat && ca.x.Type().Kind == types.Float {
		return realDecides(op, ca, cb)
	}
	return equalityDecides(op, ca, cb)
}

// againstOf is n as a comparison of a plain read with a literal or member, the read moved left (its operator mirrored).
func (t *translator) againstOf(n PExpr) (against, bool) {
	c, ok := n.(*Binary)
	if !ok || !comparison(c.Op) {
		return against{}, false
	}
	if lit, isLit := c.Y.(*Lit); isLit && t.plainRead(c.X) {
		return against{x: c.X, c: lit.V, op: c.Op}, true
	}
	if lit, isLit := c.X.(*Lit); isLit && t.plainRead(c.Y) {
		return against{x: c.Y, c: lit.V, op: mirrored[c.Op]}, true
	}
	return against{}, false
}

// ordinalDomain is the values a read of kind k holds, as integers, when they are ordinals c's kind holds: an integer type's and a Duration's (int64's, a superset, so no fold claims more than the type), an enum's member positions, a Bool's 0 and 1.
func ordinalDomain(k types.Kind, c value.Value) (lo, hi int64, ok bool) {
	switch x := c.(type) {
	case *value.Int:
		return math.MinInt64, math.MaxInt64, k == types.Int
	case *value.Dur:
		return math.MinInt64, math.MaxInt64, k == types.Duration
	case *value.Member:
		return 0, int64(len(x.Enum.Members)) - 1, k == types.Enum
	case *value.Bool:
		return 0, 1, k == types.Bool
	}
	return 0, 0, false
}

// ordinal is c as an integer of its ordinal domain.
func ordinal(c value.Value) int64 {
	switch x := c.(type) {
	case *value.Int:
		return x.V
	case *value.Dur:
		return x.Ms
	case *value.Member:
		return int64(x.Index)
	case *value.Bool:
		if x.V {
			return 1
		}
	}
	return 0
}

// spansOf is the values of lo..hi for which a holds, as spans; false for an operator the domain does not order (a Bool's).
func spansOf(a against, lo, hi int64) ([]span, bool) {
	_, isBool := a.c.(*value.Bool)
	if isBool && a.op != OpEq && a.op != OpNe {
		return nil, false
	}
	c := ordinal(a.c)
	below, above := span{lo: lo, hi: c - 1}, span{lo: c + 1, hi: hi}
	if c == math.MinInt64 {
		below = noValue()
	}
	if c == math.MaxInt64 {
		above = noValue()
	}
	return clipped(spanForms[a.op](below, span{lo: c, hi: c}, above), lo, hi), true
}

// clipped is ss within lo..hi, empty spans dropped.
func clipped(ss []span, lo, hi int64) []span {
	var out []span
	for _, s := range ss {
		s = span{lo: max(s.lo, lo), hi: min(s.hi, hi)}
		if !s.empty() {
			out = append(out, s)
		}
	}
	return out
}

// covers reports ss holding every integer of lo..hi.
func covers(ss []span, lo, hi int64) bool {
	slices.SortFunc(ss, func(a, b span) int { return cmp.Compare(a.lo, b.lo) })
	next := lo // the least value not yet covered
	for _, s := range ss {
		if s.lo > next {
			return false
		}
		if s.hi >= hi {
			return true
		}
		next = max(next, s.hi+1)
	}
	return false
}

// disjoint reports no integer in both a and b.
func disjoint(a, b []span) bool {
	for _, x := range a {
		for _, y := range b {
			if max(x.lo, y.lo) <= min(x.hi, y.hi) {
				return false
			}
		}
	}
	return true
}

// equalityDecides reports two `==` or `!=` comparisons over a type of unbounded values deciding a chain of op: `x != a or x != b` with a ≠ b, `x == a or x != a`; `x == a and x == b` with a ≠ b, `x == a and x != a`.
func equalityDecides(op Op, a, b against) bool {
	if !equality(a.op) || !equality(b.op) {
		return false
	}
	eq, mixed := value.Equal(a.c, b.c), a.op != b.op
	if mixed {
		return eq
	}
	return !eq && (a.op == OpNe) == (op == OpOr)
}

// equality reports `==` and `!=`.
func equality(op Op) bool { return op == OpEq || op == OpNe }

// casePair is a and b as two variant tests of one read.
func (t *translator) casePair(a, b PExpr) (x, y *IsCase, ok bool) {
	x, okX := a.(*IsCase)
	y, okY := b.(*IsCase)
	return x, y, okX && okY && t.testedRead(x.X) && t.sameNode(x.X, y.X)
}

// casesDecide reports two variant tests deciding a chain of op, each `==` on the case kind: of two different cases, an `and` is false, and an `or` true when the variant has no other case.
func casesDecide(op Op, x, y *IsCase) bool {
	if x.Case == y.Case {
		return false
	}
	if op == OpAnd {
		return true
	}
	v, isVariant := x.X.Type().Named.(*Variant)
	return isVariant && covers([]span{{lo: int64(x.Case), hi: int64(x.Case)}, {lo: int64(y.Case), hi: int64(y.Case)}}, 0, int64(len(v.Cases))-1)
}
