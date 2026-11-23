package gogen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
)

// index is `xs[i]`: element i, a negative i counting from the end, E4002 out of range (STDLIB.md §4.1; DECISIONS 526 (D-LISTPARAM)); the element is at the pure type.
func (t *tr) index(x *ir.Index, b *lines) string {
	ops := t.operands([]ir.PExpr{x.X, x.I}, b)
	return t.g.toPure(x.T, t.g.rtCall(indexHelper, ops...))
}

// length is `xs.len()`, an Int (DECISIONS 526 (D-LISTPARAM)).
func (t *tr) length(x *ir.Len, b *lines) string {
	return fmt.Sprintf(lenFormat, t.expr(x.X, b))
}

// forList is `for x in xs`: the list is evaluated once, each element bound at the pure type (CONFORMANCE.md §2.5; DECISIONS 526 (D-LISTPARAM)); the loop is labelled when a break leaves it through a match.
func (t *tr) forList(s *ir.ForList, b *lines) {
	list := t.expr(s.List, b)
	elem, ok := listElem(s.List.Type())
	if !ok {
		t.g.failf(ErrMalformed, forOverFormat, t.g.at)
		return
	}
	frame := &loopFrame{}
	if ir.BreaksInMatch(s.Body) {
		t.labeled++
		frame.label = ir.LoopLabel(t.labeled)
		b.add(labelFormat, frame.label)
	}
	v := t.loopVar(s.Var)
	held := s.Var != "" && t.g.toPure(elem, v) != v
	if held {
		v = t.p.temp(t.g, tempElem)
	}
	if s.Var == "" {
		b.add(rangeBareFormat, list+allCall)
	} else {
		b.add(rangeOpenFormat, v, list+allCall)
	}
	t.loops = append(t.loops, frame)
	t.branch(func(inner *lines) { t.listBody(s, elem, v, held, inner) }, b)
	t.loops = t.loops[:len(t.loops)-1]
	b.add(closeBrace)
}

// listBody binds the loop variable to the element, converted to the pure type when the list holds a narrower one, then runs the body.
func (t *tr) listBody(s *ir.ForList, elem ir.TypeRef, v string, held bool, inner *lines) {
	sc := t.scopes[len(t.scopes)-1]
	if s.Var != "" && !held {
		sc.lets = append(sc.lets, &binding{canon: s.Var, local: v})
	}
	if s.Var != "" && held {
		local := t.p.plan.Locals[s.Var]
		inner.add(defineFormat, local, t.g.toPure(elem, v))
		sc.lets = append(sc.lets, &binding{canon: s.Var, local: local, at: len(inner.l)})
	}
	t.block(s.Body, inner)
}

// listElem is the element type of a list.
func listElem(t ir.TypeRef) (ir.TypeRef, bool) {
	if t.Elem == nil {
		return ir.TypeRef{}, false
	}
	return *t.Elem, true
}
