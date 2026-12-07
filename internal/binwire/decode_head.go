package binwire

import (
	"cmp"
	"encoding/binary"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// sections reads each section of BINARY.md §5.2 present after the schema, from at, each one's fit before its content (§6.1 step 12); it is where the last one ends.
func (d *decoder) sections(at int) (int, error) {
	at, err := d.directory(at)
	if err != nil || d.kind != KindKeyed && d.kind != KindTable {
		return d.fnsAfter(at, err)
	}
	if at, err = d.keyColumn(at); err != nil {
		return 0, err
	}
	if at, err = d.orderSection(at); err != nil {
		return 0, err
	}
	if d.kind == KindTable {
		at, err = d.retired(at)
	}
	return d.fnsAfter(at, err)
}

// fnsAfter reads the package functions' block at at when flag bit 0 is set (§5.7).
func (d *decoder) fnsAfter(at int, err error) (int, error) {
	if err != nil || len(d.fns) == 0 {
		return at, err
	}
	return d.fnsSection(at)
}

// fit is `section` naming the section at at, of size bytes, when it ends past H − 8 (§6.1 step 12).
func (d *decoder) fit(at int, size int64, k diag.Kind) error {
	if int64(at)+size > int64(d.h-headTail) && kept(vSection) {
		return refuseAt(vSection, int64(at), k)
	}
	return nil
}

// directory is each chunk's end and checksum (§5.4): each end greater than the previous (H for the first), a multiple of 8 and within the file, else `chunkEnd`; then the last end, H when there is no chunk, the file's length, else `trailing`.
func (d *decoder) directory(at int) (int, error) {
	c := (d.r + ChunkRows - 1) / ChunkRows
	if d.kind == KindValue {
		c = 1
	}
	if err := d.fit(at, int64(c)*dirEntry, diag.KindBinDirectory); err != nil {
		return 0, err
	}
	d.ends, d.crcs = make([]int, c), make([]int64, c)
	prev := int64(d.h)
	for i := range c {
		e, entry := u32At(d.file, at+i*dirEntry), at+i*dirEntry
		if (e <= prev || e%align != 0 || e > d.endLimit()) && kept(vChunkEnd) {
			return 0, refuseAt(vChunkEnd, int64(entry), int64(i))
		}
		d.ends[i], d.crcs[i], prev = int(e), u32At(d.file, entry+u32Bytes), e
		d.note(entry, dirEntry, lsDirectory)
	}
	if d.trails(prev) && kept(vTrailing) {
		return 0, refuseAt(vTrailing, prev)
	}
	return at + c*dirEntry, nil
}

// columnSpec is how the key column holds its keys (§5.5): their form, an integer's or code's range, an enum's member count, a coded table's id block.
type columnSpec struct {
	form    keyForm
	lo, hi  int64
	members int64
	coded   *ir.IDSet
}

// columnOf is the key column's form for the value's type: a table's ids or codes, a keyed list's key field at its
// chain's leaf.
func columnOf(t *ir.TypeRef) columnSpec {
	if t.Kind == types.Table {
		if t.Coded != nil {
			return codedSpec(t.Coded)
		}
		return columnSpec{form: keyString}
	}
	kt := keyFieldType(t)
	if kt != nil && kt.Kind == types.Ref {
		leaf := ir.RefLeaf(*kt)
		if leaf.Coded != nil {
			return codedSpec(leaf.Coded)
		}
		kt = leaf.Key
	}
	switch {
	case kt == nil:
	case kt.Kind == types.Int:
		lo, hi, _ := basicOf(kt).Limits()
		return columnSpec{form: keyInt, lo: lo, hi: hi}
	case kt.Kind == types.Enum:
		if en, ok := kt.Named.(*ir.Enum); ok {
			return columnSpec{form: keyEnum, members: int64(len(en.Members))}
		}
	}
	return columnSpec{form: keyString}
}

// codedSpec is a coded table's column: its codes, i64 within their code type (§5.5).
func codedSpec(set *ir.IDSet) columnSpec {
	lo, hi, _ := types.Basic{K: types.Int, Bits: set.Bits, Signed: set.Signed}.Limits()
	return columnSpec{form: keyInt, lo: lo, hi: hi, coded: set}
}

// keyFieldType is the type of a keyed list's key field, nil for none.
func keyFieldType(t *ir.TypeRef) *ir.TypeRef {
	if f := keyFieldOf(t); f != nil {
		return &f.Type
	}
	return nil
}

// keyFieldOf is a keyed list's key field, nil for none.
func keyFieldOf(t *ir.TypeRef) *ir.Field {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok || t.KeyedBy == nil {
		return nil
	}
	i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == t.KeyedBy.Name })
	if i < 0 {
		return nil
	}
	return rec.Fields[i]
}

