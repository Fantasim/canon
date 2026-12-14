package cppgen_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// bvNode is one node of a value written in the test's notation, read from JSON text with its object members in order: a record is an object by Canon field name (an absent optional left out or null; `"$<fn>"` a stored result, a lookup's cells an object by its parameter's members, one level per parameter; `"$case"` names a variant's case; `"$retired": true` retires a table entry); a table an object by entry key; a list or keyed list an array; a map an object, its keys read as the map's key type; a dependent value `{"$arm": "<branch>", "v": <value>}`; a ref its key; an enum its member's name.
type bvNode struct {
	obj  bool
	arr  bool
	keys []string
	kids []*bvNode
	tok  any
}

// Fields of the notation (bvNode).
const (
	bvCase    = "$case"
	bvRetired = "$retired"
	bvArm     = "$arm"
	bvArmVal  = "v"
	bvFn      = "$"
)

// bvParse reads text as a bvNode tree.
func bvParse(t *testing.T, text string) *bvNode {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	n, err := bvRead(dec)
	if err != nil {
		t.Fatalf("value notation %q: %v", text, err)
	}
	return n
}

// bvRead reads the next JSON value of dec as a bvNode.
func bvRead(dec *json.Decoder) (*bvNode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return &bvNode{tok: tok}, nil
	}
	n := &bvNode{obj: d == '{', arr: d == '['}
	for dec.More() {
		if n.obj {
			k, err := dec.Token()
			if err != nil {
				return nil, err
			}
			n.keys = append(n.keys, fmt.Sprint(k))
		}
		kid, err := bvRead(dec)
		if err != nil {
			return nil, err
		}
		n.kids = append(n.kids, kid)
	}
	_, err = dec.Token()
	return n, err
}

// get is the member k of an object node, nil when it has none.
func (n *bvNode) get(k string) *bvNode {
	for i, key := range n.keys {
		if key == k {
			return n.kids[i]
		}
	}
	return nil
}

// null reports an absent node or JSON null.
func (n *bvNode) null() bool { return n == nil || !n.obj && !n.arr && n.tok == nil }

// bvBuilder builds values of a hand-IR fixture, whose types it mirrors as the checker's (each record, enum and variant once), as binwire.Encode reads them.
type bvBuilder struct {
	t        *testing.T
	recs     map[*ir.Record]*types.RecordType
	enums    map[*ir.Enum]*types.EnumType
	variants map[*ir.Variant]*types.VariantType
	stored   map[*value.Record][]wire.Fn
}

// newBV is a builder for test t.
func newBV(t *testing.T) *bvBuilder {
	return &bvBuilder{
		t: t, recs: map[*ir.Record]*types.RecordType{}, enums: map[*ir.Enum]*types.EnumType{},
		variants: map[*ir.Variant]*types.VariantType{}, stored: map[*value.Record][]wire.Fn{},
	}
}

// methods are the stored results the builder read, as binwire.Encode takes them.
func (b *bvBuilder) methods(r *value.Record) []wire.Fn { return b.stored[r] }

// results notes the stored results of fns that n writes as `"$<fn>"` for r, in declaration order (BINARY.md §4.5).
func (b *bvBuilder) results(r *value.Record, fns []*ir.ExportFn, n *bvNode) {
	var out []wire.Fn
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		kid := n.get(bvFn + fn.Name)
		if len(fn.Params) > 0 {
			out = append(out, b.lookup(fn, kid))
			continue
		}
		out = append(out, wire.Fn{Name: fn.Name, Result: b.optional(ir.TypeRef{Kind: types.Optional, Elem: &fn.Result}, kid)})
	}
	if len(out) > 0 {
		b.stored[r] = out
	}
}

// lookup is a lookup's cells: each parameter an enum or a Bool (E8013), its domain every member, the cells row-major, a cell n's object leaves out none.
func (b *bvBuilder) lookup(fn *ir.ExportFn, n *bvNode) wire.Fn {
	w := wire.Fn{Name: fn.Name}
	var names [][]string
	for _, p := range fn.Params {
		dom, keys := b.domain(fn, p.Type)
		w.Domains, names = append(w.Domains, dom), append(names, keys)
	}
	w.Cells = b.cells(fn.Result, names, n)
	return w
}

