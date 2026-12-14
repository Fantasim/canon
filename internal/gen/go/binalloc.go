package gogen

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binWalk finds S over a value's type (BINARY.md §7): the largest ratio of what an element allocates to the bits the format writes it in, times 8, rounded up; each class is walked once.
type binWalk struct {
	g    *gen
	seen map[any]bool
	s    int
	at   any // the class whose slots are being walked: its reader reads the values walked
}

// ratio keeps cost bytes allocated for an element of bits bits; an element of no bit is its holder's.
func (w *binWalk) ratio(cost, bits int) {
	if bits <= 0 {
		return
	}
	w.s = max(w.s, (cost*bitsPerByte+bits-1)/bits)
}

// class walks a record's or case's slots: an absent optional slot's storage per presence bit, a Bool's byte per value bit, each value's type, each lookup's cells.
func (w *binWalk) class(b *body) {
	if w.seen[b.key] {
		return
	}
	w.seen[b.key] = true
	outer := w.at
	w.at = b.key
	defer func() { w.at = outer }()
	plan := binwire.PlanOf(binOwnFields(b), binOwnFns(b))
	for _, ps := range plan.Slots {
		s := binSlotOf(b, ps.Field, ps.Fn)
		if s == nil {
			continue
		}
		if ps.Presence >= 0 {
			w.ratio(w.slotCost(s), 1)
		}
		if ps.Value >= 0 {
			w.ratio(alignByte, 1)
			continue
		}
		t, _ := binSlotType(ps)
		w.typ(t)
	}
	for _, f := range b.finite {
		w.lookup(f)
	}
}

// lookup walks a lookup's cells, and a ref domain's String keys, each copied as it is read.
func (w *binWalk) lookup(f *finiteMethod) {
	if f.res.Optional || f.res.T.Kind == types.Bool {
		w.ratio(w.g.goSize(f.res.T)+alignByte, 1)
	}
	w.typ(f.res.T)
	for _, p := range f.fn.Params {
		if p.Type.Kind == types.Ref && ir.RefLeaf(p.Type).Coded == nil {
			w.text(p.Type)
		}
	}
}

// slotCost is a slot's storage in its record.
func (w *binWalk) slotCost(s *slot) int {
	n := 0
	for _, m := range w.g.members(s) {
		n += w.g.memberSize(s, m)
	}
	return n
}

// binTypeWalks dispatches the walk of a value's type by kind (DECISIONS 26); a kind absent here allocates nothing of its own.
var binTypeWalks map[types.Kind]func(*binWalk, ir.TypeRef)

func init() {
	binTypeWalks = map[types.Kind]func(*binWalk, ir.TypeRef){
		types.String: (*binWalk).text, types.LitUnion: (*binWalk).text, types.Record: (*binWalk).record, types.Case: (*binWalk).record,
		types.Variant: (*binWalk).variant, types.TypeApp: (*binWalk).dependent, types.Optional: (*binWalk).optional,
		types.List: (*binWalk).list, types.Map: (*binWalk).mapping, types.DepMap: (*binWalk).mapping, types.Table: (*binWalk).nested,
	}
}

func (w *binWalk) typ(t ir.TypeRef) {
	if f, ok := binTypeWalks[t.Kind]; ok {
		f(w, t)
	}
}

// text is a string's copy: at most a tiny block per three bytes, so 8 per byte.
func (w *binWalk) text(ir.TypeRef) { w.ratio(bitsPerByte, bitsPerByte) }

// bodyOfType is the body of a record or case type, of this package or another.
func (w *binWalk) bodyOfType(t ir.TypeRef) *body {
	if t.Kind == types.Case && t.Case != nil {
		if v, ok := t.Named.(*ir.Variant); ok {
			return w.g.caseBody(v, t.Case)
		}
	}
	if rec, ok := t.Named.(*ir.Record); ok {
		return w.g.bodyOf(rec)
	}
	return nil
}

// record is a record or case held by a pointer: its struct, and the zero-size records it holds, against its minimum.
func (w *binWalk) record(t ir.TypeRef) {
	b := w.bodyOfType(t)
	if b == nil {
		return
	}
	w.ratio(w.g.structSize(b)+w.zeroCost(b, map[any]bool{}), w.g.minRow(b, map[any]bool{})*bitsPerByte)
	w.class(b)
}

// zeroCost is what the zero-size records b's required fields hold allocate, which the file writes in no byte.
func (w *binWalk) zeroCost(b *body, seen map[any]bool) int {
	if seen[b.key] {
		return 0
	}
	seen[b.key] = true
	n := 0
	for _, s := range b.slots {
		if s.src == nil || s.Optional || !ir.ZeroSize(&s.T) {
			continue
		}
		if c := w.bodyOfType(s.T); c != nil {
			n += w.g.structSize(c) + w.zeroCost(c, seen)
		}
	}
	return n
}

