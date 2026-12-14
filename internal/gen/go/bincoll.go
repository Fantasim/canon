package gogen

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binPerByte is Count's factor for a collection of t elements: 8 for a list or keyed list of Bool or optional elements, written as bits, 1 otherwise (BINARY.md §6.3).
func binPerByte(t ir.TypeRef) int {
	if t.Kind == types.Bool || t.Kind == types.Optional {
		return bitsPerByte
	}
	return 1
}

// binCount reads a collection's count, bounded by the bytes left in its row before anything is allocated by it (`count`), and binds its offset when its refinement of t names it.
func (g *gen) binCount(sb *strings.Builder, perByte int, t ir.TypeRef) (n, off string) {
	off = g.binOffsetIf(sb, binRefines(t))
	return g.binCall(sb, fmt.Sprintf(binCountCall, perByte)), off
}

// binList is a list or keyed list inside a value (BINARY.md §4.7, §6.3): its count, its elements one level below, a keyed list's first repeat among the elements read whole (`keyRepeat`), then its count refinement (`elementCount`).
func (g *gen) binList(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	elem := g.sub(t.Elem)
	n, off := g.binCount(sb, binPerByte(elem), t)
	if t.KeyedBy != nil {
		return g.binKeyed(sb, t, n, off, at)
	}
	xs := g.binElems(sb, elem, n, at.below(binwire.LevelElem))
	g.binRefine(sb, t, xs, off, at)
	return g.rt() + makeList + xs + rparen
}

// binElems reads n values of t as list elements into a new slice (BINARY.md §4.7): a Bool bit set; for `T?` a presence bit set, then each present value; otherwise each value, one level below. A list of records holds one backing slice and a pointer to each of its elements; no slice is sized past the bytes left in the row.
func (g *gen) binElems(sb *strings.Builder, t ir.TypeRef, n string, at binAt) string {
	xs, i := g.temp(tempValue), g.temp(tempIndex)
	switch t.Kind {
	case types.Bool:
		set := g.binBits(sb, n, at)
		fmt.Fprintf(sb, binMakeFormat, xs, goBool, n)
		fmt.Fprintf(sb, binBoolElemsFormat, i, xs, binDynBit(set, i))
	case types.Optional:
		g.binOptionalElems(sb, t, n, xs, at)
	case types.Record, types.Variant:
		backing := g.temp(tempValue)
		fmt.Fprintf(sb, binMakeFormat, backing, g.typeName(t.Named), n)
		fmt.Fprintf(sb, binMakeFormat, xs, g.goType(t), n)
		fmt.Fprintf(sb, rangeOpenFormat, i, n)
		g.binChildInto(sb, t, ampersand+backing+lbracket+i+rbracket, at)
		fmt.Fprintf(sb, binPointFormat, xs, i, backing)
		sb.WriteString(closeBrace)
	default:
		fmt.Fprintf(sb, binMakeCapFormat, xs, g.goType(t), n)
		fmt.Fprintf(sb, rangeBareFormat, n)
		fmt.Fprintf(sb, binAppendFormat, xs, g.binChild(sb, t, at))
		sb.WriteString(closeBrace)
	}
	return xs
}

// binChildInto reads a record or variant of t into the existing value p, one level below.
func (g *gen) binChildInto(sb *strings.Builder, t ir.TypeRef, p string, at binAt) {
	push := !ir.ZeroSize(&t)
	if push {
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
	}
	g.binNoneArgs(sb, t.NoneArgs, at, "")
	fmt.Fprintf(sb, binStatementFormat, g.binCallClass(t.Named, p, g.binHolderOf(at.class), at.wires))
	if push {
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
	}
}

// binOptionalElems reads `[T?]`'s presence bit set, then each present element one level below into a backing slice sized by the present elements, at most the bytes left in the row, and a pointer to each (D5).
func (g *gen) binOptionalElems(sb *strings.Builder, t ir.TypeRef, n, xs string, at binAt) {
	inner := g.sub(t.Elem)
	set := g.binBits(sb, n, at)
	present, backing, i := g.temp(tempInt), g.temp(tempValue), g.temp(tempIndex)
	fmt.Fprintf(sb, binPresentCountFormat, present, n, binDynBit(set, i), i)
	held := g.goType(inner)
	if ir.GoPointerKind(inner.Kind) {
		held = strings.TrimPrefix(held, pointer)
	}
	fmt.Fprintf(sb, binBackingFormat, backing, held, present, g.lc.R)
	fmt.Fprintf(sb, binMakeFormat, xs, g.optionalType(t), n)
	j := g.temp(tempIndex)
	fmt.Fprintf(sb, rangeOpenFormat, j, n)
	fmt.Fprintf(sb, ifOpenFormat, binDynBit(set, j))
	if ir.GoPointerKind(inner.Kind) && inner.Kind != types.TypeApp {
		fmt.Fprintf(sb, binAppendFormat, backing, held+emptyBraces)
		g.binChildInto(sb, inner, ampersand+backing+lbracket+lenCall+backing+rparen+minus+oneLit+rbracket, at)
	} else {
		x := g.binChild(sb, inner, at)
		if ir.GoPointerKind(inner.Kind) {
			x = pointer + x
		}
		fmt.Fprintf(sb, binAppendFormat, backing, x)
	}
	fmt.Fprintf(sb, binLastPointFormat, xs, j, backing)
	sb.WriteString(closeBrace + closeBrace)
}

