package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/find_linear.txt
	findLinearText string
	//go:embed text/find_perm.txt
	findPermText string
	//go:embed text/find_sorted.txt
	findSortedText string
	//go:embed text/find_direct.txt
	findDirectText string
	//go:embed text/find_code.txt
	findCodeText string
	//go:embed text/get_id.txt
	getIDText string
)

// keyRead is how a lookup reads the key of the element at a position: its C type and a format of that position.
type keyRead struct {
	typ  string
	t    *ir.TypeRef
	read func(at string) (string, error)
}

// rootWords writes a value's root words but Len and its elements' (CS-10): a map's KeyAt and Find, a keyed list's Find, a table's Find, Key, Retired, Get, GetId and FindBy<F>.
func (w *walker) rootWords(c *coll) error {
	if c.isMap() {
		if err := w.keyAt(c); err != nil {
			return err
		}
		return w.collFind(c)
	}
	if c.t.Kind == types.Table {
		return w.tableWords(c)
	}
	if c.t.KeyedBy != nil && len(w.vb.lv.Lookups) > 0 {
		return w.findBy(c, w.g.pl.Accessor(c.q, cruntime.CFind), w.vb.lv.Lookups[0])
	}
	return nil
}

// tableWords writes a table value's Find, Key, Retired, Get, GetId and FindBy<F> (CS-10, CL-17, CL-18).
func (w *walker) tableWords(c *coll) error {
	ids := w.vb.lv.IDs
	rec, ok := c.t.Elem.Named.(*ir.Record)
	if ids == nil || !ok {
		return fmt.Errorf(fmtWrap, errMalformed, c.q)
	}
	pl := place{name: c.q, row: w.g.pl.Row(c.q)}
	key := keyRead{typ: strType, t: &ir.TypeRef{Kind: types.String}, read: w.columnAt(ids.Keys, strType)}
	if err := w.search(c, w.g.pl.Accessor(c.q, cruntime.CFind), key, ids.Find); err != nil {
		return err
	}
	for _, f := range []struct {
		word string
		col  *clayout.Column
		t    types.Kind
	}{{cruntime.CKey, ids.Keys, types.String}, {cruntime.CRetired, ids.Retired, types.Bool}} {
		a := &accessor{name: w.g.pl.Accessor(c.q, f.word), params: pl.params(w.vb.container)}
		a.body.write(w.entryCheck(f.word == cruntime.CRetired))
		v, err := w.leafAt(a, f.col, &ir.TypeRef{Kind: f.t}, pl.idx())
		if err != nil {
			return err
		}
		a.ret = v.ret
		w.finish(a, v, false)
		w.vb.add(a)
	}
	if err := w.ids(c, pl, rec); err != nil {
		return err
	}
	if err := w.findByCode(c, rec); err != nil {
		return err
	}
	for _, l := range w.vb.lv.Lookups {
		f := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == l.Name })
		if f < 0 {
			return fmt.Errorf(fmtWrap, errMalformed, l.Name)
		}
		if err := w.findBy(c, w.g.pl.FindByName(w.vb.iv, rec.Fields[f]), l); err != nil {
			return err
		}
	}
	return nil
}

// leafAt is column col's leaf of type t at row idx.
func (w *walker) leafAt(a *accessor, col *clayout.Column, t *ir.TypeRef, idx string) (got, error) {
	cr, err := w.leafCell(a, col, t, idx)
	if err != nil {
		return got{}, err
	}
	return w.leaf(t, col, cr)
}

// columnAt reads column col's leaf of C type typ at a position.
func (w *walker) columnAt(col *clayout.Column, typ string) func(string) (string, error) {
	return func(at string) (string, error) {
		return w.atText(col, &ir.TypeRef{Kind: types.String}, typ, at)
	}
}