// variant is a variant and its case's struct against its ordinal and the case's minimum.
func (w *binWalk) variant(t ir.TypeRef) {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return
	}
	for _, c := range v.Cases {
		if len(c.Fields) == 0 {
			w.ratio(sizeVariant, bitsPerByte)
			continue
		}
		b := w.g.caseBody(v, c)
		w.ratio(sizeVariant+w.g.structSize(b), (1+w.g.minRow(b, map[any]bool{}))*bitsPerByte)
		w.class(b)
	}
}

// dependent is a dependent value and its arm's value against its tag.
func (w *binWalk) dependent(t ir.TypeRef) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return
	}
	for _, br := range d.Branches {
		w.ratio(sizeVariant+sizePointer+w.g.goSize(br.Type), bitsPerByte)
		w.typ(br.Type)
	}
}

// optional is `T?` written with a presence byte: a copy of the value on the heap.
func (w *binWalk) optional(t ir.TypeRef) {
	inner := w.g.sub(t.Elem)
	w.ratio(w.g.goSize(inner), bitsPerByte)
	w.typ(inner)
}

// list is a list's or keyed list's element: a Bool's byte per bit; an optional element's pointer per presence bit, and a present one's backing; a record's backing and pointer; a keyed list's key, offset and sort index, and its key's wire text when kept (binwires.go); any other's value.
func (w *binWalk) list(t ir.TypeRef) {
	elem := w.g.sub(t.Elem)
	if elem.Kind == types.Bool {
		w.ratio(alignByte, 1)
		return
	}
	if elem.Kind == types.Optional {
		inner := w.g.sub(elem.Elem)
		w.ratio(sizePointer, 1)
		w.ratio(sizePointer+w.heldSize(inner), w.g.minBytes(inner, map[any]bool{})*bitsPerByte)
		w.typ(inner)
		return
	}
	cost := w.heldSize(elem)
	if elem.Kind == types.Record || elem.Kind == types.Variant || elem.Kind == types.Case {
		cost += sizePointer
	}
	if t.KeyedBy != nil {
		cost += binMapSlack * (sizeString + sizePointer)
		if rec, ok := elem.Named.(*ir.Record); ok && w.g.binWireIndex(rec, w.g.keyField(t)) >= 0 {
			cost += sizeString
		}
	}
	w.ratio(cost, w.g.minBytes(elem, map[any]bool{})*bitsPerByte)
	w.typ(elem)
}

// heldSize is what a list holds of an element of t: a record's or variant's struct, else its value.
func (w *binWalk) heldSize(t ir.TypeRef) int {
	if b := w.bodyOfType(t); b != nil {
		return w.g.structSize(b) + w.zeroCost(b, map[any]bool{})
	}
	if t.Kind == types.Variant || t.Kind == types.TypeApp {
		return sizeVariant + sizePointer
	}
	return w.g.goSize(t)
}

// mapping is a map's entry: its key twice (read, then kept), its offset and sort index, its key's wire text when kept (binwires.go), its value and the map's index, against its key's and value's bytes.
func (w *binWalk) mapping(t ir.TypeRef) {
	key, val := w.g.sub(t.Key), w.g.sub(t.Elem)
	bits := w.g.minBytes(key, map[any]bool{}) * bitsPerByte
	if val.Kind == types.Bool || val.Kind == types.Optional {
		bits++
	} else {
		bits += w.g.minBytes(val, map[any]bool{}) * bitsPerByte
	}
	ks := w.g.goSize(key)
	text := 0
	if w.g.binUnsetKey(key, w.at) {
		text = sizeString
	}
	w.ratio(ks+binMapSlack*(ks+sizePointer)+text+w.heldSize(val)+sizePointer+sizePointer, bits)
	w.typ(key)
	w.typ(val)
}

// nested is a nested table's row: its record, its key twice, its offset and sort index, and the keyed list's index.
func (w *binWalk) nested(t ir.TypeRef) {
	rec, ok := w.g.sub(t.Elem).Named.(*ir.Record)
	if !ok {
		return
	}
	b := w.g.bodyOf(rec)
	cost := w.g.structSize(b) + sizeString + sizeString + binMapSlack*(sizeString+sizePointer) + sizePointer + sizePointer
	w.ratio(cost, (1+w.g.minRow(b, map[any]bool{}))*bitsPerByte)
	w.class(b)
}
