package golden

import (
	"slices"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// The reference reads an emit json golden with its value's type and undoes the JSON-only annotations SH-09 ignores (ADR-0029 §5.4).
const (
	noDecoderFmt   = "SH-08: no shell reference for a value of type %s"
	wrongKindFmt   = "WIRE.md §5: %s: JSON %v where %v is expected"
	missingFmt     = "WIRE.md §5.4: %s: no value for a field that is not optional"
	badMemberFmt   = "WIRE.md §5.3: %s: %q is no member's wire value or code"
	badNumberFmt   = "WIRE.md §5.1: %s: %q is no whole number"
	unsupportedFmt = "the shell reference does not read %s.%s: an inline variant has no shell form (SH-13)"
	badBitsFmt     = "WIRE.md §5.3: %s: the bit mask %d holds bits no member has"
	keyedNoneFmt   = "SH-11: a keyed list entry has no key"
	tableRowFmt    = "WIRE.md §5.7: %s: a table is neither rows nor an object"
	decimal        = 10
	idKey          = "$id"
	retiredKey     = "$retired"
	textTrue       = "true"
	textFalse      = "false"
)

// intBool is a Bool under @json(int) (WIRE.md §5.2) as the word a shell file holds.
var intBool = map[string]string{"0": textFalse, "1": textTrue}

// wireCtx is what a field's annotations say about every Duration and Bool of its type (WIRE.md §4.1).
type wireCtx struct {
	unit types.Unit
	enc  types.Enc
}

// rvKind is what a decoded value is.
type rvKind uint8

const (
	rvNone rvKind = iota
	rvScalar
	rvRecord
	rvColl
)

// rv is a decoded value, as a shell file holds it: a scalar's text, a record's fields by position, a collection's elements.
type rv struct {
	kind    rvKind
	text    string
	elems   []*rv    // a record's fields by position (nil for an input field), a collection's elements
	keyed   bool     // a collection with keys: a map, a keyed list, a table
	keys    []string // its keys, as SH-09 writes them
	retired []bool   // a table's entries, retired or not

	unordered bool // a @json(bits) list: the wire does not keep its order (WIRE.md §5.3)
}

// noneValue is a none.
var noneValue = &rv{kind: rvNone}

// scalarOf is a scalar of text.
func scalarOf(text string) *rv { return &rv{kind: rvScalar, text: text} }

// decodeFn decodes a JSON value of a type of one kind.
type decodeFn func(d *decoder, t types.Type, n *jnode, c wireCtx) *rv

// decoder reads JSON goldens with their types.
type decoder struct {
	t    *testing.T
	by   map[types.Kind]decodeFn
	sc   *scope                                   // the records and dependent maps being read, innermost first
	lets func(pkg, name string) (*rv, types.Type) // a let of the project read from its json golden, for a ref a dependent type reads through
}

// newDecoder is a decoder failing t.
func newDecoder(t *testing.T) *decoder {
	return &decoder{t: t, by: map[types.Kind]decodeFn{
		types.Bool: (*decoder).bool, types.Int: (*decoder).number, types.Float: (*decoder).number,
		types.String: (*decoder).str, types.Duration: (*decoder).duration, types.Enum: (*decoder).enum,
		types.Ref: (*decoder).ref, types.LitUnion: (*decoder).litUnion, types.Record: (*decoder).record,
		types.List: (*decoder).list, types.Map: (*decoder).mapOf, types.Table: (*decoder).table,
		types.TypeApp: (*decoder).typeApp, types.DepMap: (*decoder).depMap,
	}}
}

// expect fails the test unless n has kind k.
func (d *decoder) expect(t types.Type, n *jnode, k jKind) {
	d.t.Helper()
	if n.kind != k {
		d.t.Fatalf(wrongKindFmt, t, n.kind, k)
	}
}

// value decodes n as a t: a none for an optional's null; the value's own shape otherwise.
func (d *decoder) value(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	t = t.Base()
	if o, ok := t.(*types.OptionalType); ok {
		if n == nil || n.kind == jNull {
			return noneValue
		}
		t = o.Elem.Base()
	}
	fn, ok := d.by[t.Kind()]
	if !ok || n == nil {
		d.t.Fatalf(noDecoderFmt, t)
	}
	return fn(d, t, n, c)
}

// bool reads a Bool: true or false, or 0 or 1 under @json(int).
func (d *decoder) bool(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	if c.enc != types.EncInt {
		d.expect(t, n, jBool)
		return scalarOf(n.text)
	}
	d.expect(t, n, jNumber)
	word, ok := intBool[n.text]
	if !ok {
		d.t.Fatalf(badNumberFmt, t, n.text)
	}
	return scalarOf(word)
}

// number reads an integer or a float: its token is the text SH-09 writes (WIRE.md §7.2).
func (d *decoder) number(t types.Type, n *jnode, _ wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jNumber)
	return scalarOf(n.text)
}

