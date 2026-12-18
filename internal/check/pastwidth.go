package check

import (
	"math/big"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// pastWidth is j, or Int (Int? for an optional j) when j is sized and a literal of vals, all in 64 bits, lies outside it (DECISIONS 704).
func pastWidth(j types.Type, vals []*big.Int) types.Type {
	if j == nil {
		return nil
	}
	b, opt, sized := sizedOf(j)
	if !sized {
		return j
	}
	lo, hi, _ := b.Limits()
	past := false
	for _, v := range vals {
		if !v.IsInt64() { // a literal past 64 bits keeps its finding at the width
			return j
		}
		past = past || !inInt64(v, lo, hi)
	}
	switch {
	case !past:
		return j
	case opt:
		return &types.OptionalType{Elem: types.IntType}
	}
	return types.IntType
}

// sizedOf is the sized integer t is, or holds as an optional's value, whether it is optional, and whether there is one.
func sizedOf(t types.Type) (b types.Basic, opt, sized bool) {
	if o, ok := t.Base().(*types.OptionalType); ok {
		t, opt = o.Elem, true
	}
	b, ok := t.Base().(types.Basic)
	return b, opt, ok && b.K == types.Int && b != types.IntType
}

// valueInts are the integer literals among es, each one itself (parenthesized or negated): those a join checks statically.
func valueInts(es []syntax.Expr) []*big.Int {
	var out []*big.Int
	for _, e := range es {
		if l, ok := valueOf(e).(*syntax.IntLit); ok {
			out = append(out, l.Value)
		}
	}
	return out
}

// leafIntsOf are the integer literals among es's results, through ifs, matches and `??`, which a binding checks (DECISIONS 572).
func leafIntsOf(es []syntax.Expr) []*big.Int {
	var out []*big.Int
	for _, e := range es {
		out = append(out, valueInts(resultLeaves(e))...)
	}
	return out
}
