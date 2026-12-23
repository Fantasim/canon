package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of a lookup's row or index back, a cursor's steps and a miss (CODEGEN.md §8a.11 CT-03, CT-13).
var (
	//go:embed text/driver/row_checks.txt
	rowChecksFormat string
	//go:embed text/driver/row_find.txt
	rowFindFormat string
	//go:embed text/driver/index_find.txt
	indexFindFormat string
	//go:embed text/driver/get_check.txt
	getCheckFormat string
	//go:embed text/driver/list_cursor.txt
	listCursorFormat string
	//go:embed text/driver/map_cursor.txt
	mapCursorFormat string
	//go:embed text/driver/next_key.txt
	nextKeyFormat string
	//go:embed text/driver/next_value.txt
	nextValueFormat string
	//go:embed text/driver/row_miss.txt
	rowMissFormat string
	//go:embed text/driver/index_miss.txt
	indexMissFormat string
	//go:embed text/driver/no_absent.txt
	noAbsentFormat string
	//go:embed text/driver/past_miss.txt
	pastMissFormat string
)

// The absent-key probes of a miss (DECISIONS 763 (1)): a string, an integer, a scan of candidates.
var (
	//go:embed text/driver_absent_str.txt
	strAbsentText string
	//go:embed text/driver_absent_int.txt
	intAbsentText string
	//go:embed text/driver_absent_scan.txt
	scanAbsentText string
)

// cursorCheck walks the collection l at q with Begin and Next: as many steps as Len, each element (and a map's key)
// equal to what At, ValueAt and KeyAt give, a record's or variant's view equal to the getters at its row (CS-14, CT-03).
func (d *driver) cursorCheck(q string, t *ir.TypeRef, l string) string {
	e := t.Elem
	if e == nil || e.Kind == types.Optional || classOf(e) != nil && d.viewless(classOf(e)) {
		return ""
	}
	at := func(word string) string { return d.g.pl.Accessor(q, word) }
	isMap := t.Kind == types.Map || t.Kind == types.DepMap
	word := cruntime.CAt
	if isMap {
		word = cruntime.CValueAt
	}
	n, cur, x := d.fresh(countVar), d.fresh(cursorVar), d.fresh(elemVar)
	out, body := d.cursorBody(q, e, x, word, joinArgs(handleArgs(l), n))
	if !isMap {
		return fmt.Sprintf(listCursorFormat, cur, out, x, n, at(cruntime.CBegin), l, at(cruntime.CNext), body, at(cruntime.CLen))
	}
	k := d.fresh(keyVar)
	kt, _ := d.typed(t.Key, "")
	body += fmt.Sprintf(nextKeyFormat, eqText(kt, k, fmt.Sprintf(callFormat, at(cruntime.CKeyAt), joinArgs(handleArgs(l), n))))
	return fmt.Sprintf(mapCursorFormat, cur, out, x, kt, k, n, at(cruntime.CBegin), l, at(cruntime.CNext), body, at(cruntime.CLen))
}

// cursorBody is the type Next writes an element e of position q into, and the check of x, what it wrote, against the
// element read by word at args: a view against the getters at its row, a dependent view's arms against At<B>, a value.
func (d *driver) cursorBody(q string, e *ir.TypeRef, x, word, args string) (string, string) {
	elemAt := fmt.Sprintf(callFormat, d.g.pl.Accessor(q, word), args)
	c := classOf(e)
	switch {
	case c != nil && c == d.rootClass:
		return d.viewName(c), ""
	case c != nil:
		pos := q
		if d.recursive[c.QName()] {
			pos = d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
		}
		r := d.fresh(rowVar)
		return d.viewName(c), fmt.Sprintf(rowChecksFormat, d.g.pl.Row(pos), r, elemAt, d.classChecks(pos, handleArgs(r), x, c))
	case e.Kind == types.TypeApp:
		dep, ok := e.Named.(*ir.Dependent)
		if !ok {
			d.malformed(q)
			return "", ""
		}
		arms := armRead{get: func(br *ir.Branch) string { return d.g.pl.AtBranch(q, br) }, args: args, view: x, present: oneText, name: q, dep: dep}
		return d.viewName(dep), d.armChecks(arms)
	}
	out, _ := d.typed(e, d.g.pl.ElemPosition(q))
	return out, fmt.Sprintf(nextValueFormat, eqText(out, x, elemAt))
}

