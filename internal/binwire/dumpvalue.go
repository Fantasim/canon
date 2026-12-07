package binwire

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// DumpValue is the verdict dump of value v of type t in package p (ADR-0028 §9.2 (CONFORMANCE §9.2)), m its records' `$` keys: what DumpNode gives for the bytes Encode writes for v, a dependent value's arm its discriminant's member as Encode computes it, refs resolved through p.Entry; a value Encode refuses dumps as "".
func DumpValue(p *ir.Package, t *ir.TypeRef, v value.Value, m wire.Methods) string {
	n, err := nodeOfValue(p, t, v, m)
	if err != nil {
		return ""
	}
	return DumpNode(n)
}

// nodeOfValue is the node Decode gives for the bytes of v, a value of t in package p.
func nodeOfValue(p *ir.Package, t *ir.TypeRef, v value.Value, m wire.Methods) (Node, error) {
	c := &converter{e: newEncoder("", p, methodsOf(m))}
	c.e.dry = true
	return c.node(t, v)
}

// converter turns a value into its node, its encoder computing the scope and the dependent tags as Encode does.
type converter struct {
	e *encoder
}

// valueConverters convert a value per its type's kind (DECISIONS 26).
var valueConverters [types.Error + 1]func(*converter, *ir.TypeRef, value.Value) (Node, error)

func init() {
	valueConverters = kindTable((*converter).boolean, (*converter).integer, (*converter).float, (*converter).str,
		(*converter).duration, (*converter).enum, (*converter).record, (*converter).variant, (*converter).caseValue,
		(*converter).optional, (*converter).list, (*converter).mapValue, (*converter).mapValue,
		(*converter).nestedTable, (*converter).ref, (*converter).union, (*converter).dependent)
}

func (c *converter) node(t *ir.TypeRef, v value.Value) (Node, error) {
	if int(t.Kind) >= len(valueConverters) || valueConverters[t.Kind] == nil {
		return Node{}, fmt.Errorf(fmtKind, ErrNoForm, t.Kind)
	}
	return valueConverters[t.Kind](c, t, v)
}

func (c *converter) boolean(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Bool)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	return boolNode(x.V), nil
}

func (c *converter) integer(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Int)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	return scalar(formInt, x.V), nil
}

// float is its IEEE bits as Encode writes them, −0.0 as +0.0.
func (c *converter) float(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Float)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	f := x.V
	if f == 0 {
		f = 0
	}
	if t.Bits == float32Bits {
		return Node{form: formF32, s: string(binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(f))))}, nil
	}
	return Node{form: formF64, s: string(binary.LittleEndian.AppendUint64(nil, math.Float64bits(f)))}, nil
}

func (c *converter) str(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Str)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	return Node{form: formStr, s: x.V}, nil
}

func (c *converter) duration(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Dur)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	return scalar(formDur, x.Ms), nil
}

func (c *converter) enum(t *ir.TypeRef, v value.Value) (Node, error) {
	x, ok := v.(*value.Member)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	return scalar(formEnum, int64(x.Index)), nil
}

// optional outside a record is none, or some of its value.
func (c *converter) optional(t *ir.TypeRef, v value.Value) (Node, error) {
	if isNone(v) {
		return noneNode(), nil
	}
	n, err := c.node(t.Elem, v)
	return some(n), err
}

// list is a list's elements as list elements of its element type.
func (c *converter) list(t *ir.TypeRef, v value.Value) (Node, error) {
	l, ok := v.(*value.List)
	if !ok || t.Elem == nil {
		return Node{}, mismatch(t, v)
	}
	node := Node{form: formList, n: int64(len(l.Elems))}
	return node, c.elems(t.Elem, l.Elems, nil, &node)
}

