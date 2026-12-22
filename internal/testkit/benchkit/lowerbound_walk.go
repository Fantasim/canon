package benchkit

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// walk collects the segments of one package's C object, and each public table's key positions.
type walk struct {
	segments []*segment
	keys     map[string]map[string]int64
}

// cells are one field's values over a segment's rows, nil where the row, or the field, is absent.
type cells []value.Value

// pkg collects the id blocks, the enum tables and the selected values of p.
func (w *walk) pkg(p *ir.Package, e *ir.Emit) error {
	for _, v := range p.Values {
		if table, ok := v.V.(*value.Table); ok {
			if err := w.idBlock(v.Name, table); err != nil {
				return err
			}
		}
	}
	if err := w.enums(p.Types); err != nil {
		return err
	}
	for _, v := range p.Values {
		if len(e.Values) > 0 && !slices.Contains(e.Values, v.Name) {
			continue
		}
		if err := w.root(v); err != nil {
			return err
		}
	}
	return nil
}

// segment adds an empty segment of n rows.
func (w *walk) segment(name string, n int) *segment {
	s := &segment{name: name, rows: n}
	w.segments = append(w.segments, s)
	return s
}

// idBlock is a table's id block (CL-18): its keys; retired bits are not counted, so a retired entry is refused.
func (w *walk) idBlock(name string, table *value.Table) error {
	s := w.segment(name+idSuffix, len(table.Entries))
	col := s.column(keyColumn, colString, false)
	positions := map[string]int64{}
	for i, r := range table.Entries {
		if r.Ident == nil || r.Ident.Retired || r.Ident.Key.IsInt {
			return unsupported(name + ": a retired or integer-keyed entry")
		}
		col.present[i], col.strs[i] = true, r.Ident.Key.S
		positions[r.Ident.Key.S] = int64(i)
	}
	w.keys[name] = positions
	return nil
}

// enums are the enum tables: each member's name and wire cell; a coded enum's code table is not counted here and is refused.
func (w *walk) enums(all []ir.Type) error {
	for _, typ := range all {
		en, ok := typ.(*ir.Enum)
		if _, variant := typ.(*ir.Variant); variant || ok && en.Codes != nil {
			return unsupported(typ.QName() + ": a variant or a coded enum")
		}
		if !ok {
			continue
		}
		s := w.segment(en.Name, len(en.Members))
		name, wire := s.column(nameColumn, colString, false), s.column(wireColumn, colString, false)
		for i, m := range en.Members {
			name.present[i], name.strs[i] = true, m.Name
			wire.present[i], wire.strs[i] = true, m.Wire
		}
	}
	return nil
}

// root is the root segment of a value: a table of records, the one shape the bench fixture holds.
func (w *walk) root(v *ir.Value) error {
	table, ok := v.V.(*value.Table)
	if !ok || v.Type.Elem == nil {
		return unsupported(v.Name + ": not a table")
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		return unsupported(v.Name + ": its rows are no record")
	}
	s := w.segment(v.Name, len(table.Entries))
	rows := make([]*value.Record, len(table.Entries))
	copy(rows, table.Entries)
	return w.record(s, "", rec.Fields, rows)
}

// record adds the columns of the fields of the rows (nil where the record is absent) to s, depth first (CL-03).
func (w *walk) record(s *segment, prefix string, fields []*ir.Field, rows []*value.Record) error {
	for i, f := range fields {
		col := make(cells, len(rows))
		for r, row := range rows {
			if row == nil {
				continue
			}
			if _, none := row.Fields[i].(*value.None); !none {
				col[r] = row.Fields[i]
			}
		}
		optional := f.Optional || slices.Contains(rows, nil)
		if err := w.field(s, prefix+f.Name, f.Type, optional, col); err != nil {
			return err
		}
	}
	return nil
}

// field adds the columns of one field of type t: the shapes the bench's record holds, scalar ones through put.
func (w *walk) field(s *segment, name string, t ir.TypeRef, optional bool, col cells) error {
	if t.Kind == types.List {
		return w.list(s, name, t, optional, col)
	}
	if t.Kind == types.Record {
		return w.nested(s, name, t, optional, col)
	}
	if t.Kind == types.TypeApp {
		return w.dependent(s, name, t, col)
	}
	if !slices.Contains(scalarKinds, t.Kind) {
		return unsupported(fmt.Sprintf(kindFmt, name, t.Kind))
	}
	return w.scalar(s, name, t, optional, col)
}