// binBits reads a bit set of n bits as one item (`bitSet`), noting a Bool type's argument reading none at its first byte.
func (g *gen) binBits(sb *strings.Builder, n string, _ binAt) string {
	return g.binCall(sb, fmt.Sprintf(binBitsCall, n))
}

// binDynBit is bit i of the bit set set, i a local.
func binDynBit(set, i string) string { return fmt.Sprintf(binDynBitFormat, set, i) }

// binKeyed is a keyed list inside a value: each element read whole, then its key field kept; the first repeat among the elements read before any failure is `keyRepeat` at its element (BINARY.md §6.3); then its count refinement.
func (g *gen) binKeyed(sb *strings.Builder, t ir.TypeRef, n, off string, at binAt) string {
	rec, ok := g.sub(t.Elem).Named.(*ir.Record)
	if !ok {
		g.failf(ErrMalformed, noKeyedRecordFormat, g.at)
		return nilLit
	}
	kf := g.keyField(t)
	elemAt := at.below(binwire.LevelElem)
	rows, keys, ats, i := g.temp(tempValue), g.temp(tempKey), g.temp(localAt), g.temp(tempIndex)
	fmt.Fprintf(sb, binMakeFormat, rows, g.typeName(rec), n)
	fmt.Fprintf(sb, binMakeCapFormat, keys, g.goType(kf.Type), n)
	fmt.Fprintf(sb, binMakeCapFormat, ats, goInt64, n)
	texts := g.binWireTexts(sb, rec, kf, n)
	if texts.list != "" {
		elemAt.wires = g.binWiresLocal(sb, rec)
	}
	fmt.Fprintf(sb, rangeOpenFormat, i, n)
	start := g.binOffset(sb)
	g.binChildInto(sb, g.sub(t.Elem), ampersand+rows+lbracket+i+rbracket, elemAt)
	fmt.Fprintf(sb, binBreakFailedFormat, g.lc.R)
	fmt.Fprintf(sb, binKeepKeyFormat, keys, rows, i, g.keyMember(rec, kf), ats, start)
	if texts.list != "" {
		fmt.Fprintf(sb, binAppendFormat, texts.list, elemAt.wires+lbracket+strconv.Itoa(texts.at)+rbracket)
	}
	sb.WriteString(closeBrace)
	g.binRepeatOf(sb, kf.Type, keys, texts.list, ats)
	g.binRefine(sb, t, rows, off, at)
	return g.rt() + makeKeyedList + rows + listSep + keys + rparen
}

// binRepeatOf is binRepeat over the keys of type t, or over their wire texts, texts, when their reader may leave them holding no member (binwires.go): the same keys repeat in both, every key read whole being a member or no member's text.
func (g *gen) binRepeatOf(sb *strings.Builder, t ir.TypeRef, keys, texts, ats string) {
	if texts != "" {
		g.binRepeat(sb, ir.TypeRef{Kind: types.String}, texts, ats)
		return
	}
	g.binRepeat(sb, t, keys, ats)
}

// binRepeat finds the first repeat among keys, at their offsets ats, by a stable sort, never a hash: rt.FirstRepeat replaces the reader's failure with `keyRepeat` (BINARY.md §6.3, §7).
func (g *gen) binRepeat(sb *strings.Builder, t ir.TypeRef, keys, ats string) {
	k := g.goType(t)
	a, b := g.temp(localA), g.temp(localA)
	fmt.Fprintf(sb, binFirstRepeatFormat, g.ownRT(), g.lc.R, keys, ats, a, b, k, g.binCompare(t, a, b))
}

// binCompare is a comparison of the keys a and b of type t for finding a repeat: the key column's order (binColumnCompare), whose equality is the keys'.
func (g *gen) binCompare(t ir.TypeRef, a, b string) string { return g.binColumnCompare(t, a, b) }

