package tsgen

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binModel is TypeScript's model of the V8 heap (ADR-0028 §8 D4), each number an upper bound measured in V8 (bin_heap_test.go): a value slot tsSlotBytes; an object literal tsLiteralBytes, an object built by adds (Object.fromEntries, a spread) tsAddedBytes; an array of exactly its length tsArrayBytes plus a slot per element; a CanonMap tsMapBytes plus tsMapEntrySlots slots per entry; every row object holding every property. most is the most bytes it charges per encoded byte so far, rounded up; seen the classes met; g the file, which says how a row is built.
type binModel struct {
	most int
	seen map[any]bool
	g    *gen
}

// tsLiteralBytes is a frozen object literal of props properties: tsObjectMin and a slot each while V8 keeps them in the object (up to tsLiteralProps), then a dictionary's tsDictPropSlots slots each.
func tsLiteralBytes(props int) int {
	slots := 1
	if props > tsLiteralProps {
		slots = tsDictPropSlots
	}
	return tsObjectMin + props*slots*tsSlotBytes
}

// tsAddedBytes is a frozen object of props properties added one by one (Object.fromEntries, a spread): tsObjectMin and tsAddedPropSlots slots each up to tsFastProps, then a dictionary's tsDictPropSlots.
func tsAddedBytes(props int) int {
	slots := tsAddedPropSlots
	if props > tsFastProps {
		slots = tsDictPropSlots
	}
	return tsObjectMin + props*slots*tsSlotBytes
}

// allocPerByte is S of value v (BINARY.md §7, CODEGEN.md §8.3): the most bytes an element its type can hold costs in the heap model, its slot included, per byte the format writes it in at least, a bit counting as an eighth; opening a file of n bytes and building every row allocates at most n × S. A row also takes a slot in `all` and is written in its 4-byte rowEnd, which a row of no byte of its own is charged against.
func (g *gen) allocPerByte(v *ir.Value) int {
	m := &binModel{seen: map[any]bool{}, g: g}
	if v.Type.Kind == types.Table && v.Type.Elem != nil {
		mem, bits := m.body(v.Type.Elem.Named, rowProps)
		m.element(mem+tsSlotBytes, bits+rowEndBits)
		m.class(v.Type.Elem.Named, rowProps, 0)
		return m.most
	}
	row := v.Type
	if v.Type.Kind == types.List && v.Type.Elem != nil {
		row = *v.Type.Elem
	}
	mem, bits := m.size(row)
	m.element(mem+tsSlotBytes, bits+rowEndBits)
	m.visit(row)
	return m.most
}

// element weighs an element of mem bytes, its slot excluded, written in at least bits bits.
func (m *binModel) element(mem, bits int) {
	if bits > 0 {
		m.most = max(m.most, ((tsSlotBytes+mem)*bitsPerByte+bits-1)/bits)
	}
}

// present weighs a present optional value of t: its own allocation in its presence bit and its bits, so that a value of no byte (ir.ZeroSize) is charged against that bit.
func (m *binModel) present(t ir.TypeRef) {
	mem, bits := m.size(t)
	m.element(mem, 1+bits)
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
	case types.Optional:
		if t.Elem != nil {
			m.present(*t.Elem)
		}
		m.holds(t)
	case types.Map, types.DepMap:
		m.entries(t)
		m.holds(t)
	case types.List, types.Table, types.LitUnion:
		m.holds(t)
	case types.TypeApp:
		m.arms(t)
	default:
	}
}

// arms weighs each arm of a dependent value: its `{ branch, value }` and the arm's value in its tag and the value's bits, then every element the arm's value holds.
func (m *binModel) arms(t ir.TypeRef) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return
	}
	for _, b := range d.Branches {
		mem, bits := m.size(b.Type)
		m.element(tsLiteralBytes(branchProps)+mem, bitsPerByte+bits)
		m.visit(b.Type)
	}
}

// entries weighs a map's entry: its tsMapEntrySlots slots, the key's and the value's own allocations, in their bits (BINARY.md §4.8).
func (m *binModel) entries(t ir.TypeRef) {
	if t.Key == nil || t.Elem == nil {
		return
	}
	km, kb := m.size(*t.Key)
	vm, vb := m.cell(*t.Elem)
	m.element((tsMapEntrySlots-1)*tsSlotBytes+km+vm, kb+vb)
}

