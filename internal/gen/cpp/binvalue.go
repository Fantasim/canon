package cppgen

import (
	_ "embed"
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of a collection's read (BINARY.md §4.7, §4.8, §6.3): its count, its elements, its keys and their repeats.
var (
	//go:embed text/bin/count.txt
	binCountText string
	//go:embed text/bin/bool_set.txt
	binBoolSetText string
	//go:embed text/bin/opt_set.txt
	binOptSetText string
	//go:embed text/bin/elems_open.txt
	binElemsOpenText string
	//go:embed text/bin/key_open.txt
	binKeyOpenText string
	//go:embed text/bin/map_keys.txt
	binMapKeysText string
	//go:embed text/bin/key_close.txt
	binKeyCloseText string
	//go:embed text/bin/keys_distinct.txt
	binKeysDistinctText string
	//go:embed text/bin/keyed_close.txt
	binKeyedCloseText string
	//go:embed text/bin/map_close.txt
	binMapCloseText string
	//go:embed text/bin/table_open.txt
	binTableOpenText string
	//go:embed text/bin/table_row.txt
	binTableRowText string
	//go:embed text/bin/local.txt
	binLocalText string
)

// countType is the type a collection's count is judged as against t's refinement: an Int holding it (CODEGEN.md §5.15).
func countType(t ir.TypeRef) ir.TypeRef {
	return ir.TypeRef{Kind: types.Int, Bits: bits64, Signed: true, Range: t.Range}
}

// perByte is how many elements of t one byte can hold: 8 for Bool or optional elements, written as bits (BINARY.md §6.3).
func perByte(t ir.TypeRef) int {
	if t.Kind == types.Bool || t.Kind == types.Optional {
		return bitsPerByte
	}
	return 1
}

// binCount reads a collection's count, at most 16,777,215 and the bytes left times perByte (`count`), into n<n>; its offset, at<n>, when its refinement names it.
func (g *gen) binCount(a binAt, per int) (n, at string) {
	if g.binRefined(countType(a.t)) {
		at = g.binAtLocal(a)
	}
	g.c.textf(a.depth, binCountText, a.n, per)
	return fmt.Sprintf(binCountFormat, a.n), at
}

// binList is a list or keyed list inside a value: its count, its elements, a keyed list's repeats, then its count refinement (BINARY.md §4.7, §6.3).
func (g *gen) binList(a binAt) {
	if a.t.Elem == nil {
		g.malformed(noElem, g.at)
		return
	}
	if a.t.KeyedBy != nil {
		g.binKeyedList(a)
		return
	}
	n, at := g.binCount(a, perByte(*a.t.Elem))
	g.binElems(a, *a.t.Elem, n, a.dst, a.site.below(binwire.LevelElem))
	g.binRefine(a, countType(a.t), n, at, binVariantElementCount)
}

// binElems reads n values of t as list elements, at site, into the vector into (BINARY.md §4.7): a Bool bit set; for `T?` a presence bit set, then each present value as a T; otherwise each value, one level down. Each takes a byte or a bit, so the count bounds every allocation.
func (g *gen) binElems(a binAt, t ir.TypeRef, n, into string, site binSite) {
	switch {
	case t.Kind == types.Bool:
		g.binNoteNone(a, t.NoneArgs, binOffsetExpr, fmt.Sprintf(binGuardFormat, n))
		g.c.textf(a.depth, binBoolSetText, a.n, n, into)
	case t.Kind == types.Optional && t.Elem != nil:
		inner := *t.Elem
		g.c.textf(a.depth, binOptSetText, a.n, n, into, g.blankExpr(g.storage(inner), inner.Named))
		g.binChild(binAt{depth: a.depth + 1, t: inner, dst: fmt.Sprintf(binElemOptFormat, into, a.n), site: site, n: a.n + 1, kept: a.kept})
		g.c.linef(a.depth, closeBrace)
	default:
		g.c.textf(a.depth, binElemsOpenText, a.n, n, into, g.blankExpr(g.storage(t), t.Named))
		g.binChild(binAt{depth: a.depth + 1, t: t, dst: fmt.Sprintf(elemVarFormat, a.n), site: site, n: a.n + 1, define: a.define, kept: a.kept})
		g.c.linef(a.depth, closeBrace)
	}
}

// binKeyedList is a keyed list inside a value: each element read whole, its key collected with its first byte; a repeat among the elements read before one that fails comes first, then the repeats, then the count refinement (BINARY.md §6.3, §7: positions sorted by key, never hashed).
func (g *gen) binKeyedList(a binAt) {
	kf := g.keyField(a.t)
	rec, ok := a.t.Elem.Named.(*ir.Record)
	if kf == nil || !ok {
		return
	}
	g.binUsesDistinct()
	n, at := g.binCount(a, 1)
	elem, key := g.storage(*a.t.Elem), g.storage(kf.Type)
	g.c.textf(a.depth, binKeyOpenText, a.n, n, elem, key, g.blankExpr(elem, rec))
	g.binChild(binAt{depth: a.depth + depthTwo, t: *a.t.Elem, dst: fmt.Sprintf(elemVarFormat, a.n), site: a.site.below(binwire.LevelElem), n: a.n + 1})
	g.binKeysClose(a, fmt.Sprintf(elemVarFormat, a.n)+memberAccess+g.entryField(rec, kf))
	g.binRefine(a, countType(a.t), n, at, binVariantElementCount)
	g.c.textf(a.depth, binKeyedCloseText, a.n, a.dst, key, elem)
}

// binKeysClose ends the loop over the keys of a map, a keyed list or a nested table, key the element's, then judges their repeats: every key it holds is a member of its type, a closed id's too (DECISIONS 689).
func (g *gen) binKeysClose(a binAt, key string) {
	g.c.textf(a.depth, binKeyCloseText, a.n, key)
	g.c.textf(a.depth, binKeysDistinctText, a.n)
}

// binMap is a map or dependent map: its count, its keys (each read, then its refinement, then not a repeat, `keyRepeat`), its values as list elements, then its count refinement (BINARY.md §4.8, §6.3).
func (g *gen) binMap(a binAt) {
	if a.t.Key == nil || a.t.Elem == nil {
		g.malformed(noKey, g.at)
		return
	}
	g.binUsesDistinct()
	kt, vt := *a.t.Key, *a.t.Elem
	ks, vs := g.storage(kt), g.storage(vt)
	n, at := g.binCount(a, 1)
	g.c.textf(a.depth, binMapKeysText, a.n, n, ks)
	g.binChild(binAt{depth: a.depth + depthTwo, t: kt, dst: fmt.Sprintf(elemVarFormat, a.n), site: a.site.below(binwire.LevelKey), n: a.n + 1})
	g.binKeysClose(a, fmt.Sprintf(moveFormat, fmt.Sprintf(elemVarFormat, a.n)))
	values := fmt.Sprintf(binValuesFormat, a.n)
	g.c.textf(a.depth, binLocalText, fmt.Sprintf(vectorFormat, vs), values)
	g.binElems(a, vt, n, values, a.site.below(binwire.LevelValue))
	g.binRefine(a, countType(a.t), n, at, binVariantElementCount)
	key, value := fmt.Sprintf(binKeyAtFormat, a.n), fmt.Sprintf(indexFormat, values, fmt.Sprintf(binCellIndexFormat, a.n))
	g.c.textf(a.depth, binMapCloseText, a.n, a.dst, ks, vs, binTake(ks, key), binTake(vs, value))
}

// binTake is element x of a staging std::vector<storage> as an entry takes it: moved, but a std::vector<bool>'s element, a proxy temporary a move would only pessimise (clang's -Wpessimizing-move), converted in place.
func binTake(storage, x string) string {
	if storage == cppBool {
		return x
	}
	return fmt.Sprintf(moveFormat, x)
}

// binNestedTable is a table inside a value: its count, its retired bits, its keys (each one level below, a repeat `keyRepeat`), then its records, all in entry order; it is never coded (BINARY.md §4.7).
func (g *gen) binNestedTable(a binAt) {
	rec := g.nestedRecord(a.t)
	row := g.rowClass(rec)
	g.binUsesDistinct()
	n, _ := g.binCount(a, 1)
	g.c.textf(a.depth, binTableOpenText, a.n, n)
	g.binChild(binAt{depth: a.depth + depthTwo, t: ir.TypeRef{Kind: types.String}, dst: fmt.Sprintf(elemVarFormat, a.n), site: a.site, n: a.n + 1})
	g.binKeysClose(a, fmt.Sprintf(moveFormat, fmt.Sprintf(elemVarFormat, a.n)))
	g.c.textf(a.depth, binTableRowText, a.n, n, row, g.blankExpr(row, rec))
	e := fmt.Sprintf(elemVarFormat, a.n)
	g.binChild(binAt{depth: a.depth + 1, t: *a.t.Elem, dst: g.rowBase(e, rec), site: a.site.below(binwire.LevelElem), n: a.n + 1})
	g.binTableEntry(a, rec, e)
	g.c.linef(a.depth, closeBrace)
	g.c.textf(a.depth, binKeyedCloseText, a.n, a.dst, cppString, row)
}

// binTableEntry sets a nested table's row id and retired flag: directly in a class of this package, through its holder's hook in another package's (CODEGEN.md §5.14).
func (g *gen) binTableEntry(a binAt, rec *ir.Record, e string) {
	key, gone := fmt.Sprintf(binKeyAtFormat, a.n), fmt.Sprintf(binRetiredAtFormat, a.n)
	if owner := g.owner(); owner != g.p.Name {
		args := []string{fmt.Sprintf(moveFormat, g.rowBase(e, rec)), key, gone}
		g.c.linef(a.depth+1, assignFormat, e, g.makeCall(owner, g.tableHook(owner, rec), args))
		return
	}
	g.c.linef(a.depth+1, assignFormat, e+memberAccess+idMember, key)
	g.c.linef(a.depth+1, assignFormat, e+memberAccess+retiredMember, gone)
}