// binMask is an `enc=bits` list: the uvarint of its members' codes' OR, at most 2^63 − 1, every bit some member's code (`bitsMask`); its members in ascending code order (BINARY.md §4.2), then its count refinement.
func (g *gen) binMask(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	e, ok := g.sub(t.Elem).Named.(*ir.Enum)
	if !ok || e.Codes == nil {
		g.failf(ErrMalformed, bitsNoCodesFormat, g.at)
		return nilLit
	}
	off := g.binOffsetIf(sb, binRefines(t))
	mask := g.binCall(sb, fmt.Sprintf(binMaskCall, g.bitsMask(e)))
	byCode := slices.Clone(e.Members)
	slices.SortStableFunc(byCode, func(a, b *ir.EnumMember) int { return cmp.Compare(a.Code, b.Code) })
	var names []string
	for _, m := range byCode {
		if m.Code > 0 {
			names = append(names, g.qualify(e.Pkg, g.names.MemberName(e, m)))
		}
	}
	xs, m := g.temp(tempValue), g.temp(tempMember)
	fmt.Fprintf(sb, binMaskMembersFormat, xs, g.typeName(e), m, strings.Join(names, listSep), mask)
	g.binRefine(sb, t, xs, off, at)
	return g.rt() + makeList + xs + rparen
}

// binMap is a map or dependent map (BINARY.md §4.8, §6.3): its count, its keys one level below, each read with its refinement, the first repeat among those read before any failure (`keyRepeat`), then its values as list elements, then its count refinement.
func (g *gen) binMap(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	kt, vt := g.sub(t.Key), g.sub(t.Elem)
	n, off := g.binCount(sb, 1, t)
	keys, ats := g.temp(tempKey), g.temp(localAt)
	fmt.Fprintf(sb, binMakeCapFormat, keys, g.goType(kt), n)
	fmt.Fprintf(sb, binMakeCapFormat, ats, goInt64, n)
	texts := ""
	if g.binUnsetKey(kt, at.class) {
		texts = g.temp(tempKey)
		fmt.Fprintf(sb, binMakeCapFormat, texts, goString, n)
	}
	fmt.Fprintf(sb, rangeBareFormat, n)
	start := g.binOffset(sb)
	k, text := g.binKeyChild(sb, kt, at.below(binwire.LevelKey))
	fmt.Fprintf(sb, binBreakFailedFormat, g.lc.R)
	fmt.Fprintf(sb, binKeepMapKeyFormat, keys, k, ats, start)
	if texts != "" {
		fmt.Fprintf(sb, binAppendFormat, texts, text)
	}
	sb.WriteString(closeBrace)
	g.binRepeatOf(sb, kt, keys, texts, ats)
	vals := g.binElems(sb, vt, n, at.below(binwire.LevelValue))
	g.binRefine(sb, t, keys, off, at)
	return g.rt() + makeMap + keys + listSep + vals + rparen
}

// binNested is a table inside a value, never coded (BINARY.md §4.7): its count, its retired bits, its keys one level below (`keyRepeat`), then its records, each its holder's row with its key as its id.
func (g *gen) binNested(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	rec := g.nestedRecord(t)
	n, _ := g.binCount(sb, 1, ir.TypeRef{})
	retired := g.binBits(sb, n, at)
	elemAt := at.below(binwire.LevelElem)
	ids, ats := g.temp(tempKey), g.temp(localAt)
	fmt.Fprintf(sb, binMakeCapFormat, ids, goString, n)
	fmt.Fprintf(sb, binMakeCapFormat, ats, goInt64, n)
	fmt.Fprintf(sb, rangeBareFormat, n)
	start := g.binOffset(sb)
	fmt.Fprintf(sb, binPushFormat, g.lc.R)
	k := g.binCall(sb, binStringCall)
	fmt.Fprintf(sb, binPopFormat, g.lc.R)
	fmt.Fprintf(sb, binBreakFailedFormat, g.lc.R)
	fmt.Fprintf(sb, binKeepMapKeyFormat, ids, k, ats, start)
	sb.WriteString(closeBrace)
	g.binRepeat(sb, ir.TypeRef{Kind: types.String}, ids, ats)
	return g.binNestedRows(sb, rec, binNestedKeys{n: n, ids: ids, retired: retired}, elemAt)
}

// binNestedKeys are a nested table's locals read before its records: its count, its keys and its retired bits.
type binNestedKeys struct{ n, ids, retired string }

