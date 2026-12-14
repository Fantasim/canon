package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/bin/alloc.txt
	binAllocText string
	//go:embed text/bin/min_row.txt
	binMinRowText string
)

// binSizes writes, in the header's detail namespace, detail::k<T>MinRow of each record the rows of a container are, once, the fewest bytes a row of it encodes in, and detail::k<V>AllocPerByte of each value, the bound S of what reading a file of n bytes allocates, n × S (BINARY.md §7; ADR-0028 §6.8).
func (g *gen) binSizes() {
	if !g.data() || len(g.values) == 0 {
		return
	}
	g.h.line(detailOpen)
	defer func() {
		g.h.line(detailClose)
		g.h.blank()
	}()
	for _, rec := range g.pl.RowRecords() {
		g.h.textf(0, binMinRowText, g.pl.MinRowName(rec), g.binMinClass(rec.Fields, rec.Methods, map[any]bool{rec: true}))
	}
	for _, v := range g.values {
		g.h.textf(0, binAllocText, g.pl.AllocPerByteName(v), strings.Join(g.binAllocTerms(v), listSep))
	}
}

// binMinClass is the fewest bytes a record or case with these fields and functions encodes in: its bit area, then each field and stored result written as a value (BINARY.md §4.5).
func (g *gen) binMinClass(fields []*ir.Field, fns []*ir.ExportFn, seen map[any]bool) int {
	plan := binwire.PlanOf(fields, fns)
	n := presenceBytes(plan.Bits)
	for _, s := range plan.Slots {
		switch {
		case s.Presence >= 0 || s.Value >= 0:
		case s.Field != nil:
			n += g.binMin(s.Field.Type, seen)
		case s.Fn != nil:
			t, _ := resultType(s.Fn.Result)
			n += g.binMin(t, seen)
		}
	}
	return n
}

// binMin is the fewest bytes a value of t encodes in outside a bit area: a float's width, a variant's or a dependent value's ordinal and its smallest case or arm, a record's fields, one byte for every other value; 0 for a class met again, which only an optional or a collection holds (BINARY.md §4).
func (g *gen) binMin(t ir.TypeRef, seen map[any]bool) int {
	switch t.Kind {
	case types.Float:
		return t.Bits / bitsPerByte
	case types.Record:
		rec, ok := t.Named.(*ir.Record)
		if !ok || seen[rec] {
			return 0
		}
		seen[rec] = true
		defer delete(seen, rec)
		return g.binMinClass(rec.Fields, rec.Methods, seen)
	case types.Case:
		if t.Case == nil {
			return 0
		}
		return g.binMinClass(t.Case.Fields, t.Case.Methods, seen)
	case types.Variant, types.TypeApp:
		return 1 + g.binMinArm(t, seen)
	default:
		return 1
	}
}

// binMinArm is the fewest bytes of a variant's case or a dependent value's arm.
func (g *gen) binMinArm(t ir.TypeRef, seen map[any]bool) int {
	least := -1
	consider := func(n int) {
		if least < 0 || n < least {
			least = n
		}
	}
	if v, ok := t.Named.(*ir.Variant); ok && !seen[v] {
		seen[v] = true
		defer delete(seen, v)
		for _, c := range v.Cases {
			consider(g.binMinClass(c.Fields, c.Methods, seen))
		}
	}
	if d, ok := t.Named.(*ir.Dependent); ok {
		for _, b := range d.Branches {
			consider(g.binMin(b.Type, seen))
		}
	}
	return max(least, 0)
}

// binAllocTerms are the sizes whose largest is S: per row, the row's class and its order entry; per element of each collection a value can hold, what reading it allocates (its storage, its key and its first byte's offset while repeats are judged, its index), eight times it for an element written in one bit (BINARY.md §7).
func (g *gen) binAllocTerms(v *ir.Value) []string {
	terms := []string{fmt.Sprintf(binSizeofFormat, g.valueClass(v))}
	if ir.IsContainer(v) {
		terms = []string{fmt.Sprintf(binRowSizeFormat, g.valueElem(v))}
	}
	seen := map[any]bool{}
	root := v.Type
	if root.Elem != nil && v.Type.Kind != types.Record {
		root = *root.Elem
	}
	g.binAllocWalk(root, &terms, seen)
	return terms
}

// binAllocWalk adds the terms of the collections a value of t holds.
func (g *gen) binAllocWalk(t ir.TypeRef, terms *[]string, seen map[any]bool) {
	if seen[t.Named] && t.Named != nil {
		return
	}
	if t.Named != nil {
		seen[t.Named] = true
	}
	for _, sub := range g.binAllocStep(t, terms) {
		g.binAllocWalk(sub, terms, seen)
	}
}

// binAllocStep adds t's own term when it is a collection and is the types a value of t holds, one level down.
func (g *gen) binAllocStep(t ir.TypeRef, terms *[]string) []ir.TypeRef {
	switch {
	case t.Kind == types.List && t.Elem != nil:
		term := g.binElemTerm(*t.Elem, t.KeyedBy != nil)
		if rec, ok := t.Elem.Named.(*ir.Record); ok && t.KeyedBy != nil && len(g.binWireFields(rec)) > 0 { // and its wire text
			term += binWireTermText
		}
		*terms = append(*terms, term)
		return []ir.TypeRef{*t.Elem}
	case (t.Kind == types.Map || t.Kind == types.DepMap) && t.Key != nil && t.Elem != nil:
		term := fmt.Sprintf(binMapTermFormat, g.storage(*t.Key), g.storage(*t.Elem))
		if g.binUnset(*t.Key) {
			term += binWireTermText
		}
		*terms = append(*terms, term, g.binElemTerm(*t.Elem, false))
		return []ir.TypeRef{*t.Key, *t.Elem}
	case t.Kind == types.Table && t.Elem != nil:
		*terms = append(*terms, fmt.Sprintf(binKeyedTermFormat, g.storage(*t.Elem), cppString))
		return []ir.TypeRef{*t.Elem}
	case t.Kind == types.Optional && t.Elem != nil:
		return []ir.TypeRef{*t.Elem}
	}
	return g.binHeld(t)
}

// binElemTerm is what reading one element of type t allocates per byte that writes it: eight times its storage for a Bool or an optional element, its storage and a key's for a keyed list's.
func (g *gen) binElemTerm(t ir.TypeRef, keyed bool) string {
	if t.Kind == types.Bool || t.Kind == types.Optional {
		return fmt.Sprintf(binBitTermFormat, g.storage(t))
	}
	if keyed {
		return fmt.Sprintf(binKeyedTermFormat, g.storage(t), cppString)
	}
	return fmt.Sprintf(binSizeofFormat, g.storage(t))
}

// binHeld are the types a record's, a case's, a variant's or a dependent value's values hold: its fields and stored results, its cases', its arms'.
func (g *gen) binHeld(t ir.TypeRef) []ir.TypeRef {
	var out []ir.TypeRef
	add := func(fields []*ir.Field, fns []*ir.ExportFn) {
		for _, f := range fields {
			out = append(out, f.Type)
		}
		for _, fn := range fns {
			r, _ := resultType(fn.Result)
			out = append(out, r)
		}
	}
	switch n := t.Named.(type) {
	case *ir.Record:
		add(n.Fields, n.Methods)
	case *ir.Variant:
		for _, c := range n.Cases {
			add(c.Fields, c.Methods)
		}
	case *ir.Dependent:
		for _, b := range n.Branches {
			out = append(out, b.Type)
		}
	}
	return out
}
