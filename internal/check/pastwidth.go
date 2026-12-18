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
	b, opt := sizedOf(j)
	if b == nil {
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

// sizedOf is the sized integer t is, or holds as an optional's value, and whether it is optional; nil for any other type.
func sizedOf(t types.Type) (*types.Basic, bool) {
	opt := false
	if o, ok := t.Base().(*types.OptionalType); ok {
		t, opt = o.Elem, true
	}
	b, ok := t.Base().(types.Basic)
	if !ok || b.K != types.Int || b == types.IntType {
		return nil, false
	}
	return &b, opt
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

// leafInts are the integer literals among e's results, through ifs, matches and `??`, which a binding checks (DECISIONS 572).
func leafInts(e syntax.Expr) []*big.Int {
	switch x := inner(e).(type) {
	case *syntax.IfExpr:
		return leafIntsOf(ifResults(x))
	case *syntax.MatchExpr:
		arms := make([]syntax.Expr, len(x.Arms))
		for i, a := range x.Arms {
			arms[i] = a.Body
		}
		return leafIntsOf(arms)
	case *syntax.BinaryExpr:
		if x.Op == syntax.TokCoalesce {
			return leafIntsOf([]syntax.Expr{x.X, x.Y})
		}
	}
	return valueInts([]syntax.Expr{e})
}

// leafIntsOf is leafInts over several expressions.
func leafIntsOf(es []syntax.Expr) []*big.Int {
	var out []*big.Int
	for _, e := range es {
		out = append(out, leafInts(e)...)
	}
	return out
}

// concatPast is l, the list `[S] + y` gives, its element Int when y is a list literal holding a literal past it (DECISIONS 704).
func concatPast(y syntax.Expr, l types.Type) types.Type {
	lit, isLit := inner(y).(*syntax.ListLit)
	list, isList := l.Base().(*types.ListType)
	if !isLit || !isList {
		return l
	}
	if elem := pastWidth(list.Elem, leafIntsOf(lit.Elems)); elem != list.Elem {
		return &types.ListType{Elem: elem}
	}
	return l
}

// rightOther is the type the right operand of e is checked against: tx, a list widened past its width for `[S] + [...]`.
func rightOther(e *syntax.BinaryExpr, tx types.Type) types.Type {
	if e.Op != syntax.TokPlus {
		return tx
	}
	return concatPast(e.Y, tx)
}
