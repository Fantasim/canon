package tsgen

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binModel is TypeScript's fixed model of the V8 heap (ADR-0028 §8 D4): a value slot tsSlotBytes, an object tsObjectBytes plus a slot per property, an array tsArrayBytes plus a slot per element, every row object holding every property. most is the most bytes it charges per encoded byte so far, rounded up; seen the classes met.
type binModel struct {
	most int
	seen map[any]bool
}

// allocPerByte is S of value v (BINARY.md §7, CODEGEN.md §8.3): the most bytes an element its type can hold costs in the heap model, its slot included, per byte the format writes it in at least, a bit counting as an eighth; opening a file of n bytes and building every row allocates at most n × S.
func (g *gen) allocPerByte(v *ir.Value) int {
	m := &binModel{seen: map[any]bool{}}
	switch {
	case v.Type.Kind == types.Table && v.Type.Elem != nil:
		m.class(v.Type.Elem.Named, rowProps, 0)
	case v.Type.Kind == types.List && v.Type.Elem != nil:
		m.visit(*v.Type.Elem)
	default:
		m.visit(v.Type)
	}
	return m.most
}

// element weighs an element of mem bytes, its slot excluded, written in at least bits bits.
func (m *binModel) element(mem, bits int) {
	if bits > 0 {
		m.most = max(m.most, ((tsSlotBytes+mem)*bitsPerByte+bits-1)/bits)
	}
}

// visit weighs every element a value of t can hold, t itself included.
func (m *binModel) visit(t ir.TypeRef) {
	mem, bits := m.size(t)
	m.element(mem, bits)
	switch t.Kind {
	case types.Record, types.Variant:
		m.class(t.Named, 0, 0)
	case types.Case:
		if t.Case != nil {
			m.class(t.Case, 1, 0)
		}
	case types.Optional, types.List, types.Table, types.Map, types.DepMap, types.LitUnion:
		m.holds(t)
	case types.TypeApp:
		if d, ok := t.Named.(*ir.Dependent); ok {
			for _, b := range d.Branches {
				m.visit(b.Type)
			}
		}
	default:
	}
}

// holds weighs the elements a collection, an optional or a union holds: an absent optional element or a Bool element is one bit.
func (m *binModel) holds(t ir.TypeRef) {
	if t.Elem != nil {
		if e := t.Elem.Kind; e == types.Bool || e == types.Optional {
			m.element(0, 1)
		}
		m.visit(*t.Elem)
	}
	if t.Key != nil {
		m.visit(*t.Key)
	}
}

// class weighs a record, a variant's cases or a case, extra properties more (a row's id and retired) and extra bits more (a case's ordinal), and every element its fields and stored fns hold.
func (m *binModel) class(named any, extra, bits int) {
	if v, ok := named.(*ir.Variant); ok {
		for _, c := range v.Cases {
			m.class(c, 1, bitsPerByte)
		}
		return
	}
	if m.seen[named] {
		return
	}
	m.seen[named] = true
	mem, min := m.body(named, extra)
	m.element(mem, min+bits)
	m.members(classOf(named))
}

// members weighs every element a record's or case's fields and stored fns hold: an absent optional or a Bool field, or a lookup's Bool or optional cell, is one bit.
func (m *binModel) members(fields []*ir.Field, fns []*ir.ExportFn) {
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		if f.Optional || f.Type.Kind == types.Bool {
			m.element(0, 1)
		}
		m.visit(f.Type)
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		if r := fn.Result.Kind; len(fn.Params) > 0 && (r == types.Bool || r == types.Optional) {
			m.element(0, 1)
		}
		m.visit(fn.Result)
	}
}

// classOf is a record's or case's fields and export fns.
func classOf(named any) ([]*ir.Field, []*ir.ExportFn) {
	switch x := named.(type) {
	case *ir.Record:
		return x.Fields, x.Methods
	case *ir.Case:
		return x.Fields, x.Methods
	}
	return nil, nil
}

