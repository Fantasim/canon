package benchkit

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Bound is the packed lower bound of CM-02: its bytes and their parts, in the order of the walk.
type Bound struct {
	Bytes int
	Parts []BoundPart
}

// BoundPart is what one column, or the unique string bytes, costs at its least.
type BoundPart struct {
	Name  string
	Bytes int
}

// colKind is what a column holds, which decides its cost.
type colKind int

// column is one column of a segment: its cells by row, a present row's value in ints, floats or strs.
type column struct {
	name     string
	kind     colKind
	optional bool
	present  []bool
	ints     []int64
	floats   []float64
	strs     []string
}

// segment is an array of rows (CODEGEN.md §8a.2 CL-01): its columns, and the bytes its list columns cost.
type segment struct {
	name  string
	rows  int
	cols  []*column
	lists []BoundPart
}

// LowerBound is the packed lower bound of the data the C object of p's emit e holds (IMPLEMENTATION-PLAN.md §7.6 CM-02): the columns of every selected value's segments, the id block of every public table and the package's enum tables, computed from the IR values with this file's own walk and formulas, never from the layout of the generator. A shape it cannot count is errBound.
func LowerBound(p *ir.Package, e *ir.Emit) (Bound, error) {
	w := &walk{keys: map[string]map[string]int64{}}
	if err := w.pkg(p, e); err != nil {
		return Bound{}, err
	}
	return w.bound(), nil
}

// bound sums every segment's columns and lists, then the unique string bytes.
func (w *walk) bound() Bound {
	offsets, total := w.stringLayout()
	var out Bound
	add := func(name string, n int) {
		if n > 0 {
			out.Parts = append(out.Parts, BoundPart{name, n})
			out.Bytes += n
		}
	}
	add(stringBytesPart, total)
	for _, s := range w.segments {
		seen := map[string]bool{}
		for _, c := range s.cols {
			name := s.name + partSep + c.name
			add(name, c.cellBytes(offsets))
			if c.optional {
				add(name+presencePart, presenceBytes(c.present, seen))
			}
		}
		for _, l := range s.lists {
			add(l.Name, l.Bytes)
		}
	}
	return out
}

// stringLayout lays every unique non-empty string of the object out once, sorted by bytes (CM-02): each one's offset, and the total.
func (w *walk) stringLayout() (map[string]int64, int) {
	var all []string
	for _, s := range w.segments {
		for _, c := range s.cols {
			all = c.appendStrings(all)
		}
	}
	slices.Sort(all)
	offsets := map[string]int64{}
	total := 0
	for _, str := range slices.Compact(all) {
		offsets[str] = int64(total)
		total += len(str)
	}
	return offsets, total
}

// appendStrings adds the non-empty strings of c's present cells to all.
func (c *column) appendStrings(all []string) []string {
	for i, str := range c.strs {
		if c.present[i] && str != "" {
			all = append(all, str)
		}
	}
	return all
}

// cellBytes is what the present cells of c cost at their least: frame of reference for an integer, a binary32 or binary64 per float, an offset and a length column for a string.
func (c *column) cellBytes(offsets map[string]int64) int {
	if c.kind == colFloat {
		return c.floatBytes()
	}
	var codes, lengths []int64
	for i, present := range c.present {
		switch {
		case !present:
		case c.kind == colString:
			codes, lengths = append(codes, offsets[c.strs[i]]), append(lengths, int64(len(c.strs[i])))
		default:
			codes = append(codes, c.ints[i])
		}
	}
	return frameBytes(codes) + frameBytes(lengths)
}

// floatBytes is 4 bytes per present cell when every one is exactly a binary32, else 8.
func (c *column) floatBytes() int {
	k, size := 0, binary32Bytes
	for i, v := range c.floats {
		if !c.present[i] {
			continue
		}
		k++
		if math.Float64bits(float64(float32(v))) != math.Float64bits(v) {
			size = binary64Bytes
		}
	}
	return k * size
}

// frameBytes is ⌈k·W(hi−lo)/8⌉ over the k values (CL-04, CL-05).
func frameBytes(vals []int64) int {
	if len(vals) == 0 {
		return 0
	}
	span := new(big.Int).Sub(big.NewInt(slices.Max(vals)), big.NewInt(slices.Min(vals)))
	return packedBytes(len(vals), span.BitLen())
}

// packedBytes is ⌈k·width/8⌉.
func packedBytes(k, width int) int {
	return (k*width + bitsPerByte - 1) / bitsPerByte
}

// widthOf is W(x): the bit length of x, 0 for 0.
func widthOf(x int) int { return big.NewInt(int64(x)).BitLen() }

// presenceBytes is min(⌈n/8⌉, ⌈k·W(n−1)/8⌉), a bitmap or a list of the present rows, 0 for a pattern already counted in the segment.
func presenceBytes(present []bool, seen map[string]bool) int {
	var pattern strings.Builder
	k := 0
	for _, p := range present {
		if p {
			k++
			pattern.WriteByte(1)
		} else {
			pattern.WriteByte(0)
		}
	}
	if seen[pattern.String()] {
		return 0
	}
	seen[pattern.String()] = true
	n := len(present)
	return min(packedBytes(n, 1), packedBytes(k, widthOf(max(n-1, 0))))
}

func unsupported(what string) error { return fmt.Errorf("%w: %s", errBound, what) }
