package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// recordValue is a value of a buildable record type where CONFORMANCE.md §2.6 allows one, the returned value (top) or a field of a record literal there: a record literal, a record path of self or of a structured parameter copied, `none`, or at the top an `if` whose branches are such values; anything else is E9001 `record` (DECISIONS 527 (D-RECRESULT)).
func (t *translator) recordValue(e syntax.Expr, top bool) PExpr {
	e = syntax.Unparen(e)
	if n, done := t.exprs[e]; done {
		return n
	}
	var n PExpr
	switch x := e.(type) {
	case *syntax.BraceLit:
		n = t.recordLit(x, x)
	case *syntax.TypedLit:
		n = t.recordLit(x, x.Lit)
	case *syntax.NoneLit:
		n = t.none(x)
	case *syntax.IfExpr:
		if !top {
			n = t.refuseRecord(x)
			break
		}
		n = t.recordIf(x, t.typ(x))
	default:
		n = t.copyOf(e)
	}
	if n != nil {
		n = t.convert(e, n)
	}
	t.exprs[e] = n
	return n
}

// recordIf is a returned `if` expression whose branches are record values.
func (t *translator) recordIf(x *syntax.IfExpr, ty TypeRef) PExpr {
	cond := t.expr(x.Cond)
	var then, els PExpr
	if x.Then != nil {
		then = t.typedNone(t.recordValue(x.Then.X, true), ty)
	}
	switch {
	case x.ElseIf != nil:
		els = t.recordIf(x.ElseIf, ty)
	case x.Else != nil:
		els = t.typedNone(t.recordValue(x.Else.X, true), ty)
	}
	if !present(cond, then, els) {
		return nil
	}
	return &If{T: ty, Cond: cond, Then: then, Else: els}
}

// typedNone is n, a `none` there typed want.
func (t *translator) typedNone(n PExpr, want TypeRef) PExpr {
	if nl, isNone := n.(*NoneLit); isNone && nl.T.Kind == types.None {
		return &NoneLit{T: want}
	}
	return n
}

// refuseRecord is E9001 `record` at a record value outside the places that build one, its operands still translated (decision 194).
func (t *translator) refuseRecord(e syntax.Expr) PExpr {
	t.refuseAs(e, diag.E9001.AtRecord)
	t.scanChildren(e)
	return nil
}

// recordLit is a record literal (typed or not): its written fields in the order written, each at its field's type, a spread E9001 `record`, a field omitted whose default is computed E9001 `default` (CONFORMANCE.md §2.6).
func (t *translator) recordLit(e syntax.Expr, lit *syntax.BraceLit) PExpr {
	ty := t.s.info.Types[e]
	if ty == nil {
		t.broken = true
		return nil
	}
	inner, _ := unwrapOptional(ty)
	rec := structuredRecord(inner)
	if rec == nil || t.s.info.Literals[lit] != check.LitRecord || len(lit.Clauses) > 0 {
		return t.refuseRecord(e)
	}
	out := &RecordLit{T: t.s.ref(inner)}
	ok := true
	for _, item := range lit.Items {
		f := t.recordItem(item, rec)
		ok = ok && f != nil
		if f != nil {
			out.Fields = append(out.Fields, *f)
		}
	}
	t.computedDefaults(e, rec, out.Fields)
	if !ok {
		return nil
	}
	return out
}

// recordItem is one written field at its field's type, a record one a record value; nil for a spread or a refused value.
func (t *translator) recordItem(item syntax.BraceItem, rec *types.RecordType) *RecordField {
	it, isField := item.(*syntax.FieldItem)
	if !isField {
		t.refuseAs(item, diag.E9001.AtRecord)
		t.within(func() { t.scanStmt(item) })
		return nil
	}
	f := (*types.Field)(nil)
	if it.Name != nil {
		f = fieldNamed(rec.Fields, it.Name.Name)
	}
	if f == nil {
		t.broken = true
		return nil
	}
	if t.bigintUse(it, bigField(f), rec.Name+qnameSep+f.Name) { // a store into the field (DECISIONS 595)
		t.within(func() { t.expr(it.Value) })
		return nil
	}
	want := t.s.ref(f.Type)
	var x PExpr
	if inner, _ := unwrapOptional(f.Type); structuredRecord(inner) != nil {
		x = t.typedNone(t.recordValue(it.Value, false), want)
	} else {
		x = t.exprAs(it.Value, want)
	}
	if x == nil {
		return nil
	}
	return &RecordField{Index: f.Index, X: x}
}

