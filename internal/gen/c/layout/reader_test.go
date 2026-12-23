package clayout_test

import (
	"fmt"
	"math"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// reader is the Go reference reader of clayout's layout (CT-12): it reads a value back from its arrays and
// the pool alone, walking the value's type as C's accessors do; an absent cell where the type requires a
// value is an error; pkg is the package whose values they are.
type reader struct {
	pkg  string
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

// at is a position of a segment's row: the segment, the position's path, the row.
type at struct {
	seg  int
	path string
	row  int
}

func (a at) to(name string) at { return at{a.seg, join(a.path, name), a.row} }

// class is the body of a record or case: its fields, its fns, and the fields read from elsewhere (a coded
// table's code field) by index.
type class struct {
	fields []*ir.Field
	fns    []*ir.ExportFn
	fixed  map[int]node
}

func newReader(pkg string, lay *clayout.Package, v *clayout.Value) (*reader, error) {
	r := &reader{pkg: pkg, pool: lay.Pool, v: v, cols: map[colKey]*clayout.Column{}, segs: map[string]int{}}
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

func (r *reader) col(a at, role clayout.Role) (*clayout.Column, error) {
	if c := r.cols[colKey{a.seg, a.path, role}]; c != nil {
		return c, nil
	}
	return nil, fmt.Errorf("segment %s has no column %q of role %d", r.v.Segments[a.seg].Position, a.path, role)
}

// code is a required cell's code: an absent one is an error.
func (r *reader) code(a at, role clayout.Role) (uint64, *clayout.Column, error) {
	c, err := r.col(a, role)
	if err != nil {
		return 0, nil, err
	}
	present, code, _ := cellAt(c, a.row)
	if !present {
		return 0, c, fmt.Errorf("%s row %d: %q role %d absent where a value is required", r.v.Segments[a.seg].Position, a.row, a.path, role)
	}
	return code, c, nil
}

// str is a string cell: its offset and length in the pool (CL-16 (a)).
func (r *reader) str(c *clayout.Column, row int) (string, bool, error) {
	present, off, n := cellAt(c, row)
	if !present {
		return "", false, nil
	}
	if off+n > uint64(len(r.pool.Bytes)) {
		return "", false, fmt.Errorf("%s row %d: string past the pool", c.Path, row)
	}
	return string(r.pool.Bytes[off : off+n]), true, nil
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
	return r.slot(at{0, "", row}, t, false, nil)
}

// table reads a table value: its keys from the id's key column, a coded table's code field from its code
// table unless its rows are a recursive class, whose segment keeps the field (CL-03).
func (r *reader) table(iv *ir.Value) (node, error) {
	out := node{tag: tagTable}
	code, coded := ir.CodeField(iv)
	rec, _ := iv.Type.Elem.Named.(*ir.Record)
	for i := range r.v.Len {
		key, _, err := r.str(r.v.IDs.Keys, i)
		if err != nil {
			return node{}, err
		}
		present, gone, _ := cellAt(r.v.IDs.Retired, i) // the id block's, laid out from the declaration (DECISIONS 757)
		if !present {
			return node{}, fmt.Errorf("%s row %d: no retired bit", iv.Name, i)
		}
		var k node
		switch {
		case r.v.Segments[0].Class != "":
			k, err = r.instance(0, i, iv.Type.Elem)
		case coded:
			_, c, _ := cellAt(r.v.IDs.Codes, i)
			k, err = r.record(at{0, "", i}, class{rec.Fields, rec.Methods, map[int]node{code: {tag: tagInt, n: c}}})
		default:
			k, err = r.slot(at{0, "", i}, iv.Type.Elem, false, nil)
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
		return r.record(at{seg, "", row}, class{fields: x.Fields, fns: x.Methods})
	case *ir.Variant:
		return r.variant(at{seg, "", row}, x)
	}
	return node{}, fmt.Errorf("instance of %v", t.Kind)
}

// slot reads the position of type t at a; ctx is the record whose fields share the row.
func (r *reader) slot(a at, t *ir.TypeRef, opt bool, ctx *readCtx) (node, error) {
	if t.Kind == types.Optional {
		return r.slot(a, t.Elem, true, ctx)
	}
	if t.Kind == types.TypeApp {
		return r.dependent(a, t, opt, ctx)
	}
	if opt {
		if none, err := r.none(a, t); none || err != nil {
			return node{tag: tagNone}, err
		}
	}
	switch t.Kind {
	case types.Record, types.Variant:
		return r.class(a, t)
	case types.Case:
		return r.record(a, class{fields: t.Case.Fields, fns: t.Case.Methods})
	case types.List, types.Table, types.Map, types.DepMap:
		return r.coll(a, t)
	}
	code, c, err := r.code(a, clayout.RoleValue)
	if err != nil {
		return node{}, err
	}
	return r.leaf(c, t, a.row, code)
}

// none reads an optional position's absence: a presence column where the position has several columns, else
// its one column's absent cell; a Never? field has no column and is absent (DECISIONS 780 (4)).
func (r *reader) none(a at, t *ir.TypeRef) (bool, error) {
	if t.Kind == types.Never {
		return true, nil
	}
	if c := r.cols[colKey{a.seg, a.path, clayout.RolePresence}]; c != nil {
		_, code, _ := cellAt(c, a.row)
		return code == 0, nil
	}
	for _, role := range []clayout.Role{clayout.RoleValue, clayout.RoleKind, clayout.RoleRow} {
		if c := r.cols[colKey{a.seg, a.path, role}]; c != nil {
			present, _, _ := cellAt(c, a.row)
			return !present, nil
		}
	}
	return false, fmt.Errorf("optional %q of %v has no presence", a.path, t.Kind)
}

// class reads a record or variant: a row index into its class's segment, or its columns in this row.
func (r *reader) class(a at, t *ir.TypeRef) (node, error) {
	if r.cols[colKey{a.seg, a.path, clayout.RoleRow}] != nil {
		row, c, err := r.code(a, clayout.RoleRow)
		if err != nil {
			return node{}, err
		}
		return r.instance(c.Segment, int(row), t)
	}
	switch x := t.Named.(type) {
	case *ir.Record:
		return r.record(a, class{fields: x.Fields, fns: x.Methods})
	case *ir.Variant:
		return r.variant(a, x)
	}
	return node{}, fmt.Errorf("class %q", a.path)
}

func (r *reader) variant(a at, v *ir.Variant) (node, error) {
	k, _, err := r.code(a, clayout.RoleKind)
	if err != nil {
		return node{}, err
	}
	if k >= uint64(len(v.Cases)) {
		return node{}, fmt.Errorf("%q: case %d", a.path, k)
	}
	kc := v.Cases[k]
	body, err := r.record(a.to(kc.Name), class{fields: kc.Fields, fns: kc.Methods})
	return node{tag: tagVariant, n: k, kids: []node{body}}, err
}

// record reads a record's fields but its inputs, fixed ones as given, then its stored fns.
func (r *reader) record(a at, c class) (node, error) {
	out := node{tag: tagRecord}
	ctx := &readCtx{a: a, fields: c.fields}
	for i, f := range c.fields {
		if k, ok := c.fixed[i]; ok {
			out.kids = append(out.kids, k)
			continue
		}
		if f.Input != nil {
			continue
		}
		k, err := r.slot(a.to(f.Name), &f.Type, f.Optional, ctx)
		if err != nil {
			return node{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		out.kids = append(out.kids, k)
	}
	for _, fn := range c.fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		k, err := r.stored(a.to(fn.Name+"()"), fn)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// stored reads a stored fn's result, or its D cells at row·D of its cells segment (CL-01, CL-09).
func (r *reader) stored(a at, fn *ir.ExportFn) (node, error) {
	if len(fn.Params) == 0 {
		return r.slot(a, &fn.Result, false, nil)
	}
	child, ok := r.segs[childPos(r.v.Segments[a.seg].Position, a.path)]
	if !ok {
		return node{}, fmt.Errorf("no cells segment for %s", a.path)
	}
	d := 1
	for _, dom := range fn.Domains {
		d *= len(dom)
	}
	out := node{tag: tagCells}
	for j := a.row * d; j < a.row*d+d; j++ {
		k, err := r.slot(at{child, "", j}, &fn.Result, false, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// coll reads a collection's elements from begin(row) to end(row) of its child segment (CL-09), or a bits
// list's mask (CL-10).
func (r *reader) coll(a at, t *ir.TypeRef) (node, error) {
	if m := r.cols[colKey{a.seg, a.path, clayout.RoleMask}]; m != nil {
		return maskList(m, a.row, t)
	}
	ends, err := r.col(a, clayout.RoleEnds)
	if err != nil {
		return node{}, err
	}
	begin, end := endsAt(ends, a.row)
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
		k, err := r.slot(at{ends.Segment, "", j}, t.Elem, false, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k)
	}
	return out, nil
}

// maskList reads a bits list's mask: its set bits in ascending order, each code's member (CL-10).
func maskList(m *clayout.Column, row int, t *ir.TypeRef) (node, error) {
	present, mask, _ := cellAt(m, row)
	en, ok := t.Elem.Named.(*ir.Enum)
	if !present || !ok {
		return node{}, fmt.Errorf("%q: no mask", m.Path)
	}
	out := node{tag: tagList}
	for b := range 64 {
		if mask>>b&1 == 0 {
			continue
		}
		i := slices.IndexFunc(en.Members, func(x *ir.EnumMember) bool { return codeBits(en, x.Code) == 1<<b })
		if i < 0 {
			return node{}, fmt.Errorf("%q: bit %d names no member", m.Path, b)
		}
		out.kids = append(out.kids, node{tag: tagEnum, n: uint64(i)})
	}
	return out, nil
}

// codeBits is a member's code as an unsigned integer of the enum's code width (CL-10).
func codeBits(en *ir.Enum, code int64) uint64 {
	if b := en.Codes.Bits; b > 0 && b < 64 {
		return uint64(code) & (1<<b - 1)
	}
	return uint64(code)
}

// entry reads a table field entry's key and retired flag.
func (r *reader) entry(seg, row int) ([]node, error) {
	keys, err := r.col(at{seg, "", row}, clayout.RoleKey)
	if err != nil {
		return nil, err
	}
	key, present, err := r.str(keys, row)
	if err == nil && !present {
		err = fmt.Errorf("table field row %d: no key", row)
	}
	gone, _, gerr := r.code(at{seg, "", row}, clayout.RoleRetired)
	if err == nil {
		err = gerr
	}
	return []node{{tag: tagString, s: key}, {tag: tagBool, n: gone}}, err
}

func (r *reader) pairs(seg, begin, end int, t *ir.TypeRef) (node, error) {
	out := node{tag: tagMap}
	for j := begin; j < end; j++ {
		k, err := r.slot(at{seg, "key", j}, t.Key, false, nil)
		if err != nil {
			return node{}, err
		}
		v, err := r.slot(at{seg, "value", j}, t.Elem, false, nil)
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, k, v)
	}
	return out, nil
}

// leaf reads a present leaf cell as the value C's getter gives.
func (r *reader) leaf(c *clayout.Column, t *ir.TypeRef, row int, code uint64) (node, error) {
	if c.Kind == clayout.CellString {
		s, _, err := r.str(c, row)
		switch {
		case err != nil:
			return node{}, err
		case t.Kind == types.LitUnion && !slices.Contains(t.Literals, s):
			return unionBase(t.Elem, s)
		case t.Kind == types.Ref:
			return node{tag: tagRef, s: s}, nil
		}
		return node{tag: tagString, s: s}, nil
	}
	switch t.Kind {
	case types.Bool:
		return node{tag: tagBool, n: code}, nil
	case types.Int, types.Duration:
		return node{tag: tagInt, n: code}, nil
	case types.Enum:
		i, err := r.member(t, code)
		return node{tag: tagEnum, n: uint64(i)}, err
	case types.VariantKind:
		return node{tag: tagKind, n: code}, nil
	case types.Float:
		if c.Kind == clayout.CellFloat32 {
			return node{tag: tagFloat, n: math.Float64bits(float64(math.Float32frombits(uint32(code))))}, nil
		}
		return node{tag: tagFloat, n: code}, nil
	case types.Ref:
		return refKey(c, t, code)
	}
	return node{}, fmt.Errorf("leaf of %v", t.Kind)
}

// unionBase is a literal union's value that is no literal, decoded from its wire string as FromWire does: a
// string, an enum member by its wire name, a ref's key, an enum key by its member's wire name.
func unionBase(t *ir.TypeRef, s string) (node, error) {
	wired := func(en *ir.Enum) int {
		return slices.IndexFunc(en.Members, func(m *ir.EnumMember) bool { return m.Wire == s })
	}
	switch t.Kind {
	case types.String:
		return node{tag: tagString, s: s}, nil
	case types.Enum:
		if en, ok := t.Named.(*ir.Enum); ok && wired(en) >= 0 {
			return node{tag: tagEnum, n: uint64(wired(en))}, nil
		}
	case types.Ref:
		if en, ok := ir.RefKeyEnum(*t); ok && wired(en) >= 0 {
			return node{tag: tagRef, s: en.Members[wired(en)].Name}, nil
		}
		return node{tag: tagRef, s: s}, nil
	}
	return node{}, fmt.Errorf("%q is no wire string of a %v", s, t.Kind)
}

// refKey is the key a ref's code names: an entry position into the keys its column records (CL-04), else the key itself.
func refKey(c *clayout.Column, t *ir.TypeRef, code uint64) (node, error) {
	if c.Entries != nil {
		if code >= uint64(len(c.Entries)) {
			return node{}, fmt.Errorf("ref position %d of %d", code, len(c.Entries))
		}
		return node{tag: tagRef, s: c.Entries[code]}, nil
	}
	if set := ir.RefLeaf(*t).Coded; set != nil { // another package's coded table: its code (DECISIONS 753 (1))
		if i := slices.Index(set.Codes, int64(code)); i >= 0 {
			return node{tag: tagRef, s: set.Keys[i]}, nil
		}
		return node{}, fmt.Errorf("ref code %d of no entry", code)
	}
	kt := ir.RefLeaf(*t).Key
	if en, ok := kt.Named.(*ir.Enum); ok && kt.Kind == types.Enum {
		return node{tag: tagRef, s: en.Members[code].Name}, nil
	}
	return node{tag: tagRef, s: itoa(code)}, nil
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