// elems puts vals into node as list elements of t: a Bool bit set, a presence bit set and the present values, or
// each value; keys, when not nil, are a dependent map's, each in scope for its value.
func (c *converter) elems(t *ir.TypeRef, vals, keys []value.Value, node *Node) error {
	opt, inner := optionalOf(t)
	set := make([]bool, len(vals))
	for i, v := range vals {
		if b, isBool := v.(*value.Bool); isBool && t.Kind == types.Bool {
			set[i] = b.V
		}
		set[i] = set[i] || opt && !isNone(v)
	}
	switch {
	case t.Kind == types.Bool:
		node.elem, node.s = elemBool, string(appendBits(nil, set))
		return nil
	case opt:
		node.elem, node.s = elemOpt, string(appendBits(nil, set))
	}
	for i, v := range vals {
		if opt && !set[i] {
			continue
		}
		outer := c.e.sc
		if keys != nil {
			c.e.sc.key, c.e.sc.keys = keys[i], c.e.sc.keys+1
		}
		n, err := c.node(inner, v)
		c.e.sc = outer
		if err != nil {
			return err
		}
		node.kids = append(node.kids, n)
	}
	return nil
}

// mapValue is its keys in insertion order, then its values as list elements.
func (c *converter) mapValue(t *ir.TypeRef, v value.Value) (Node, error) {
	m, ok := v.(*value.Map)
	if !ok || len(m.Keys) != len(m.Vals) {
		return Node{}, mismatch(t, v)
	}
	node := Node{form: formMap, n: int64(len(m.Keys))}
	for _, k := range m.Keys {
		n, err := c.node(t.Key, k)
		if err != nil {
			return Node{}, err
		}
		node.kids = append(node.kids, n)
	}
	var keys []value.Value
	if t.Kind == types.DepMap {
		keys = m.Keys
	}
	return node, c.elems(t.Elem, m.Vals, keys, &node)
}

// nestedTable is its retired bits, its keys, its records, in entry order.
func (c *converter) nestedTable(t *ir.TypeRef, v value.Value) (Node, error) {
	tbl, ok := v.(*value.Table)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	retired := make([]bool, len(tbl.Entries))
	node := Node{form: formTable, n: int64(len(tbl.Entries))}
	for i, r := range tbl.Entries {
		if r.Ident == nil {
			return Node{}, mismatch(t, r)
		}
		retired[i] = r.Ident.Retired
		node.kids = append(node.kids, Node{form: formStr, s: r.Ident.Key.Text()})
	}
	node.s = string(appendBits(nil, retired))
	for _, r := range tbl.Entries {
		n, err := c.node(t.Elem, r)
		if err != nil {
			return Node{}, err
		}
		node.kids = append(node.kids, n)
	}
	return node, nil
}

// ref is its key at its chain's leaf, a coded table's entry key with its code.
func (c *converter) ref(t *ir.TypeRef, v value.Value) (Node, error) {
	r, ok := v.(*value.Ref)
	if !ok {
		return Node{}, mismatch(t, v)
	}
	k, err := refKeyOf(t, r.Key)
	if err != nil {
		return Node{}, err
	}
	leaf := ir.RefLeaf(*t)
	if leaf.Coded != nil {
		return Node{form: formRef, elem: elemCoded, n: k.n, kids: []Node{{form: formStr, s: r.Key.Text()}}}, nil
	}
	return Node{form: formRef, kids: []Node{keyNode(k, nil)}}, nil
}

// union is the literal its wire equals, else its base.
func (c *converter) union(t *ir.TypeRef, v value.Value) (Node, error) {
	if s, ok := wireString(t.Elem, v); ok {
		if i := slices.Index(t.Literals, s); i >= 0 {
			return scalar(formUnion, int64(i+1)), nil
		}
	}
	n, err := c.node(t.Elem, v)
	return Node{form: formUnion, kids: []Node{n}}, err
}

// dependent is its arm's index among the arms that are not Never, its value and the member Encode writes.
func (c *converter) dependent(t *ir.TypeRef, v value.Value) (Node, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return Node{}, mismatch(t, v)
	}
	args, err := c.e.args(t.Args)
	if err != nil {
		return Node{}, err
	}
	m, arm, err := c.e.member(d, args, v)
	if err != nil {
		return Node{}, err
	}
	outer := c.e.sc
	c.e.sc = scope{params: args}
	n, err := c.node(arm, v)
	c.e.sc = outer
	return Node{form: formDep, n: int64(d.ByMember[m]), kids: []Node{n, scalar(formInt, toInt64(m))}}, err
}
