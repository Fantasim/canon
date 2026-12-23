package cgen

import (
	_ "embed"
	"fmt"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/begin.txt
	beginText string
	//go:embed text/next.txt
	nextText string
	//go:embed text/next_pair.txt
	nextPairText string
	//go:embed text/mask_at.txt
	maskAtText string
	//go:embed text/read_rec.txt
	readRecText string
	//go:embed text/read_at_optional.txt
	readAtOptionalText string
)

// coll is a collection position (CS-10, CS-14): its name and type, its handle's C type and parameter ("" at a value's root, whose rows are indexed directly), the sites of its elements (a map's values) and a map's keys, its child segment's rows, a bits list's mask and the site it lies at, the segment's Find.
type coll struct {
	q, handle, param string
	t                *ir.TypeRef
	elem, key        site
	rows             int
	mask             *clayout.Column
	at               site
	find             *clayout.Lookup
}

// isMap reports a map or a dependent map.
func (c *coll) isMap() bool { return c.t.Kind == types.Map || c.t.Kind == types.DepMap }

// value is the type of an element, or of a map's value.
func (c *coll) value() *ir.TypeRef { return c.t.Elem }

// params are an accessor's parameters on c: the container, then the handle; none for a constant's (CS-08).
func (c *coll) params(container string) string {
	switch {
	case c.param == "" && container == "":
		return voidParams
	case c.param == "":
		return fmt.Sprintf(containerParam, container)
	}
	return fmt.Sprintf(handleParams, container, c.handle, c.param)
}

// indexArgs are a constant's index argument, the arguments its wrapper passes (CS-08); none on a container.
func (c *coll) indexArgs(container string) string {
	if c.param == "" && container == "" {
		return cruntime.CParamIndex
	}
	return ""
}

// joinArgs is the arguments a, then b.
func joinArgs(a, b string) string {
	if a == "" {
		return b
	}
	return a + listSep + space + b
}

// index is the parameters with the index i: the index alone for a constant's (CS-08).
func (c *coll) index(container string) string {
	if c.param == "" && container == "" {
		return indexParam
	}
	return fmt.Sprintf(indexParams, c.params(container))
}

// row is the row of element i: the index at the root, else the handle's begin plus i, or the mask's row.
func (c *coll) row() string {
	switch {
	case c.param == "":
		return cruntime.CParamIndex
	case c.mask != nil:
		return fmt.Sprintf(handleAtFormat, c.param)
	}
	return fmt.Sprintf(elemRowFormat, c.param, cruntime.CParamIndex)
}

// check is the trap of an index past the count or a handle past its segment (CS-14, §8a.9).
func (c *coll) check() string {
	switch {
	case c.rows == 0 && c.param == "":
		return fmt.Sprintf(voidFormat+space+trapText, cruntime.CParamIndex)
	case c.rows == 0:
		return fmt.Sprintf(voidFormat+space+voidFormat+space+trapText, c.param, cruntime.CParamIndex)
	case c.param == "":
		return fmt.Sprintf(trapPastFormat, cruntime.CParamIndex, c.rows)
	case c.mask != nil:
		return fmt.Sprintf(maskCheckFormat, cruntime.CParamIndex, c.param, c.rows)
	}
	return fmt.Sprintf(elemCheckFormat, cruntime.CParamIndex, c.param, c.rows)
}

// coll writes collection position q of type t whose ends or mask column is at s (CS-14): its words, then its elements' or values' positions.
func (w *walker) coll(q string, t *ir.TypeRef, s site) error {
	c := &coll{q: q, t: t, handle: listType, param: cruntime.CParamList, at: s}
	if c.isMap() {
		c.handle, c.param = mapType, cruntime.CParamMap
	}
	if c.mask = w.find(s, clayout.RoleMask); c.mask != nil {
		c.rows = w.vb.lv.Segments[s.seg].Rows
	} else {
		ends, err := w.column(s, clayout.RoleEnds)
		if err != nil {
			return err
		}
		child := w.vb.lv.Segments[ends.Segment]
		c.elem, c.rows, c.find = site{seg: ends.Segment}, child.Rows, child.Find
	}
	if c.isMap() {
		c.key, c.elem = c.elem.to(cruntime.CParamKey), c.elem.to(cruntime.CParamValue)
	}
	return w.collWords(c)
}

