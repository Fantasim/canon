package binwire

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// rowSet is a file's rows (BINARY.md §5.1): its kind, the row type, and each row's value.
type rowSet struct {
	kind byte
	elem *ir.TypeRef
	rows []value.Value
}

// rowsOf are the rows of value v of type t: a list's or keyed list's elements, a table's records, else v itself.
func rowsOf(t *ir.TypeRef, v value.Value) (rowSet, error) {
	switch x := v.(type) {
	case *value.List:
		if t.Kind == types.List && t.Elem != nil {
			var kind byte = KindList
			if t.KeyedBy != nil {
				kind = KindKeyed
			}
			return rowSet{kind: kind, elem: t.Elem, rows: x.Elems}, nil
		}
	case *value.Table:
		if t.Kind == types.Table && t.Elem != nil {
			rows := make([]value.Value, len(x.Entries))
			for i, r := range x.Entries {
				rows[i] = r
			}
			return rowSet{kind: KindTable, elem: t.Elem, rows: rows}, nil
		}
	}
	if t.Kind == types.List || t.Kind == types.Table {
		return rowSet{}, mismatch(t, v)
	}
	return rowSet{kind: KindValue, elem: t, rows: []value.Value{v}}, nil
}

// chunkEntry is one chunk's directory entry (BINARY.md §5.4): its end in the chunks' bytes, its padding included, and its checksum.
type chunkEntry struct {
	end int
	sum uint32
}

// file is v's binary data file, with the package functions fns and their data ws when it carries them (BINARY.md §5.2): the rows first, since the head's directory holds each chunk's end and checksum.
func (e *encoder) file(v *ir.Value, fns []*ir.ExportFn, ws []wire.Fn) ([]byte, error) {
	set, err := rowsOf(&v.Type, v.V)
	if err != nil {
		return nil, err
	}
	if set.kind == KindList && e.zeroSize(set.elem) {
		return nil, fmt.Errorf(fmtAt, ErrNoForm, whyZeroSize)
	}
	if err := e.checkCount(len(set.rows)); err != nil {
		return nil, err
	}
	dir, err := e.chunks(set)
	if err != nil {
		return nil, err
	}
	body := e.out
	cols, err := columns(&v.Type, set)
	if err != nil {
		return nil, err
	}
	block, err := e.fnsRow(fns, ws)
	if err != nil || e.dry {
		return nil, err
	}
	return e.assemble(head{v: v, set: set, cols: cols, block: block}, body, dir)
}

// chunks encodes the rows, 256 per chunk, back to back in e.out (BINARY.md §5.4): each chunk its row ends, its rows, its padding; none in a dry walk.
func (e *encoder) chunks(set rowSet) ([]chunkEntry, error) {
	e.out = pager{}
	var dir []chunkEntry
	for start := 0; start < len(set.rows); start += ChunkRows {
		at := e.out.n
		if err := e.rowBytes(set, set.rows[start:min(start+ChunkRows, len(set.rows))], start); err != nil {
			return nil, err
		}
		if e.dry {
			continue
		}
		e.out.pad()
		if err := checkFile(e.name, e.out.n); err != nil {
			return nil, err
		}
		dir = append(dir, chunkEntry{end: e.out.n, sum: e.out.crc(at)})
	}
	return dir, nil
}

// rowBytes encodes rows of set, the first of number first, each one value of the row type at level 1, after their u32 row ends counted from the end of the row-end table, which it fills in place (BINARY.md §5.4).
func (e *encoder) rowBytes(set rowSet, rows []value.Value, first int) error {
	ends := e.out.n
	if !e.dry {
		put(&e.out, make([]byte, len(rows)*u32Bytes))
	}
	base := e.out.n
	for i, r := range rows {
		e.sc = scope{}
		s := indexStep(first + i)
		if set.kind == KindValue {
			s.index = noIndex
		}
		if err := e.child(set.elem, r, s); err != nil {
			return err
		}
		end, err := e.size(e.out.n - base)
		if err != nil {
			return err
		}
		if !e.dry {
			e.out.putU32(ends+i*u32Bytes, end)
		}
	}
	return nil
}

// fnsRow is the package functions' block (BINARY.md §5.7): a chunk of one row without a checksum; nil without fns.
func (e *encoder) fnsRow(fns []*ir.ExportFn, ws []wire.Fn) ([]byte, error) {
	if len(fns) == 0 {
		return nil, nil
	}
	e.out, e.sc, e.level = pager{}, scope{}, 1
	err := e.fnsBlock(fns, ws)
	e.level = 0
	if err != nil {
		return nil, err
	}
	end, err := e.appendSize(nil, e.out.n)
	return pad8(e.out.appendTo(end)), err
}

