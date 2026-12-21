package clayout

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
)

// Lookup is a lookup's index (CL-17) or a map's sorted-order permutation (CS-14): the path of the key column
// it compares, its form, the smallest key or code a direct array or an offset starts from, and its index
// array, nil where the form has none.
type Lookup struct {
	Name  string
	Form  Form
	Base  uint64
	Index *Array
	name  string
}

// key is a key in CL-21's order: a string by bytes, or a code (a signed one's sign bit flipped).
type key struct {
	s string
	o uint64
}

func compareKeys(a, b key) int {
	if c := strings.Compare(a.s, b.s); c != 0 {
		return c
	}
	return cmp.Compare(a.o, b.o)
}

// findPlan is where a collection's keys are: a column of its segment, or of its elements' class segment;
// ends is the parent's ends column, nil for a value's own rows.
type findPlan struct {
	name string
	path string
	role Role
	ends *Column
}

// keyOf is row's key: a string, an id by its code where the column holds a coded table's positions, a
// signed code by value (CL-21).
func (c *Column) keyOf(row uint64) key {
	x := c.cells[row]
	switch {
	case c.Kind == CellString:
		return key{s: x.str}
	case c.coded != nil && x.code < count(len(c.coded.Codes)):
		return key{o: codeOrder(c.coded.Codes[x.code], c.coded.Signed)}
	case c.signed:
		return key{o: x.code ^ signBit}
	}
	return key{o: x.code}
}

// codeOrder is a code in unsigned order: a signed one with its sign bit flipped.
func codeOrder(code int64, signed bool) uint64 {
	if signed {
		return twos(code) ^ signBit
	}
	return twos(code)
}

func findColumn(s *Segment, path string, role Role) *Column {
	i := slices.IndexFunc(s.Columns, func(c *Column) bool { return c.Path == path && c.Role == role })
	if i < 0 {
		return nil
	}
	return s.Columns[i]
}

// keys are the keys of s's rows, read through a row index where its elements are a recursive class (CL-02),
// and the column they are read from.
func (v *Value) keys(s *Segment, path string, role Role) ([]key, *Column) {
	col, via := findColumn(s, path, role), findColumn(s, "", RoleRow)
	if col == nil && via != nil && via.Segment >= 0 {
		col = findColumn(v.Segments[via.Segment], path, role)
	} else {
		via = nil
	}
	if col == nil {
		return nil, nil
	}
	out := make([]key, s.Rows)
	for r := range out {
		at := count(r)
		if via != nil {
			at = via.cells[r].code
		}
		out[r] = col.keyOf(at)
	}
	return out, col
}

// flip is what turns a key of c back into its code: the sign bit of a signed code.
func (c *Column) flip() uint64 {
	if c.coded != nil && c.coded.Signed || c.coded == nil && c.signed {
		return signBit
	}
	return 0
}

// lookups are v's: each collection segment's Find (CS-14), and the value's own Find and FindBy (CL-17).
func (e *encoder) lookups(v *Value) {
	for _, s := range v.Segments {
		if s.find != nil {
			s.Find = v.order(s, s.find)
		}
	}
	for _, f := range v.finds {
		ks, col := v.keys(v.Segments[0], f.path, RoleValue)
		what := nameFindBy
		if f.name == "" {
			what = nameFind
		}
		name := fmt.Sprintf(fmtLookup, v.Name, f.name, what)
		switch {
		case col == nil:
		case col.Kind == CellString:
			v.Lookups = append(v.Lookups, sortedIndex(ks, f.path, name))
		default:
			v.Lookups = append(v.Lookups, intIndex(ks, col.flip(), f.path, name))
		}
	}
}

// order is a collection segment's Find: linear when no instance holds more than 16 rows, else each
// instance's rows sorted by key, packed at W(max rows − 1) (CS-14).
func (v *Value) order(s *Segment, f *findPlan) *Lookup {
	bounds := []uint64{0, count(s.Rows)}
	if f.ends != nil {
		bounds = []uint64{0}
		for _, x := range f.ends.cells {
			bounds = append(bounds, x.code)
		}
	}
	most := uint64(0)
	for i := 1; i < len(bounds); i++ {
		most = max(most, bounds[i]-bounds[i-1])
	}
	ks, col := v.keys(s, f.path, f.role)
	if col == nil || most <= mapLinearMax {
		return &Lookup{Name: f.path, Form: FormLinear}
	}
	perm := make([]uint64, s.Rows)
	for i := 1; i < len(bounds); i++ {
		b, e := bounds[i-1], bounds[i]
		for j, at := range sortedPositions(ks[b:e]) {
			perm[b+count(j)] = count(at)
		}
	}
	a := packArray(perm, width(most-1))
	a.Kind, a.Name = ArrayIndex, fmt.Sprintf(fmtLookup, s.Position, f.name, nameOrder)
	return &Lookup{Name: f.path, Form: FormPermutation, Index: a}
}

