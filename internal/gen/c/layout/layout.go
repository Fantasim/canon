package clayout

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// Role is what a column holds for its position (CL-03).
type Role uint8

// CellKind is what a column's cells code (CL-04).
type CellKind uint8

// Form is how a column's codes, a list's ends or a lookup's index are stored (CL-06, CL-09, CL-17).
type Form uint8

// Coding is how a column's present cells become codes (CL-06, CL-16).
type Coding uint8

// Elem is what a getter reads, the third key of the step table (CL-14).
type Elem uint8

// ArrayKind is what one array of a column holds.
type ArrayKind uint8

// Package is the layout of one package's baked values: its pool, its values, its lookups' and precomputed
// fns' stored results (CL-19), its list and map constants, stored like a value without a container (CS-08), its
// recursive classes, its tables' id blocks (CL-18), its enums' tables (CS-08).
type Package struct {
	Pool    *Pool
	Values  []*Value
	Fns     []*Value
	Consts  []*Value
	Classes []*Class
	IDs     []*IDs
	Enums   []*Enum
}

// Class is a recursive class of the package's class graph, by its qualified name, and its cut fields (CL-02).
type Class struct {
	Name string
	Cuts []string
}

// Value is one baked value: its own rows (Len), its segments, the root first (CL-01), a table's id block
// (CL-18) and its boundary lookups (CL-17).
type Value struct {
	Name     string
	Len      int
	Segments []*Segment
	IDs      *IDs
	Lookups  []*Lookup
	finds    []findPlan
}

// Segment is an array of rows (CL-01); Class is the recursive class whose instances its rows are, else "";
// Find is a map's, keyed list's or table field's sorted-order permutation (CS-14).
type Segment struct {
	Position string
	Class    string
	Rows     int
	Columns  []*Column
	Find     *Lookup
	find     *findPlan
	dropped  bool
}

// Column is one leaf position of a segment's rows (CL-03); Segment is an ends column's child or a row column's
// class segment, else -1; Entries, of a ref column held by entry position, the target's keys in entry order
// (CL-04); Dict the dictionary's length (CL-22).
type Column struct {
	Path    string
	Role    Role
	Kind    CellKind
	Elem    Elem
	Segment int
	Form    Form
	Coding  Coding
	Dict    int
	Arrays  []*Array
	Entries []string
	cells   []cell
	index   map[string]int
	signed  bool
	noDict  bool
	coded   *ir.IDSet
	codes   *ir.IDSet
	mask    *Column
}

// Array is one C array (CL-12, CL-13): Bytes the packed codes with their tail (CL-05, CL-11), Words typed
// elements of Width bits (Signed ones sign-extended); Width 0 and no data is the literal Base; Sentinel the
// code that writes an absent cell; Shares the equal bitmap or rank directory it reads instead (CL-07).
type Array struct {
	Name     string
	Kind     ArrayKind
	Width    int
	Base     uint64
	Count    int
	Signed   bool
	Sentinel uint64
	Shares   string
	Bytes    []byte
	Words    []uint64
}

// cell is one row of a column: a code, a float's bits or a string, with a string's offset and length once pooled.
type cell struct {
	present bool
	code    uint64
	length  uint64
	str     string
}

// Layout lays out every value of p as C bakes it (CODEGEN.md §8a.2).
func Layout(p *ir.Package) (*Package, error) {
	return layout(p, nil, fieldMajor, nil)
}

// LayoutSelected is Layout for an emit that selects the values names holds, every one when it is nil: theirs alone are
// laid out and pooled, beside p's fns, constants and type blocks, which do not depend on the selection (DECISIONS 757, 766 (3)).
func LayoutSelected(p *ir.Package, names []string) (*Package, error) {
	return layout(p, names, fieldMajor, nil)
}

// fieldMajor is CL-02's walk order: a generation's occurrences take their rows field by field, in declaration
// order depth first, each field's over the generation's rows in row order (DECISIONS 735).
func fieldMajor(gen []*occurrence) {
	slices.SortStableFunc(gen, func(a, b *occurrence) int { return cmp.Compare(a.ordinal, b.ordinal) })
}

