package ir

import (
	"strconv"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// bindOnce is body over n, an operand body tests then reads: n itself when a leaf, which evaluates nothing, else a Let binding a fresh name to n, evaluated once and before body (CONFORMANCE.md §2.3's evaluation order; DECISIONS 525 (D-OPTPARAM)).
func (t *translator) bindOnce(n PExpr, body func(PExpr) PExpr) PExpr {
	if leaf(n) {
		return body(n)
	}
	name := t.bindName()
	b := body(&LocalRef{T: n.Type(), Name: name})
	return &Let{T: b.Type(), Name: name, Value: n, Body: b}
}

// bindStmt is bindOnce for a statement's operand: a LetStmt binding a fresh name to n, which the enclosing block writes before the statement (block), and a reference to it; n itself when a leaf.
func (t *translator) bindStmt(n PExpr) PExpr {
	if leaf(n) {
		return n
	}
	name := t.bindName()
	t.pre = append(t.pre, &LetStmt{Name: name, Value: n})
	return &LocalRef{T: n.Type(), Name: name}
}

// bindName is a bound operand's name: boundStem numbered from 1, past every name of fnNames and its Go optional twin (`<name>Ok`).
func (t *translator) bindName() string {
	if t.names == nil {
		t.names = t.fnNames()
	}
	for {
		t.binds++
		name := boundStem + strconv.Itoa(t.binds)
		if !t.names[name] && !t.names[name+goOKSuffix] {
			return name
		}
	}
}

// fnNames are the names a bound operand must not take: every name the fn's declaration writes (its parameters, locals, and the fields, methods, functions and members it names) and the fields of self, which a copy reads under their own names; every other read's name holds `_` or is a parameter's (CONFORMANCE.md §2.3), and boundStem's names hold none.
func (t *translator) fnNames() map[string]bool {
	out := map[string]bool{}
	syntax.Inspect(t.site.decl, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.Ident:
			out[x.Name] = true
		case *syntax.IdentExpr:
			out[x.Name] = true
		}
		return true
	})
	if t.site.recv != nil {
		for _, f := range ownFields(t.site.recv) {
			out[f.Name] = true
		}
	}
	return out
}

// presentWidth is the optional n at the other float width (CONFORMANCE.md §2.3; DECISIONS 525 (D-OPTPARAM), 534): none stays none, a present value converts (rounding, E3202 there, when it narrows) and is wrapped, n evaluated once.
func (t *translator) presentWidth(n PExpr, conv *check.Conversion) PExpr {
	to := t.s.ref(conv.To)
	if _, isNone := n.(*NoneLit); isNone {
		return &NoneLit{T: to}
	}
	return t.bindOnce(n, func(v PExpr) PExpr {
		present := &Wrap{T: to, X: t.widthConv(presentValue(v), conv.Inner)}
		return &If{T: to, Cond: t.isNone(v), Then: &NoneLit{T: to}, Else: present}
	})
}

// widthCoalesce is `x ?? y` whose left, no read (optionalOperand), changes float width once present (CONFORMANCE.md §2.3): no Coalesce, whose X keeps its optional type, but If(IsNone(x), y, Convert(Unwrap(x))), the converted value wrapped when the `??` is optional; x evaluated once, first, and y only when x is none.
func (t *translator) widthCoalesce(x, y PExpr, width *check.Conversion, ty TypeRef) PExpr {
	return t.bindOnce(x, func(v PExpr) PExpr {
		present := t.widthConv(presentValue(v), width)
		if ty.Kind == types.Optional {
			present = &Wrap{T: ty, X: present}
		}
		return &If{T: ty, Cond: t.isNone(v), Then: y, Else: present}
	})
}

// isNone is the absence test of the optional x, a leaf.
func (t *translator) isNone(x PExpr) PExpr { return &IsNone{T: t.s.ref(types.BoolType), X: x} }

// presentValue is the value of the optional x where it is present, a leaf.
func presentValue(x PExpr) PExpr {
	ty := x.Type()
	if ty.Elem != nil {
		ty = *ty.Elem
	}
	return &Unwrap{T: ty, X: x}
}

// readMark is how many reads and read uses the translator holds.
type readMark struct{ reads, uses int }

// mark is the reads and read uses held now.
func (t *translator) mark() readMark { return readMark{reads: len(t.order), uses: len(t.uses)} }

// folded translates f, code a fold drops, for its findings alone: what it reads is no read of the fn (a pure function parameter no body uses).
func (t *translator) folded(f func()) {
	m := t.mark()
	f()
	t.dropReads(m)
}

// dropReads forgets the reads and read uses registered since m.
func (t *translator) dropReads(m readMark) {
	for _, pr := range t.order[m.reads:] {
		delete(t.reads, readKey(pr.read))
	}
	for _, u := range t.uses[m.uses:] {
		delete(t.refReads, u.ref)
	}
	t.order, t.uses = t.order[:m.reads], t.uses[:m.uses]
}
