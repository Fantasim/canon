package clayout_test

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// node is a value as the read-back compares it: what C's accessors give, computed here from the IR value
// alone (the reference) and by the reader from the layout's arrays alone.
type node struct {
	tag  byte
	n    uint64
	s    string
	kids []node
}

// The tags of a node.
const (
	tagBool    = 'b'
	tagInt     = 'i'
	tagFloat   = 'f'
	tagString  = 's'
	tagEnum    = 'e'
	tagKind    = 'k'
	tagRef     = 'R'
	tagNone    = 'o'
	tagRecord  = 'r'
	tagVariant = 'v'
	tagList    = 'l'
	tagMap     = 'm'
	tagTable   = 't'
	tagCells   = 'c'
)

var errRef = errors.New("value does not fit its type")

// dump is n's text, one line per node, indented by depth.
func (n node) dump(b *strings.Builder, depth int) {
	fmt.Fprintf(b, "%s%c %d %q\n", strings.Repeat("  ", depth), n.tag, n.n, n.s)
	for _, k := range n.kids {
		k.dump(b, depth+1)
	}
}

func (n node) String() string {
	var b strings.Builder
	n.dump(&b, 0)
	return b.String()
}

// refConv is the reference: a value's node from its type and its value, its records' stored fns from m.
type refConv struct {
	stored func(*value.Record) ([]value.Value, [][]value.Value)
}

func newRefConv(p *ir.Package) *refConv {
	m, _ := ir.DataMethods(p)
	return &refConv{stored: func(r *value.Record) ([]value.Value, [][]value.Value) {
		var res []value.Value
		var cells [][]value.Value
		for _, fn := range m(r) {
			res, cells = append(res, fn.Result), append(cells, fn.Cells)
		}
		return res, cells
	}}
}

func (c *refConv) node(t *ir.TypeRef, v value.Value, opt bool) (node, error) {
	if _, none := v.(*value.None); none {
		if opt || t.Kind == types.Optional {
			return node{tag: tagNone}, nil
		}
		return node{}, errRef
	}
	switch t.Kind {
	case types.Optional:
		return c.node(t.Elem, v, true)
	case types.Record, types.Variant, types.Case:
		return c.class(t, v)
	case types.List, types.Table, types.Map, types.DepMap:
		return c.coll(t, v)
	case types.TypeApp:
		return c.dependent(t, v)
	default:
		return c.leaf(t, v)
	}
}

func (c *refConv) leaf(t *ir.TypeRef, v value.Value) (node, error) {
	switch x := v.(type) {
	case *value.Bool:
		return node{tag: tagBool, n: b2u(x.V)}, nil
	case *value.Int:
		return node{tag: tagInt, n: uint64(x.V)}, nil
	case *value.Float:
		f := x.V
		if t.Bits == 32 {
			f = float64(float32(f))
		}
		return node{tag: tagFloat, n: math.Float64bits(f)}, nil
	case *value.Str:
		return node{tag: tagString, s: x.V}, nil
	case *value.Dur:
		return node{tag: tagInt, n: uint64(x.Ms)}, nil
	case *value.Member:
		return node{tag: tagEnum, n: uint64(x.Index)}, nil
	case *value.CaseKind:
		return node{tag: tagKind, n: uint64(x.Index)}, nil
	case *value.Ref:
		return node{tag: tagRef, s: x.Key.Text()}, nil
	}
	return node{}, fmt.Errorf("%w: %T at %v", errRef, v, t.Kind)
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

func (c *refConv) class(t *ir.TypeRef, v value.Value) (node, error) {
	r, ok := v.(*value.Record)
	if !ok {
		return node{}, errRef
	}
	switch x := t.Named.(type) {
	case *ir.Record:
		if t.Kind == types.Record {
			return c.record(x.Fields, x.Methods, r)
		}
	case *ir.Variant:
		if t.Kind == types.Case && t.Case != nil {
			return c.record(t.Case.Fields, t.Case.Methods, r)
		}
		ct, isCase := r.T.Base().(*types.CaseType)
		for i, k := range x.Cases {
			if isCase && k.Name == ct.Name && ct.Variant.Name == x.Name {
				body, err := c.record(k.Fields, k.Methods, r)
				return node{tag: tagVariant, n: uint64(i), kids: []node{body}}, err
			}
		}
	}
	return node{}, fmt.Errorf("%w: class %v", errRef, t.Kind)
}

// record is a record's fields but its inputs, then its stored fns.
func (c *refConv) record(fields []*ir.Field, fns []*ir.ExportFn, r *value.Record) (node, error) {
	if len(r.Fields) != len(fields) {
		return node{}, errRef
	}
	out := node{tag: tagRecord}
	for i, f := range fields {
		if f.Input != nil {
			continue
		}
		k, err := c.node(&f.Type, r.Fields[i], f.Optional)
		if err != nil {
			return node{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		out.kids = append(out.kids, k)
	}
	res, cells := c.stored(r)
	i := 0
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		if i >= len(res) {
			return node{}, errRef
		}
		k, err := c.storedNode(fn, res[i], cells[i])
		if err != nil {
			return node{}, err
		}
		out.kids, i = append(out.kids, k), i+1
	}
	return out, nil
}

func (c *refConv) storedNode(fn *ir.ExportFn, res value.Value, cells []value.Value) (node, error) {
	if len(fn.Params) == 0 {
		return c.node(&fn.Result, res, false)
	}
	out := node{tag: tagCells}
	for _, x := range cells {
		k, err := c.node(&fn.Result, x, false)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

func (c *refConv) coll(t *ir.TypeRef, v value.Value) (node, error) {
	switch x := v.(type) {
	case *value.List:
		out := node{tag: tagList}
		for _, e := range x.Elems {
			k, err := c.node(t.Elem, e, false)
			if err != nil {
				return node{}, err
			}
			out.kids = append(out.kids, k)
		}
		return out, nil
	case *value.Table:
		return c.table(t, x)
	case *value.Map:
		out := node{tag: tagMap}
		for i, key := range x.Keys {
			kn, err := c.node(t.Key, key, false)
			if err != nil {
				return node{}, err
			}
			vn, err := c.node(t.Elem, x.Vals[i], false)
			if err != nil {
				return node{}, err
			}
			out.kids = append(out.kids, kn, vn)
		}
		return out, nil
	}
	return node{}, errRef
}

// table is each entry's key, retired flag and record.
func (c *refConv) table(t *ir.TypeRef, x *value.Table) (node, error) {
	out := node{tag: tagTable}
	rec, _ := t.Elem.Named.(*ir.Record)
	for _, e := range x.Entries {
		if e.Ident == nil || rec == nil {
			return node{}, errRef
		}
		k, err := c.record(rec.Fields, rec.Methods, e)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, node{tag: tagString, s: e.Ident.Key.Text()}, node{tag: tagBool, n: b2u(e.Ident.Retired)}, k)
	}
	return out, nil
}

// dependent is the value as the first branch whose type it fits: the reference never reads the discriminant.
func (c *refConv) dependent(t *ir.TypeRef, v value.Value) (node, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return node{}, errRef
	}
	for _, b := range d.Branches {
		if n, err := c.node(&b.Type, v, false); err == nil {
			return n, nil
		}
	}
	return node{}, fmt.Errorf("%w: no branch of %s fits", errRef, d.Name)
}

// valueNode is the reference node of an emitted value.
func valueNode(p *ir.Package, v *ir.Value) (node, error) {
	return newRefConv(p).node(&v.Type, v.V, false)
}

func itoa(n uint64) string { return strconv.FormatInt(int64(n), 10) }