// rootColl writes a value's root position of collection type t (CS-10): its own rows, indexed directly.
func (w *walker) rootColl(t *ir.TypeRef) error {
	c := &coll{q: w.root, t: t, rows: w.vb.lv.Len, elem: site{}, find: w.vb.lv.Segments[0].Find}
	if c.isMap() {
		c.key, c.elem = site{path: cruntime.CParamKey}, site{path: cruntime.CParamValue}
	}
	if err := w.length(c); err != nil {
		return err
	}
	if err := w.rootWords(c); err != nil {
		return err
	}
	return w.elems(c)
}

// collWords writes a collection's words below a value's root (CS-14): Len, a table field's Key and Retired, a map's KeyAt, Find, the cursor, then its elements'.
func (w *walker) collWords(c *coll) error {
	if err := w.length(c); err != nil {
		return err
	}
	steps := []func(*coll) error{w.tableField, w.keyAt, w.collFind}
	for _, step := range steps {
		if err := step(c); err != nil {
			return err
		}
	}
	return w.elems(c)
}

// length writes Len: the handle's count, or the value's row count at its root.
func (w *walker) length(c *coll) error {
	a := &accessor{ret: countType, name: w.accessor(c.q, cruntime.CLen), params: c.params(w.vb.container)}
	if c.param == "" {
		a.body.write(returned(countText(c.rows)))
	} else {
		a.body.write(returned(fmt.Sprintf(handleCountFormat, c.param)))
	}
	w.vb.add(a)
	return nil
}

// elems writes a collection's element words and positions (CS-14, CS-17): At (At<Branch> for dependent elements), ReadAt, or a map's ValueAt and ReadValueAt, but for a record without a view, whose rows At and ValueAt give (DECISIONS 780 (2)); then the position of record, variant or collection elements.
func (w *walker) elems(c *coll) error {
	e := bare(c.value())
	word, read := cruntime.CAt, cruntime.CReadAt
	if c.isMap() {
		word, read = cruntime.CValueAt, cruntime.CReadValueAt
	}
	if e.Kind == types.TypeApp {
		if err := w.atBranches(c, e); err != nil {
			return err
		}
		return w.cursor(c)
	}
	pos := c.q
	if containedKinds[e.Kind] && classOf(e) == nil {
		pos = w.g.pl.ElemPosition(c.q)
	}
	if err := w.element(c, word, pos); err != nil {
		return err
	}
	if cl := classOf(e); cl != nil && c.param != "" && !w.g.pl.Viewless(cl) {
		if err := w.readAt(c, read, word, w.elemPlace(pos, cl)); err != nil {
			return err
		}
	}
	if c.param != "" {
		if err := w.cursor(c); err != nil {
			return err
		}
	}
	return w.elemPosition(c, e, pos)
}

// elemPlace is the position whose Read fills an element's view: a recursive class's segment, else pos.
func (w *walker) elemPlace(pos string, cl ir.Type) string {
	if w.recursive(cl) {
		return w.g.pl.SegmentPosition(w.root, &w.vb.iv.Type, cl)
	}
	return pos
}

// elemPosition writes the position of a collection's elements: a class at its own rows or its segment, a nested collection.
func (w *walker) elemPosition(c *coll, e *ir.TypeRef, pos string) error {
	cl := classOf(e)
	switch {
	case cl != nil && c.param == "" && w.vb.lv.Segments[0].Class == cl.QName():
		return w.class(place{name: pos, site: c.elem, row: w.g.pl.Row(pos)}, cl)
	case cl != nil || containedKinds[e.Kind]:
		return w.nested(pos, e, c.elem)
	}
	return nil
}