// cell is a value of t written as a list element (BINARY.md §4.7): its largest own allocation and the fewest bits it is written in, a Bool's or an optional's bit.
func (m *binModel) cell(t ir.TypeRef) (mem, bits int) {
	switch {
	case t.Kind == types.Bool:
		return 0, 1
	case t.Kind == types.Optional && t.Elem != nil:
		mem, _ = m.size(*t.Elem)
		return mem, 1
	}
	return m.size(t)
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

// members weighs every element a record's or case's fields and stored fns hold: an absent optional or a Bool field, or a lookup's Bool or optional cell, is one bit; a present optional field is charged with its presence bit.
func (m *binModel) members(fields []*ir.Field, fns []*ir.ExportFn) {
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		if f.Optional || f.Type.Kind == types.Bool {
			m.element(0, 1)
		}
		if f.Optional {
			m.present(f.Type)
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

// body is a record's or case's smallest value: its object, extra properties more, every present field's own allocation, every lookup's and every stored result of no byte's (ir.ZeroSize); and its bits, its bit area, every field it cannot leave out and every lookup's.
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
		if fn.Kind == ir.FnTranslated {
			continue
		}
		props++
		fm, fb := m.stored(fn)
		mem, bits = mem+fm, bits+fb
	}
	return mem + m.object(named, extra, props), bits
}

// object is a record's or case's object of props properties: a row built as a copy (gen.copiedRow) by adds, any other a literal.
func (m *binModel) object(named any, extra, props int) int {
	if rec, ok := named.(*ir.Record); ok && extra == rowProps && m.g.copiedRow(rec) {
		return tsAddedBytes(props)
	}
	return tsLiteralBytes(props)
}

// stored is what a stored fn adds to its record's body: a lookup's own allocation and bits; a result without parameter of no byte (ir.ZeroSize), which no element of its own can be charged for; nothing else, a result being an element of its own.
func (m *binModel) stored(fn *ir.ExportFn) (mem, bits int) {
	if len(fn.Params) > 0 {
		return m.lookup(fn)
	}
	if ir.ZeroSize(&fn.Result) {
		mem, _ = m.size(fn.Result)
	}
	return mem, 0
}

// lookup is a lookup's own allocation and the fewest bits it is written in (BINARY.md §4.12): at each domain level, an object built by Object.fromEntries of its domain's keys for each key of the levels above, then every cell's largest value; its ref domains' counts and keys, a byte each at least, and its cells' bits, a bit set's rounded to a byte.
func (m *binModel) lookup(fn *ir.ExportFn) (mem, bits int) {
	objects := 1
	for i, p := range fn.Params {
		keys := 0
		if i < len(fn.Domains) {
			keys = len(fn.Domains[i])
		}
		mem += objects * tsAddedBytes(keys)
		objects *= keys
		if p.Type.Kind == types.Ref {
			bits += (1 + keys) * bitsPerByte
		}
	}
	cm, cb := m.cell(fn.Result)
	if r := fn.Result.Kind; r == types.Bool || r == types.Optional {
		return mem + objects*cm, bits + (objects+bitsPerByte-1)/bitsPerByte*bitsPerByte
	}
	return mem + objects*cm, bits + objects*cb
}

// size is a value of t's own allocation, its slot excluded, and the fewest bits it is written in: a list's or table's empty array, a map's CanonMap, a dependent value's `{ branch, value }`, a record's body.
func (m *binModel) size(t ir.TypeRef) (mem, bits int) {
	switch t.Kind {
	case types.List, types.Table:
		return tsArrayBytes, bitsPerByte
	case types.Map, types.DepMap:
		return tsMapBytes, bitsPerByte
	case types.Float:
		if t.Bits == float32Bits {
			return 0, float32Bits
		}
		return 0, float64Bits
	case types.Record:
		if m.seen[t.Named] {
			return tsObjectMin, bitsPerByte
		}
		return m.body(t.Named, 0)
	case types.TypeApp:
		return tsLiteralBytes(branchProps), bitsPerByte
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