// tableChecks are a table entry's lookups (CS-10): Find of its key, Get of its id, FindBy<F> of each @stable field,
// each giving its row back.
func (d *driver) tableChecks(root string, t *ir.TypeRef, r string) string {
	at := func(word string) string { return d.g.pl.Accessor(root, word) }
	row := d.g.pl.Row(root)
	var b strings.Builder
	fmt.Fprintf(&b, rowFindFormat, row, at(cruntime.CFind), fmt.Sprintf(rowCallExpr, at(cruntime.CKey), r), r, findMark)
	fmt.Fprintf(&b, getCheckFormat, at(cruntime.CGet), at(cruntime.CGetID), r)
	for _, f := range d.findByFields(t) {
		key := fmt.Sprintf(rowCallExpr, d.g.pl.Getter(root, f, ""), r)
		fmt.Fprintf(&b, rowFindFormat, row, d.g.pl.FindByName(d.value, f), key, r, findByMark)
	}
	return b.String()
}

// findByFields are the fields of a table's record with a FindBy<F>: @stable, not optional, a coded table's code among them (CS-10).
func (d *driver) findByFields(t *ir.TypeRef) []*ir.Field {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok {
		d.malformed(d.value.Name)
		return nil
	}
	var out []*ir.Field
	for _, f := range rec.Fields {
		if f.Stable && !f.Optional {
			out = append(out, f)
		}
	}
	return out
}

// keyedCheck is a keyed list element's Find by its key field (CS-10, CS-14): at the root, its row back; in a row, its index.
func (d *driver) keyedCheck(q string, t *ir.TypeRef, elemRow, handle, i string) string {
	pos, key := d.keyOf(q, t)
	if key == nil {
		return ""
	}
	getKey := fmt.Sprintf(rowCallExpr, d.g.pl.Getter(pos, key, ""), elemRow)
	if handle == "" {
		return fmt.Sprintf(rowFindFormat, d.g.pl.Row(q), d.g.pl.Accessor(q, cruntime.CFind), getKey, elemRow, findMark)
	}
	return fmt.Sprintf(indexFindFormat, d.g.pl.Accessor(q, cruntime.CFind), joinArgs(handleArgs(handle), getKey), i)
}

// keyOf is a keyed list's key field and the position whose getters read it: the list's, or its class's segment.
func (d *driver) keyOf(q string, t *ir.TypeRef) (string, *ir.Field) {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok {
		d.malformed(q)
		return q, nil
	}
	k := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == t.KeyedBy.Name })
	if k < 0 {
		d.malformed(q)
		return q, nil
	}
	if d.recursive[rec.QName()] {
		return d.g.pl.SegmentPosition(d.root, &d.value.Type, rec), rec.Fields[k]
	}
	return q, rec.Fields[k]
}

// mapCheck is a map pair's Find of its key: its index back (CS-14).
func (d *driver) mapCheck(q, args, i string) string {
	key := fmt.Sprintf(callFormat, d.g.pl.Accessor(q, cruntime.CKeyAt), joinArgs(args, i))
	return fmt.Sprintf(indexFindFormat, d.g.pl.Accessor(q, cruntime.CFind), joinArgs(args, key), i)
}

// missProbe is a Find of a key no row holds (CT-13; CS-10, CS-14, §8a.9): its finder, leading arguments, the Len a handle's miss index is ("" at a root, whose miss is the row 0), the row type, the name a failure prints.
type missProbe struct {
	find, args, count, row, name string
}

