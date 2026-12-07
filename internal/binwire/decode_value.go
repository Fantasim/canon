package binwire

import (
	"fmt"
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// valueDecoders dispatches a value written as its own bytes on its type's kind (DECISIONS 26); nil has no form.
var valueDecoders [types.Error + 1]func(*decoder, *ir.TypeRef) (Node, error)

func init() {
	valueDecoders = kindTable((*decoder).boolean, (*decoder).integer, (*decoder).float, (*decoder).str,
		(*decoder).duration, (*decoder).enum, (*decoder).record, (*decoder).variant, (*decoder).caseValue,
		(*decoder).optional, (*decoder).list, (*decoder).mapValue, (*decoder).mapValue, (*decoder).nestedTable,
		(*decoder).ref, (*decoder).union, (*decoder).dependent)
}

// valueKinds are the kinds a value of the wire has, in the order kindTable takes their handlers (BINARY.md §4).
var valueKinds = [...]types.Kind{
	types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum, types.Record, types.Variant,
	types.Case, types.Optional, types.List, types.Map, types.DepMap, types.Table, types.Ref, types.LitUnion,
	types.TypeApp,
}

// kindTable is a dispatch table indexed by types.Kind (DECISIONS 26): handler i for valueKinds[i], nil elsewhere.
func kindTable[F any](handlers ...F) [types.Error + 1]F {
	var t [types.Error + 1]F
	for i, k := range valueKinds {
		t[k] = handlers[i]
	}
	return t
}

// value reads a value of t written outside a bit area (BINARY.md §4, §6.3); one whose type an argument reading none makes Never is judged at its first byte with its record.
func (d *decoder) value(t *ir.TypeRef) (Node, error) {
	if int(t.Kind) >= len(valueDecoders) || valueDecoders[t.Kind] == nil {
		return Node{}, fmt.Errorf(fmtKind, ErrNoForm, t.Kind)
	}
	d.noteNoneArgs(t.NoneArgs, d.cur.pos)
	return valueDecoders[t.Kind](d, t)
}

// boolean is one byte, 00 or 01 (BINARY.md §4.1).
func (d *decoder) boolean(*ir.TypeRef) (Node, error) {
	b, at, err := d.cur.flag()
	n := boolNode(b)
	d.noteNode(at, n)
	return n, err
}

// basicOf is an integer type's basic form.
func basicOf(t *ir.TypeRef) types.Basic {
	return types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}
}

// integer is a svarint for a signed type, else a uvarint, within the type (`intRange`), then within its refinement.
func (d *decoder) integer(t *ir.TypeRef) (Node, error) {
	lo, hi, _ := basicOf(t).Limits()
	n, at, err := d.intItem(t.Signed, lo, hi, basicOf(t).String())
	if err != nil {
		return Node{}, err
	}
	node := scalar(formInt, n)
	d.noteNode(at, node)
	return node, d.refine(t, at, inBound(t.Range, n))
}

// intItem is an integer item between lo and hi: a svarint when signed, else a uvarint; `intRange` naming typ outside.
func (d *decoder) intItem(signed bool, lo, hi int64, typ string) (int64, int, error) {
	if signed {
		n, at, err := d.cur.svarint()
		if err == nil && (n < lo || n > hi) && kept(vIntRange) {
			err = refuseAt(vIntRange, int64(at), typeText(typ))
		}
		return n, at, d.afterRange(at, n, err)
	}
	u, at, err := d.cur.uvarint()
	n := toInt64(u)
	if err == nil && (u > math.MaxInt64 || n < lo || n > hi) && kept(vIntRange) {
		err = refuseAt(vIntRange, int64(at), typeText(typ))
	}
	return n, at, d.afterRange(at, n, err)
}

// float is 8 bytes, or 4 for a Float32, finite and not negative zero, then within its refinement (BINARY.md §4.1).
func (d *decoder) float(t *ir.TypeRef) (Node, error) {
	bits, form := float64Bits, formF64
	if t.Bits == float32Bits {
		bits, form = float32Bits, formF32
	}
	at := d.cur.pos
	f, raw, err := d.cur.float(bits)
	if err != nil {
		return Node{}, err
	}
	node := Node{form: form, s: string(raw)}
	d.noteNode(at, node)
	return node, d.refine(t, at, inBoundF(t.Range, f))
}