// ids writes a table's Get and GetId (CS-10): an entry position's id, or a coded table's code from its code table (CL-18).
func (w *walker) ids(c *coll, pl place, rec *ir.Record) error {
	id := w.g.pl.IDName(rec)
	set := w.vb.iv.Type.Coded
	get := &accessor{ret: pl.row, name: w.g.pl.Accessor(c.q, cruntime.CGet), params: fmt.Sprintf(idParams, w.vb.container, id)}
	getID := &accessor{ret: id, name: w.g.pl.Accessor(c.q, cruntime.CGetID), params: pl.params(w.vb.container)}
	at, idOf := fmt.Sprintf(castFormat, uint64Type, cruntime.CParamID), fmt.Sprintf(castFormat, id, paren(rowIndexText))
	if set != nil {
		ct := intType(width(ir.TypeRef{Bits: set.Bits}), set.Signed)
		at = fmt.Sprintf(callCastFormat, w.g.pl.IDOrdinalOfCode(rec), passedType(&ir.TypeRef{Bits: set.Bits, Signed: set.Signed}), cruntime.CParamID)
		cr, err := w.cell(getID, w.vb.lv.IDs.Codes, rowIndexText)
		if err != nil {
			return err
		}
		idOf = fmt.Sprintf(doubleCastFormat, id, ct, paren(cr.vals[0]))
	}
	get.body.write(fmt.Sprintf(getIDText, at, c.rows, pl.row, cruntime.CLocalRow, w.idCheck(c.rows)))
	getID.body.write(w.entryCheck(false))
	getID.body.write(returned(idOf))
	w.vb.add(get)
	w.vb.add(getID)
	return nil
}

// findByCode writes a coded table's FindBy<F> of its code field (CS-10): the id's code-to-position, with no index of its own (CL-17 by code); false and the handle 0 for a code no entry has.
func (w *walker) findByCode(c *coll, rec *ir.Record) error {
	code, coded := ir.CodeField(w.vb.iv)
	if !coded {
		return nil
	}
	f := rec.Fields[code]
	typ, _, err := w.g.cType(f.Type)
	if err != nil {
		return err
	}
	a := &accessor{ret: boolType, name: w.g.pl.FindByName(w.vb.iv, f), params: fmt.Sprintf(findParams, w.vb.container, typ, w.g.pl.Row(c.q))}
	if c.rows == 0 {
		a.body.write(findNoCodeText)
	} else {
		a.body.write(fmt.Sprintf(findCodeText, w.g.pl.IDOrdinalOfCode(rec), passed(&f.Type, cruntime.CParamKey), c.rows))
	}
	w.vb.add(a)
	return nil
}

// entryCheck is the guard of an accessor of a table row that reads the id block, when the table's rows are a recursive
// class whose segment holds nested rows past its entries (DECISIONS 760): Retired is false there without reading, Key
// and GetId trap; "" for a table whose rows are its entries alone.
func (w *walker) entryCheck(retired bool) string {
	entries := w.vb.lv.Len
	if w.vb.lv.Segments[0].Rows <= entries {
		return ""
	}
	var b writer
	if retired {
		b.line(1, notEntryFormat, rowIndexText, entries)
	} else {
		b.line(1, trapPastFormat, rowIndexText, entries)
	}
	return b.String()
}

// idCheck is Get's trap of an id no entry holds: past the count, always for a table of no entry.
func (w *walker) idCheck(rows int) string {
	if rows == 0 {
		return trapText
	}
	return fmt.Sprintf(idCheckFormat, rows)
}

// findBy writes a lookup of a value's rows by a column (CL-17): a keyed list's Find, a table's FindBy<F>.
func (w *walker) findBy(c *coll, name string, l *clayout.Lookup) error {
	col := w.find(site{path: l.Name}, clayout.RoleValue)
	if col == nil {
		return fmt.Errorf(fmtColumn, errMalformed, l.Name, clayout.RoleValue)
	}
	rec, ok := c.t.Elem.Named.(*ir.Record)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, c.q)
	}
	f := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == l.Name })
	if f < 0 {
		return fmt.Errorf(fmtWrap, errMalformed, l.Name)
	}
	t := &rec.Fields[f].Type
	typ, _, err := w.g.cType(*t)
	if err != nil {
		return err
	}
	return w.search(c, name, keyRead{typ: typ, t: t, read: func(at string) (string, error) { return w.atText(col, t, typ, at) }}, l)
}

