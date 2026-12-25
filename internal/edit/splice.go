package edit

import (
	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// canonDiff finds the smallest set of items whose value changed between a stated value and its
// new value (API.md M1), as changes of one .canon file: a re-printed item, an item inserted
// where W7 or the collection puts it, an item removed (M2-M4).
type canonDiff struct {
	a    *applier
	at   types.Type    // the declared type of the value compared, for its typed literals (API.md M7)
	fr   depFrame      // the frame at is computed in (DECISIONS 790)
	full *value.Record // the new record being compared, filled, once a field asks for it (leftOut)
	out  []format.Change
}

// value turns n, the node stating old, into a statement of nw: n is a value expression, a
// table entry or an entry declaration, whose value is its brace.
func (d *canonDiff) value(old, nw value.Value, n syntax.Node) error {
	if d.a.unchanged(old, nw) {
		return nil
	}
	done, err := d.structural(old, nw, n)
	if done || err != nil {
		return err
	}
	return d.replace(nw, n)
}

// structural compares old and nw item by item when both are the same kind of collection and
// n states it item by item; false when the whole node is re-printed instead (M1).
func (d *canonDiff) structural(old, nw value.Value, n syntax.Node) (bool, error) {
	switch o := old.(type) {
	case *value.Record:
		r, ok := nw.(*value.Record)
		if lit := braceOf(n); ok && lit != nil && sameShape(o.T, r.T) {
			return true, d.record(o, r, lit, declaredKey(o, n))
		}
	case *value.Table:
		if t, ok := nw.(*value.Table); ok && braceOf(n) != nil {
			return d.table(o, t, braceOf(n))
		}
	case *value.Map:
		if m, ok := nw.(*value.Map); ok && braceOf(n) != nil {
			at := d.at
			_, vt := itemsAt(at, o)
			return d.inside(vt, func() (bool, error) { return d.mapItems(o, m, braceOf(n), at) })
		}
	case *value.List:
		if l, ok := nw.(*value.List); ok {
			return d.inside(elemsAt(d.at, o), func() (bool, error) { return d.list(o, l, n) })
		}
	}
	return false, nil
}

// inside is compare run with d.at the declared type at of the items it compares, d.at after.
func (d *canonDiff) inside(at types.Type, compare func() (bool, error)) (bool, error) {
	saved := d.at
	d.at = at
	defer func() { d.at = saved }()
	return compare()
}

// replace re-prints the whole value n states (M2): an entry's brace for an entry.
func (d *canonDiff) replace(nw value.Value, n syntax.Node) error {
	text, err := d.a.canonTextAt(nw, d.at, d.fr)
	if err != nil {
		return err
	}
	switch x := n.(type) {
	case *syntax.EntryItem:
		n = x.Value
	case *syntax.EntryDecl:
		n = x.Value
	}
	d.out = append(d.out, format.Change{Kind: format.Replace, Node: n, Text: text})
	return nil
}

// record compares field by field (M1): a field left or set to its default is removed (E6,
// M7), a new one inserted in declaration order (W7), beside a spread when one supplies it (W9);
// the field at key, which lit's entry declaration names, is never written in lit (declaredKey).
func (d *canonDiff) record(old, nw *value.Record, lit *syntax.BraceLit, key int) error {
	saved, around, full := d.at, d.fr, d.full
	d.fr, d.full = around.enter(nw, saved), nil
	defer func() { d.at, d.fr, d.full = saved, around, full }()
	for i, f := range fieldsOf(nw.T) {
		if f.Input != nil || i == key {
			continue
		}
		d.at = f.Type
		fi := fieldItem(lit, f.Name)
		var err error
		switch {
		case !nw.Set[i] || nw.Fields[i] == nil:
			err = d.leftOut(old, nw, i, lit, fi)
		case fi != nil:
			err = d.present(old, nw, i, lit, fi)
		default:
			err = d.absent(old, nw, i, lit)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// declaredKey is the index of the key field of rec, a keyed-list element, when n is the `entry`
// declaration stating it: its name gives the key, which its body omits (TYPES.md 9.3); else -1.
func declaredKey(rec *value.Record, n syntax.Node) int {
	_, declared := n.(*syntax.EntryDecl)
	if !declared || rec.Ident == nil || rec.Ident.Coll == nil || rec.Ident.Coll.KeyedBy == nil {
		return -1
	}
	return rec.Ident.Coll.KeyedBy.Index
}

// present is a written field the literal holds: kept when unchanged, removed when set to its
// default (E6) unless a spread would then supply it, else compared.
func (d *canonDiff) present(old, nw *value.Record, i int, lit *syntax.BraceLit, fi *syntax.FieldItem) error {
	switch {
	case d.a.unchanged(old.Fields[i], nw.Fields[i]):
		return nil
	case !hasSpread(lit) && d.isDefault(i):
		d.remove(fi)
		return nil
	}
	return d.value(old.Fields[i], nw.Fields[i], syntax.Unparen(fi.Value))
}

// isDefault reports field i of the new record holding its default, computed with the record's parameters (E6; TYPES.md 11.1).
func (d *canonDiff) isDefault(i int) bool {
	vd, _ := d.a.defaultVerdict(d.fr, i)
	return vd == vEqual
}

// absent is a written field the literal lacks: inserted unless a spread supplies that value,
// or, without a spread, the value is its default computed from the new record (W7, W9, E6).
func (d *canonDiff) absent(old, nw *value.Record, i int, lit *syntax.BraceLit) error {
	if hasSpread(lit) && sameValue(old.Fields[i], nw.Fields[i]) || !hasSpread(lit) && d.isDefault(i) {
		return nil
	}
	return d.insertField(nw, i, nw.Fields[i], lit)
}

// leftOut is a field the new value leaves to its default (API.md V3): its item is removed, or
// under a spread its default is written, since removing it would let the spread supply it (W9);
// a field the literal leaves out whose value the new value keeps is the spread's, left as it is.
func (d *canonDiff) leftOut(old, nw *value.Record, i int, lit *syntax.BraceLit, fi *syntax.FieldItem) error {
	if !hasSpread(lit) {
		if fi != nil {
			d.remove(fi)
		}
		return nil
	}
	if fi == nil && nw.Fields[i] != nil {
		return nil // the spread supplies it: the operation set no default here (W9, M6)
	}
	if d.full == nil {
		d.full = d.a.filled(d.fr)
	}
	dv := d.full.Fields[i]
	switch {
	case dv == nil || sameValue(old.Fields[i], dv):
		return nil
	case fi != nil:
		return d.value(old.Fields[i], dv, syntax.Unparen(fi.Value))
	}
	return d.insertField(nw, i, dv, lit)
}

// insertField inserts `name: v` after the nearest present field declared before it, after
// any spread (W7, W9).
func (d *canonDiff) insertField(rec *value.Record, i int, v value.Value, lit *syntax.BraceLit) error {
	fields := fieldsOf(rec.T)
	text, err := d.a.canonTextAt(v, fields[i].Type, d.fr)
	if err != nil {
		return err
	}
	d.insert(lit.First(), w7Position(lit, fields, i), fields[i].Name+colonSp+text)
	return nil
}

// w7Position is where field i goes in lit: after the present field declared nearest before
// it, first if none, and never before a spread (API.md W7, W9).
func w7Position(lit *syntax.BraceLit, fields []*types.Field, i int) int {
	at, nearest := 0, -1
	for k, it := range lit.Items {
		switch x := it.(type) {
		case *syntax.SpreadItem:
			at = max(at, k+1)
		case *syntax.FieldItem:
			if j := fieldIndex(fields, x.Name.Name); j >= 0 && j < i && j > nearest {
				nearest = j
				at = max(at, k+1)
			}
		}
	}
	return at
}

func (d *canonDiff) remove(n syntax.Node) {
	d.out = append(d.out, format.Change{Kind: format.Remove, Node: n})
}

func (d *canonDiff) insert(list syntax.Tok, at int, text string) {
	d.out = append(d.out, format.Change{Kind: format.Insert, List: list, At: at, Text: text})
}