// domain is a lookup parameter's domain and its members' names: an enum's members, or false then true.
func (b *bvBuilder) domain(fn *ir.ExportFn, t ir.TypeRef) ([]value.Value, []string) {
	if t.Kind == types.Bool {
		return []value.Value{&value.Bool{}, &value.Bool{V: true}}, []string{"false", "true"}
	}
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		b.t.Fatalf("value notation: lookup %s over a %v", fn.Name, t.Kind)
	}
	var dom []value.Value
	var keys []string
	for i, m := range e.Members {
		dom, keys = append(dom, &value.Member{Enum: b.enumType(e), Index: i}), append(keys, m.Name)
	}
	return dom, keys
}

// cells are the cells under n, the first parameter's member slowest.
func (b *bvBuilder) cells(t ir.TypeRef, names [][]string, n *bvNode) []value.Value {
	if len(names) == 0 {
		return []value.Value{b.optional(ir.TypeRef{Kind: types.Optional, Elem: &t}, n)}
	}
	var out []value.Value
	for _, k := range names[0] {
		var kid *bvNode
		if n != nil {
			kid = n.get(k)
		}
		out = append(out, b.cells(t, names[1:], kid)...)
	}
	return out
}

// bvKinds builds a value of each kind from its node; a kind no fixture writes has none.
var bvKinds [types.Error + 1]func(b *bvBuilder, t ir.TypeRef, n *bvNode) value.Value

func init() {
	bvKinds[types.Bool] = (*bvBuilder).boolean
	bvKinds[types.Int] = (*bvBuilder).integer
	bvKinds[types.Float] = (*bvBuilder).float
	bvKinds[types.String] = (*bvBuilder).str
	bvKinds[types.Duration] = (*bvBuilder).duration
	bvKinds[types.Enum] = (*bvBuilder).enum
	bvKinds[types.Record] = (*bvBuilder).record
	bvKinds[types.Variant] = (*bvBuilder).variant
	bvKinds[types.Optional] = (*bvBuilder).optional
	bvKinds[types.List] = (*bvBuilder).list
	bvKinds[types.Map] = (*bvBuilder).mapValue
	bvKinds[types.DepMap] = (*bvBuilder).mapValue
	bvKinds[types.Table] = (*bvBuilder).table
	bvKinds[types.Ref] = (*bvBuilder).ref
	bvKinds[types.LitUnion] = (*bvBuilder).union
	bvKinds[types.TypeApp] = (*bvBuilder).dependent
}

// value is the value of type t node n writes.
func (b *bvBuilder) value(t ir.TypeRef, n *bvNode) value.Value {
	if int(t.Kind) >= len(bvKinds) || bvKinds[t.Kind] == nil {
		b.t.Fatalf("value notation: no value of kind %v", t.Kind)
	}
	return bvKinds[t.Kind](b, t, n)
}

// text is a scalar node's text.
func (b *bvBuilder) text(n *bvNode) string {
	if n == nil || n.tok == nil {
		b.t.Fatal("value notation: a scalar is missing")
	}
	return fmt.Sprint(n.tok)
}

func (b *bvBuilder) boolean(_ ir.TypeRef, n *bvNode) value.Value {
	return &value.Bool{V: b.text(n) == "true"}
}

func (b *bvBuilder) integer(_ ir.TypeRef, n *bvNode) value.Value {
	i, err := strconv.ParseInt(b.text(n), 10, 64)
	if err != nil {
		b.t.Fatal(err)
	}
	return &value.Int{V: i, T: types.IntType}
}

func (b *bvBuilder) float(_ ir.TypeRef, n *bvNode) value.Value {
	f, err := strconv.ParseFloat(b.text(n), 64)
	if err != nil {
		b.t.Fatal(err)
	}
	return &value.Float{V: f, T: types.FloatType}
}

func (b *bvBuilder) str(_ ir.TypeRef, n *bvNode) value.Value {
	return &value.Str{V: b.text(n), T: types.StringType}
}

func (b *bvBuilder) duration(_ ir.TypeRef, n *bvNode) value.Value {
	ms, err := strconv.ParseInt(b.text(n), 10, 64)
	if err != nil {
		b.t.Fatal(err)
	}
	return &value.Dur{Ms: ms}
}

// enum is the member n names.
func (b *bvBuilder) enum(t ir.TypeRef, n *bvNode) value.Value {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		b.t.Fatal("value notation: an enum of no enum type")
	}
	i := ir.MemberIndex(e, b.text(n))
	if i < 0 {
		b.t.Fatalf("value notation: %s has no member %s", e.Name, b.text(n))
	}
	return &value.Member{Enum: b.enumType(e), Index: i}
}