// atText is col's leaf of type t, C type typ, at a position, as an expression (a lookup's key, CL-17).
func (w *walker) atText(col *clayout.Column, t *ir.TypeRef, typ, at string) (string, error) {
	cr, err := readCell(&reading{b: w.vb.block, col: col, at: at, inline: w.vb.inline, codeTable: w.codeTable(t)})
	if err != nil {
		return "", err
	}
	return w.convert(t, typ, col, cr.vals)
}

// search writes a value's Find or FindBy<F> through lookup l (CL-17): a binary search of the key column, through a sorted index or in order, or a direct array over the key span; false and the handle 0 for a miss.
func (w *walker) search(c *coll, name string, k keyRead, l *clayout.Lookup) error {
	row := w.g.pl.Row(c.q)
	a := &accessor{ret: boolType, name: name, params: fmt.Sprintf(findParams, w.vb.container, k.typ, row)}
	if l.Form == clayout.FormDirect {
		at, err := w.lookupAt(a, l, cruntime.CLocalProbe)
		if err != nil {
			return err
		}
		a.body.write(fmt.Sprintf(findDirectText, w.order(k, cruntime.CParamKey), l.Base, l.Index.Count, at, c.rows))
		w.vb.add(a)
		return nil
	}
	at, err := w.lookupAt(a, l, cruntime.CLocalProbe)
	if err != nil {
		return err
	}
	key, err := k.read(cruntime.CLocalAt)
	if err != nil {
		return err
	}
	a.body.write(fmt.Sprintf(findSortedText, c.rows, at, k.typ, key, w.compare(k, cruntime.CLocalEl, cruntime.CParamKey)))
	w.vb.add(a)
	return nil
}

// lookupAt is a lookup's position at index i: i itself in order, else its index array's entry (CL-17).
func (w *walker) lookupAt(a *accessor, l *clayout.Lookup, i string) (string, error) {
	b := w.vb.block
	if l == nil || l.Index == nil {
		return fmt.Sprintf(castFormat, sizeType, i), nil
	}
	r := &reading{b: b, inline: w.vb.header(a), col: &clayout.Column{Path: l.Name}}
	text, err := r.window(l.Index, i)
	return fmt.Sprintf(castFormat, sizeType, paren(addBase(text, l.Index.Base))), err
}

// order is a key as the lookups order it (CL-21): this package's @codes enum by its declaration position, any other key
// as it is (another package's @codes enum is held, and ordered, by its code; DECISIONS 754 (3)).
func (w *walker) order(k keyRead, x string) string {
	t := bare(k.t)
	if key := refKey(t); key != nil { // a ref held by its key is ordered as that key
		t = key
	}
	if e, ok := t.Named.(*ir.Enum); ok && e.Codes != nil && t.Kind == types.Enum && e.Pkg == w.g.p.Name {
		return fmt.Sprintf(callFormat, w.g.pl.Helper(w.g.pl.EnumName(e), cruntime.CToPosition), x)
	}
	return x
}

// compare is the comparison of a and b in the key order (CL-21): strings by bytes, any other key as order gives it.
func (w *walker) compare(k keyRead, a, b string) string {
	if k.typ == strType {
		return fmt.Sprintf(strCmpFormat, a, b)
	}
	return fmt.Sprintf(cmpFormat, w.order(k, a), w.order(k, b))
}

