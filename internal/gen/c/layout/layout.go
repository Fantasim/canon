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

// Form is how a column's codes are stored (CL-06).
type Form uint8

// ArrayKind is what one array of a column holds.
type ArrayKind uint8

// Package is the layout of one package's baked values: its pool, its values and its recursive classes.
type Package struct {
	Pool    *Pool
	Values  []*Value
	Classes []*Class
}

// Class is a recursive class of the package's class graph, by its qualified name, and its cut fields (CL-02).
type Class struct {
	Name string
	Cuts []string
}

// Value is one baked value: its own rows (Len), its segments, the root first (CL-01), and a table's id keys (CL-18).
type Value struct {
	Name     string
	Len      int
	Segments []*Segment
	Keys     *Column
}

// Segment is an array of rows (CL-01); Class is the recursive class whose instances its rows are, else "".
type Segment struct {
	Position string
	Class    string
	Rows     int
	Columns  []*Column
}

// Column is one leaf position of a segment's rows (CL-03); Segment is an ends column's child or a row column's
// class segment, else -1; Entries, of a ref column held by entry position, the target's keys in entry order (CL-04).
type Column struct {
	Path    string
	Role    Role
	Kind    CellKind
	Segment int
	Form    Form
	Arrays  []*Array
	Entries []string
	cells   []cell
	index   map[string]int
}

// Array is one C array of a column: Bytes the packed codes with their tail (CL-05, CL-11), Words 64-bit words (CL-12).
type Array struct {
	Name  string
	Kind  ArrayKind
	Width int
	Base  uint64
	Count int
	Bytes []byte
	Words []uint64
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
	return layout(p, fieldMajor)
}

// fieldMajor is CL-02's walk order: a generation's occurrences take their rows field by field, in declaration
// order depth first, each field's over the generation's rows in row order (DECISIONS 735).
func fieldMajor(gen []*occurrence) {
	slices.SortStableFunc(gen, func(a, b *occurrence) int { return cmp.Compare(a.ordinal, b.ordinal) })
}

// layout is Layout with the order each generation's occurrences take their rows in.
func layout(p *ir.Package, order func([]*occurrence)) (*Package, error) {
	g := newGraph(p)
	m, failed := ir.DataMethods(p)
	stored := func(r *value.Record) []storedFn {
		var out []storedFn
		for _, fn := range m(r) {
			out = append(out, storedFn{result: fn.Result, cells: fn.Cells})
		}
		return out
	}
	out := &Package{Classes: g.classes()}
	held := &heldTables{p: p, index: map[string]map[string]int{}}
	for _, v := range p.Values {
		if v.V == nil {
			continue
		}
		w := &walker{p: p, stored: stored, order: order, held: held}
		lv, err := w.value(g, v)
		if err != nil {
			return nil, fmt.Errorf(fmtWrap, v.Name, err)
		}
		out.Values = append(out.Values, lv)
	}
	if err := failed(); err != nil {
		return nil, fmt.Errorf(fmtBoth, ErrValue, err)
	}
	out.Pool = newPool(poolStrings(p, out.Values))
	for _, v := range out.Values {
		out.Pool.encodeValue(v)
	}
	return out, nil
}

// Size is the bytes the array holds in C, its tail included.
func (a *Array) Size() int {
	switch a.Kind {
	case ArrayBitmap, ArrayFloat64:
		return wordBytes * len(a.Words)
	case ArrayFloat32:
		return float32Bytes * len(a.Words)
	case ArrayCodes, ArrayLengths:
		return len(a.Bytes) + wordBytes*len(a.Words)
	}
	return 0
}
