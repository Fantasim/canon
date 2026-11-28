package progen_test

import (
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// listType is a list parameter's type: `[T]` of a scalar or a sized Int, now and then counted.
func (g *fgen) listType() ftype {
	t := ftype{kind: progen.Pick(g.r, listKinds), list: true}
	switch {
	case t.kind == fkEnum:
		t.enum = g.r.Intn(len(g.p.enums))
	case t.kind == fkInt && g.r.OneIn(sizedElemOneIn):
		s := progen.Pick(g.r, sizedInts)
		t.sized, t.lo, t.hi = s.name, s.lo, s.hi
	}
	if g.r.OneIn(countOneIn) {
		t.cnt = true
		t.clo = int64(g.r.Intn(maxCountLo + 1))
		t.chi = t.clo + 1 + int64(g.r.Intn(maxCountSpan))
	}
	return t
}

// listOf is a list variable of t's element type in scope, or nil (CONFORMANCE.md §2.2's E9001 list).
func (g *fgen) listOf(t ftype) *fnode {
	var vs []fvar
	for _, v := range g.lists {
		if v.ty.elem() == t.elem() {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		return nil
	}
	v := progen.Pick(g.r, vs)
	n := leaf(t, v.name, true)
	n.decl = v.ty
	return n
}

// prodListLen is `xs.len()`.
func prodListLen(g *fgen, t ftype, _ int) *fnode {
	if len(g.lists) == 0 {
		return nil
	}
	return g.node(t, tagListLen, progen.Pick(g.r, g.lists).name+".len()")
}

// prodListIndex is `xs[i]` on a list of t's kind (E4002 unless -len <= i < len), i a small
// literal or any Int; a sized element keeps its type.
func prodListIndex(g *fgen, t ftype, depth int) *fnode {
	var vs []fvar
	for _, v := range g.lists {
		if v.ty.kind == t.kind && (t.kind != fkEnum || v.ty.enum == t.enum) {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		return nil
	}
	v := progen.Pick(g.r, vs)
	i := g.expr(intType, depth-1)
	if g.r.OneIn(2) {
		i = leaf(intType, strconv.Itoa(g.r.Intn(2*indexSpan+1)-indexSpan), false)
	}
	return typed(g.node(t, tagListIndex, v.name+"[%s]", i), v.ty.elem())
}

// listValue is a test list: its length inside the count refinement, its elements test values.
func (g *fgen) listValue(t ftype) string {
	lo, hi := int64(0), int64(maxListLen)
	if t.cnt {
		lo, hi = t.clo, t.chi
	}
	n := lo + int64(g.r.Intn(int(hi-lo+1)))
	parts := make([]string, n)
	for i := range parts {
		parts[i] = g.value(t.elem())
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
