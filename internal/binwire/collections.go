package binwire

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// list is a list or keyed list inside a value: its count, then its elements (BINARY.md §4.7). A list of a zero-size type has no binary form (E8151 `zeroSize`, which stage E reports first).
func (e *encoder) list(t *ir.TypeRef, v value.Value) error {
	l, ok := v.(*value.List)
	if !ok || t.Elem == nil {
		return mismatch(t, v)
	}
	if e.zeroSize(t.Elem) {
		return fmt.Errorf(fmtAt, ErrNoForm, whyZeroSize)
	}
	if err := e.count(len(l.Elems)); err != nil {
		return err
	}
	return e.elems(t.Elem, l.Elems, nil)
}

// zeroSize is ir.ZeroSize of t, once per type.
func (e *encoder) zeroSize(t *ir.TypeRef) bool {
	z, ok := e.zero[t]
	if !ok {
		z = ir.ZeroSize(t)
		e.zero[t] = z
	}
	return z
}

// elems writes values as list elements of t (BINARY.md §4.7): for `T?` a presence bit set, then each present value as a value of T; for Bool a bit set; otherwise each value, one level down. keys, when not nil, are a dependent map's, each in scope for its value (member.go).
func (e *encoder) elems(t *ir.TypeRef, vals, keys []value.Value) error {
	if t.Kind == types.Bool {
		return e.boolSet(t, vals)
	}
	optional, inner := optionalOf(t)
	if optional {
		present := make([]bool, len(vals))
		for i, v := range vals {
			present[i] = !isNone(v)
		}
		e.bits(present)
	}
	for i, v := range vals {
		if optional && isNone(v) {
			continue
		}
		if err := e.elem(inner, v, keys, i); err != nil {
			return err
		}
	}
	return nil
}

// elem writes element i, with keys[i] the innermost dependent map key in scope when keys is not nil.
func (e *encoder) elem(t *ir.TypeRef, v value.Value, keys []value.Value, i int) error {
	if keys == nil {
		return e.child(t, v, indexStep(i))
	}
	outer := e.sc
	e.sc = outer.withKey(keys[i])
	err := e.child(t, v, valueStep())
	e.sc = outer
	return err
}

// boolSet is a bit set of Bool values (BINARY.md §4.1, §4.7).
func (e *encoder) boolSet(t *ir.TypeRef, vals []value.Value) error {
	if len(vals) > 0 {
		if err := e.noneIn(t.NoneArgs); err != nil {
			return err
		}
	}
	set := make([]bool, len(vals))
	for i, v := range vals {
		b, ok := v.(*value.Bool)
		if !ok {
			return mismatch(t, v)
		}
		set[i] = b.V
	}
	e.bits(set)
	return nil
}

// mapValue is a map or dependent map: its count, its keys in insertion order, then its values as list elements (BINARY.md §4.8).
func (e *encoder) mapValue(t *ir.TypeRef, v value.Value) error {
	m, ok := v.(*value.Map)
	if !ok || t.Key == nil || t.Elem == nil || len(m.Keys) != len(m.Vals) {
		return mismatch(t, v)
	}
	if err := e.count(len(m.Keys)); err != nil {
		return err
	}
	for _, k := range m.Keys {
		if err := e.child(t.Key, k, keyStep()); err != nil {
			return err
		}
	}
	var keys []value.Value
	if t.Kind == types.DepMap {
		keys = m.Keys
	}
	return e.elems(t.Elem, m.Vals, keys)
}

// nestedTable is a table inside a value: its count, its retired bits, its keys, then its records, in entry order; it is never coded (BINARY.md §4.7).
func (e *encoder) nestedTable(t *ir.TypeRef, v value.Value) error {
	tbl, ok := v.(*value.Table)
	if !ok || t.Elem == nil {
		return mismatch(t, v)
	}
	if err := e.count(len(tbl.Entries)); err != nil {
		return err
	}
	retired := make([]bool, len(tbl.Entries))
	for i, r := range tbl.Entries {
		if r.Ident == nil {
			return mismatch(t, r)
		}
		retired[i] = r.Ident.Retired
	}
	e.bits(retired)
	for i, r := range tbl.Entries {
		if err := e.below(indexStep(i), func() error { return e.key(r.Ident.Key.Text()) }); err != nil {
			return err
		}
	}
	for i, r := range tbl.Entries {
		if err := e.child(t.Elem, r, indexStep(i)); err != nil {
			return err
		}
	}
	return nil
}

// key is a String key one level below its holder, a value of its own (BINARY.md §7).
func (e *encoder) key(s string) error {
	if err := e.depth(); err != nil {
		return err
	}
	return e.text(s)
}