// collMisses are the misses of a collection at q, args its leading arguments: a table's Find and FindBy<F>, a keyed
// list's and a map's Find, each of a key no row holds, false and *out written (CT-13).
func (d *driver) collMisses(q string, t *ir.TypeRef, args string) string {
	at := func(word string) string { return d.g.pl.Accessor(q, word) }
	p := missProbe{find: at(cruntime.CFind), args: args, row: d.g.pl.Row(q), name: q}
	keys := func(j string) string { return fmt.Sprintf(callFormat, at(cruntime.CKeyAt), joinArgs(args, j)) }
	if q != d.root {
		p.count = at(cruntime.CLen)
	}
	switch {
	case t.Kind == types.Map || t.Kind == types.DepMap:
		p.count = at(cruntime.CLen)
		return d.absent(t.Key, p, fmt.Sprintf(callFormat, at(cruntime.CLen), args), keys)
	case t.Kind == types.Table && q == d.root:
		keyAt := func(j string) string {
			return fmt.Sprintf(rowCallExpr, at(cruntime.CKey), fmt.Sprintf(rowCallExpr, at(cruntime.CAt), j))
		}
		return d.absent(&ir.TypeRef{Kind: types.String}, p, fmt.Sprintf(callFormat, at(cruntime.CLen), args), keyAt) + d.findByMisses(q, t)
	case t.Kind == types.Table:
		keyAt := func(j string) string { return fmt.Sprintf(callFormat, at(cruntime.CKey), joinArgs(args, j)) }
		return d.absent(&ir.TypeRef{Kind: types.String}, p, fmt.Sprintf(callFormat, at(cruntime.CLen), args), keyAt)
	case t.KeyedBy != nil:
		pos, key := d.keyOf(q, t)
		if key == nil {
			return ""
		}
		keyAt := func(j string) string {
			return fmt.Sprintf(rowCallExpr, d.g.pl.Getter(pos, key, ""), fmt.Sprintf(callFormat, at(cruntime.CAt), joinArgs(args, j)))
		}
		return d.absent(&key.Type, p, fmt.Sprintf(callFormat, at(cruntime.CLen), args), keyAt)
	}
	return ""
}

// findByMisses are a table's FindBy<F> of a value no row holds, each false and *out the handle 0 (CS-10, CT-13).
func (d *driver) findByMisses(root string, t *ir.TypeRef) string {
	var b strings.Builder
	count := fmt.Sprintf(callFormat, d.g.pl.Accessor(root, cruntime.CLen), selfName)
	for _, f := range d.findByFields(t) {
		p := missProbe{find: d.g.pl.FindByName(d.value, f), args: selfName, row: d.g.pl.Row(root), name: f.Name}
		keyAt := func(j string) string {
			return fmt.Sprintf(rowCallExpr, d.g.pl.Getter(root, f, ""), fmt.Sprintf(rowCallExpr, d.g.pl.Accessor(root, cruntime.CAt), j))
		}
		b.WriteString(d.absent(&f.Type, p, count, keyAt))
	}
	return b.String()
}

// miss is p's Find of key, which no row holds: false, and *out the handle 0 at a root, Len in a handle (CS-10, CS-14).
func (d *driver) miss(p missProbe, key string) string {
	f := d.fresh(foundVar)
	if p.count == "" {
		return fmt.Sprintf(rowMissFormat, p.row, f, p.find, joinArgs(p.args, key), p.name)
	}
	return fmt.Sprintf(indexMissFormat, f, p.find, joinArgs(p.args, key), p.count, p.args, p.name)
}

