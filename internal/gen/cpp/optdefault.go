package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The text of opt_t's constructor, which stores the defaults no member initialiser can write (CODEGEN.md §5.4, §7.2; DECISIONS 623).
var (
	//go:embed text/opt_ctor.txt
	optCtorText string
)

// optCtors define, after the hooks, the opt_t constructor of each class holding an optional whose default holds a record or a variant: it stores each such default through its setter, built by the hooks, so the optional starts present (CODEGEN.md §5.4, §7.2).
func (g *gen) optCtors() {
	for _, c := range g.classes {
		if c.rec == nil && c.cs == nil {
			continue
		}
		var body strings.Builder
		for _, m := range g.optMembers(c) {
			if m.ctor != nil {
				leave := g.enter(c.canonName() + qnameSep + m.canon)
				g.fromGlobal(func() {
					fmt.Fprintf(&body, declFormatLine+newline, ir.CppSetPrefix+m.canon+fmt.Sprintf(parenFormat, g.builtValue(m.t, m.ctor)))
				})
				leave()
			}
		}
		if body.Len() > 0 {
			g.h.textf(0, optCtorText, g.className(c), ir.CppOptClass, indented(body.String(), 1))
			g.h.blank()
		}
	}
}

// builtValue is constant v of type t as an expression: a record, a variant's case and a list or map holding them built through their owners' hooks, from the global namespace when g.qualify is set; any other constant as its literal; none as std::nullopt (CODEGEN.md §5.14).
func (g *gen) builtValue(t ir.TypeRef, v value.Value) string {
	switch {
	case absent(v):
		return cppNullopt
	case t.Kind == types.Optional && t.Elem != nil:
		return g.builtValue(*t.Elem, v)
	case !ir.HoldsRecordValue(v):
		return g.element(t, v)
	}
	switch x := v.(type) {
	case *value.Record:
		if t.Kind == types.Variant {
			return g.caseValue(t, x)
		}
		return g.recordValue(t, x)
	case *value.List:
		return g.listValue(t, x)
	case *value.Map:
		return g.mapValue(t, x)
	}
	return g.element(t, v)
}

// caseValue is a constant of variant t, built through its case's hook.
func (g *gen) caseValue(t ir.TypeRef, r *value.Record) string {
	vt, ok := t.Named.(*ir.Variant)
	ct, isCase := ir.CaseOf(r)
	if !ok || !isCase || ct.Index < 0 || ct.Index >= len(vt.Cases) {
		g.malformed(fmt.Sprintf(valueFormat, r), g.at)
		return cppInvalid
	}
	h := g.written(g.pl.CaseHook(vt, vt.Cases[ct.Index]))
	return g.makeCall(vt.Pkg, h.Name, g.hookArgs(h.Members, r, vt.QName()))
}

// listValue is a constant list holding records or variants: its storage built from its elements, a keyed list's rows with their keys.
func (g *gen) listValue(t ir.TypeRef, l *value.List) string {
	if t.Elem == nil {
		g.malformed(noElem, g.at)
		return cppInvalid
	}
	elems := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		elems[i] = g.builtValue(*t.Elem, e)
	}
	rows := strings.Join(elems, listSep)
	if t.KeyedBy == nil {
		return g.storage(t) + openBrace + rows + closeBrace
	}
	kf := g.keyField(t)
	if kf == nil {
		return cppInvalid // keyField reported the malformed IR
	}
	keys := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		r, _ := e.(*value.Record)
		k, _ := ir.FieldValue(r, kf.Name)
		keys[i] = g.element(kf.Type, k)
	}
	return fmt.Sprintf(fromRowsCallFormat, g.storage(t), fmt.Sprintf(vectorFormat, g.storage(*t.Elem)), rows, strings.Join(keys, listSep))
}

// mapValue is a constant map holding records or variants: a FlatMap built from its entries in insertion order.
func (g *gen) mapValue(t ir.TypeRef, m *value.Map) string {
	if t.Key == nil || t.Elem == nil || len(m.Keys) != len(m.Vals) {
		g.malformed(fmt.Sprintf(valueFormat, m), g.at)
		return cppInvalid
	}
	items := make([]string, len(m.Keys))
	for i, k := range m.Keys {
		items[i] = openBrace + g.builtValue(*t.Key, k) + listSep + g.builtValue(*t.Elem, m.Vals[i]) + closeBrace
	}
	return fmt.Sprintf(fromEntriesFormat, g.storage(t), strings.Join(items, listSep))
}

// hookless reports constant v of type t building a record or case whose hook the emit does not write: in a non-baked emit, one whose loader resolves a ref into a table loaded at run time, so opt_t() cannot build it (CODEGEN.md §5.14).
func (g *gen) hookless(t ir.TypeRef, v value.Value) bool {
	switch x := v.(type) {
	case *value.Record:
		return g.recordHookless(t, x)
	case *value.List:
		return t.Elem != nil && slices.ContainsFunc(x.Elems, func(e value.Value) bool { return g.hookless(*t.Elem, e) })
	case *value.Map:
		return t.Elem != nil && slices.ContainsFunc(x.Vals, func(e value.Value) bool { return g.hookless(*t.Elem, e) })
	}
	return false
}

// recordHookless is hookless for a record or a variant's case: its hook unwritten, or a field's constant hookless.
func (g *gen) recordHookless(t ir.TypeRef, r *value.Record) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	var h ir.CppHook
	switch x := t.Named.(type) {
	case *ir.Record:
		h = g.pl.RecordHook(x)
	case *ir.Variant:
		ct, ok := ir.CaseOf(r)
		if !ok || ct.Index < 0 || ct.Index >= len(x.Cases) {
			return false
		}
		h = g.pl.CaseHook(x, x.Cases[ct.Index])
	default:
		return false
	}
	return !h.Written || slices.ContainsFunc(h.Members, func(m ir.CppHookMember) bool {
		if m.Field == nil {
			return false
		}
		fv, ok := ir.FieldValue(r, m.Field.Name)
		return ok && g.hookless(m.Field.Type, fv)
	})
}