// computedDefaults is E9001 `default` for each field the literal omits whose default reads other fields: the make hook takes a value for it, and none is written (CONFORMANCE.md §2.6).
func (t *translator) computedDefaults(e syntax.Expr, rec *types.RecordType, written []RecordField) {
	built := t.s.record(rec)
	for i, f := range built.Fields {
		if !f.Computed || slices.ContainsFunc(written, func(w RecordField) bool { return w.Index == i }) {
			continue
		}
		name := f.Name
		t.report(t.file.Span(e), func(sp source.Span) *diag.Builder { return diag.E9001.AtDefault(sp, sp, t.site.label, name) })
	}
}

// copyOf is a record path of self or of a structured parameter copied field by field: an optional path its presence, then the copy wrapped, else none; anything else is E9001 `record`.
func (t *translator) copyOf(e syntax.Expr) PExpr {
	rp, isPath := t.pathOf(e)
	if !isPath {
		return t.refuseRecord(e)
	}
	pr := t.fieldRead(e, rp)
	if pr == nil {
		return nil
	}
	rec := structuredRecord(pr.elem)
	if rec == nil {
		return t.refuseRecord(e)
	}
	c := t.copyRecord(pr, rec, e)
	if c == nil || !pr.read.Optional || !optionalType(t.s.info.Types[e]) {
		return c
	}
	opt := TypeRef{Kind: types.Optional, Elem: &c.(*RecordLit).T}
	return &If{T: opt, Cond: t.presenceRef(pr, e), Then: &Wrap{T: opt, X: c}, Else: &NoneLit{T: opt}}
}

// copyRecord copies rec's fields from the path pr, in declaration order: a scalar its read (unwrapped where the path is known present), an optional scalar its optional read, a record its copy, an optional record an If on its presence; a field of another type, met only below a refused result (E9004), refuses the copy.
func (t *translator) copyRecord(pr *pendingRead, rec *types.RecordType, at syntax.Expr) PExpr {
	if slices.Contains(pr.through, rec) { // a record reaching itself, refused as the result (E9004 `field`)
		t.refused = true
		return nil
	}
	out := &RecordLit{T: t.s.ref(rec), Copy: true}
	for _, f := range rec.Fields {
		leaf := pr.child(f)
		leaf.through = append(slices.Clone(pr.through), rec)
		x := t.copyField(leaf, at)
		if x == nil {
			t.refused = true
			return nil
		}
		out.Fields = append(out.Fields, RecordField{Index: f.Index, X: x})
	}
	return out
}

// copyField is one field of a copy, leaf the path to it.
func (t *translator) copyField(leaf *pendingRead, at syntax.Expr) PExpr {
	ty, optional := unwrapOptional(leaf.field.Type)
	sub := structuredRecord(ty)
	switch {
	case sub != nil && optional:
		c := t.copyRecord(leaf, sub, at)
		if c == nil {
			return nil
		}
		opt := t.s.ref(leaf.field.Type)
		return &If{T: opt, Cond: t.presenceRef(leaf, at), Then: &Wrap{T: opt, X: c}, Else: &NoneLit{T: opt}}
	case sub != nil:
		return t.copyRecord(leaf, sub, at)
	case !portableScalar(ty):
		return nil
	case t.unreadable(leaf):
		t.badRead(at, leaf.shown, leaf.elem)
		return nil
	case t.bigintUse(at, bigField(leaf.field), leaf.shown): // a copy uses each field it copies (DECISIONS 595)
		return nil
	}
	p := t.register(leaf, at)
	ref := t.readRef(p)
	if p.read.Optional && !optional {
		return &Unwrap{T: p.read.Type, X: ref} // below a presence test or a narrowing
	}
	return ref
}

// child is the path to field f below pr: optional when f or a step above it is.
func (pr *pendingRead) child(f *types.Field) *pendingRead {
	ty, optional := unwrapOptional(f.Type)
	return &pendingRead{
		read:  &Read{Param: pr.read.Param, Path: append(slices.Clone(pr.read.Path), f.Name), Optional: pr.read.Optional || optional},
		key:   append(slices.Clone(pr.key), f.Index),
		elem:  ty,
		field: f,
		shown: pr.shown + qnameSep + f.Name,
	}
}

// literalRecord is a brace or typed literal outside a returned record: a record there is E9001 `record`, a comprehension E9001 (`list` over a list), any other collection literal E9001.
func (t *translator) literalRecord(e syntax.Expr) PExpr {
	lit, _ := e.(*syntax.BraceLit)
	if tl, isTyped := e.(*syntax.TypedLit); isTyped {
		lit = tl.Lit
	}
	switch {
	case lit != nil && len(lit.Clauses) > 0:
		t.comprehension(e, lit, lit.Clauses)
		return nil
	case lit != nil && t.s.info.Literals[lit] == check.LitRecord:
		return t.refuseRecord(e)
	}
	t.refuse(e)
	t.scanChildren(e)
	return nil
}