// keyColumn is a key column's form and keys, in row order (BINARY.md §5.5).
type keyColumn struct {
	form keyForm
	keys []keyOf
}

// columns are the key column of a keyed list or table, nil for another kind (BINARY.md §5.5): a table's entry ids, a coded table's codes, a keyed list's key field at its chain's leaf.
func columns(t *ir.TypeRef, set rowSet) (*keyColumn, error) {
	if set.kind != KindKeyed && set.kind != KindTable {
		return nil, nil
	}
	col := &keyColumn{keys: make([]keyOf, len(set.rows))}
	keyed, at := keyField(t, set)
	for i, row := range set.rows {
		r, ok := row.(*value.Record)
		if !ok {
			return nil, mismatch(set.elem, row)
		}
		k, err := rowKey(t, r, keyed, at)
		if err != nil {
			return nil, err
		}
		col.keys[i] = k
	}
	if len(col.keys) > 0 {
		col.form = col.keys[0].form
	}
	if t.Coded != nil && len(set.rows) != len(t.Coded.Keys) {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyCode)
	}
	return col, nil
}

// keyField is a keyed list's key field and its index in the element record; nil for a table.
func keyField(t *ir.TypeRef, set rowSet) (*ir.Field, int) {
	rec, ok := set.elem.Named.(*ir.Record)
	if set.kind != KindKeyed || !ok {
		return nil, 0
	}
	at := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == t.KeyedBy.Name })
	if at < 0 {
		return nil, 0
	}
	return rec.Fields[at], at
}

// rowKey is row's key: its key field's value for a keyed list, else its entry's id or code.
func rowKey(t *ir.TypeRef, row *value.Record, keyed *ir.Field, at int) (keyOf, error) {
	if keyed != nil && at < len(row.Fields) {
		return fieldKey(&keyed.Type, row.Fields[at])
	}
	if row.Ident == nil || t.Kind != types.Table {
		return keyOf{}, mismatch(t, row)
	}
	if t.Coded != nil {
		return codeOf(t.Coded, row.Ident.Key.Text())
	}
	return keyOf{form: keyString, s: row.Ident.Key.Text()}, nil
}

// fieldKey is a keyed list's key field value as the key column holds it (BINARY.md §5.5).
func fieldKey(t *ir.TypeRef, v value.Value) (keyOf, error) {
	switch x := v.(type) {
	case *value.Ref:
		return refKeyOf(t, x.Key)
	case *value.Str:
		return plainKey(t, value.Key{S: x.V})
	case *value.Int:
		return plainKey(t, value.Key{I: x.V, IsInt: true})
	case *value.Member:
		if x.Enum != nil && x.Index >= 0 && x.Index < len(x.Enum.Members) {
			return plainKey(t, value.Key{S: x.Enum.Members[x.Index].Name})
		}
	}
	return keyOf{}, mismatch(t, v)
}

// order is the row numbers sorted by key (BINARY.md §5.5); two equal keys are ErrInternal.
func order(col *keyColumn) ([]int, error) {
	perm := identity(len(col.keys))
	slices.SortStableFunc(perm, func(a, b int) int { return compareKeys(col.keys[a], col.keys[b]) })
	for i := 1; i < len(perm); i++ {
		if compareKeys(col.keys[perm[i-1]], col.keys[perm[i]]) == 0 {
			return nil, fmt.Errorf(fmtAt, ErrInternal, whyKeys)
		}
	}
	return perm, nil
}

// head is what the head holds besides the directory: the value, its rows, its key column, its functions' block.
type head struct {
	v     *ir.Value
	set   rowSet
	cols  *keyColumn
	block []byte
}

// assemble is the head, then the chunks, body (BINARY.md §5.2): the directory's ends follow from the head's size.
func (e *encoder) assemble(h head, body pager, dir []chunkEntry) ([]byte, error) {
	pre, err := e.pre(h)
	if err != nil {
		return nil, err
	}
	post, err := e.post(h)
	if err != nil {
		return nil, err
	}
	size := len(pre) + len(dir)*align + len(post) + headTail
	total := size + body.n
	if err := checkFile(e.name, total); err != nil {
		return nil, err
	}
	b := append(make([]byte, 0, total), pre...)
	if b, err = e.directory(b, size, dir); err != nil {
		return nil, err
	}
	b = append(b, post...)
	b = appendU32(appendU32(b, crc(b)), 0)
	return body.appendTo(b), nil
}