// enumType mirrors e.
func (b *bvBuilder) enumType(e *ir.Enum) *types.EnumType {
	if m, ok := b.enums[e]; ok {
		return m
	}
	m := &types.EnumType{Pkg: e.Pkg, Name: e.Name, WireCodes: e.JSONCodes}
	for i, em := range e.Members {
		m.Members = append(m.Members, &types.Member{Name: em.Name, Wire: em.Wire, Index: i, Code: em.Code})
	}
	b.enums[e] = m
	return m
}

// fieldsOf mirrors fields, each with its index and wire path.
func fieldsOf(fields []*ir.Field) []*types.Field {
	out := make([]*types.Field, len(fields))
	for i, f := range fields {
		wire := f.WirePath
		if len(wire) == 0 {
			wire = []string{f.Name}
		}
		out[i] = &types.Field{Name: f.Name, Index: i, Wire: wire[len(wire)-1], WirePath: wire}
	}
	return out
}

// recordType mirrors r.
func (b *bvBuilder) recordType(r *ir.Record) *types.RecordType {
	if m, ok := b.recs[r]; ok {
		return m
	}
	m := &types.RecordType{Pkg: r.Pkg, Name: r.Name, Fields: fieldsOf(r.Fields)}
	b.recs[r] = m
	return m
}

// variantType mirrors v, its cases included.
func (b *bvBuilder) variantType(v *ir.Variant) *types.VariantType {
	if m, ok := b.variants[v]; ok {
		return m
	}
	m := &types.VariantType{Pkg: v.Pkg, Name: v.Name}
	for i, c := range v.Cases {
		m.Cases = append(m.Cases, &types.CaseType{Variant: m, Name: c.Name, Wire: c.Name, Index: i, Fields: fieldsOf(c.Fields)})
	}
	b.variants[v] = m
	return m
}

// fields are the values of fields node n writes by name, none for an absent one.
func (b *bvBuilder) fields(fields []*ir.Field, n *bvNode) []value.Value {
	out := make([]value.Value, len(fields))
	for i, f := range fields {
		kid := n.get(f.Name)
		switch {
		case f.Optional && kid.null():
			out[i] = &value.None{}
		case f.Optional:
			out[i] = b.value(f.Type, kid)
		case kid == nil:
			b.t.Fatalf("value notation: no field %s", f.Name)
		default:
			out[i] = b.value(f.Type, kid)
		}
	}
	return out
}

// record is a record of the fields n writes.
func (b *bvBuilder) record(t ir.TypeRef, n *bvNode) value.Value {
	r, ok := t.Named.(*ir.Record)
	if !ok || !n.obj {
		b.t.Fatal("value notation: a record is an object of a record type")
	}
	v := &value.Record{T: b.recordType(r), Fields: b.fields(r.Fields, n)}
	b.results(v, r.Methods, n)
	return v
}

// variant is the case n's "$case" names, with its fields.
func (b *bvBuilder) variant(t ir.TypeRef, n *bvNode) value.Value {
	v, ok := t.Named.(*ir.Variant)
	if !ok || !n.obj {
		b.t.Fatal("value notation: a variant is an object of a variant type")
	}
	name := b.text(n.get(bvCase))
	vt := b.variantType(v)
	for i, c := range v.Cases {
		if c.Name == name {
			r := &value.Record{T: vt.Cases[i], Fields: b.fields(c.Fields, n)}
			b.results(r, c.Methods, n)
			return r
		}
	}
	b.t.Fatalf("value notation: %s has no case %s", v.Name, name)
	return nil
}

// optional is none for null, else the value.
func (b *bvBuilder) optional(t ir.TypeRef, n *bvNode) value.Value {
	if n.null() {
		return &value.None{}
	}
	return b.value(*t.Elem, n)
}

// list is a list or keyed list of n's elements.
func (b *bvBuilder) list(t ir.TypeRef, n *bvNode) value.Value {
	l := &value.List{}
	for _, kid := range n.kids {
		if t.Elem.Kind == types.Optional && kid.null() {
			l.Elems = append(l.Elems, &value.None{})
			continue
		}
		l.Elems = append(l.Elems, b.value(*t.Elem, kid))
	}
	return l
}

// mapValue is a map of n's members in order, each key read as the key type.
func (b *bvBuilder) mapValue(t ir.TypeRef, n *bvNode) value.Value {
	m := &value.Map{}
	for i, k := range n.keys {
		m.Keys = append(m.Keys, b.value(*t.Key, &bvNode{tok: k}))
		m.Vals = append(m.Vals, b.value(*t.Elem, n.kids[i]))
	}
	return m
}

