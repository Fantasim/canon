package binwire

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// record is a record value's fields and stored results, its arguments bound for its fields' dependent types.
func (c *converter) record(t *ir.TypeRef, v value.Value) (Node, error) {
	r, ok := v.(*value.Record)
	rec, isRec := t.Named.(*ir.Record)
	if !ok || !isRec {
		return Node{}, mismatch(t, v)
	}
	params, err := c.e.args(t.Args)
	if err != nil {
		return Node{}, err
	}
	return c.class(rec.Fields, rec.Methods, r, scope{rec: r, params: params})
}

// variant is its case's ordinal and fields.
func (c *converter) variant(t *ir.TypeRef, v value.Value) (Node, error) {
	r, ok := v.(*value.Record)
	vt, isVariant := t.Named.(*ir.Variant)
	if !ok || !isVariant {
		return Node{}, mismatch(t, v)
	}
	for i, k := range vt.Cases {
		if sameClass(r.T, vt.Pkg, vt.Name, k.Name) {
			n, err := c.class(k.Fields, k.Methods, r, scope{rec: r})
			return Node{form: formVariant, n: int64(i), kids: []Node{n}}, err
		}
	}
	return Node{}, mismatch(t, v)
}

// caseValue is a case type's fields.
func (c *converter) caseValue(t *ir.TypeRef, v value.Value) (Node, error) {
	r, ok := v.(*value.Record)
	if !ok || t.Case == nil {
		return Node{}, mismatch(t, v)
	}
	return c.class(t.Case.Fields, t.Case.Methods, r, scope{rec: r})
}

// class is the node of record value r: each non-input field (none, a Bool, a bits list or its value), then each
// stored fn's data.
func (c *converter) class(fields []*ir.Field, fns []*ir.ExportFn, r *value.Record, sc scope) (Node, error) {
	if len(r.Fields) != len(fields) {
		return Node{}, mismatch(&ir.TypeRef{Kind: types.Record}, r)
	}
	stored := storedFns(fns)
	res, err := c.e.results(r, stored)
	if err != nil {
		return Node{}, err
	}
	outer := c.e.sc
	c.e.sc = sc
	defer func() { c.e.sc = outer }()
	node := Node{form: formRecord}
	for i, f := range fields {
		if f.Input != nil {
			continue
		}
		n, err := c.field(f, r.Fields[i])
		if err != nil {
			return Node{}, err
		}
		node.kids = append(node.kids, n)
	}
	node.n = int64(len(node.kids))
	for i, fn := range stored {
		n, err := c.storedNode(fn, res[i])
		if err != nil {
			return Node{}, err
		}
		node.kids = append(node.kids, n)
	}
	return node, nil
}

// field is a field's node: none, a Bool, an `enc=bits` field's members in code order, else its value.
func (c *converter) field(f *ir.Field, v value.Value) (Node, error) {
	if isNone(v) {
		return noneNode(), nil
	}
	if f.Enc != types.EncBits {
		return c.node(&f.Type, v)
	}
	l, ok := v.(*value.List)
	en, isEnum := f.Type.Elem.Named.(*ir.Enum)
	if !ok || !isEnum {
		return Node{}, mismatch(&f.Type, v)
	}
	held := map[int]bool{}
	for _, x := range l.Elems {
		if m, isMember := x.(*value.Member); isMember {
			held[m.Index] = true
		}
	}
	node := Node{form: formBits}
	for _, m := range membersByCode(en) {
		if held[m] {
			node.kids = append(node.kids, scalar(formEnum, int64(m)))
		}
	}
	return node, nil
}

// storedNode is a stored fn's data: a result without `?`, or a lookup.
func (c *converter) storedNode(fn *ir.ExportFn, w wire.Fn) (Node, error) {
	if len(fn.Params) > 0 {
		return c.lookup(fn, w)
	}
	if isNone(w.Result) {
		return noneNode(), nil
	}
	_, base := optionalOf(&fn.Result)
	return c.node(base, w.Result)
}

// lookup is each domain as the file writes it, then the cells in that order (BINARY.md §4.12).
func (c *converter) lookup(fn *ir.ExportFn, w wire.Fn) (Node, error) {
	if len(w.Domains) != len(fn.Params) {
		return Node{}, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	node := Node{form: formLookup}
	perms := make([][]int, len(fn.Params))
	for i, p := range fn.Params {
		dom, perm, err := domainNode(&p.Type, w.Domains[i])
		if err != nil {
			return Node{}, err
		}
		node.kids, perms[i] = append(node.kids, dom), perm
	}
	cells, err := permuted(perms, w.Cells)
	if err != nil {
		return Node{}, err
	}
	cellNode := Node{form: formList, n: int64(len(cells))}
	if err := c.elems(&fn.Result, cells, nil, &cellNode); err != nil {
		return Node{}, err
	}
	node.kids = append(node.kids, cellNode)
	return node, nil
}

// domainNode is a parameter's domain node: an enum's or Bool's count, an integer's first value and count, a ref's
// keys in increasing key order; and the order of the values as written.
func domainNode(t *ir.TypeRef, dom []value.Value) (Node, []int, error) {
	keys, perm, err := domainKeys(t, dom)
	if err != nil {
		return Node{}, nil, err
	}
	if t.Kind == types.Int {
		lo, _ := intLo(dom)
		return Node{form: formDomainInt, n: lo, kids: []Node{scalar(formInt, int64(len(dom)))}}, perm, nil
	}
	if t.Kind != types.Ref {
		return scalar(formDomainCount, int64(len(dom))), perm, nil
	}
	n := Node{form: formDomainRef}
	for _, i := range perm {
		n.kids = append(n.kids, Node{form: formRef, kids: []Node{refDomainKey(t, keys[i], dom[i])}})
	}
	return n, perm, nil
}

// refDomainKey is a ref domain key's node: a coded key its entry's key, else the key.
func refDomainKey(t *ir.TypeRef, k keyOf, v value.Value) Node {
	if r, ok := v.(*value.Ref); ok && ir.RefLeaf(*t).Coded != nil {
		return Node{form: formStr, s: r.Key.Text()}
	}
	return keyNode(k, nil)
}