// str reads a String or an asset.
func (d *decoder) str(t types.Type, n *jnode, _ wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jString)
	return scalarOf(n.text)
}

// duration reads a Duration: a count of the field's unit, as milliseconds (WIRE.md §5.1).
func (d *decoder) duration(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jNumber)
	count, err := strconv.ParseInt(n.text, decimal, 64)
	if err != nil {
		d.t.Fatalf(badNumberFmt, t, n.text)
	}
	return scalarOf(strconv.FormatInt(count*c.unit.Millis(), decimal))
}

// member is the member of e whose wire value, or under @json(codes) whose code, is text.
func member(e *types.EnumType, text string) (*types.Member, bool) {
	code, err := strconv.ParseInt(text, decimal, 64)
	i := slices.IndexFunc(e.Members, func(m *types.Member) bool {
		if e.WireCodes {
			return err == nil && m.HasCode && m.Code == code
		}
		return m.Wire == text
	})
	if i < 0 {
		return nil, false
	}
	return e.Members[i], true
}

// enum reads an enum member: its wire value as a string, its code as a number under @json(codes) (WIRE.md §5.3); a shell file holds its wire value (SH-09).
func (d *decoder) enum(t types.Type, n *jnode, _ wireCtx) *rv {
	d.t.Helper()
	e := t.(*types.EnumType)
	if e.WireCodes {
		d.expect(t, n, jNumber)
	} else {
		d.expect(t, n, jString)
	}
	m, ok := member(e, n.text)
	if !ok {
		d.t.Fatalf(badMemberFmt, t, n.text)
	}
	return scalarOf(m.Wire)
}

// refLeaf is the type of the key a ref's JSON holds: a table's entry key is a String, a keyed list's key field read to its chain's leaf (WIRE.md §5.9, DECISIONS 456).
func refLeaf(rt *types.RefType) types.Type {
	for c := rt.Target; ; {
		if c.KeyedBy == nil {
			return types.StringType
		}
		ft := c.KeyedBy.Type.Base()
		next, ok := ft.(*types.RefType)
		if !ok {
			return ft
		}
		c = next.Target
	}
}

// ref reads a ref as its chain leaf's text: an enum leaf's wire value, never its code (SH-09; log-2026-12-19, GEN-SH round 2).
func (d *decoder) ref(t types.Type, n *jnode, _ wireCtx) *rv {
	d.t.Helper()
	return d.value(refLeaf(t.(*types.RefType)), n, wireCtx{})
}

// litUnion reads a literal union: a string is the literal or the base's string, anything else the base's form.
func (d *decoder) litUnion(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	if n.kind == jString {
		return scalarOf(n.text)
	}
	return d.value(t.(*types.LitUnionType).Of, n, c)
}

// recordOf is the record of a record or an applied record (TYP-18).
func recordOf(t types.Type) *types.RecordType {
	if a, ok := t.(*types.AppliedRecord); ok {
		return a.Rec
	}
	return t.(*types.RecordType)
}

// record reads an object: each field by its wire name, in declaration order; input fields have none (WIRE.md §5.5.4).
func (d *decoder) record(t types.Type, n *jnode, _ wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jObject)
	rec := recordOf(t)
	out := &rv{kind: rvRecord, elems: make([]*rv, len(rec.Fields))}
	defer d.push(&scope{rec: rec, fields: out.elems, params: d.bindParams(t)})()
	for i, f := range rec.Fields {
		if f.Input != nil {
			continue
		}
		if f.Inline {
			d.t.Fatalf(unsupportedFmt, rec, f.Name)
		}
		out.elems[i] = d.fieldAt(f, d.jsonOf(f, n))
	}
	return out
}

// isNone is whether a field's JSON is none: absent, null, or its @json(none:) marker (WIRE.md §5.4).
func (d *decoder) isNone(f *types.Field, n *jnode) bool {
	d.t.Helper()
	if n == nil || n.kind == jNull {
		return true
	}
	if f.NoneWire == nil {
		return false
	}
	marker, err := parseJSON(f.NoneWire)
	if err != nil {
		d.t.Fatal(err)
	}
	return sameJSON(n, marker)
}

// jsonOf is the JSON of field f in object obj: at its @json(path:), or under its @json(pairs:) slots (WIRE.md §5.5.3, §5.14).
func (d *decoder) jsonOf(f *types.Field, obj *jnode) *jnode {
	d.t.Helper()
	if f.Pairs != nil {
		return obj
	}
	n, path := obj, f.WirePath
	if len(path) == 0 {
		path = []string{f.Wire}
	}
	for _, seg := range path {
		if n == nil || n.kind != jObject {
			return nil
		}
		n = n.get(seg)
	}
	return n
}

