package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// storedResults are every result baked Go writes for a stored fn: its value or cells, per receiver for a method.
func storedResults(fn *ExportFn) []value.Value {
	out := cellsOf(fn.Table)
	if fn.Value != nil {
		out = append(out, fn.Value)
	}
	for _, in := range fn.Instances {
		out = append(append(out, cellsOf(in.Table)...), in.Result)
	}
	return out
}

func cellsOf(t *LookupTable) []value.Value {
	if t == nil {
		return nil
	}
	return t.Cells
}

// literalHolds reports a part of the Go literal of v, of type t, that bad accepts, v itself or its elements, keys, map values and fields: none is written for a `none` or an empty list. A composite of a type found clean is not searched again, as bad is a pure predicate (ADR-0027 §17.3).
func literalHolds(t *TypeRef, v value.Value, bad func(*TypeRef, value.Value) bool) bool {
	h := &holdSearch{bad: bad, clean: map[holdKey]bool{}}
	return h.holds(t, v)
}

// holdSearch is one literalHolds call: the predicate and the (type, composite) pairs found clean.
type holdSearch struct {
	bad   func(*TypeRef, value.Value) bool
	clean map[holdKey]bool
}

// holdKey is a composite met at a type.
type holdKey struct {
	t *TypeRef
	v value.Value
}

// holds is literalHolds' search, memoising each composite found clean.
func (h *holdSearch) holds(t *TypeRef, v value.Value) bool {
	if t == nil || v == nil {
		return false
	}
	if t.Kind == types.Optional {
		return h.holds(t.Elem, v)
	}
	if !composite(v) {
		return h.bad(t, v) || h.parts(t, v)
	}
	key := holdKey{t: t, v: v}
	if h.clean[key] {
		return false
	}
	if h.bad(t, v) || h.parts(t, v) {
		return true
	}
	h.clean[key] = true
	return false
}

// composite reports a record, list, map or table, the values that hold others.
func composite(v value.Value) bool {
	switch v.(type) {
	case *value.Record, *value.List, *value.Map, *value.Table:
		return true
	}
	return false
}

// parts searches what v holds: its elements, keys, map values or fields.
func (h *holdSearch) parts(t *TypeRef, v value.Value) bool {
	holds := func(t *TypeRef) func(value.Value) bool {
		return func(e value.Value) bool { return h.holds(t, e) }
	}
	switch x := v.(type) {
	case *value.Record:
		return h.record(t, x)
	case *value.List:
		return slices.ContainsFunc(x.Elems, holds(t.Elem))
	case *value.Table:
		return slices.ContainsFunc(x.Entries, func(e *value.Record) bool { return h.holds(t.Elem, e) })
	case *value.Map:
		return slices.ContainsFunc(x.Keys, holds(t.Key)) || slices.ContainsFunc(x.Vals, holds(t.Elem))
	default:
		return false
	}
}

// record reports a field value of a record value that holds accepts.
func (h *holdSearch) record(t *TypeRef, r *value.Record) bool {
	if !recordKinds[t.Kind] || t.Named == nil {
		return false
	}
	decl := ownFields(r.T)
	for _, f := range bodyFields(t, r) {
		i := slices.IndexFunc(decl, func(d *types.Field) bool { return d.Name == f.Name })
		if i >= 0 && i < len(r.Fields) && h.holds(&f.Type, r.Fields[i]) {
			return true
		}
	}
	return false
}

// bodyFields are the IR fields of a record value of type t: its record's, or its case's.
func bodyFields(t *TypeRef, r *value.Record) []*Field {
	switch n := t.Named.(type) {
	case *Record:
		return n.Fields
	case *Variant:
		if r.T == nil {
			return nil
		}
		if ct, ok := r.T.Base().(*types.CaseType); ok && ct.Index >= 0 && ct.Index < len(n.Cases) {
			return n.Cases[ct.Index].Fields
		}
	}
	return nil
}
