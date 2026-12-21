package clayout_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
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
	tagBool      = 'b'
	tagInt       = 'i'
	tagFloat     = 'f'
	tagString    = 's'
	tagEnum      = 'e'
	tagKind      = 'k'
	tagRef       = 'R'
	tagNone      = 'o'
	tagRecord    = 'r'
	tagVariant   = 'v'
	tagList      = 'l'
	tagMap       = 'm'
	tagTable     = 't'
	tagCells     = 'c'
	tagDependent = 'd'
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

// refConv is the reference: a value's node from its type and value, a dependent value's branch read from its
// discriminant as verification reads it, in the scope rec, params and keys give.
type refConv struct {
	p      *ir.Package
	stored func(*value.Record) ([]value.Value, [][]value.Value)
	rec    *value.Record
	params []value.Value
	keys   []value.Value
}

func newRefConv(p *ir.Package) *refConv {
	m, _ := ir.DataMethods(p)
	return &refConv{p: p, stored: func(r *value.Record) ([]value.Value, [][]value.Value) {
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
	case types.LitUnion:
		return c.union(t, v)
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
	saved := *c
	defer func() { *c = saved }()
	params := c.args(t.Args)
	c.params = nil
	switch x := t.Named.(type) {
	case *ir.Record:
		if t.Kind == types.Record {
			c.params = params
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
	saved := c.rec
	c.rec = r
	defer func() { c.rec = saved }()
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
			saved := c.keys
			c.keys = append(slices.Clip(c.keys), key)
			vn, err := c.node(t.Elem, x.Vals[i], false)
			c.keys = saved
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
	saved := c.params
	c.params = nil
	defer func() { c.params = saved }()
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

// dependent is the value as the branch its discriminant selects, with that branch's ordinal.
func (c *refConv) dependent(t *ir.TypeRef, v value.Value) (node, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return node{}, errRef
	}
	args := c.args(t.Args)
	m, ok := value.ArmIndex(c.read(args[d.DiscParam], d.DiscPath))
	if !ok || m >= len(d.ByMember) || d.ByMember[m] < 0 {
		return node{}, fmt.Errorf("%w: %s selects no branch", errRef, d.Name)
	}
	saved := *c
	defer func() { *c = saved }()
	c.rec, c.params = nil, args
	b := d.ByMember[m]
	k, err := c.node(&d.Branches[b].Type, v, false)
	return node{tag: tagDependent, n: uint64(b), kids: []node{k}}, err
}

// args are the values the sources read in the current scope, nil where one reads nothing.
func (c *refConv) args(srcs []*ir.Source) []value.Value {
	out := make([]value.Value, len(srcs))
	for i, s := range srcs {
		var base value.Value
		switch {
		case s == nil:
		case s.From == types.ArgField && c.rec != nil:
			base = c.rec
		case s.From == types.ArgParam && s.Param < len(c.params):
			base = c.params[s.Param]
		case s.From == types.ArgKey && s.KeyDepth < len(c.keys):
			base = c.keys[len(c.keys)-1-s.KeyDepth]
		}
		if s != nil && base != nil {
			out[i] = c.read(base, s.WirePath)
		}
	}
	return out
}

// read is v down the wire path segs, a ref through the entry it names; nil where it reads nothing or none.
func (c *refConv) read(v value.Value, segs []string) value.Value {
	if _, none := v.(*value.None); none || v == nil {
		return nil
	}
	if len(segs) == 0 {
		return v
	}
	if ref, ok := v.(*value.Ref); ok && c.p.Entry != nil {
		if e := c.p.Entry(ref); e != nil {
			return c.read(e, segs)
		}
		return nil
	}
	r, ok := v.(*value.Record)
	if !ok {
		return nil
	}
	for i, f := range declFields(r.T) {
		if n := len(f.WirePath); n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) && i < len(r.Fields) {
			return c.read(r.Fields[i], segs[n:])
		}
	}
	return nil
}

func declFields(t types.Type) []*types.Field {
	switch d := t.Base().(type) {
	case *types.RecordType:
		return d.Fields
	case *types.AppliedRecord:
		return d.Rec.Fields
	case *types.CaseType:
		return d.Fields
	}
	return nil
}

// union is a literal union as DumpValue converts it: its wire string when that is one of its literals, else
// its value as its base.
func (c *refConv) union(t *ir.TypeRef, v value.Value) (node, error) {
	if s, ok := wireOf(t, v); ok && slices.Contains(t.Literals, s) {
		return node{tag: tagString, s: s}, nil
	}
	if t.Elem == nil {
		return node{}, errRef
	}
	return c.node(t.Elem, v, false)
}

// wireOf is a union value's wire string: a literal, a member's wire name, a string key, an enum key's member's wire name.
func wireOf(t *ir.TypeRef, v value.Value) (string, bool) {
	switch x := v.(type) {
	case *value.Str:
		return x.V, true
	case *value.Member:
		if x.Enum != nil && x.Index >= 0 && x.Index < len(x.Enum.Members) {
			return x.Enum.Members[x.Index].Wire, true
		}
	case *value.Ref:
		if en, ok := ir.RefKeyEnum(*t.Elem); ok && ir.MemberIndex(en, x.Key.S) >= 0 {
			return en.Members[ir.MemberIndex(en, x.Key.S)].Wire, true
		}
		return x.Key.S, !x.Key.IsInt
	}
	return "", false
}

// valueNode is the reference node of an emitted value.
func valueNode(p *ir.Package, v *ir.Value) (node, error) {
	return newRefConv(p).node(&v.Type, v.V, false)
}

func itoa(n uint64) string { return strconv.FormatInt(int64(n), 10) }