// body is a record's or case's smallest value: its object, extra properties more, every present field's own allocation; and its bits, its bit area and every field it cannot leave out.
func (m *binModel) body(named any, extra int) (mem, bits int) {
	fields, fns := classOf(named)
	plan := binwire.PlanOf(fields, fns)
	props := extra
	bits = (plan.Bits + bitsPerByte - 1) / bitsPerByte * bitsPerByte
	for _, f := range fields {
		if f.Input != nil || f.Optional && f.Type.Kind == types.Never {
			continue
		}
		props++
		if !f.Optional && f.Type.Kind != types.Bool {
			fm, fb := m.size(f.Type)
			mem, bits = mem+fm, bits+fb
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			props++
		}
	}
	return mem + tsObjectBytes + props*tsSlotBytes, bits
}

// size is a value of t's own allocation, its slot excluded, and the fewest bits it is written in: a list's or table's empty array, a map's object, a dependent value's `{ branch, value }`, a record's body.
func (m *binModel) size(t ir.TypeRef) (mem, bits int) {
	switch t.Kind {
	case types.List, types.Table:
		return tsArrayBytes, bitsPerByte
	case types.Map, types.DepMap:
		return tsObjectBytes, bitsPerByte
	case types.Float:
		if t.Bits == float32Bits {
			return 0, float32Bits
		}
		return 0, float64Bits
	case types.Record:
		if m.seen[t.Named] {
			return tsObjectBytes, bitsPerByte
		}
		return m.body(t.Named, 0)
	case types.TypeApp:
		return tsObjectBytes + branchProps*tsSlotBytes, bitsPerByte
	default:
		return 0, bitsPerByte
	}
}

// binDeepValues reports emitted values whose data can nest past 512 levels (BINARY.md §7): a type that holds itself, or one deeper than that; only their readers count levels.
func (g *gen) binDeepValues() bool {
	for _, v := range g.emitted {
		if binDepth(v.Type, map[any]bool{}) >= binwire.MaxDepth {
			return true
		}
	}
	return false
}

// binDepth is the most levels below a value of t (BINARY.md §7), binwire.MaxDepth for a type that holds itself.
func binDepth(t ir.TypeRef, open map[any]bool) int {
	var named any = t.Named
	if t.Case != nil {
		named = t.Case
	}
	if open[named] && named != nil {
		return binwire.MaxDepth
	}
	switch t.Kind {
	case types.Record, types.Case:
		open[named] = true
		defer delete(open, named)
		fields, fns := classOf(named)
		return 1 + classDepth(fields, fns, open)
	case types.Variant:
		return variantDepth(t, open)
	case types.Optional, types.LitUnion:
		return binDepth(*t.Elem, open)
	case types.List, types.Table, types.Map, types.DepMap:
		return 1 + max(binDepth(*t.Elem, open), keyDepth(t, open))
	case types.TypeApp:
		return 1 + armsDepth(t, open)
	default:
		return 0
	}
}

// classDepth is the most levels below a field or stored fn of a record or case, a lookup's cells two below it.
func classDepth(fields []*ir.Field, fns []*ir.ExportFn, open map[any]bool) int {
	most := 0
	for _, f := range fields {
		most = max(most, binDepth(f.Type, open))
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			most = max(most, binDepth(fn.Result, open)+len(fn.Params))
		}
	}
	return most
}

func variantDepth(t ir.TypeRef, open map[any]bool) int {
	v, _ := t.Named.(*ir.Variant)
	most := 0
	for _, c := range v.Cases {
		most = max(most, binDepth(ir.TypeRef{Kind: types.Case, Named: v, Case: c}, open))
	}
	return most
}

func keyDepth(t ir.TypeRef, open map[any]bool) int {
	if t.Key == nil {
		return 0
	}
	return binDepth(*t.Key, open)
}

func armsDepth(t ir.TypeRef, open map[any]bool) int {
	d, _ := t.Named.(*ir.Dependent)
	most := 0
	for _, b := range d.Branches {
		most = max(most, binDepth(b.Type, open))
	}
	return most
}
