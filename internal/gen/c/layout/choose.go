package clayout

import (
	"math/bits"
	"slices"
)

// choice is a (form, coding) pair the chooser can return (CL-06).
type choice struct {
	form   Form
	coding Coding
}

// stats are a column's cells as the chooser costs them (CL-06, CL-16): the present rows, their codes with a
// signed code's sign bit flipped (unsigned order is value order, CL-04), a string's lengths, lo, hi, the
// distinct codes sorted, every present cell equal, and the presence bitmap.
type stats struct {
	n        int
	rows     []int
	ords     []uint64
	lens     []uint64
	lo, hi   uint64
	distinct []uint64
	equal    bool
	presence []uint64
	flip     uint64
}

// coder is one coding of a column (CL-06, CL-16): the width and largest code of its codes, a second stream's
// width (a string's lengths), bytes per raw float and per dictionary entry, the bytes its dictionary adds,
// whether the constant forms take it, and for the identity whether it holds by row and by rank.
type coder struct {
	id      Coding
	width   int
	top     uint64
	second  int
	raw     int
	entry   int
	extra   uint64
	literal bool
	byRow   bool
	byRank  bool
}

func (st *stats) k() int { return len(st.rows) }

// newStats are the stats of cells, a signed column's codes ordered by value.
func newStats(cells []cell, signed bool) *stats {
	st := &stats{n: len(cells), equal: true, presence: make([]uint64, wordsFor(len(cells)))}
	if signed {
		st.flip = signBit
	}
	for r, x := range cells {
		if !x.present {
			continue
		}
		o := x.code ^ st.flip
		if len(st.rows) > 0 {
			st.equal = st.equal && o == st.ords[0] && x.length == st.lens[0]
		}
		st.rows, st.ords, st.lens = append(st.rows, r), append(st.ords, o), append(st.lens, x.length)
		st.presence[r/bitsPerWord] |= 1 << (r % bitsPerWord)
	}
	if len(st.ords) > 0 {
		st.lo, st.hi = slices.Min(st.ords), slices.Max(st.ords)
	}
	st.distinct = slices.Compact(slices.Sorted(slices.Values(st.ords)))
	return st
}

// width is CL-05's W(x).
func width(x uint64) int { return bits.Len64(x) }

// packedCost is CL-05's P(m, w).
func packedCost(m, w int) uint64 { return packedCostU(count(m), w) }

func wordsFor(n int) int { return (n + bitsPerWord - 1) / bitsPerWord }

// codeCoders are an integer column's codings: the identity where a row-index column allows it, frame of
// reference, and a dictionary unless the column holds row indexes or is a Bool (CL-06).
func (st *stats) codeCoders(c *Column) []coder {
	var out []coder
	if c.Elem == ElemRow {
		if row, rank := st.identity(); row || rank {
			out = append(out, coder{id: CodingIdentity, byRow: row, byRank: rank})
		}
	}
	out = append(out, coder{id: CodingFOR, width: width(st.hi - st.lo), top: st.hi - st.lo, literal: true})
	if !c.noDict && c.Elem != ElemRow && c.Elem != ElemBool && len(st.distinct) > 0 {
		d := count(len(st.distinct) - 1)
		bytes, _ := st.entryBytes()
		out = append(out, coder{id: CodingDict, width: width(d), top: d, entry: bytes, extra: count(len(st.distinct) * bytes)})
	}
	return out
}

// entryBytes is a dictionary entry's bytes, the narrowest of 1, 2, 4 or 8 that holds every value, and
// whether the entries are signed: the values are, and the smallest is negative (CL-06).
func (st *stats) entryBytes() (int, bool) {
	neg := st.flip != 0 && st.lo < signBit
	for _, b := range entrySizes {
		half := uint64(1) << (bitsPerByte*b - 1)
		if neg && st.lo >= signBit-half && st.hi < signBit+half || !neg && st.hi^st.flip < half<<1 {
			return b, neg
		}
	}
	return wordBytes, neg
}

// identity reports whether every present index is its row plus one base, and its rank plus one base (CL-06).
func (st *stats) identity() (bool, bool) {
	row, rank := len(st.rows) > 0, len(st.rows) > 0
	for i, r := range st.rows {
		row = row && st.ords[i]-count(r) == st.ords[0]-count(st.rows[0])
		rank = rank && st.ords[i]-count(i) == st.ords[0]
	}
	return row, rank
}

// floatCoders are a float column's codings: raw, at 4 bytes when the column is Float32 or every value is
// exactly a binary32, and a float dictionary at the same size (CL-06).
func (st *stats) floatCoders(kind CellKind) []coder {
	size := wordBytes
	if kind == CellFloat32 || allBinary32(st.distinct) {
		size = float32Bytes
	}
	d := count(len(st.distinct) - 1)
	return []coder{
		{id: CodingRaw, raw: size, literal: true},
		{id: CodingFloatDict, width: width(d), top: d, entry: size, extra: count(len(st.distinct) * size)},
	}
}

// stringCoders are CL-16 (a)'s codings: an offset and a length column, or a pair dictionary.
func (st *stats) stringCoders() []coder {
	pairs := st.pairs()
	maxOff := slices.Max(st.ords)
	lw := width(slices.Max(st.lens) - slices.Min(st.lens))
	d := count(len(pairs) - 1)
	dict := packedCost(len(pairs), width(maxOff)) + packedCost(len(pairs), lw)
	return []coder{
		{id: CodingLengths, width: width(maxOff), top: maxOff, second: lw, literal: true},
		{id: CodingPairs, width: width(d), top: d, extra: dict},
	}
}

// codes are the bytes of m codes of the coding.
func (cd *coder) codes(m int) uint64 {
	if cd.raw > 0 {
		return count(m * cd.raw)
	}
	return packedCost(m, cd.width) + packedCost(m, cd.second)
}

// sentinelCodes are the sentinel form's bytes, the absent cell coded top + 1; refused for raw floats, the
// identity, and a top of 2^64 − 1 (CL-06).
func (cd *coder) sentinelCodes(m int) (uint64, bool) {
	if cd.raw > 0 || cd.id == CodingIdentity || cd.top == ^uint64(0) {
		return 0, false
	}
	return packedCost(m, width(cd.top+1)) + packedCost(m, cd.second), true
}