// sortedPositions are the positions of ks sorted by key, ties (none: keys are unique) by position.
func sortedPositions(ks []key) []int {
	out := make([]int, len(ks))
	for i := range out {
		out[i] = i
	}
	slices.SortStableFunc(out, func(a, b int) int { return compareKeys(ks[a], ks[b]) })
	return out
}

// sortedIndex is a lookup by string: the positions sorted by key, packed at W(n − 1); none when the
// positions are already in key order (CL-17).
func sortedIndex(ks []key, label, name string) *Lookup {
	perm := sortedPositions(ks)
	if slices.IsSorted(perm) {
		return &Lookup{Name: label, Form: FormInOrder, name: name}
	}
	vals := make([]uint64, len(perm))
	for i, p := range perm {
		vals[i] = count(p)
	}
	a := packArray(vals, width(count(len(ks)-1)))
	a.Kind, a.Name = ArrayIndex, name
	return &Lookup{Name: label, Form: FormSorted, Index: a, name: name}
}

// intIndex is a lookup by integer or enum: the smaller of a direct array over the key span, entries W(n)
// bits with n for no row, and the sorted index; on equal bytes, the direct array (CL-17).
func intIndex(ks []key, flip uint64, label, name string) *Lookup {
	sorted := sortedIndex(ks, label, name)
	if len(ks) == 0 {
		return sorted
	}
	cost := uint64(0)
	if sorted.Index != nil {
		cost = count(sorted.Index.Size())
	}
	if lo, span := keySpan(ks); packedCostU(span, width(count(len(ks)))) <= cost {
		l := direct(ks, lo, label, name)
		l.Base = lo ^ flip
		return l
	}
	return sorted
}

// keySpan is the smallest key and the number of keys from it to the largest, saturated at 2^64 − 1.
func keySpan(ks []key) (uint64, uint64) {
	lo, hi := ks[0].o, ks[0].o
	for _, k := range ks {
		lo, hi = min(lo, k.o), max(hi, k.o)
	}
	if hi-lo == math.MaxUint64 {
		return lo, math.MaxUint64
	}
	return lo, hi - lo + 1
}

// direct is a direct array over the key span: each slot the position of its key, n for none.
func direct(ks []key, lo uint64, label, name string) *Lookup {
	_, span := keySpan(ks)
	vals := make([]uint64, span)
	for i := range vals {
		vals[i] = count(len(ks))
	}
	for i, k := range ks {
		vals[k.o-lo] = count(i)
	}
	a := packArray(vals, width(count(len(ks))))
	a.Kind, a.Name = ArrayIndex, name
	return &Lookup{Name: label, Form: FormDirect, Base: lo, Index: a, name: name}
}

// codeIndex is a code-to-position (CL-17): offset when every code is the first plus its position; else
// direct, unless the search form saves at least 10% of the table's other bytes plus the direct array; Base the
// first code (offset), or the smallest (direct, search).
func codeIndex(ks []key, flip, others uint64, name string) *Lookup {
	if len(ks) == 0 || offsetCodes(ks) {
		base := uint64(0)
		if len(ks) > 0 {
			base = ks[0].o ^ flip
		}
		return &Lookup{Form: FormOffset, Base: base, name: name}
	}
	lo, span := keySpan(ks)
	d := packedCostU(span, width(count(len(ks))))
	search := sortedIndex(ks, "", name)
	s := uint64(0)
	if search.Index != nil {
		s = count(search.Index.Size())
	}
	if d > s && savesTenth(d-s, others, d) {
		search.Form, search.Base = FormSearch, lo^flip
		return search
	}
	l := direct(ks, lo, "", name)
	l.Base = lo ^ flip
	return l
}

func offsetCodes(ks []key) bool {
	for i, k := range ks {
		if k.o != ks[0].o+count(i) {
			return false
		}
	}
	return true
}

// savesTenth reports saved ≥ (others + d) / 10, in 128 bits.
func savesTenth(saved, others, d uint64) bool {
	lh, ll := bits.Mul64(saved, searchShareOf)
	rl, rh := bits.Add64(others, d, 0)
	return lh > rh || lh == rh && ll >= rl
}

// packedCostU is CL-05's P(m, w) for a count past an int, saturated at 2^64 − 1.
func packedCostU(m uint64, w int) uint64 {
	if w == 0 {
		return 0
	}
	if w > window64Width {
		hi, lo := bits.Mul64(m, wordBytes)
		return saturate(hi, lo, 0)
	}
	tail := uint64(window32Tail)
	if w > window32Width {
		tail = window64Tail
	}
	hi, lo := bits.Mul64(m, count(w))
	return saturate(hi, lo, bitsPerByte-1)/bitsPerByte + tail
}

func saturate(hi, lo, add uint64) uint64 {
	sum, carry := bits.Add64(lo, add, 0)
	if hi != 0 || carry != 0 {
		return math.MaxUint64
	}
	return sum
}
