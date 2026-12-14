package gogen

import (
	"fmt"
	"math/bits"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binSizes dispatches the Go size of goType(t) by kind, layout.go's sizes (CODEGEN.md §6.1): a kind absent here is held by a pointer.
var binSizes map[types.Kind]func(*gen, ir.TypeRef) int

func init() {
	binSizes = map[types.Kind]func(*gen, ir.TypeRef) int{
		types.Bool: func(*gen, ir.TypeRef) int { return alignByte }, types.Int: widthAlign, types.Float: widthAlign,
		types.String: func(*gen, ir.TypeRef) int { return sizeString }, types.LitUnion: func(*gen, ir.TypeRef) int { return sizeString },
		types.Enum: (*gen).enumAlign, types.VariantKind: (*gen).kindAlign, types.Map: func(*gen, ir.TypeRef) int { return sizeRtMap },
		types.DepMap: func(*gen, ir.TypeRef) int { return sizeRtMap }, types.Table: func(*gen, ir.TypeRef) int { return sizeRtKeyedList },
		types.List: (*gen).listSize, types.Ref: (*gen).refSize,
	}
}

// goSize is the Go size of goType(t), layout.go's sizes: a string 16, an rt.List 24, an rt.Map 56, an rt.KeyedList 32, a pointer 8, a number its width, an enum or id its position or code type's.
func (g *gen) goSize(t ir.TypeRef) int {
	if f, ok := binSizes[t.Kind]; ok {
		if t.Kind == types.Enum && g.enumAlign(t) == alignWord {
			return sizeString // an opened enum holds its wire
		}
		return f(g, t)
	}
	return sizePointer
}

// listSize is an rt.List's or a keyed list's rt.KeyedList's.
func (g *gen) listSize(t ir.TypeRef) int {
	if t.KeyedBy != nil {
		return sizeRtKeyedList
	}
	return sizeRtList
}

// refSize is a ref's key's: a string id's, a closed id's position, a key's type.
func (g *gen) refSize(t ir.TypeRef) int {
	if a := g.refAlign(t); a != alignWord {
		return a
	}
	if t.Key != nil && !ir.IsTableRef(t.Ref) && !isFieldRef(t.Ref) {
		return g.goSize(*t.Key)
	}
	return sizeString
}

// structSize is the Go size of b's struct as layout.go writes it: its members grouped by alignment, so no member pads, the whole rounded to its largest alignment (CODEGEN.md §6.1).
func (g *gen) structSize(b *body) int {
	n, align := 0, alignByte
	add := func(size, a int) {
		n += size
		align = max(align, a)
	}
	if b.idType != "" {
		add(g.binIDSize(b), g.ownIDAlign(b))
		add(alignByte, alignByte)
	}
	for _, s := range b.slots {
		for _, m := range g.members(s) {
			add(g.memberSize(s, m), g.memberAlign(s, m))
		}
	}
	for _, f := range b.finite {
		add(g.finiteSize(f), g.cellAlign(f.res))
	}
	n += presentBytes(b.bits)
	return binRound(n, align)
}

// binIDSize is a row id's size: a string, or a closed id's position.
func (g *gen) binIDSize(b *body) int {
	if a := g.ownIDAlign(b); a != alignWord {
		return a
	}
	return sizeString
}

// memberSize is the size of member m of slot s: its value, its key, a define's value, a list of entries or keys.
func (g *gen) memberSize(s *slot, m member) int {
	switch {
	case m.name == s.Store && s.Ref != nil && s.List, m.name == s.KeyStore && s.List:
		return sizeRtList
	case m.name == s.Store && s.Ref != nil:
		return sizePointer
	case m.name == s.Store:
		return g.goSize(s.T)
	case m.name == s.KeyStore:
		return g.goSize(s.refType())
	case m.name == s.OKStore:
		return alignByte
	}
	if s.List {
		return sizeRtList
	}
	return sizePointer
}

// finiteSize is a lookup's table's size: its cells, each a pair when nil cannot mark none.
func (g *gen) finiteSize(f *finiteMethod) int {
	cell := g.goSize(f.res.T)
	if f.res.Ref != nil && f.res.Main {
		cell = sizePointer
	}
	if f.pair {
		cell = binRound(cell+alignByte, g.cellAlign(f.res))
	}
	return f.cells() * cell
}

// binRound is n rounded up to a multiple of a.
func binRound(n, a int) int { return (n + a - 1) / a * a }

// minRow is the fewest bytes a value of the record or case b encodes in (D5): its bit area, then each required field outside it, at least one byte, 8 for a Float, 4 for a Float32, a required record its own minimum, a zero-size one none; each stored result likewise, and a lookup's cells.
func (g *gen) minRow(b *body, seen map[any]bool) int {
	if seen[b.key] {
		return 0
	}
	seen[b.key] = true
	defer delete(seen, b.key)
	plan := binwire.PlanOf(b.fields, b.methods)
	n := presentBytes(plan.Bits)
	for _, s := range plan.Slots {
		t, opt := binSlotType(s)
		if !opt && s.Value < 0 {
			n += g.minBytes(t, seen)
		}
	}
	for _, f := range b.finite {
		n += g.minCells(f, seen)
	}
	return n
}

// binSlotType is a plan slot's type, its outer `?` removed, and whether it is optional.
func binSlotType(s binwire.Slot) (ir.TypeRef, bool) {
	if s.Field != nil {
		return s.Field.Type, s.Field.Optional
	}
	if s.Fn.Result.Kind == types.Optional && s.Fn.Result.Elem != nil {
		return *s.Fn.Result.Elem, true
	}
	return s.Fn.Result, false
}

// minCells is the fewest bytes a lookup's cells take: a bit set for Bool or optional cells, else each cell's minimum.
func (g *gen) minCells(f *finiteMethod, seen map[any]bool) int {
	if f.res.Optional || f.res.T.Kind == types.Bool && !f.res.List {
		return presentBytes(f.cells())
	}
	return f.cells() * g.minBytes(f.res.T, seen)
}

// minBytes is the fewest bytes a value of t takes written as its own bytes: a Float's 8 or 4, a record's or case's own minimum, nothing for a zero-size type, at least one byte for any other.
func (g *gen) minBytes(t ir.TypeRef, seen map[any]bool) int {
	switch {
	case ir.ZeroSize(&t):
		return 0
	case t.Kind == types.Float:
		return t.Bits / bitsPerByte
	case t.Kind == types.Record:
		if rec, ok := t.Named.(*ir.Record); ok && rec.Pkg == g.p.Name {
			return g.minRow(g.bodyOf(rec), seen)
		}
	case t.Kind == types.Case && t.Case != nil:
		if v, ok := t.Named.(*ir.Variant); ok && v.Pkg == g.p.Name {
			return g.minRow(g.caseBody(v, t.Case), seen)
		}
	}
	return 1
}

// binMinRows writes binMinRow<T> of the record of each emitted table and keyed list, once per record (D5).
func (g *gen) binMinRows() {
	seen := map[*ir.Record]bool{}
	for _, v := range g.emitted {
		rec, _ := ir.GoRootClass(v).(*ir.Record)
		if rec == nil || !isContainer(v) || seen[rec] {
			continue
		}
		seen[rec] = true
		fmt.Fprintf(&g.body, binMinRowFormat, g.names.MinRowName(rec), g.minRow(g.bodyOf(rec), map[any]bool{}))
	}
}

// allocPerByte is S, the bound of what reading a file of the value allocates per byte of it (BINARY.md §7; adjudication C1): the largest, over the elements its type can hold, of an element's Go size divided by the fewest bytes the format writes it in, a bit counting as 1/8 byte: 8 times the size of an element written in one bit (an absent optional element or field, a Bool), the size of a record written in its bit area alone plus its pointer, a row's size against its row end and minimum.
func (g *gen) allocPerByte(v *ir.Value) int {
	w := &binWalk{g: g, seen: map[any]bool{}, s: alignByte}
	rec, _ := ir.GoRootClass(v).(*ir.Record)
	if rec == nil {
		return w.s
	}
	b := g.rowBody(v, rec)
	if isContainer(v) {
		w.ratio(g.structSize(b)+g.indexCost(v, rec)+rowOfCost(v), (binRowEndBytes+g.minRow(b, map[any]bool{}))*bitsPerByte)
	}
	w.class(b)
	w.ratio(g.openCost(v, rec, b), binSmallestFile(v)*bitsPerByte)
	return w.s
}

// openCost is what an open allocates whatever the file holds, each block rounded up to its size class: rt's BinFile, then the container (its rows, order, held file and FindBy maps, each map's header; a coded table's without the order and twice, its rowOf counted by rowOfCost) or the record of a record value (BINARY.md §7).
func (g *gen) openCost(v *ir.Value, rec *ir.Record, b *body) int {
	if !isContainer(v) {
		return binOpenFile + binSizeClass(g.structSize(b))
	}
	n, maps := sizeSlice+sizeSlice, 0
	if rowOfCost(v) > 0 {
		n = sizeSlice // a coded table holds no key order
	}
	if v.Type.Kind == types.Table {
		maps = len(g.indexes(v, rec))
	}
	if g.names.HoldsFile(v) {
		n += sizePointer
	}
	block := binSizeClass(n + maps*sizePointer)
	if rowOfCost(v) > 0 {
		block *= binClassSlack
	}
	return binOpenFile + block + maps*binMapHeader
}

// rowOfCost is what a coded table's rowOf adds per row, R being its member count once the head is read (CODEGEN.md §5.9): a position, twice, as the container's one block, rowOf in it, takes less than twice its bytes in its class, so at most twice its fixed part (openCost) plus twice rowOf (BINARY.md §7). It is accounting with no test that needs it.
func rowOfCost(v *ir.Value) int {
	if v.Type.Kind != types.Table || v.Type.Coded == nil {
		return 0
	}
	return binClassSlack * positionAlign(len(v.Type.Coded.Codes))
}

// binSmallestFile is the length of the smallest file of v whose identifier a reader checks whole, so that it accepts it or refuses it past its header: the fixed header and v's schema identifier, padded, then the head's checksum (BINARY.md §5.2, §6.1 steps 1-7).
func binSmallestFile(v *ir.Value) int {
	return binRound(binSchemaTextAt+len(v.Schema), bitsPerByte) + binHeadTail
}

// binSizeClass is at least what the Go allocator charges for a block of n bytes: the power of two holding it, no smaller than its size class, or its pages past the largest class.
func binSizeClass(n int) int {
	if n > binLargestClass {
		return binRound(n, binPage)
	}
	return 1 << bits.Len(uint(max(n, 1)-1))
}

// rowBody is the body a container's row is read into: the record's, its own row type's for another package's record.
func (g *gen) rowBody(v *ir.Value, rec *ir.Record) *body {
	b := g.bodyOf(rec)
	if v.Type.Kind == types.Table && rec.Pkg != g.p.Name {
		return &body{key: rec, slots: b.slots, finite: b.finite, bits: b.bits, idType: g.idType(rec)}
	}
	return b
}

// indexCost is what a row adds to the FindBy indexes built at open: a key and an int, twice for the map's spare room.
func (g *gen) indexCost(v *ir.Value, rec *ir.Record) int {
	n := 0
	if v.Type.Kind != types.Table {
		return n
	}
	for _, x := range g.indexes(v, rec) {
		_ = x
		n += binMapSlack * (sizeString + sizePointer)
	}
	return n
}