// binNestedRows reads a nested table's n records into its holder's rows, each with its id and retired bit: this package's record holds them, another package's goes into the holder's row type (CODEGEN.md §4.2, §5.9).
func (g *gen) binNestedRows(sb *strings.Builder, rec *ir.Record, read binNestedKeys, at binAt) string {
	n, ids, retired := read.n, read.ids, read.retired
	rows, keys, j := g.temp(tempValue), g.temp(tempKey), g.temp(tempIndex)
	elem, id := g.rowElem(rec, true), g.nestedID(rec)
	fmt.Fprintf(sb, binMakeFormat, rows, elem, n)
	fmt.Fprintf(sb, binMakeFormat, keys, id, n)
	fmt.Fprintf(sb, rangeOpenFormat, j, n)
	fmt.Fprintf(sb, binBreakFailedFormat, g.lc.R)
	row := rows + lbracket + j + rbracket
	idExpr, retiredExpr := id+lparen+ids+lbracket+j+rbracket+rparen, binDynBit(retired, j)
	recT := ir.TypeRef{Kind: types.Record, Named: rec}
	switch h := g.holder(); {
	case rec.Pkg == h && h == g.p.Name:
		g.binChildInto(sb, recT, ampersand+row, at)
		fmt.Fprintf(sb, setRowFormat, row, ir.GoIDStore, ir.GoRetiredStore, idExpr, retiredExpr)
	case h == g.p.Name:
		g.binChildInto(sb, recT, ampersand+row+dot+rowRecordStore, at)
		fmt.Fprintf(sb, setRowFormat, row, ir.GoIDStore, ir.GoRetiredStore, idExpr, retiredExpr)
	default:
		r := g.temp(tempElem)
		fmt.Fprintf(sb, binNewFormat, r, g.typeName(rec))
		g.binChildInto(sb, recT, r, at)
		fmt.Fprintf(sb, cellStoreFormat, row, g.heldRowHook(rec)+callArgs([]string{pointer + r, idExpr, retiredExpr}))
	}
	fmt.Fprintf(sb, cellStoreFormat, keys+lbracket+j+rbracket, row+dot+g.rowID())
	sb.WriteString(closeBrace)
	return g.rt() + makeKeyedList + rows + listSep + keys + rparen
}

// binRefList reads a list of refs into its slot (CODEGEN.md §5.8): its count, each key one level below, checked as a ref, then the entries a resolved list points to and a define list's values, then its count refinement.
func (g *gen) binRefList(sb *strings.Builder, s *slot, t ir.TypeRef, at binAt) {
	keys, entries, values := g.binRefLists(sb, s, t, at)
	recv := at.rec.recv
	if s.Key {
		fmt.Fprintf(sb, assignFormat, recv, s.KeyStore, keys)
	}
	if s.Main {
		fmt.Fprintf(sb, assignFormat, recv, s.Store, entries)
	}
	if s.Define {
		fmt.Fprintf(sb, assignFormat, recv, s.ValueStore, values)
	}
}

// binRefLists reads a list of refs held as s holds one: the lists of its keys, of the entries they resolve to and of their define values, each "" when s holds none.
func (g *gen) binRefLists(sb *strings.Builder, s *slot, t ir.TypeRef, at binAt) (keys, entries, values string) {
	elem := g.sub(t.Elem)
	n, off := g.binCount(sb, 1, t)
	elemAt := at.below(binwire.LevelElem)
	keys = g.temp(tempKey)
	fmt.Fprintf(sb, binMakeCapFormat, keys, g.goType(elem), n)
	if s.Main {
		entries = g.temp(tempEntry)
		fmt.Fprintf(sb, binMakeCapFormat, entries, pointer+g.entryType(s.Ref), n)
	}
	if s.Define {
		values = g.temp(tempValue)
		fmt.Fprintf(sb, binMakeCapFormat, values, goInt64, n)
	}
	fmt.Fprintf(sb, rangeBareFormat, n)
	fmt.Fprintf(sb, binPushFormat, g.lc.R)
	k := g.binRefRead(sb, elem, elemAt, s.Main)
	fmt.Fprintf(sb, binPopFormat, g.lc.R)
	fmt.Fprintf(sb, binAppendFormat, keys, k.stored)
	if s.Main {
		fmt.Fprintf(sb, binAppendFormat, entries, g.binResolve(sb, s.Ref, k, elemAt))
	}
	if s.Define {
		fmt.Fprintf(sb, binAppendFormat, values, k.define)
	}
	sb.WriteString(closeBrace)
	g.binRefine(sb, t, keys, off, at)
	list := func(x string) string {
		if x == "" {
			return ""
		}
		return g.rt() + makeList + x + rparen
	}
	return list(keys), list(entries), list(values)
}