// element writes At (or a map's ValueAt): the element at i, trapping past the count or the segment; a mask's i-th set bit (CL-10).
func (w *walker) element(c *coll, word, pos string) error {
	a := &accessor{name: w.accessor(c.q, word), params: c.index(w.vb.container), args: c.indexArgs(w.vb.container)}
	a.body.text(1, c.check())
	if c.mask != nil {
		return w.maskAt(a, c)
	}
	e := c.value()
	if cl := classOf(bare(e)); cl != nil && c.param == "" && w.vb.lv.Segments[0].Class == cl.QName() {
		v := rowGot(w.g.pl.Row(pos), c.row(), "")
		a.ret = v.ret
		w.finish(a, v, false)
	} else if err := w.slot(a, e, false, slotAt{c.elem, c.row(), pos}); err != nil {
		return err
	}
	w.vb.add(a)
	if w.find(c.elem, clayout.RoleDefine) == nil {
		return nil
	}
	value := &accessor{name: w.g.pl.Accessor(c.q, cruntime.CAtValue), params: c.index(w.vb.container)}
	value.body.text(1, c.check())
	return w.defineGetter(value, slotAt{c.elem, c.row(), ""}, false) // a [ref D] list's AtValue (CS-14)
}

// maskAt is a mask-form bits list's At: the member whose code is the i-th set bit of the row's mask (CS-14, CL-10).
func (w *walker) maskAt(a *accessor, c *coll) error {
	cr, err := readCell(&reading{b: w.vb.block, col: c.mask, at: c.row(), inline: w.vb.header(a), noCount: true})
	if err != nil {
		return err
	}
	en, ok := bare(c.value()).Named.(*ir.Enum)
	if !ok || en.Codes == nil {
		return fmt.Errorf(fmtWrap, errMalformed, c.q)
	}
	a.ret = w.g.plan(en).EnumName(en)
	code := intType(width(*en.Codes), en.Codes.Signed)
	a.body.write(fmt.Sprintf(maskAtText, a.ret, code, cr.vals[0], cruntime.CParamIndex))
	w.vb.add(a)
	return nil
}

// readAt writes ReadAt (a map's ReadValueAt): the element's view, through its position's Read (CS-14, CS-22); an optional one's returns whether it is present, *out as Read leaves an absent record field's member when it is not, and is defined in .gen.c (DECISIONS 780 (3)).
func (w *walker) readAt(c *coll, read, word, pos string) error {
	cl := classOf(bare(c.value()))
	view := w.g.plan(cl).ViewName(cl)
	a := &accessor{ret: voidType, name: w.g.pl.Accessor(c.q, read), params: fmt.Sprintf(outParam, c.index(w.vb.container), view)}
	reader, row, at := w.g.pl.Accessor(pos, cruntime.CRead), w.g.pl.Row(pos), w.g.pl.Accessor(c.q, word)
	if cl == w.rootClass {
		reader, row = w.g.pl.Accessor(pos, cruntime.CReadRec), recType // an element of the value's own class is its canon_rec
	}
	if c.value().Kind == types.Optional {
		var absent accessor
		if err := w.zeroView(&absent, nestedDepth, cruntime.CParamOut+arrow, cl); err != nil {
			return err
		}
		a.ret, a.outOfLine = boolType, true
		a.body.write(fmt.Sprintf(readAtOptionalText, row, at, c.param, absent.body.String(), reader))
	} else {
		a.body.line(1, readCallFormat, reader, at, c.param)
	}
	w.vb.add(a)
	return nil
}

// keyAt writes a map's KeyAt (CS-14).
func (w *walker) keyAt(c *coll) error {
	if !c.isMap() {
		return nil
	}
	a := &accessor{name: w.accessor(c.q, cruntime.CKeyAt), params: c.index(w.vb.container), args: c.indexArgs(w.vb.container)}
	a.body.text(1, c.check())
	if err := w.slot(a, c.t.Key, false, slotAt{c.key, c.row(), ""}); err != nil {
		return err
	}
	w.vb.add(a)
	return nil
}