// str is a String or an asset: its length, its UTF-8, then its byte length within its refinement (BINARY.md §4.1).
func (d *decoder) str(t *ir.TypeRef) (Node, error) {
	s, at, err := d.cur.text()
	if err != nil {
		return Node{}, err
	}
	node := Node{form: formStr, s: s}
	d.noteNode(at, node)
	return node, d.refineLength(t, at, int64(len(s)), vByteLength)
}

// duration is the svarint of its milliseconds, at most ±9,223,372,036,854 (`intRange`), then its refinement.
func (d *decoder) duration(t *ir.TypeRef) (Node, error) {
	ms, at, err := d.intItem(true, -types.DurationLimit, types.DurationLimit, types.DurationType.String())
	if err != nil {
		return Node{}, err
	}
	node := scalar(formDur, ms)
	d.noteNode(at, node)
	return node, d.refine(t, at, inBound(t.Range, ms))
}

// enum is a member's ordinal, below the member count (`member`, BINARY.md §4.2).
func (d *decoder) enum(t *ir.TypeRef) (Node, error) {
	en, ok := t.Named.(*ir.Enum)
	if !ok {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	m, at, err := d.ordinal(len(en.Members), vMember, t)
	node := scalar(formEnum, m)
	d.noteNode(at, node)
	return node, err
}

// ordinal is a uvarint below count, else variant naming the ordinal and the type t.
func (d *decoder) ordinal(count int, variant string, t *ir.TypeRef) (int64, int, error) {
	u, at, err := d.cur.uvarint()
	n := toInt64(u)
	if err == nil && (u > math.MaxInt64 || n >= int64(count)) && kept(variant) {
		err = refuseAt(variant, int64(at), u, typeText(typeName(t)))
	}
	return n, at, err
}

// optional is one byte, 00 for none, or 01 then the value; it adds no level (BINARY.md §4.3).
func (d *decoder) optional(t *ir.TypeRef) (Node, error) {
	present, at, err := d.cur.flag()
	d.noteItem(at, lsPresence, boolInt(present))
	if err != nil || !present {
		return noneNode(), err
	}
	v, err := d.value(t.Elem)
	return some(v), err
}

// typeName is t's canonical type text in a refusal (ERRORS.md §1.3 `Type`): a basic name, a qualified declaration, a literal union over its base, a dependent type's static view `F(*)`.
func typeName(t *ir.TypeRef) string {
	switch n := t.Named.(type) {
	case *ir.Enum:
		return qualified(n.Pkg, n.Name)
	case *ir.Record:
		return qualified(n.Pkg, n.Name)
	case *ir.Variant:
		return qualified(n.Pkg, n.Name)
	case *ir.Dependent:
		return qualified(n.Pkg, n.Name) + depAll
	}
	if t.Kind == types.LitUnion && t.Elem != nil {
		return unionName(t)
	}
	if t.Kind == types.Ref && t.Ref != nil {
		return refName(t.Ref)
	}
	return types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.String()
}

// unionName is a literal union's text: its base, its refinement, then each literal quoted (TYPES.md §13.2).
func unionName(t *ir.TypeRef) string {
	var b strings.Builder
	b.WriteString(typeName(t.Elem))
	if r := ir.RangeText(t.Elem); r != "" {
		b.WriteString(stepParen + r + stepParenEnd)
	}
	for _, l := range t.Literals {
		b.WriteString(unionSep + types.QuoteString(l))
	}
	return b.String()
}

// refName is a ref type's text as types.RefType writes it: `ref` and its let then its fields, or the element type of
// a ref resolved in an enclosing record.
func refName(r *ir.RefTarget) string {
	c := &types.Collection{Kind: types.CollLet, Pkg: r.Pkg, Name: r.Value, FieldPath: r.Path}
	if r.Value == "" && r.Elem != nil {
		c = &types.Collection{Kind: types.CollLet, Name: r.Elem.QName()}
	}
	return (&types.RefType{Target: c}).String()
}

// qualified is pkg.name, or name without a package.
func qualified(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + siteDot + name
}
