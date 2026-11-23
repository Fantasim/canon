package check

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// scalarParam is the one parameter whose scalar type tells the rows apart, every other one the same in each (pow's exponent, STDLIB.md §2.2); -1 otherwise.
func scalarParam(rows []row) int {
	n := len(rows[0].sig.params)
	if slices.ContainsFunc(rows, func(r row) bool { return len(r.sig.params) != n || r.sig.variadic }) {
		return -1
	}
	p := -1
	for i := range n {
		same, ok := scalarAt(rows, i)
		switch {
		case !ok || (!same && p >= 0):
			return -1
		case !same:
			p = i
		}
	}
	return p
}

// scalarAt reports whether the rows' parameter i has one name and a scalar type in each, and
// whether that type is the same in each.
func scalarAt(rows []row, i int) (same, ok bool) {
	first := rows[0].sig.params[i]
	same = true
	for _, r := range rows {
		q := r.sig.params[i]
		if _, basic := q.t.(types.Basic); !basic || q.name != first.name {
			return false, false
		}
		same = same && types.Identical(q.t, first.t)
	}
	return same, true
}

// applyScalarRow applies the row the argument at p chooses by its static type, `?` stripped: an integer type or literal the Int row, a float the Float row, any other the first (STDLIB.md §2.2, TYPES.md §12.2, DECISIONS 532).
func (c *checker) applyScalarRow(env *env, bc *builtinCall, fit []row, maps [][]int, p int) types.Type {
	i := slices.Index(maps[0], p)
	e := bc.x.Args[i].Value
	t, own := c.rowArgType(env, e)
	k := 0
	if t != nil {
		k = max(0, slices.IndexFunc(fit, func(r row) bool { return r.sig.params[p].t.Kind() == optBase(t).Kind() }))
	}
	r, m := fit[k], maps[k]
	for j, a := range bc.x.Args {
		if j != i {
			c.bindArg(env, bc, a.Value, r.sig.params[m[j]].t)
		}
	}
	if want := r.sig.params[p].t; own {
		c.accept(env, e, t, want)
	} else {
		c.expr(env, e, want)
	}
	return c.builtinResult(env, bc, r)
}

// rowArgType is the type an argument chooses a row by: Int or Float for literals (DECISIONS 572), synthesized (own) when it types itself, nil when only its context types it.
func (c *checker) rowArgType(env *env, e syntax.Expr) (t types.Type, own bool) {
	if lit, float := literalResults(e); lit && float {
		return types.FloatType, false
	} else if lit {
		return types.IntType, false
	}
	if !c.ownTyped(env, e) {
		return nil, false
	}
	return c.synth(env, e), true
}

// shiftCount is E4109 at a count written as an integer literal, negated or not, outside 0..maxShift; past 64 bits it is E3201's (STDLIB.md §2.5, DECISIONS 537, 460).
func (c *checker) shiftCount(env *env, bc *builtinCall, r row, m []int) {
	for i, a := range bc.x.Args {
		if r.sig.params[m[i]].name == paramN {
			c.shiftLiteral(env, bc.name, a.Value)
		}
	}
}

// shiftLiteral is E4109 at a count e of fn written as an integer literal outside 0..maxShift.
func (c *checker) shiftLiteral(env *env, fn string, e syntax.Expr) {
	lit, isInt := valueOf(e).(*syntax.IntLit)
	if !isInt || !lit.Value.IsInt64() {
		return
	}
	if n := lit.Value.Int64(); n < 0 || n > maxShift {
		c.report(env, diag.E4109.At(env.span(e), fn, n))
	}
}