// tableField writes a table field's Key and Retired, by index (CS-14).
func (w *walker) tableField(c *coll) error {
	if c.t.Kind != types.Table {
		return nil
	}
	for _, f := range []struct {
		word string
		role clayout.Role
		t    *ir.TypeRef
	}{{cruntime.CKey, clayout.RoleKey, &ir.TypeRef{Kind: types.String}}, {cruntime.CRetired, clayout.RoleRetired, &ir.TypeRef{Kind: types.Bool}}} {
		col, err := w.column(c.elem, f.role)
		if err != nil {
			return err
		}
		a := &accessor{name: w.g.pl.Accessor(c.q, f.word), params: c.index(w.vb.container)}
		a.body.text(1, c.check())
		cr, err := w.leafCell(a, col, f.t, c.row())
		if err != nil {
			return err
		}
		v, err := w.leaf(f.t, col, cr)
		if err != nil {
			return err
		}
		a.ret = v.ret
		w.finish(a, v, false)
		w.vb.add(a)
	}
	return nil
}

// cursor writes Begin and Next (CS-14): Next yields the elements in order through At, ReadAt, or a map's KeyAt and ValueAt; a list of optional elements and a map of optional values have none (DECISIONS 750 (2)), nor have those of a record without a view (780 (2)).
func (w *walker) cursor(c *coll) error {
	e := c.value()
	if cl := classOf(e); e.Kind == types.Optional || cl != nil && w.g.pl.Viewless(cl) {
		return nil
	}
	begin := &accessor{ret: voidType, name: w.g.pl.Accessor(c.q, cruntime.CBegin), params: fmt.Sprintf(cursorParams, c.params(w.vb.container))}
	begin.body.write(fmt.Sprintf(beginText, c.param))
	w.vb.add(begin)
	next := &accessor{ret: boolType, name: w.g.pl.Accessor(c.q, cruntime.CNext)}
	return w.next(next, c)
}

// next writes Next's body: one element per step, the element's view for a record or a dependent value.
func (w *walker) next(a *accessor, c *coll) error {
	e := bare(c.value())
	var outType, call string
	switch cl := classOf(e); {
	case cl != nil:
		outType, call = w.g.plan(cl).ViewName(cl), fmt.Sprintf(readNextFormat, w.g.pl.Accessor(c.q, c.readWord()), c.param, c.target())
	case e.Kind == types.TypeApp:
		return w.dependentNext(a, c, e)
	default:
		t, _, err := w.g.cType(*e)
		if err != nil {
			return err
		}
		outType, call = t, fmt.Sprintf(atNextFormat, w.g.pl.Accessor(c.q, c.elemWord()), c.param, c.target())
	}
	if c.isMap() {
		k, _, err := w.g.cType(*c.t.Key)
		if err != nil {
			return err
		}
		a.params = fmt.Sprintf(nextPairParams, w.vb.container, k, outType)
		a.body.write(fmt.Sprintf(nextPairText, c.handle, c.param, w.g.pl.Accessor(c.q, cruntime.CKeyAt), call))
	} else {
		a.params = fmt.Sprintf(nextParams, w.vb.container, outType)
		a.body.write(fmt.Sprintf(nextText, c.handle, c.param, call))
	}
	w.vb.add(a)
	return nil
}

// target is what Next writes an element into: out, or a map's value.
func (c *coll) target() string {
	if c.isMap() {
		return cruntime.CParamValue
	}
	return cruntime.CParamOut
}

// elemWord is At, or a map's ValueAt.
func (c *coll) elemWord() string {
	if c.isMap() {
		return cruntime.CValueAt
	}
	return cruntime.CAt
}

// readWord is ReadAt, or a map's ReadValueAt.
func (c *coll) readWord() string {
	if c.isMap() {
		return cruntime.CReadValueAt
	}
	return cruntime.CReadAt
}