// collFind writes a map's, keyed list's or table field's Find (CS-14): a linear scan when no instance passes 16 rows, else a binary search of the instance's sorted-order permutation (G4); false and *out = Len for a miss.
func (w *walker) collFind(c *coll) error {
	k, ok, err := w.collKey(c)
	if err != nil || !ok {
		return err
	}
	a := &accessor{ret: boolType, name: w.accessor(c.q, cruntime.CFind)}
	switch {
	case c.param == "" && w.vb.container == "":
		a.params, a.args = fmt.Sprintf(bareFindParams, k.typ), joinArgs(cruntime.CParamKey, cruntime.CParamOut)
	case c.param == "":
		a.params = fmt.Sprintf(rootFindParams, w.vb.container, k.typ)
	default:
		a.params = fmt.Sprintf(collFindParams, c.params(w.vb.container), k.typ)
	}
	count, base := countText(c.rows), zeroRow
	if c.param != "" {
		count, base = fmt.Sprintf(handleCountFormat, c.param), fmt.Sprintf(handleAtFormat, c.param)
	}
	elem, err := k.read(fmt.Sprintf(addRowFormat, base, cruntime.CLocalAt))
	if err != nil {
		return err
	}
	// a handle past its segment is a miss, never a trap (DECISIONS 751 (1))
	switch {
	case c.param == "" && c.rows == 0: // an empty root map, a none optional one's among them (DECISIONS 764): no loop to write
		a.body.write(fmt.Sprintf(findEmptyFormat, cruntime.CParamKey, cruntime.CParamOut))
	case c.find == nil || c.find.Form != clayout.FormPermutation:
		a.body.write(fmt.Sprintf(findLinearText, count, k.typ, elem, w.equal(k), cruntime.CLocalAt, base, c.rows))
	default:
		probe, err := w.lookupAt(a, c.find, fmt.Sprintf(addRowFormat, base, cruntime.CLocalProbe))
		if err != nil {
			return err
		}
		a.body.write(fmt.Sprintf(findPermText, count, probe, k.typ, elem, w.compare(k, cruntime.CLocalEl, cruntime.CParamKey), base, c.rows))
	}
	w.vb.add(a)
	return nil
}

// equal is the test of a found key against the key sought.
func (w *walker) equal(k keyRead) string {
	if k.typ == strType {
		return fmt.Sprintf(strEqFormat, cruntime.CLocalEl, cruntime.CParamKey)
	}
	return fmt.Sprintf(eqFormat, cruntime.CLocalEl, cruntime.CParamKey)
}

// collKey is the key a collection's Find reads: a map's key, a keyed list's key field, a table field's key; none for a plain list.
func (w *walker) collKey(c *coll) (keyRead, bool, error) {
	switch {
	case c.isMap():
		return w.siteKey(c.key, c.t.Key)
	case c.t.Kind == types.Table:
		col, err := w.column(c.elem, clayout.RoleKey)
		return keyRead{typ: strType, t: &ir.TypeRef{Kind: types.String}, read: w.columnAt(col, strType)}, err == nil, err
	case c.t.KeyedBy != nil:
		rec, ok := c.t.Elem.Named.(*ir.Record)
		if !ok {
			return keyRead{}, false, fmt.Errorf(fmtWrap, errMalformed, c.q)
		}
		f := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == c.t.KeyedBy.Name })
		if f < 0 {
			return keyRead{}, false, fmt.Errorf(fmtWrap, errMalformed, c.q)
		}
		return w.elemKey(c, rec.Fields[f])
	}
	return keyRead{}, false, nil
}

// siteKey reads a leaf of type t at s.
func (w *walker) siteKey(s site, t *ir.TypeRef) (keyRead, bool, error) {
	col, err := w.column(s, clayout.RoleValue)
	if err != nil {
		return keyRead{}, false, err
	}
	typ, _, err := w.g.cType(*t)
	return keyRead{typ: typ, t: t, read: func(at string) (string, error) { return w.atText(col, t, typ, at) }}, err == nil, err
}

// elemKey reads a keyed list's key field: in the element's row, or through its row index in its class's segment (CL-02).
func (w *walker) elemKey(c *coll, f *ir.Field) (keyRead, bool, error) {
	cl := classOf(c.t.Elem)
	if cl == nil || !w.recursive(cl) {
		return w.siteKey(c.elem.to(f.Name), &f.Type)
	}
	rowCol, err := w.column(c.elem, clayout.RoleRow)
	if err != nil {
		return keyRead{}, false, err
	}
	k, ok, err := w.siteKey(site{seg: rowCol.Segment, path: f.Name}, &f.Type)
	inner := k.read
	k.read = func(at string) (string, error) {
		cr, err := readCell(&reading{b: w.vb.block, col: rowCol, at: at, inline: w.vb.inline})
		if err != nil {
			return "", err
		}
		return inner(cr.vals[0])
	}
	return k, ok, err
}
