package clayout_test

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// reader is the Go reference reader of clayout's layout (CT-12): it reads a value back from its arrays and
// the pool alone, walking the value's type as C's accessors do.
type reader struct {
	p    *ir.Package
	pool *clayout.Pool
	v    *clayout.Value
	cols map[colKey]*clayout.Column
	segs map[string]int
}

type colKey struct {
	seg  int
	path string
	role clayout.Role
}

// readCtx is the record a dependent value's computed branch reads its discriminant in.
type readCtx struct {
	seg    int
	path   string
	fields []*ir.Field
}

func newReader(p *ir.Package, lay *clayout.Package, v *clayout.Value) (*reader, error) {
	r := &reader{p: p, pool: lay.Pool, v: v, cols: map[colKey]*clayout.Column{}, segs: map[string]int{}}
	for i, s := range v.Segments {
		r.segs[s.Position] = i
		for _, c := range s.Columns {
			r.cols[colKey{i, c.Path, c.Role}] = c
			if err := checkArrays(c, s.Rows); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

// checkArrays checks that each array of c holds a code per row, and a bitmap exactly in the bitmap form.
func checkArrays(c *clayout.Column, rows int) error {
	bitmap := false
	for _, a := range c.Arrays {
		if a.Count != rows {
			return fmt.Errorf("%s: %d codes for %d rows", a.Name, a.Count, rows)
		}
		bitmap = bitmap || a.Kind == clayout.ArrayBitmap
	}
	if bitmap != (c.Form == clayout.FormBitmapDense) || !bitmap && c.Form != clayout.FormDense {
		return fmt.Errorf("column %q: form %d with bitmap %v", c.Path, c.Form, bitmap)
	}
	return nil
}

func (r *reader) col(seg int, path string, role clayout.Role) (*clayout.Column, error) {
	if c := r.cols[colKey{seg, path, role}]; c != nil {
		return c, nil
	}
	return nil, fmt.Errorf("segment %s has no column %q of role %d", r.v.Segments[seg].Position, path, role)
}

// cellAt is row's presence, code and length, read from c's arrays as canon_c.h reads them (CL-07, CL-11).
func cellAt(c *clayout.Column, row int) (bool, uint64, uint64) {
	present, code, length := true, uint64(0), uint64(0)
	for _, a := range c.Arrays {
		switch a.Kind {
		case clayout.ArrayBitmap:
			present = a.Words[row/64]>>(row%64)&1 == 1
		case clayout.ArrayCodes:
			code = unpack(a, row)
		case clayout.ArrayLengths:
			length = unpack(a, row)
		case clayout.ArrayFloat32, clayout.ArrayFloat64:
			code = a.Words[row]
		}
	}
	return present, code, length
}

// unpack is code row of a packed array through the window its width reads: 4 bytes up to 25 bits, 8 up to
// 57, a typed 64-bit word past that; a short tail panics.
func unpack(a *clayout.Array, row int) uint64 {
	if a.Words != nil {
		return a.Words[row] + a.Base
	}
	if a.Width == 0 {
		return a.Base
	}
	pos := row * a.Width
	var win uint64
	if a.Width <= 25 {
		win = uint64(binary.LittleEndian.Uint32(a.Bytes[pos/8 : pos/8+4]))
	} else {
		win = binary.LittleEndian.Uint64(a.Bytes[pos/8 : pos/8+8])
	}
	return (win>>(pos%8))&(1<<a.Width-1) + a.Base
}

// str is row's string: from the pool at its offset, its length from the length column (CL-16 a) or from
// the varint before the string (CL-16 b).
func (r *reader) str(c *clayout.Column, row int) (string, bool, error) {
	present, off, n := cellAt(c, row)
	if !present {
		return "", false, nil
	}
	pool := r.pool.Bytes
	if r.pool.Form == clayout.LengthPrefix {
		v, k := binary.Uvarint(pool[off:])
		if k <= 0 {
			return "", false, fmt.Errorf("%s row %d: no length at %d", c.Path, row, off)
		}
		off, n = off+uint64(k), v
	}
	if off+n > uint64(len(pool)) {
		return "", false, fmt.Errorf("%s row %d: string past the pool", c.Path, row)
	}
	return string(pool[off : off+n]), true, nil
}

// value reads the whole value back.
func (r *reader) value(iv *ir.Value) (node, error) {
	t := &iv.Type
	switch t.Kind {
	case types.Table:
		return r.table(iv)
	case types.List:
		out := node{tag: tagList}
		for i := range r.v.Len {
			k, err := r.rootRow(t.Elem, i)
			if err != nil {
				return node{}, err
			}
			out.kids = append(out.kids, k)
		}
		return out, nil
	case types.Map, types.DepMap:
		return r.pairs(0, 0, r.v.Len, t)
	}
	return r.rootRow(t, 0)
}

func (r *reader) rootRow(t *ir.TypeRef, row int) (node, error) {
	if r.v.Segments[0].Class != "" {
		return r.instance(0, row, t)
	}
	return r.slot(0, "", t, false, row, nil)
}

// table reads a table value: its keys from the id's key column, a coded table's code field from its code table.
func (r *reader) table(iv *ir.Value) (node, error) {
	out := node{tag: tagTable}
	retired, err := r.col(0, "", clayout.RoleRetired)
	if err != nil {
		return node{}, err
	}
	code, coded := ir.CodeField(iv)
	rec, _ := iv.Type.Elem.Named.(*ir.Record)
	for i := range r.v.Len {
		key, _, err := r.str(r.v.Keys, i)
		if err != nil {
			return node{}, err
		}
		_, gone, _ := cellAt(retired, i)
		var k node
		switch {
		case r.v.Segments[0].Class != "":
			k, err = r.instance(0, i, iv.Type.Elem)
		case coded:
			k, err = r.record(0, "", rec.Fields, rec.Methods, i, map[int]node{code: {tag: tagInt, n: uint64(iv.Type.Coded.Codes[i])}})
		default:
			k, err = r.slot(0, "", iv.Type.Elem, false, i, nil)
		}
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, node{tag: tagString, s: key}, node{tag: tagBool, n: gone}, k)
	}
	return out, nil
}

// instance reads row of a recursive class's segment.
func (r *reader) instance(seg, row int, t *ir.TypeRef) (node, error) {
	if row >= r.v.Segments[seg].Rows {
		return node{}, fmt.Errorf("row %d past segment %s", row, r.v.Segments[seg].Position)
	}
	switch x := t.Named.(type) {
	case *ir.Record:
		return r.record(seg, "", x.Fields, x.Methods, row, nil)
	case *ir.Variant:
		return r.variant(seg, "", x, row)
	}
	return node{}, fmt.Errorf("instance of %v", t.Kind)
}

// slot reads the position of type t at path in segment seg's row.
func (r *reader) slot(seg int, path string, t *ir.TypeRef, opt bool, row int, ctx *readCtx) (node, error) {
	if t.Kind == types.Optional {
		return r.slot(seg, path, t.Elem, true, row, ctx)
	}
	if opt {
		if none, err := r.none(seg, path, t, row); none || err != nil {
			return node{tag: tagNone}, err
		}
	}
	switch t.Kind {
	case types.Record, types.Variant:
		return r.class(seg, path, t, row)
	case types.Case:
		return r.record(seg, path, t.Case.Fields, t.Case.Methods, row, nil)
	case types.List, types.Table, types.Map, types.DepMap:
		return r.coll(seg, path, t, row)
	case types.TypeApp:
		return r.dependent(seg, path, t, row, ctx)
	}
	c, err := r.col(seg, path, clayout.RoleValue)
	if err != nil {
		return node{}, err
	}
	return r.leaf(c, t, row)
}

// none reads an optional position's absence: a presence column where the position has several columns, else
// its one column's absent cell.
func (r *reader) none(seg int, path string, t *ir.TypeRef, row int) (bool, error) {
	if c := r.cols[colKey{seg, path, clayout.RolePresence}]; c != nil {
		_, code, _ := cellAt(c, row)
		return code == 0, nil
	}
	for _, role := range []clayout.Role{clayout.RoleValue, clayout.RoleKind, clayout.RoleRow} {
		if c := r.cols[colKey{seg, path, role}]; c != nil {
			present, _, _ := cellAt(c, row)
			return !present, nil
		}
	}
	return false, fmt.Errorf("optional %q of %v has no presence", path, t.Kind)
}

// class reads a record or variant: a row index into its class's segment, or its columns in this row.
func (r *reader) class(seg int, path string, t *ir.TypeRef, row int) (node, error) {
	if c := r.cols[colKey{seg, path, clayout.RoleRow}]; c != nil {
		_, at, _ := cellAt(c, row)
		return r.instance(c.Segment, int(at), t)
	}
	switch x := t.Named.(type) {
	case *ir.Record:
		return r.record(seg, path, x.Fields, x.Methods, row, nil)
	case *ir.Variant:
		return r.variant(seg, path, x, row)
	}
	return node{}, fmt.Errorf("class %q", path)
}

func (r *reader) variant(seg int, path string, v *ir.Variant, row int) (node, error) {
	c, err := r.col(seg, path, clayout.RoleKind)
	if err != nil {
		return node{}, err
	}
	_, k, _ := cellAt(c, row)
	if k >= uint64(len(v.Cases)) {
		return node{}, fmt.Errorf("%q: case %d", path, k)
	}
	kc := v.Cases[k]
	body, err := r.record(seg, join(path, kc.Name), kc.Fields, kc.Methods, row, nil)
	return node{tag: tagVariant, n: k, kids: []node{body}}, err
}

// record reads a record's fields but its inputs, fixed ones as given, then its stored fns.
func (r *reader) record(seg int, path string, fields []*ir.Field, fns []*ir.ExportFn, row int, fixed map[int]node) (node, error) {
	out := node{tag: tagRecord}
	ctx := &readCtx{seg: seg, path: path, fields: fields}
	for i, f := range fields {
		if k, ok := fixed[i]; ok {
			out.kids = append(out.kids, k)
			continue
		}
		if f.Input != nil {
			continue
		}
		k, err := r.slot(seg, join(path, f.Name), &f.Type, f.Optional, row, ctx)
		if err != nil {
			return node{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		out.kids = append(out.kids, k)
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		k, err := r.stored(seg, join(path, fn.Name+"()"), fn, row)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// stored reads a stored fn's result, or its D cells at row·D of its cells segment (CL-01, CL-09).
func (r *reader) stored(seg int, path string, fn *ir.ExportFn, row int) (node, error) {
	if len(fn.Params) == 0 {
		return r.slot(seg, path, &fn.Result, false, row, nil)
	}
	child, ok := r.segs[childPos(r.v.Segments[seg].Position, path)]
	if !ok {
		return node{}, fmt.Errorf("no cells segment for %s", path)
	}
	d := 1
	for _, dom := range fn.Domains {
		d *= len(dom)
	}
	out := node{tag: tagCells}
	for j := row * d; j < row*d+d; j++ {
		k, err := r.slot(child, "", &fn.Result, false, j, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// coll reads a collection's elements from begin(row) = end(row − 1) to end(row) of its child segment (CL-09).
func (r *reader) coll(seg int, path string, t *ir.TypeRef, row int) (node, error) {
	ends, err := r.col(seg, path, clayout.RoleEnds)
	if err != nil {
		return node{}, err
	}
	begin := uint64(0)
	if row > 0 {
		_, begin, _ = cellAt(ends, row-1)
	}
	_, end, _ := cellAt(ends, row)
	if t.Kind == types.Map || t.Kind == types.DepMap {
		return r.pairs(ends.Segment, int(begin), int(end), t)
	}
	out := node{tag: tagList}
	if t.Kind == types.Table {
		out.tag = tagTable
	}
	for j := int(begin); j < int(end); j++ {
		if t.Kind == types.Table {
			kids, err := r.entry(ends.Segment, j)
			if err != nil {
				return node{}, err
			}
			out.kids = append(out.kids, kids...)
		}
		k, err := r.slot(ends.Segment, "", t.Elem, false, j, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// entry reads a table field entry's key and retired flag.
func (r *reader) entry(seg, row int) ([]node, error) {
	keys, err := r.col(seg, "", clayout.RoleKey)
	if err != nil {
		return nil, err
	}
	retired, err := r.col(seg, "", clayout.RoleRetired)
	if err != nil {
		return nil, err
	}
	key, _, err := r.str(keys, row)
	_, gone, _ := cellAt(retired, row)
	return []node{{tag: tagString, s: key}, {tag: tagBool, n: gone}}, err
}

func (r *reader) pairs(seg, begin, end int, t *ir.TypeRef) (node, error) {
	out := node{tag: tagMap}
	for j := begin; j < end; j++ {
		k, err := r.slot(seg, "key", t.Key, false, j, nil)
		if err != nil {
			return node{}, err
		}
		v, err := r.slot(seg, "value", t.Elem, false, j, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k, v)
	}
	return out, nil
}

// dependent reads a dependent value's branch, from its branch column or, where it has none, from its
// discriminant's column in the same row through the type's match (CL-03, CS-13), then that branch.
func (r *reader) dependent(seg int, path string, t *ir.TypeRef, row int, ctx *readCtx) (node, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return node{}, fmt.Errorf("%q: no dependent type", path)
	}
	var b int
	if c := r.cols[colKey{seg, path, clayout.RoleBranch}]; c != nil {
		_, code, _ := cellAt(c, row)
		b = int(code)
	} else {
		m, err := r.disc(ctx, t, d, row)
		if err != nil {
			return node{}, err
		}
		b = d.ByMember[m]
	}
	if b < 0 || b >= len(d.Branches) {
		return node{}, fmt.Errorf("%q: branch %d", path, b)
	}
	br := d.Branches[b]
	return r.slot(seg, join(path, br.Name), &br.Type, false, row, nil)
}

// disc reads the discriminant's member down its wire path from the record ctx, through required records.
func (r *reader) disc(ctx *readCtx, t *ir.TypeRef, d *ir.Dependent, row int) (int, error) {
	if ctx == nil || d.DiscParam >= len(t.Args) {
		return 0, fmt.Errorf("%s: a computed branch outside a record", d.Name)
	}
	segs := slices.Concat(t.Args[d.DiscParam].WirePath, d.DiscPath)
	fields, path := ctx.fields, ctx.path
	for len(segs) > 0 {
		i := clayout.FieldAt(fields, segs)
		if i < 0 {
			return 0, fmt.Errorf("%s: no field at %v", d.Name, segs)
		}
		f := fields[i]
		path, segs = join(path, f.Name), segs[len(f.WirePath):]
		if rec, isRec := f.Type.Named.(*ir.Record); isRec && len(segs) > 0 {
			fields = rec.Fields
		}
	}
	c, err := r.col(ctx.seg, path, clayout.RoleValue)
	if err != nil {
		return 0, err
	}
	present, m, _ := cellAt(c, row)
	if !present || m >= uint64(len(d.ByMember)) {
		return 0, fmt.Errorf("%s: discriminant %d", d.Name, m)
	}
	return int(m), nil
}

// leaf reads a leaf cell as the value C's getter gives.
func (r *reader) leaf(c *clayout.Column, t *ir.TypeRef, row int) (node, error) {
	if c.Kind == clayout.CellString {
		s, _, err := r.str(c, row)
		if t.Kind == types.Ref {
			return node{tag: tagRef, s: s}, err
		}
		return node{tag: tagString, s: s}, err
	}
	_, code, _ := cellAt(c, row)
	switch t.Kind {
	case types.Bool:
		return node{tag: tagBool, n: code}, nil
	case types.Int, types.Duration:
		return node{tag: tagInt, n: code}, nil
	case types.Enum:
		return node{tag: tagEnum, n: code}, nil
	case types.VariantKind:
		return node{tag: tagKind, n: code}, nil
	case types.Float:
		if c.Kind == clayout.CellFloat32 {
			return node{tag: tagFloat, n: math.Float64bits(float64(math.Float32frombits(uint32(code))))}, nil
		}
		return node{tag: tagFloat, n: code}, nil
	case types.LitUnion:
		return r.leaf(c, t.Elem, row)
	case types.Ref:
		return r.ref(t, code)
	}
	return node{}, fmt.Errorf("leaf of %v", t.Kind)
}

// ref is the key a ref's code names: an entry position of a table C holds, else the key itself.
func (r *reader) ref(t *ir.TypeRef, code uint64) (node, error) {
	if keys, held := tableKeys(r.p, t); held {
		if code >= uint64(len(keys)) {
			return node{}, fmt.Errorf("ref position %d of %d", code, len(keys))
		}
		return node{tag: tagRef, s: keys[code]}, nil
	}
	kt := ir.RefLeaf(*t).Key
	if en, ok := kt.Named.(*ir.Enum); ok && kt.Kind == types.Enum {
		return node{tag: tagRef, s: en.Members[code].Name}, nil
	}
	return node{tag: tagRef, s: itoa(code)}, nil
}

// tableKeys are the entry keys of the table a ref names when C holds its rows: a coded table's, or a table value of p (CL-04).
func tableKeys(p *ir.Package, t *ir.TypeRef) ([]string, bool) {
	if c := t.Coded; c != nil {
		return c.Keys, true
	}
	if c := ir.RefLeaf(*t).Coded; c != nil {
		return c.Keys, true
	}
	ref := t.Ref
	if ref == nil || ref.Coll != types.CollLet || ref.Keyed || ref.Local || len(ref.Path) > 0 || ref.Pkg != p.Name {
		return nil, false
	}
	i := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == ref.Value && v.Type.Kind == types.Table })
	if i < 0 {
		return nil, false
	}
	return p.Values[i].IDs, true
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func childPos(position, path string) string {
	if path == "" {
		path = "[]"
	}
	return position + "." + path
}