// keyColumn is the key of each row, in row order (§5.5, §6.1 step 12), then its padding.
func (d *decoder) keyColumn(at int) (int, error) {
	spec := columnOf(&d.v.Type)
	d.col = keyColumn{form: spec.form}
	var end int
	var err error
	switch spec.form {
	case keyString:
		end, err = d.stringKeys(at)
	case keyInt:
		end, err = d.intKeys(at, spec)
	default:
		end, err = d.enumKeys(at, spec)
	}
	if err == nil {
		d.doc.Keys = keyNodes(d.col.keys, spec.coded)
	}
	return end, err
}

// keyNodes are the keys' nodes: a coded key its entry's key, a String (ADR-0028 §9.2 (CONFORMANCE §9.2)).
func keyNodes(keys []keyOf, coded *ir.IDSet) []Node {
	out := make([]Node, len(keys))
	for i, k := range keys {
		out[i] = keyNode(k, coded)
	}
	return out
}

// keyNode is a key's node: a String, an integer, an enum ordinal, or a coded table's entry key.
func keyNode(k keyOf, coded *ir.IDSet) Node {
	switch {
	case coded != nil:
		if i := slices.Index(coded.Codes, k.n); i >= 0 && i < len(coded.Keys) {
			return Node{form: formStr, s: coded.Keys[i]}
		}
	case k.form == keyString:
		return Node{form: formStr, s: k.s}
	case k.form == keyEnum:
		return scalar(formEnum, k.n)
	}
	return scalar(formInt, k.n)
}

// stringKeys are R key ends, then the keys' bytes, then padding: each end at least the previous and its bytes within
// the head (`keyEnd`), then UTF-8 (`keyText`).
func (d *decoder) stringKeys(at int) (int, error) {
	if err := d.fit(at, int64(d.r)*u32Bytes, diag.KindBinKeyColumn); err != nil {
		return 0, err
	}
	size := int64(d.r) * u32Bytes
	if d.r > 0 {
		size += u32At(d.file, at+(d.r-1)*u32Bytes)
	}
	if err := d.fit(at, size+int64(padLen(int(size%align))), diag.KindBinKeyColumn); err != nil {
		return 0, err
	}
	d.col.keys = make([]keyOf, d.r)
	base, prev := at+d.r*u32Bytes, 0
	for i := range d.r {
		end := int(u32At(d.file, at+i*u32Bytes))
		if (end < prev || base+end > d.h-headTail) && kept(vKeyEnd) {
			return 0, refuseAt(vKeyEnd, int64(at+i*u32Bytes), int64(i))
		}
		if !utf8.Valid(d.file[base+prev:base+end]) && kept(vKeyText) {
			return 0, refuseAt(vKeyText, int64(base+prev), int64(i))
		}
		d.col.keys[i] = keyOf{form: keyString, s: string(d.file[base+prev : base+end])}
		d.note(at+i*u32Bytes, u32Bytes, lsKeyEnd)
		d.note(base+prev, end-prev, lsKey)
		prev = end
	}
	return d.padded(base + prev)
}

// padded checks the padding from at to the next multiple of 8, and is that offset.
func (d *decoder) padded(at int) (int, error) {
	return at + padLen(at), d.padding(at, padLen(at))
}

// intKeys are R i64 keys or codes: each within its type (`keyRange`), then a code held by a member (`keyCode`).
func (d *decoder) intKeys(at int, spec columnSpec) (int, error) {
	if err := d.fit(at, int64(d.r)*u64Bytes, diag.KindBinKeyColumn); err != nil {
		return 0, err
	}
	d.col.keys = make([]keyOf, d.r)
	for i := range d.r {
		off := at + i*u64Bytes
		x := asInt64(binary.LittleEndian.Uint64(d.file[off:]))
		if (x < spec.lo || x > spec.hi) && kept(vKeyRange) {
			return 0, refuseAt(vKeyRange, int64(off), int64(i))
		}
		if err := d.unsafeKey(off, x); err != nil {
			return 0, err
		}
		if spec.coded != nil && !slices.Contains(spec.coded.Codes, x) && kept(vKeyCode) {
			return 0, refuseAt(vKeyCode, int64(off), int64(i), strconv.FormatInt(x, decimalBase))
		}
		d.col.keys[i] = keyOf{form: keyInt, n: x}
		d.note(off, u64Bytes, lsKey)
	}
	return at + d.r*u64Bytes, nil
}

