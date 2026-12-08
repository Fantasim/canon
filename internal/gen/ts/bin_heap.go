package tsgen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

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

// at makes big the bigint state of the integers read until the returned func restores the outer one: a field's or fn's @ts(bigint) (CODEGEN.md §4.1).
func (m *binModel) at(big bool) (restore func()) {
	outer := m.big
	m.big = big
	return func() { m.big = outer }
}

// scalar is a scalar value of t's own allocation, its slot excluded, and the fewest bits it is written in, as V8 keeps it (bin_heap_test.go): a Float's HeapNumber, tsNumberBytes, in its 4 or 8 bytes; a bigint position's BigInt, tsBigIntBytes, in a byte; a String, its header and rounding plus at most 2 B per UTF-8 byte (a two-byte string), so at most tsStringBytes in its length byte and less per byte after; a ref's key as its kind reads it (none for a coded table's, whose id is a member's constant); nothing for an integer, which boxed is visit's own element (boxed).
func (m *binModel) scalar(t ir.TypeRef) (mem, bits int) {
	switch t.Kind {
	case types.Float:
		if t.Bits == float32Bits {
			return tsNumberBytes, float32Bits
		}
		return tsNumberBytes, float64Bits
	case types.Int, types.Duration:
		if m.big {
			return tsBigIntBytes, bitsPerByte
		}
	case types.String:
		return tsStringBytes, bitsPerByte
	case types.Ref:
		if key, ok := refKey(t); ok {
			defer m.at(t.Ref.BigInt)()
			return m.scalar(key)
		}
	default:
	}
	return 0, bitsPerByte
}

// refKey is the key a ref's value is read as, false for a coded table's ref, read as its member's constant id.
func refKey(t ir.TypeRef) (ir.TypeRef, bool) {
	leaf := ir.RefLeaf(t)
	if t.Ref == nil || leaf.Coded != nil || leaf.Key == nil {
		return ir.TypeRef{}, false
	}
	return *leaf.Key, true
}

// boxed weighs an integer V8 boxes in a HeapNumber, tsNumberBytes: one past ±tsSmiMax, so written in tsBoxedBits at least; never one whose range, its refinement's, stays within them, nor a bigint.
func (m *binModel) boxed(t ir.TypeRef) {
	if t.Kind == types.Ref {
		key, ok := refKey(t)
		if !ok || t.Ref.BigInt {
			return
		}
		t = key
	}
	if (t.Kind == types.Int || t.Kind == types.Duration) && !m.big && !smiRange(t) {
		m.element(tsNumberBytes, tsBoxedBits)
	}
}

// smiRange reports an integer type whose every value, by its range or refinement, V8 keeps unboxed: within ±tsSmiMax.
func smiRange(t ir.TypeRef) bool {
	lo, hi, ok := types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.Limits()
	if !ok {
		return false
	}
	if r := t.Range; r != nil {
		if r.HasLo {
			lo = max(lo, r.Lo.I)
		}
		if r.HasHi {
			hi = min(hi, r.Hi.I)
		}
	}
	return lo >= -tsSmiMax-1 && hi <= tsSmiMax
}

// fieldSize is a field's value's own allocation, its slot excluded, and the fewest bits it is written in: an @json(bits) list's (mask), any other its type's size.
func (m *binModel) fieldSize(f *ir.Field) (mem, bits int) {
	if f.Enc == types.EncBits {
		return mask(f.Type)
	}
	return m.size(f.Type)
}

// mask is an @json(bits) list (BINARY.md §4.2): the array of the members its mask holds, up to bitsPerByte - 1 of them (a varint byte's value bits) in its first byte (CODEGEN.md §8.3).
func mask(t ir.TypeRef) (mem, bits int) {
	members := 0
	var e *ir.Enum
	if t.Elem != nil {
		e, _ = t.Elem.Named.(*ir.Enum)
	}
	for i := 0; e != nil && i < len(e.Members); i++ {
		if e.Members[i].Code > 0 {
			members++
		}
	}
	return tsArrayBytes + min(members, bitsPerByte-1)*tsSlotBytes, bitsPerByte
}

// masks weighs an @json(bits) list's further members: bitsPerByte - 1 slots in each further byte of its mask.
func (m *binModel) masks(f *ir.Field) {
	if f.Enc == types.EncBits {
		m.element((bitsPerByte-1)*tsSlotBytes-tsSlotBytes, bitsPerByte)
	}
}