// absent probes p with a key of type kt that none of the count keys keyAt gives holds (DECISIONS 763 (1)): a string
// longer than every key, an integer past them or in a gap, an enum, kind or id member none is; where every value is held there is no probe, and the driver says so in a comment.
func (d *driver) absent(kt *ir.TypeRef, p missProbe, count string, keyAt func(string) string) string {
	if k := d.refKey(kt); kt.Kind == types.Ref && k != nil {
		kt = k
	}
	typ, j := d.leafType(kt), d.fresh(indexVar)
	switch {
	case typ == strType:
		mx, x, k := d.fresh(lengthVar), d.fresh(elemVar), d.fresh(keyVar)
		return fmt.Sprintf(strAbsentText, mx, j, count, x, keyAt(j), k, d.miss(p, k))
	case kt.Kind == types.Int:
		return d.intAbsent(typ, p, count, keyAt)
	}
	past := d.pastMiss(kt, p, count, keyAt)
	if cands := d.candidates(kt); len(cands) > 0 {
		arr, m, k, held := d.fresh(candidateVar), d.fresh(memberVar), d.fresh(keyVar), d.fresh(heldVar)
		return past + fmt.Sprintf(scanAbsentText, typ, arr, strings.Join(cands, argSep), m, k, j, held, count, eqText(typ, keyAt(j), k), d.miss(p, k))
	}
	return past + fmt.Sprintf(noAbsentFormat, typ)
}

// pastMiss probes p with a value past the codes' own type whose low bits are the first key's code, which no member holds (DECISIONS 781 (1)); "" for a key without codes or with codes as wide as a C int.
func (d *driver) pastMiss(kt *ir.TypeRef, p missProbe, count string, keyAt func(string) string) string {
	s := codesOf(kt)
	if s == nil || s.bits >= bits32 {
		return ""
	}
	k := d.fresh(keyVar)
	return fmt.Sprintf(pastMissFormat, count, d.leafType(kt), k, keyAt(zeroRow), 1<<s.bits, d.miss(p, k))
}

// intAbsent probes p with an integer of C type typ no key holds: one past the greatest, else one below the least, else
// the first gap upward from the least; none when the keys fill the type.
func (d *driver) intAbsent(typ string, p missProbe, count string, keyAt func(string) string) string {
	stem := strings.ToUpper(strings.TrimSuffix(typ, intTypeSuffix))
	least := fmt.Sprintf(limitMacroFormat, stem, minSuffix)
	if strings.HasPrefix(typ, lowerUnsigned) {
		least = fmt.Sprintf(castFormat, typ, zeroText)
	}
	hi, lo, k, j, x, room, held := d.fresh(keyVar), d.fresh(keyVar), d.fresh(keyVar), d.fresh(indexVar), d.fresh(elemVar), d.fresh(roomVar), d.fresh(heldVar)
	greatest := fmt.Sprintf(limitMacroFormat, stem, maxSuffix)
	return fmt.Sprintf(intAbsentText, typ, hi, lo, k, j, x, room, held, count, keyAt(j), greatest, least, d.miss(p, k))
}

// candidates are the values of a key type a scan picks an absent key from: an enum's members, a variant kind's cases,
// an id's entries (CS-08, CS-09); none for another type.
func (d *driver) candidates(kt *ir.TypeRef) []string {
	var out []string
	en, isEnum := kt.Named.(*ir.Enum)
	v, isVariant := kt.Named.(*ir.Variant)
	switch {
	case kt.Kind == types.Enum && isEnum:
		for _, m := range en.Members {
			out = append(out, d.enumerator(en, m))
		}
	case kt.Kind == types.VariantKind && isVariant:
		for _, c := range v.Cases {
			out = append(out, d.kindMember(v, c))
		}
	case kt.Kind == types.Ref && d.refID(kt) != "":
		out = d.idMembers(kt)
	}
	return out
}

// idMembers are the enumerators of the entries of the table a ref with an id names, in entry order (CS-09, CS-15).
func (d *driver) idMembers(kt *ir.TypeRef) []string {
	leaf := ir.RefLeaf(*kt)
	rec, ok := leaf.Ref.Elem.(*ir.Record)
	if !ok {
		return nil
	}
	var keys []string
	switch table := d.refTable(leaf.Ref); {
	case table != nil && table.Type.Coded != nil:
		keys = table.Type.Coded.Keys
	case table != nil:
		keys = table.IDs
	case leaf.Coded != nil:
		keys = leaf.Coded.Keys
	}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, d.g.planOf(leaf.Ref.Pkg).IDMember(rec, key))
	}
	return out
}