// column adds an empty column of s.
func (s *segment) column(name string, kind colKind, optional bool) *column {
	c := &column{name: name, kind: kind, optional: optional, present: make([]bool, s.rows)}
	// Only the slice the kind reads: at 100× a column's cells are what the walk's memory is.
	switch kind {
	case colInt:
		c.ints = make([]int64, s.rows)
	case colFloat:
		c.floats = make([]float64, s.rows)
	case colString:
		c.strs = make([]string, s.rows)
	}
	s.cols = append(s.cols, c)
	return c
}

// scalar adds the one column of a scalar field (CL-04).
func (w *walk) scalar(s *segment, name string, t ir.TypeRef, optional bool, col cells) error {
	c := s.column(name, kindColumns[t.Kind], optional)
	for r, v := range col {
		if v == nil {
			continue
		}
		c.present[r] = true
		if err := w.put(c, r, t, v); err != nil {
			return unsupported(name + ": " + err.Error())
		}
	}
	return nil
}

// put writes the code of v, a value of type t, into row r of c.
func (w *walk) put(c *column, r int, t ir.TypeRef, v value.Value) error {
	switch x := v.(type) {
	case *value.Int:
		c.ints[r] = x.V
	case *value.Bool:
		if x.V {
			c.ints[r] = 1
		}
	case *value.Dur:
		c.ints[r] = x.Ms
	case *value.Member:
		c.ints[r] = int64(x.Index)
	case *value.Float:
		c.floats[r] = x.V
	case *value.Str:
		c.strs[r] = x.V
	case *value.Ref:
		return w.ref(c, r, t, x)
	default:
		return errBound
	}
	return nil
}

// ref writes the target's entry position (CL-04: a ref into a table of a baked package).
func (w *walk) ref(c *column, r int, t ir.TypeRef, x *value.Ref) error {
	if t.Ref == nil {
		return errBound
	}
	at, ok := w.keys[t.Ref.Value][x.Key.S]
	if !ok {
		return errBound
	}
	c.ints[r] = at
	return nil
}

// nested is an optional record field: a Bool presence column, then its fields' columns (CL-03); a required one is flattened.
func (w *walk) nested(s *segment, name string, t ir.TypeRef, optional bool, col cells) error {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		return unsupported(name + ": no record type")
	}
	rows := make([]*value.Record, len(col))
	for r, v := range col {
		if v == nil {
			continue
		}
		if rows[r], ok = v.(*value.Record); !ok {
			return unsupported(name + ": not a record value")
		}
	}
	if optional {
		c := s.column(name, colInt, false)
		for r, row := range rows {
			c.present[r] = true
			if row != nil {
				c.ints[r] = 1
			}
		}
	}
	return w.record(s, name+partSep, rec.Fields, rows)
}

// dependent adds one column per branch that is not Never, absent where another holds (CL-03); the bench's discriminant is a field of the same row, so it has no branch column.
func (w *walk) dependent(s *segment, name string, t ir.TypeRef, col cells) error {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		return unsupported(name + ": no dependent type")
	}
	held := 0
	for _, b := range dep.Branches {
		enum, ok := b.Type.Named.(*ir.Enum)
		if !ok {
			return unsupported(name + ": a branch that is no enum")
		}
		c := s.column(name+partSep+b.Name, colInt, true)
		for r, v := range col {
			m, ok := v.(*value.Member)
			if ok && m.Enum.Pkg == enum.Pkg && m.Enum.Name == enum.Name {
				c.present[r], c.ints[r] = true, int64(m.Index)
				held++
			}
		}
	}
	if held != len(col)-countNil(col) {
		return unsupported(name + ": a value of no single branch")
	}
	return nil
}

func countNil(col cells) int {
	n := 0
	for _, v := range col {
		if v == nil {
			n++
		}
	}
	return n
}

// list adds a list column, ⌈n·W(total)/8⌉ (CL-09), its presence when optional, and the child segment of its elements.
func (w *walk) list(s *segment, name string, t ir.TypeRef, optional bool, col cells) error {
	if t.Elem == nil || t.Elem.Kind != types.Enum {
		return unsupported(name + ": a list of no enum")
	}
	if optional {
		c := s.column(name, colInt, true)
		for r, v := range col {
			c.present[r] = v != nil
		}
	}
	var elems cells
	for _, v := range col {
		if v == nil {
			continue
		}
		l, ok := v.(*value.List)
		if !ok {
			return unsupported(name + ": not a list value")
		}
		elems = append(elems, l.Elems...)
	}
	s.lists = append(s.lists, BoundPart{s.name + partSep + name + endsPart, packedBytes(s.rows, widthOf(len(elems)))})
	return w.scalar(w.segment(s.name+partSep+name, len(elems)), elemColumn, *t.Elem, false, elems)
}