// enumKeys are R u32 ordinals, each below the member count (`keyRange`), then padding.
func (d *decoder) enumKeys(at int, spec columnSpec) (int, error) {
	size := int64(d.r) * u32Bytes
	if err := d.fit(at, size+int64(padLen(int(size%align))), diag.KindBinKeyColumn); err != nil {
		return 0, err
	}
	d.col.keys = make([]keyOf, d.r)
	for i := range d.r {
		off := at + i*u32Bytes
		x := u32At(d.file, off)
		if x >= spec.members && kept(vKeyRange) {
			return 0, refuseAt(vKeyRange, int64(off), int64(i))
		}
		d.col.keys[i] = keyOf{form: keyEnum, n: x}
		d.note(off, u32Bytes, lsKey)
	}
	return d.padded(at + d.r*u32Bytes)
}

// orderSection is R row numbers sorting the keys (§5.5): each below R and not seen before (`order`), its key other than the previous entry's (`keyTwice`), then greater (`keySort`); then padding; then, for a coded table, a row per member of its id block (`noRow`).
func (d *decoder) orderSection(at int) (int, error) {
	size := int64(d.r) * u32Bytes
	if err := d.fit(at, size+int64(padLen(int(size%align))), diag.KindBinOrder); err != nil {
		return 0, err
	}
	d.order = make([]int, d.r)
	seen := make([]byte, (d.r+bitsPerByte-1)/bitsPerByte)
	for i := range d.r {
		off := at + i*u32Bytes
		e := u32At(d.file, off)
		if (e >= int64(d.r) || bitAt(seen, int(e))) && kept(vOrder) {
			return 0, refuseAt(vOrder, int64(off))
		}
		seen[e/bitsPerByte] |= 1 << (e % bitsPerByte)
		d.order[i] = int(e)
		if err := d.sorted(i, off); err != nil {
			return 0, err
		}
		d.note(off, u32Bytes, lsOrder)
	}
	end, err := d.padded(at + d.r*u32Bytes)
	if err != nil || d.kind != KindTable || d.v.Type.Coded == nil {
		return end, err
	}
	return end, d.everyMember(d.v.Type.Coded)
}

// sorted judges order entry i at off against the previous one: `keyTwice` for an equal key, `keySort` for a smaller.
func (d *decoder) sorted(i, off int) error {
	if i == 0 {
		return nil
	}
	a, b := d.order[i-1], d.order[i]
	switch c := compareKeys(d.col.keys[a], d.col.keys[b]); {
	case c == 0 && kept(vKeyTwice):
		return refuseAt(vKeyTwice, int64(off), int64(a), int64(b))
	case c > 0 && kept(vKeySort):
		return refuseAt(vKeySort, int64(off))
	}
	return nil
}

// everyMember is `noRow` naming the first member of set, in code order, with no row, when R is not its member count.
func (d *decoder) everyMember(set *ir.IDSet) error {
	if d.r == len(set.Codes) || !kept(vNoRow) {
		return nil
	}
	byCode := identity(len(set.Codes))
	slices.SortFunc(byCode, func(a, b int) int { return cmp.Compare(set.Codes[a], set.Codes[b]) })
	j := 0
	for _, m := range byCode {
		if j < d.r && d.col.keys[d.order[j]].n == set.Codes[m] {
			j++
			continue
		}
		return refuse(vNoRow, noOffset, set.Keys[m])
	}
	return nil
}

// retired is a bit set of R bits (§5.6), none past R set (`bitSet`), then padding.
func (d *decoder) retired(at int) (int, error) {
	n := (d.r + bitsPerByte - 1) / bitsPerByte
	if err := d.fit(at, int64(n+padLen(n)), diag.KindBinRetired); err != nil {
		return 0, err
	}
	bits := d.file[at : at+n]
	if !spareClear(bits, d.r) && kept(vBitSet) {
		return 0, refuseAt(vBitSet, int64(at))
	}
	d.doc.Retired = make([]bool, d.r)
	for i := range d.doc.Retired {
		d.doc.Retired[i] = bitAt(bits, i)
	}
	d.note(at, n, lsRetired)
	return d.padded(at + n)
}
