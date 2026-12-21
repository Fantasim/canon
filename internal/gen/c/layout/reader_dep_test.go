package clayout_test

import (
	"fmt"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// readCtx is the record a dependent value's computed branch reads its discriminant in.
type readCtx struct {
	a      at
	fields []*ir.Field
}

// dependent reads a dependent value: its branch from its branch column or, where it has none, from its
// discriminant's column in the same row through the type's match (CL-03, CS-13), then that branch's one
// column; an optional value's none is an absent branch cell, a Never branch, or an absent column (CL-03).
func (r *reader) dependent(a at, t *ir.TypeRef, opt bool, ctx *readCtx) (node, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return node{}, fmt.Errorf("%q: no dependent type", a.path)
	}
	b, err := r.branch(a, t, d, ctx)
	switch {
	case err != nil:
		return node{}, err
	case b < 0 && opt:
		return node{tag: tagNone}, nil
	case b < 0 || b >= len(d.Branches):
		return node{}, fmt.Errorf("%q: branch %d", a.path, b)
	}
	br := d.Branches[b]
	if opt {
		if none, err := r.none(a.to(br.Name), &br.Type); none || err != nil {
			return node{tag: tagNone}, err
		}
	}
	v, err := r.slot(a.to(br.Name), &br.Type, false, nil)
	return node{tag: tagDependent, n: uint64(b), kids: []node{v}}, err
}

// branch is the branch ordinal, -1 for none: the branch column's cell, else the discriminant's member mapped.
func (r *reader) branch(a at, t *ir.TypeRef, d *ir.Dependent, ctx *readCtx) (int, error) {
	if c := r.cols[colKey{a.seg, a.path, clayout.RoleBranch}]; c != nil {
		present, code, _ := cellAt(c, a.row)
		if !present {
			return -1, nil
		}
		return int(code), nil
	}
	if ctx == nil {
		return 0, fmt.Errorf("%s: a computed branch outside a record", d.Name)
	}
	route := ir.DiscFields(ctx.fields, *t)
	if len(route) == 0 {
		return 0, fmt.Errorf("%s: no branch column and no discriminant in the row", d.Name)
	}
	disc := ctx.a
	for _, f := range route {
		disc = disc.to(f.Name)
	}
	m, _, err := r.code(disc, clayout.RoleValue)
	if err != nil {
		return 0, err
	}
	if m >= uint64(len(d.ByMember)) {
		return 0, fmt.Errorf("%s: discriminant %d", d.Name, m)
	}
	return d.ByMember[m], nil
}
