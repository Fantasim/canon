package binwire

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// fnsSection is the package functions' block (BINARY.md §5.7, §6.1 step 12): the four bytes of its row end, then its size, within the head (`section`); its padding (`padding`); then its row, each stored package function in declaration order one level below it, and no byte left (`rowLength`).
func (d *decoder) fnsSection(at int) (int, error) {
	if err := d.fit(at, u32Bytes, diag.KindBinFns); err != nil {
		return 0, err
	}
	size := u32Bytes + u32At(d.file, at)
	end := int64(at) + size
	if err := d.fit(at, size+int64(padLen(int(end%align))), diag.KindBinFns); err != nil {
		return 0, err
	}
	if err := d.padding(int(end), padLen(int(end%align))); err != nil {
		return 0, err
	}
	d.note(at, u32Bytes, lsRowEnd)
	d.cur, d.level = cursor{b: d.file, pos: at + u32Bytes, end: int(end)}, 1
	d.deps, d.binds = nil, nil
	d.doc.Fns = make([]Node, 0, len(d.fns))
	for _, fn := range d.fns {
		n, err := d.packageFn(fn)
		if err != nil {
			return 0, err
		}
		d.doc.Fns = append(d.doc.Fns, n)
	}
	d.level = 0
	if d.cur.pos != d.cur.end && kept(vRowLength) {
		return 0, refuseAt(vRowLength, int64(d.cur.pos), int64(0))
	}
	return int(end) + padLen(int(end%align)), nil
}

// packageFn is one package function's data in the block: its result as a value of its type, a lookup per §4.12.
func (d *decoder) packageFn(fn *ir.ExportFn) (Node, error) {
	defer d.leave(d.enter("", stepFn+fn.Name))
	d.site.big = fn.BigInt
	if len(fn.Params) > 0 {
		err := d.down(fnStep(fn.Name), nil)
		defer d.up()
		if err != nil {
			return Node{}, err
		}
		return d.lookup(fn)
	}
	n, err := d.child(&fn.Result, fnStep(fn.Name))
	if n.form == formSome {
		n = n.kids[0]
	}
	return n, err
}

// readChunks reads every chunk in ascending order (BINARY.md §6.2, §6.4).
func (d *decoder) readChunks() error {
	d.doc.Kind = int(d.kind)
	elem := &d.v.Type
	switch d.kind {
	case KindKeyed:
		elem, d.keyAt = d.v.Type.Elem, keyedIndex(&d.v.Type)
	case KindTable:
		elem, d.keyAt = d.v.Type.Elem, codeIndex(&d.v.Type)
	case KindList:
		elem = d.v.Type.Elem
	}
	start := d.h
	for c, e := range d.ends {
		if err := d.heldChunk(c, start, e); err != nil {
			return err
		}
		if err := d.chunk(c, start, e, elem); err != nil {
			return err
		}
		start = e
	}
	return nil
}

// chunk is chunk c from s to e: its checksum (`chunkChecksum`), its row ends (`rowEnd`), its length (`chunkLength`)
// and padding, then its rows in order.
func (d *decoder) chunk(c, s, e int, elem *ir.TypeRef) error {
	if int64(crc(d.file[s:e])) != d.crcs[c] && kept(vChunkChecksum) {
		return refuseAt(vChunkChecksum, int64(s), int64(c))
	}
	m, first := 1, c*ChunkRows
	if d.kind != KindValue {
		m = min(ChunkRows, d.r-first)
	}
	ends, err := d.rowEnds(s, e, m, first)
	if err != nil {
		return err
	}
	body := s + m*u32Bytes
	last := body + ends[m-1]
	if e != last+padLen(last) && kept(vChunkLength) {
		return refuseAt(vChunkLength, int64(last+padLen(last)), int64(c))
	}
	if err := d.padding(last, padLen(last)); err != nil {
		return err
	}
	from := body
	for j := range m {
		if err := d.row(first+j, from, body+ends[j], elem); err != nil {
			return err
		}
		from = body + ends[j]
	}
	return nil
}

