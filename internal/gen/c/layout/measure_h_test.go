package clayout_test

import (
	"fmt"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// formH is ADR-0030 §2's form H over P2's export: 9,469,625 B for 467 values.
const formH = 9469625

// hBreakdown is this layout against form H by component: the values' columns, keys and their strings' pool;
// the length columns, H's NULs and 8-byte tails, the pair dictionary's and identity's savings, the masks.
type hBreakdown struct {
	columns, keys, lengths, pairs, identity, tails, masks int
	strs                                                  []string
}

func (h *hBreakdown) add(lay *clayout.Package) {
	r := &reader{pool: lay.Pool}
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			h.segment(r, s)
		}
	}
	for _, b := range lay.IDs {
		if slices.ContainsFunc(lay.Values, func(v *clayout.Value) bool { return v.IDs == b }) {
			h.keys += arraysSize(b.Keys.Arrays)
			h.column(r, b.Keys, columnRows(b.Keys), nil)
		}
	}
}

// segment adds a segment's columns in order, each costed after the bitmaps the segment emitted before it.
func (h *hBreakdown) segment(r *reader, s *clayout.Segment) {
	var before [][]uint64
	for _, c := range s.Columns {
		h.columns += arraysSize(c.Arrays)
		h.column(r, c, s.Rows, before)
		for _, a := range c.Arrays {
			if a.Kind == clayout.ArrayBitmap && a.Shares == "" {
				before = append(before, a.Words)
			}
		}
	}
}

// column adds one column's strings, its length and form savings, and its tails.
func (h *hBreakdown) column(r *reader, c *clayout.Column, rows int, before [][]uint64) {
	for _, a := range c.Arrays {
		if a.Bytes != nil {
			h.tails += 8 - (len(a.Bytes) - (a.Count*a.Width+7)/8)
		}
	}
	if c.Role == clayout.RoleMask {
		h.masks++
	}
	if c.Kind != clayout.CellString && c.Coding != clayout.CodingIdentity {
		return
	}
	cc := clayout.ColumnCase{Kind: c.Kind, Elem: c.Elem, Signed: c.Signed(), Present: make([]bool, rows), Codes: make([]uint64, rows), Before: before}
	lens := make([]uint64, rows)
	for i := range rows {
		cc.Present[i], cc.Codes[i], lens[i] = cellAt(c, i)
		if s, ok, _ := r.str(c, i); ok && c.Kind == clayout.CellString {
			h.strs = append(h.strs, s)
		}
	}
	switch {
	case c.Kind == clayout.CellString:
		offsets, _ := clayout.Choose(clayout.ColumnCase{Kind: clayout.CellCode, Elem: clayout.ElemCode, Present: cc.Present, Codes: cc.Codes, Before: before})
		withLengths := int(columnBytes(c))
		if c.Coding == clayout.CodingPairs {
			withLengths = int(bestOf(bruteForce(cc, cc.Codes, lens), clayout.CodingLengths))
			h.pairs += withLengths - int(columnBytes(c))
		}
		h.lengths += withLengths - int(columnBytes(offsets))
	case c.Coding == clayout.CodingIdentity:
		h.identity += int(bestOf(bruteForce(cc, cc.Codes, lens), clayout.CodingFOR)) - int(columnBytes(c))
	}
}

// bestOf is the fewest bytes of the candidates of one coding.
func bestOf(cands []bfCand, coding clayout.Coding) uint64 {
	best := ^uint64(0)
	for _, c := range cands {
		if c.coding == coding {
			best = min(best, c.cost)
		}
	}
	return best
}

// keptStrings are the unique non-empty strings no other one ends: each took a NUL in H's pool.
func keptStrings(strs []string) int {
	rev := make([]string, 0, len(strs))
	for _, s := range strs {
		if s != "" {
			b := []byte(s)
			slices.Reverse(b)
			rev = append(rev, string(b))
		}
	}
	rev = slices.Compact(slices.Sorted(slices.Values(rev)))
	kept := 0
	for i, s := range rev {
		if i+1 == len(rev) || !strings.HasPrefix(rev[i+1], s) {
			kept++
		}
	}
	return kept
}

func (h *hBreakdown) write(b *strings.Builder) {
	pool := clayout.PoolBytes(h.strs)
	total := h.columns + h.keys + pool
	nuls := keptStrings(h.strs)
	fmt.Fprintf(b, "against form H %d: columns %d + keys %d + their pool %d = %d, %+d\n", formH, h.columns, h.keys, pool, total, total-formH)
	fmt.Fprintf(b, "  length columns (CL-16 (a)) over offset-only columns: %+d\n", h.lengths)
	fmt.Fprintf(b, "  NUL terminators H's pool held, one per kept string: %+d\n", -nuls)
	fmt.Fprintf(b, "  tails, 8 bytes in H on every packed array: %+d\n", -h.tails)
	fmt.Fprintf(b, "  pair dictionary (CL-16) over the best length columns: %+d\n", -h.pairs)
	fmt.Fprintf(b, "  identity coding (CL-06, M1) over frame of reference: %+d\n", -h.identity)
	fmt.Fprintf(b, "  (bitmaps costed after the equal ones their segment emitted before them; rank directories at full R; %d masks)\n", h.masks)
	rest := total - formH - h.lengths + nuls + h.tails + h.pairs + h.identity
	fmt.Fprintf(b, "  unexplained (data difference 465 vs 467 values and other forms, not measured): %+d\n", rest)
}
