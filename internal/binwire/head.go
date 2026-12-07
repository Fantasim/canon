package binwire

import (
	"bytes"
	"encoding/binary"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// HeadSchema is the schema identifier of a binary data file, read through BINARY.md §6.1 steps 1 to 7 up to its form (size, magic, version, length, H, head checksum, L, the identifier's form) and compared with nothing; a step's failure is its *RefusalError. It reads no section past the identifier.
func HeadSchema(file []byte) (string, error) {
	d := &decoder{file: file, n: int64(len(file))}
	return d.identifier()
}

// identifier is §6.1 steps 1 to 7 but the comparison: the identifier the file names.
func (d *decoder) identifier() (string, error) {
	if d.n > MaxFileBytes {
		return "", refuse(vLength, noOffset, d.n)
	}
	if d.n < MinHeadBytes || !bytes.HasPrefix(d.file, Magic[:]) {
		return "", refuse(vNotData, noOffset)
	}
	d.note(0, len(Magic), lsMagic)
	if v := u32At(d.file, versionAt); v != Version {
		return "", refuse(vVersion, noOffset, v)
	}
	d.note(versionAt, u32Bytes, lsVersion)
	if d.n%align != 0 {
		return "", refuse(vLength, noOffset, d.n)
	}
	h := u32At(d.file, headSizeAt)
	if h%align != 0 || h < MinHeadBytes || h > d.n {
		return "", refuse(vHeadSize, headSizeAt, h)
	}
	d.h = int(h)
	if err := d.headChecksum(); err != nil {
		return "", err
	}
	return d.schemaText()
}

// headChecksum is step 6: the CRC of bytes 0 to H − 9 at H − 8, then four zero bytes, else `headChecksum` at H − 8.
func (d *decoder) headChecksum() error {
	at := d.h - headTail
	if u32At(d.file, at) != int64(crc(d.file[:at])) || u32At(d.file, at+u32Bytes) != 0 {
		return refuseAt(vHeadChecksum, int64(at))
	}
	d.note(at, headTail, lsHeadCRC)
	return nil
}

// schemaText is step 7 up to the form: L from 1 to 486 within the head (`schemaLength`), then WIRE.md §8.4's pattern (`schemaForm`).
func (d *decoder) schemaText() (string, error) {
	l := int(binary.LittleEndian.Uint16(d.file[schemaAt:]))
	if l < 1 || l > MaxSchemaBytes || markerFixed+l > d.h-headTail {
		return "", refuse(vSchemaLength, schemaAt, int64(l))
	}
	s := string(d.file[markerFixed : markerFixed+l])
	if !wire.SchemaPattern.MatchString(s) {
		return "", refuse(vSchemaForm, markerFixed)
	}
	d.note(schemaAt, u16Bytes, lsSchemaLength)
	d.note(markerFixed, l, lsSchema)
	return s, nil
}

// readHead is BINARY.md §6.1: the fixed steps, the schema, kind, flags, reserved bytes, row count, the schema's padding, each section in order, the head's end, then the row count's refinement.
func (d *decoder) readHead() error {
	s, err := d.identifier()
	if err != nil {
		return err
	}
	if s != d.v.Schema {
		return refuse(vSchema, noOffset, s, d.v.Schema)
	}
	if err := d.fixedFields(); err != nil {
		return err
	}
	end := markerFixed + len(s)
	if err := d.padding(end, padLen(end)); err != nil {
		return err
	}
	at, err := d.sections(end + padLen(end))
	if err != nil {
		return err
	}
	if at != d.h-headTail {
		return refuseAt(vHeadEnd, int64(at))
	}
	return d.rowsRefined()
}

// fixedFields are steps 8 to 10: the kind, the flags and reserved bytes, the row count.
func (d *decoder) fixedFields() error {
	want, got := int64(kindOf(&d.v.Type)), int64(d.file[kindAt])
	if got != want {
		return refuse(vKind, kindAt, got, want)
	}
	d.kind = d.file[kindAt]
	var wantFlags int64
	if len(d.fns) > 0 {
		wantFlags = FlagFns
	}
	if flags := int64(d.file[flagsAt]); flags != wantFlags {
		return refuse(vFlags, flagsAt, flags, wantFlags)
	}
	for i := reservedAt; i < headSizeAt; i++ {
		if d.file[i] != 0 {
			return refuseAt(vReserved, int64(i))
		}
	}
	r := u32At(d.file, rowCountAt)
	if r > MaxCount || d.kind == KindValue && r != 1 {
		return refuse(vRowCount, rowCountAt, r)
	}
	d.r = int(r)
	d.note(kindAt, headSizeAt-kindAt, lsFixed)
	d.note(headSizeAt, u32Bytes, lsHeadSize)
	d.note(rowCountAt, u32Bytes, lsRowCount)
	return nil
}

// kindOf is the kind of BINARY.md §5.1 a value of type t has.
func kindOf(t *ir.TypeRef) byte {
	switch {
	case t.Kind == types.Table:
		return KindTable
	case t.Kind == types.List && t.KeyedBy != nil:
		return KindKeyed
	case t.Kind == types.List:
		return KindList
	}
	return KindValue
}

// padding is n zero bytes at at, else `padding` at the first one that is not (BINARY.md §3).
func (d *decoder) padding(at, n int) error {
	for i := at; i < at+n; i++ {
		if d.file[i] != 0 {
			return refuseAt(vPadding, int64(i))
		}
	}
	d.note(at, n, lsPadding)
	return nil
}

// rowsRefined is step 14: the row count of a top-level list or keyed list within its count refinement, `elementCount`
// at byte 20, the site the value's name.
func (d *decoder) rowsRefined() error {
	if d.kind != KindList && d.kind != KindKeyed || inBound(d.v.Type.Range, int64(d.r)) {
		return nil
	}
	return refuseAt(vElementCount, rowCountAt, d.v.Name, ir.RangeText(&d.v.Type))
}

// entryPkg is the package of the let v is, from the identity of one of its entries.
func entryPkg(v *ir.Value) (string, bool) {
	var first *value.Record
	switch x := v.V.(type) {
	case *value.Table:
		if len(x.Entries) > 0 {
			first = x.Entries[0]
		}
	case *value.List:
		if len(x.Elems) > 0 {
			first, _ = x.Elems[0].(*value.Record)
		}
	}
	if first == nil || first.Ident == nil || first.Ident.Coll == nil || first.Ident.Coll.Pkg == "" {
		return "", false
	}
	return first.Ident.Coll.Pkg, true
}

// schemaName is an identifier's name part (FINGERPRINT.md §2.1).
func schemaName(id string) string {
	name, _, _ := strings.Cut(id, schemaHashSep)
	return name
}

// trimLast is name without its last dotted segment, which is last when the name ends with it.
func trimLast(name, last string) string {
	if pkg, ok := strings.CutSuffix(name, siteDot+last); ok {
		return pkg
	}
	if i := strings.LastIndex(name, siteDot); i >= 0 {
		return name[:i]
	}
	return name
}