// layout is LayoutSelected with the order each generation's occurrences take their rows in, and a choice that
// overrides the chooser's where it is valid (nil for none).
func layout(p *ir.Package, names []string, order func([]*occurrence), force *choice) (*Package, error) {
	decl := declared(p, force) // the type blocks' tables, laid out and pooled first (DECISIONS 757)
	g := newGraph(p)
	m, failed := ir.DataMethods(p)
	stored := func(r *value.Record) []storedFn {
		var out []storedFn
		for _, fn := range m(r) {
			out = append(out, storedFn{result: fn.Result, cells: fn.Cells})
		}
		return out
	}
	out := &Package{Classes: decl.Classes, IDs: decl.IDs, Enums: decl.Enums}
	held := &heldTables{p: p, index: map[string]map[string]int{}}
	walk := func(v *ir.Value) (*Value, error) {
		w := &walker{p: p, stored: stored, order: order, held: held}
		lv, err := w.value(g, v)
		if err != nil {
			return nil, fmt.Errorf(fmtWrap, v.Name, err)
		}
		return lv, nil
	}
	var err error
	if out.Values, err = walkAll(p.Values, selectedOf(names), walk); err != nil {
		return nil, err
	}
	if out.Fns, err = walkAll(p.Fns, fnValue, walk); err != nil {
		return nil, err
	}
	if out.Consts, err = walkAll(p.Consts, constValue, walk); err != nil {
		return nil, err
	}
	if err = failed(); err != nil {
		return nil, fmt.Errorf(fmtBoth, ErrValue, err)
	}
	adoptIDs(out.Values, decl.IDs)
	results, err := resultStrings(p, held)
	if err != nil {
		return nil, err
	}
	out.Pool = decl.Pool
	out.Pool.extend(append(poolStrings(p, out), results...))
	e := &encoder{pool: out.Pool, force: force}
	for _, v := range slices.Concat(out.Values, out.Fns, out.Consts) {
		e.value(v)
	}
	return out, nil
}

// selectedOf is a value itself when names holds its name or is nil, else nil.
func selectedOf(names []string) func(*ir.Value) *ir.Value {
	return func(v *ir.Value) *ir.Value {
		if names == nil || slices.Contains(names, v.Name) {
			return v
		}
		return nil
	}
}

// adoptIDs gives each table value the id block the declared layout made of its table, the value's own retired column
// dropped: keys, retired bits, codes and their indexes are the type block's, read by the value through it (CL-18;
// DECISIONS 757).
func adoptIDs(values []*Value, ids []*IDs) {
	for _, v := range values {
		if v.IDs == nil {
			continue
		}
		i := slices.IndexFunc(ids, func(b *IDs) bool { return b.Table == v.IDs.Table })
		for _, s := range v.Segments {
			s.Columns = slices.DeleteFunc(s.Columns, func(c *Column) bool { return c == v.IDs.Retired })
		}
		v.IDs = nil
		if i >= 0 {
			v.IDs = ids[i]
		}
	}
}

// walkAll lays out the value each of xs stores, skipping those that store none.
func walkAll[T any](xs []T, of func(T) *ir.Value, walk func(*ir.Value) (*Value, error)) ([]*Value, error) {
	var out []*Value
	for _, x := range xs {
		v := of(x)
		if v == nil || v.V == nil {
			continue
		}
		lv, err := walk(v)
		if err != nil {
			return nil, err
		}
		out = append(out, lv)
	}
	return out, nil
}

// Size is the bytes the array holds in C, its tail included; a literal or a shared array holds none.
func (a *Array) Size() int {
	if a.Shares != "" {
		return 0
	}
	if a.Words != nil && packedKinds[a.Kind] {
		return wordBytes * len(a.Words)
	}
	return len(a.Bytes) + a.Width/bitsPerByte*len(a.Words)
}
