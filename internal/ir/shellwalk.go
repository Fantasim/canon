package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/types"
)

// shellAt is where a shell form is walked: the name and Canon origin so far, the field positions to the collection (outer) and from its element (inner), and the collection whose element this is, nil outside one.
type shellAt struct {
	name, origin string
	outer, inner []int
	elem         *shellElem
}

// shellElem is how a collection's element leaves are written: in indexed or associative arrays, keyed how.
type shellElem struct {
	kind ShellVarKind
	key  ShellKeyForm
}

// shellWalker walks a selected declaration's type to its shell form (SHELL.md SH-08-SH-13): its vars in file order, the parts with no form it met, each the outermost on its path, and the records on the path since the last collection, one met again among them containing itself (DECISIONS 714).
type shellWalker struct {
	env   bool
	vars  []ShellVar
	parts []*shellPart
	path  []*Record
}

// walk is t's shell form at at; a part with no form is noted once and nothing below it is walked (SH-13).
func (w *shellWalker) walk(t TypeRef, at shellAt) {
	switch {
	case noShellKinds[t.Kind] || t.Kind == types.Table && t.Elem != nil && t.Elem.Kind == types.Define:
		w.refuse(shellNoForm)
	case t.Kind == types.Optional:
		w.walk(*t.Elem, at)
	case t.Kind == types.Variant:
		w.refuse(shellVariant)
	case t.Kind == types.Case:
		w.refuse(shellCase)
	case t.Kind == types.Record:
		w.record(t, at)
	case shellCollections[t.Kind]:
		w.collection(t, at)
	default:
		w.leaf(at, ShellScalar, ShellKeyNone)
	}
}

// refuse notes part, once per declaration.
func (w *shellWalker) refuse(part *shellPart) {
	if !slices.Contains(w.parts, part) {
		w.parts = append(w.parts, part)
	}
}

// record is the forms of a record's fields but its inputs, in declaration order; a record already on the path since the last collection contains itself (DECISIONS 714).
func (w *shellWalker) record(t TypeRef, at shellAt) {
	rec, _ := t.Named.(*Record)
	switch {
	case rec == nil:
	case slices.Contains(w.path, rec):
		w.refuse(shellRecordCycle)
	default:
		w.path = append(w.path, rec)
		for i, f := range rec.Fields {
			if f.Input == nil {
				w.walk(f.Type, at.field(i, f))
			}
		}
		w.path = w.path[:len(w.path)-1]
	}
}

// collection is SH-11's arrays in bash; under env, or inside an element, the collection has no form (SH-13).
func (w *shellWalker) collection(t TypeRef, at shellAt) {
	switch {
	case w.env:
		w.refuse(shellEnvCollection)
	case at.elem != nil:
		w.refuse(shellNested)
	default:
		w.arrays(t, at)
	}
}

// arrays is a collection's names (SH-11): _LEN for a plain list, else _KEYS keyed as the collection is; its element's leaves; then a table's _RETIRED. The records on the path start again inside the element, whose collections are refused first.
func (w *shellWalker) arrays(t TypeRef, at shellAt) {
	elem := shellElem{kind: ShellAssoc, key: shellKeyOf(t)}
	if t.Kind == types.List && t.KeyedBy == nil {
		elem = shellElem{kind: ShellIndexed}
		w.leaf(at.suffixed(shellLen), ShellLen, ShellKeyNone)
	} else {
		w.leaf(at.suffixed(shellKeys), ShellKeys, elem.key)
	}
	path := w.path
	w.path = nil
	w.walk(*t.Elem, shellAt{name: at.name, origin: at.origin, outer: at.outer, elem: &elem})
	w.path = path
	if t.Kind == types.Table {
		w.leaf(at.suffixed(shellRetired), ShellRetired, ShellKeyEntry)
	}
}

// shellKeyOf is how a keyed collection's keys are read: a table's entry key, a keyed list's key field, a map's key.
func shellKeyOf(t TypeRef) ShellKeyForm {
	switch {
	case t.Kind == types.Table:
		return ShellKeyEntry
	case t.KeyedBy != nil:
		return ShellKeyField
	}
	return ShellKeyMap
}

// leaf is one var at at; a scalar inside a collection's element is a slot of the element's array.
func (w *shellWalker) leaf(at shellAt, kind ShellVarKind, key ShellKeyForm) {
	if at.elem != nil && kind == ShellScalar {
		kind, key = at.elem.kind, at.elem.key
	}
	w.vars = append(w.vars, ShellVar{Name: at.name, Origin: at.origin, Outer: at.outer, Inner: at.inner, Kind: kind, Key: key})
}

// field is at one field further: U of the field's wire name joins the name, its Canon name the origin, its index the positions (SH-14).
func (at shellAt) field(i int, f *Field) shellAt {
	next := at
	next.name = at.name + underscore + check.ConvertCase(shellWire(f), upperSnake)
	next.origin = at.origin + qnameSep + f.Name
	if at.elem == nil {
		next.outer = append(slices.Clone(at.outer), i)
	} else {
		next.inner = append(slices.Clone(at.inner), i)
	}
	return next
}

// suffixed is at's collection name with a suffix of SH-11.
func (at shellAt) suffixed(suffix string) shellAt {
	at.name += suffix
	return at
}

// shellWire is a field's wire name (WIRE.md §5.5.2): its key, or its Canon name for a field whose key is a @json(path:) or that has none (inline, pairs), which E34 gives no positional name (SH-18).
func shellWire(f *Field) string {
	if len(f.WirePath) == 1 {
		return f.WirePath[0]
	}
	return f.Name
}