// rowEnds are a chunk's m row ends: the table within the chunk (`rowEnd` at s), each end at least the previous and
// within the chunk (`rowEnd` at the entry).
func (d *decoder) rowEnds(s, e, m, first int) ([]int, error) {
	// An equivalent mutant without this guard: the first entry's check below refuses at s with the same text.
	if e-s < m*u32Bytes && kept(vRowEnd) {
		return nil, refuseAt(vRowEnd, int64(s), int64(first))
	}
	ends, prev := make([]int, m), int64(0)
	for j := range m {
		x := u32At(d.file, s+j*u32Bytes)
		if (x < prev || int64(m*u32Bytes)+x > int64(e-s)) && kept(vRowEnd) {
			return nil, refuseAt(vRowEnd, int64(s+j*u32Bytes), int64(first+j))
		}
		ends[j], prev = int(x), x
		d.note(s+j*u32Bytes, u32Bytes, lsRowEnd)
	}
	return ends, nil
}

// row reads row i, from start to end, as one value of the row type at level 1; then no byte left (`rowLength`), a
// keyed list's key field equal to its key (`keyField`), a coded table's code field equal to its code (`codeField`).
func (d *decoder) row(i, start, end int, elem *ir.TypeRef) error {
	d.cur, d.level = cursor{b: d.file, pos: start, end: end}, 0
	d.deps, d.binds = nil, nil
	d.site = site{field: d.v.Name}
	s := indexStep(i)
	if d.kind == KindValue {
		s.index = noIndex
	} else {
		d.site.levels = append(d.site.levels, LevelElem)
	}
	n, err := d.child(elem, s)
	if err != nil {
		return err
	}
	if d.cur.pos != end && kept(vRowLength) {
		return refuseAt(vRowLength, int64(d.cur.pos), int64(i))
	}
	d.doc.Rows = append(d.doc.Rows, n)
	return d.rowKey(i, start, n)
}

// rowKey judges row i's key field (a keyed list) or code field (a coded table) against the key column.
func (d *decoder) rowKey(i, start int, n Node) error {
	switch {
	case d.kind == KindKeyed:
		if k, ok := d.fieldKey(n, d.keyAt); (!ok || compareKeys(k, d.col.keys[i]) != 0) && kept(vKeyField) {
			return refuseAt(vKeyField, int64(start), int64(i))
		}
	case d.kind == KindTable && d.v.Type.Coded != nil:
		if k, ok := d.fieldKey(n, d.keyAt); (!ok || k.n != d.col.keys[i].n) && kept(vCodeField) {
			return refuseAt(vCodeField, int64(start), int64(i))
		}
	}
	return nil
}

// fieldKey is the key the non-input field at index at of a record node holds, as the key column writes it.
func (d *decoder) fieldKey(n Node, at int) (keyOf, bool) {
	if n.form != formRecord || at < 0 || at >= len(n.kids) {
		return keyOf{}, false
	}
	return nodeKey(n.kids[at])
}

// nodeKey is a key node as the key column holds it: a String, an integer, an ordinal, a coded ref's code.
func nodeKey(n Node) (keyOf, bool) {
	if n.form == formRef && n.elem != elemCoded {
		return nodeKey(n.kids[0])
	}
	k, ok := keyForms[n.form]
	return keyOf{form: k, s: n.s, n: n.n}, ok
}

// keyedIndex is the index of a keyed list's key field among its record's non-input fields, −1 for none.
func keyedIndex(t *ir.TypeRef) int {
	return fieldIndex(t, func(f *ir.Field) bool { return t.KeyedBy != nil && f.Name == t.KeyedBy.Name })
}

// codeIndex is the index of a coded table's code field, its @stable integer field, among the non-input fields.
func codeIndex(t *ir.TypeRef) int { return fieldIndex(t, isCodeField) }

// isCodeField reports a coded table's code field: @stable and an integer.
func isCodeField(f *ir.Field) bool { return f.Stable && f.Type.Kind == types.Int }

// fieldIndex is the index among the row record's non-input fields of the first that is, −1 for none.
func fieldIndex(t *ir.TypeRef, is func(*ir.Field) bool) int {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok {
		return noIndex
	}
	written := slices.DeleteFunc(slices.Clone(rec.Fields), func(f *ir.Field) bool { return f.Input != nil })
	return slices.IndexFunc(written, is)
}