// fieldAt reads one field's JSON n under its own annotations: @json(unit:), @json(int), @json(bits), @json(none:) and @json(pairs:).
func (d *decoder) fieldAt(f *types.Field, n *jnode) *rv {
	d.t.Helper()
	if f.Pairs != nil {
		return d.pairs(f, n)
	}
	if d.isNone(f, n) {
		if _, ok := f.Type.Base().(*types.OptionalType); !ok {
			d.t.Fatalf(missingFmt, f.Name)
		}
		return noneValue
	}
	if f.Enc == types.EncBits {
		return d.bits(f, n)
	}
	return d.value(f.Type, n, wireCtx{unit: f.Unit, enc: f.Enc})
}

// bits reads a bit mask as the list of the members whose codes it holds, in ascending code order (WIRE.md §5.3).
func (d *decoder) bits(f *types.Field, n *jnode) *rv {
	d.t.Helper()
	t := f.Type.Base()
	if o, ok := t.(*types.OptionalType); ok {
		t = o.Elem.Base()
	}
	d.expect(t, n, jNumber)
	mask, err := strconv.ParseInt(n.text, decimal, 64)
	if err != nil {
		d.t.Fatalf(badNumberFmt, t, n.text)
	}
	members := slices.Clone(t.(*types.ListType).Elem.Base().(*types.EnumType).Members)
	slices.SortFunc(members, func(a, b *types.Member) int { return int(a.Code - b.Code) })
	out := &rv{kind: rvColl, unordered: true}
	for _, m := range members {
		if m.HasCode && mask&m.Code != 0 {
			mask &^= m.Code
			out.elems = append(out.elems, scalarOf(m.Wire))
		}
	}
	if mask != 0 {
		d.t.Fatalf(badBitsFmt, t, mask)
	}
	return out
}

// list reads an array; a keyed list also reads each element's key (SH-11).
func (d *decoder) list(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jArray)
	lt := t.(*types.ListType)
	out := &rv{kind: rvColl, keyed: lt.KeyedBy != nil}
	for _, e := range n.items {
		el := d.value(lt.Elem, e, c)
		out.elems = append(out.elems, el)
		if lt.KeyedBy == nil {
			continue
		}
		key := el.elems[lt.KeyedBy.Index]
		if key == nil || key.kind != rvScalar {
			d.t.Fatal(keyedNoneFmt)
		}
		out.keys = append(out.keys, key.text)
	}
	return out
}

// keyText is a map key as SH-09 writes a value of its type: verbatim, but an enum under @json(codes), or a ref ending at one, holds the code (WIRE.md §5.8).
func (d *decoder) keyText(kt types.Type, key string) string {
	d.t.Helper()
	kt = kt.Base()
	if r, ok := kt.(*types.RefType); ok {
		kt = refLeaf(r).Base()
	}
	e, ok := kt.(*types.EnumType)
	if !ok || !e.WireCodes {
		return key
	}
	m, found := member(e, key)
	if !found {
		d.t.Fatalf(badMemberFmt, kt, key)
	}
	return m.Wire
}

// mapOf reads an object: keys in the map's insertion order.
func (d *decoder) mapOf(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jObject)
	mt := t.(*types.MapType)
	out := &rv{kind: rvColl, keyed: true}
	for i, k := range n.keys {
		out.keys = append(out.keys, d.keyText(mt.Key, k))
		out.elems = append(out.elems, d.value(mt.Value, n.items[i], c))
	}
	return out
}

// isRetired is whether a table's row object carries "$retired": true.
func isRetired(row *jnode) bool {
	r := row.get(retiredKey)
	return r != nil && r.text == textTrue
}

// table reads a table: the rows of a data file's top level, each with its "$id", or the object of a nested one (WIRE.md §5.7).
func (d *decoder) table(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	tt := t.(*types.TableType)
	out := &rv{kind: rvColl, keyed: true}
	switch n.kind {
	case jArray:
		for _, row := range n.items {
			d.expect(t, row, jObject)
			id := row.get(idKey)
			if id == nil {
				d.t.Fatalf(missingFmt, idKey)
			}
			out.keys = append(out.keys, id.text)
		}
	case jObject:
		out.keys = n.keys
	default:
		d.t.Fatalf(tableRowFmt, t)
	}
	for _, row := range n.items {
		out.retired = append(out.retired, isRetired(row))
		out.elems = append(out.elems, d.value(tt.Elem, row, c))
	}
	return out
}