// table is a table of n's entries in order, each keyed by its member's name.
func (b *bvBuilder) table(t ir.TypeRef, n *bvNode) value.Value {
	tbl := &value.Table{}
	for i, k := range n.keys {
		r, ok := b.value(*t.Elem, n.kids[i]).(*value.Record)
		if !ok {
			b.t.Fatal("value notation: a table entry is a record")
		}
		r.Ident = &value.Identity{Key: value.Key{S: k}, Retired: n.kids[i].get(bvRetired) != nil}
		tbl.Entries = append(tbl.Entries, r)
	}
	return tbl
}

// ref is a ref to the key n writes: an integer for an integer key, else its text.
func (b *bvBuilder) ref(t ir.TypeRef, n *bvNode) value.Value {
	leaf := ir.RefLeaf(t)
	k := value.Key{S: b.text(n)}
	if leaf.Key != nil && leaf.Key.Kind == types.Int {
		i, err := strconv.ParseInt(k.S, 10, 64)
		if err != nil {
			b.t.Fatal(err)
		}
		k = value.Key{I: i, IsInt: true}
	}
	return &value.Ref{T: &types.RefType{}, Key: k}
}

// union is a literal union's value: one of its literals, a String, or a value of its base (BINARY.md §4.10).
func (b *bvBuilder) union(t ir.TypeRef, n *bvNode) value.Value {
	if n != nil && n.tok != nil && slices.Contains(t.Literals, fmt.Sprint(n.tok)) {
		return &value.Str{V: fmt.Sprint(n.tok), T: types.StringType}
	}
	return b.value(*t.Elem, n)
}

// dependent is the value of the arm n's "$arm" names.
func (b *bvBuilder) dependent(t ir.TypeRef, n *bvNode) value.Value {
	d, ok := t.Named.(*ir.Dependent)
	if !ok || !n.obj {
		b.t.Fatal("value notation: a dependent value is {\"$arm\": …, \"v\": …}")
	}
	name := b.text(n.get(bvArm))
	for _, br := range d.Branches {
		if br.Name == name {
			return b.value(br.Type, n.get(bvArmVal))
		}
	}
	b.t.Fatalf("value notation: %s has no branch %s", d.Name, name)
	return nil
}

// bvFile is value v of package p, written in the notation as text, encoded by binwire.Encode.
func bvFile(t *testing.T, p *ir.Package, v *ir.Value, text string) []byte {
	t.Helper()
	return newBV(t).file(p, v, text)
}

// file is value v of package p, written in the notation as text, encoded by binwire.Encode.
func (b *bvBuilder) file(p *ir.Package, v *ir.Value, text string) []byte {
	b.t.Helper()
	vv := *v
	vv.V = b.of(v.Type, text)
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: &vv, Methods: b.methods})
	if err != nil {
		b.t.Fatalf("encode %s: %v", v.Name, err)
	}
	return file
}

// of is the value of type t written in the notation as text.
func (b *bvBuilder) of(t ir.TypeRef, text string) value.Value {
	return b.value(t, bvParse(b.t, text))
}

// bvValue is package p's value name, failing the test when p has none.
func bvValue(t *testing.T, p *ir.Package, name string) *ir.Value {
	t.Helper()
	for _, v := range p.Values {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("no value %s in %s", name, p.Name)
	return nil
}

// bvVerdict is binwire.Verdict's text on file, a file of value v of package p read in strict mode by reader rd, its label and held set (BINARY.md §6.3, §6.5): "" when it accepts the file.
func bvVerdict(t *testing.T, p *ir.Package, v *ir.Value, file []byte, rd binwire.Reader) string {
	t.Helper()
	rd.Mode = binwire.Strict
	_, err := binwire.Verdict(p, v, file, rd)
	var r *binwire.RefusalError
	switch {
	case errors.As(err, &r):
		return r.Text(rd.Label)
	case err != nil:
		t.Fatalf("verdict on %s: %v", rd.Label, err)
	}
	return ""
}

// bvEncode is value v of package p as it holds it (v.V), with its stored results from p's instances (ir.DataMethods), encoded by binwire.Encode.
func bvEncode(t *testing.T, p *ir.Package, v *ir.Value) []byte {
	t.Helper()
	methods, done := ir.DataMethods(p)
	if err := done(); err != nil {
		t.Fatal(err)
	}
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v, Methods: methods})
	if err != nil {
		t.Fatalf("encode %s: %v", v.Name, err)
	}
	return file
}