// directory sets the head size in the header b, then appends each chunk's end and checksum (BINARY.md §5.4).
func (e *encoder) directory(b []byte, size int, dir []chunkEntry) ([]byte, error) {
	h, err := e.size(size)
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(b[headSizeAt:], h)
	for _, d := range dir {
		if b, err = e.appendSize(b, size+d.end); err != nil {
			return nil, err
		}
		b = appendU32(b, d.sum)
	}
	return b, nil
}

// size is n, a size, an offset, a count or an index within one file, as the u32 the format writes; past MaxFileBytes the file is too (LimitFile, BINARY.md §7).
func (e *encoder) size(n int) (uint32, error) {
	if n < 0 || n > MaxFileBytes {
		return 0, &LimitError{What: LimitFile, N: int64(n), Max: MaxFileBytes, Path: e.name}
	}
	return uint32(n), nil
}

// appendSize is b with n as a u32 (size).
func (e *encoder) appendSize(b []byte, n int) ([]byte, error) {
	x, err := e.size(n)
	return appendU32(b, x), err
}

// pre is the fixed header, its head size left 0, then the schema and its padding (BINARY.md §5.2, §5.3).
func (e *encoder) pre(h head) ([]byte, error) {
	flags := byte(0)
	if h.block != nil {
		flags = FlagFns
	}
	b := append(Magic[:0:0], Magic[:]...)
	b = appendU32(b, Version)
	b = append(b, h.set.kind, flags, 0, 0)
	b, err := e.appendSize(appendU32(b, 0), len(h.set.rows))
	if err != nil {
		return nil, err
	}
	n := len(h.v.Schema)
	if n > MaxSchemaBytes {
		return nil, checkSchema(h.v)
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	return pad8(append(b, h.v.Schema...)), nil
}

// post are the sections after the directory (BINARY.md §5.5-§5.7): the key column and the order, the retired bits, the package functions' block, each padded.
func (e *encoder) post(h head) ([]byte, error) {
	var b []byte
	if h.cols != nil {
		perm, err := order(h.cols)
		if err != nil {
			return nil, err
		}
		if b, err = e.appendColumn(b, h.cols); err != nil {
			return nil, err
		}
		if b, err = e.appendOrder(b, perm); err != nil {
			return nil, err
		}
	}
	if h.set.kind == KindTable {
		retired := make([]bool, len(h.set.rows))
		for i, row := range h.set.rows {
			r, ok := row.(*value.Record)
			if !ok || r.Ident == nil {
				return nil, mismatch(h.set.elem, row)
			}
			retired[i] = r.Ident.Retired
		}
		b = pad8(appendBits(b, retired))
	}
	return append(b, h.block...), nil
}

// appendColumn is the key column (BINARY.md §5.5): String keys as u32 key ends then their bytes, integers and codes as i64, enum ordinals as u32; then padding.
func (e *encoder) appendColumn(b []byte, col *keyColumn) ([]byte, error) {
	var err error
	switch col.form {
	case keyString:
		end := 0
		for i := 0; i < len(col.keys) && err == nil; i++ {
			end += len(col.keys[i].s)
			b, err = e.appendSize(b, end)
		}
		for _, k := range col.keys {
			b = append(b, k.s...)
		}
	case keyInt:
		for i := 0; i < len(col.keys) && err == nil; i++ {
			b, err = binary.Append(b, binary.LittleEndian, col.keys[i].n)
		}
	case keyEnum:
		for i := 0; i < len(col.keys) && err == nil; i++ {
			b, err = appendOrdinal(b, col.keys[i].n)
		}
	}
	return pad8(b), err
}

// appendOrdinal is b with an enum key's ordinal as a u32; a number no ordinal is, which no checked key holds, is ErrInternal.
func appendOrdinal(b []byte, n int64) ([]byte, error) {
	if n < 0 || n > MaxCount {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyRange)
	}
	return appendU32(b, uint32(n)), nil
}

// appendOrder is the order: the row numbers sorted by key, as u32, then padding (BINARY.md §5.5).
func (e *encoder) appendOrder(b []byte, perm []int) ([]byte, error) {
	var err error
	for i := 0; i < len(perm) && err == nil; i++ {
		b, err = e.appendSize(b, perm[i])
	}
	return pad8(b), err
}
