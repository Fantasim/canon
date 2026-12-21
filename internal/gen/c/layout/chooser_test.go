package clayout_test

import (
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// bfCand is one (form, coding) the brute force allows, with its bytes.
type bfCand struct {
	form   clayout.Form
	coding clayout.Coding
	cost   uint64
}

// bfCoding is a coding as the brute force costs it: bytes of m codes, of the sentinel form's n codes (ok
// false when refused), its dictionary bytes, whether the constant forms take it, identity by row and rank.
type bfCoding struct {
	id                 clayout.Coding
	codes              func(m int) uint64
	sentinel           func(m int) (uint64, bool)
	extra              uint64
	literal, row, rank bool
	identity           bool
}

func bfP(m int, w int) uint64 {
	switch {
	case w == 0 || m == 0:
		return 0
	case w <= 25:
		return uint64((m*w+7)/8 + 3)
	case w <= 57:
		return uint64((m*w+7)/8 + 7)
	}
	return uint64(8 * m)
}

func bfW(x uint64) int { return bits.Len64(x) }

// bruteForce is every (form, coding) CL-06 allows the column, costed from its cells alone, in tie order.
func bruteForce(cc clayout.ColumnCase, offs, lens []uint64) []bfCand {
	n := len(cc.Present)
	var rows []int
	var ords []uint64
	for r, p := range cc.Present {
		if p {
			rows = append(rows, r)
			o := offs[r]
			if cc.Signed {
				o ^= 1 << 63
			}
			ords = append(ords, o)
		}
	}
	k := len(rows)
	presence := make([]uint64, (n+63)/64)
	for _, r := range rows {
		presence[r/64] |= 1 << (r % 64)
	}
	shared := slices.ContainsFunc(cc.Before, func(b []uint64) bool { return slices.Equal(b, presence) })
	B := uint64(8 * len(presence))
	if shared {
		B = 0
	}
	R := uint64(len(presence) * rankWidth(k))
	if shared && cc.Ranked {
		R = 0
	}
	col := bfColumn{cc: cc, n: n, k: k, B: B, R: R, ords: ords, rows: rows}
	col.equal = len(slices.Compact(slices.Clone(pairsOf(ords, lens, rows)))) <= 1
	var out []bfCand
	for f := clayout.FormConstant; f <= clayout.FormBitmapConstant; f++ {
		for _, cd := range bfCodings(cc, rows, ords, lens) {
			if c, ok := col.cost(f, cd); ok {
				out = append(out, bfCand{f, cd.id, c})
			}
		}
	}
	return out
}

// bfColumn is a column as the brute force costs it: n rows, k present, every present cell equal, its
// bitmap's B and R, its present codes in order and their rows.
type bfColumn struct {
	cc    clayout.ColumnCase
	n, k  int
	equal bool
	B, R  uint64
	ords  []uint64
	rows  []int
}

func rankWidth(k int) int {
	switch {
	case k < 1<<8:
		return 1
	case k < 1<<16:
		return 2
	}
	return 4
}

func pairsOf(ords, lens []uint64, rows []int) [][2]uint64 {
	out := make([][2]uint64, len(ords))
	for i := range ords {
		out[i] = [2]uint64{ords[i], lens[rows[i]]}
	}
	return out
}

func (c bfColumn) cost(f clayout.Form, cd bfCoding) (uint64, bool) {
	n, k, B := c.n, c.k, c.B
	sparse := k > 0 && k < n
	switch f {
	case clayout.FormConstant:
		return 0, cd.literal && (k == 0 || k == n && c.equal)
	case clayout.FormDense:
		ok := k == n && n > 0 && (!cd.identity || cd.row)
		if ok && c.cc.Elem == clayout.ElemBool && cd.id == clayout.CodingFOR {
			return c.boolBitmap(), ok
		}
		return cd.codes(n) + cd.extra, ok
	case clayout.FormSentinel:
		s, ok := cd.sentinel(n)
		return s + cd.extra, ok && sparse
	case clayout.FormBitmapDense:
		return B + cd.codes(n) + cd.extra, sparse && (!cd.identity || cd.row)
	case clayout.FormBitmapRank:
		return B + c.R + cd.codes(k) + cd.extra, sparse && (!cd.identity || cd.rank)
	case clayout.FormBitmapConstant:
		return B, cd.literal && sparse && c.equal
	}
	return 0, false
}

// boolBitmap is a Bool's dense form: a bitmap of its codes from the smallest, 0 bytes when emitted before.
func (c bfColumn) boolBitmap() uint64 {
	vals := make([]uint64, (c.n+63)/64)
	lo := slices.Min(c.ords)
	for i, r := range c.rows {
		vals[r/64] |= (c.ords[i] - lo) << (r % 64)
	}
	if slices.ContainsFunc(c.cc.Before, func(b []uint64) bool { return slices.Equal(b, vals) }) {
		return 0
	}
	return uint64(8 * len(vals))
}

// bfCodings are the codings of the column's kind, as CL-06 and CL-16 cost them.
func bfCodings(cc clayout.ColumnCase, rows []int, ords, lens []uint64) []bfCoding {
	if len(rows) == 0 {
		return []bfCoding{{id: literalOf(cc.Kind), literal: true, codes: func(int) uint64 { return 0 },
			sentinel: func(int) (uint64, bool) { return 0, false }}}
	}
	lo, hi := slices.Min(ords), slices.Max(ords)
	distinct := slices.Compact(slices.Sorted(slices.Values(ords)))
	d := uint64(len(distinct))
	packed := func(w int, top uint64, second int, id clayout.Coding, extra uint64) bfCoding {
		return bfCoding{id: id, extra: extra, codes: func(m int) uint64 { return bfP(m, w) + bfP(m, second) },
			sentinel: func(m int) (uint64, bool) { return bfP(m, bfW(top+1)) + bfP(m, second), top != math.MaxUint64 }}
	}
	switch cc.Kind {
	case clayout.CellFloat32, clayout.CellFloat64:
		size := 8
		if cc.Kind == clayout.CellFloat32 || allExact32(distinct) {
			size = 4
		}
		raw := bfCoding{id: clayout.CodingRaw, literal: true, codes: func(m int) uint64 { return uint64(m * size) },
			sentinel: func(int) (uint64, bool) { return 0, false }}
		return []bfCoding{raw, packed(bfW(d-1), d-1, 0, clayout.CodingFloatDict, d*uint64(size))}
	case clayout.CellString:
		var plens []uint64
		for _, r := range rows {
			plens = append(plens, lens[r])
		}
		lw := bfW(slices.Max(plens) - slices.Min(plens))
		pairs := slices.Compact(slices.SortedFunc(slices.Values(pairsOf(ords, lens, rows)), cmpPair))
		pd := uint64(len(pairs))
		cols := packed(bfW(hi), hi, lw, clayout.CodingLengths, 0)
		cols.literal = true
		return []bfCoding{cols, packed(bfW(pd-1), pd-1, 0, clayout.CodingPairs, bfP(len(pairs), bfW(hi))+bfP(len(pairs), lw))}
	}
	var out []bfCoding
	if cc.Elem == clayout.ElemRow {
		row, rank := bfIdentity(rows, ords)
		if row || rank {
			out = append(out, bfCoding{id: clayout.CodingIdentity, identity: true, row: row, rank: rank,
				codes: func(int) uint64 { return 0 }, sentinel: func(int) (uint64, bool) { return 0, false }})
		}
	}
	forC := packed(bfW(hi-lo), hi-lo, 0, clayout.CodingFOR, 0)
	forC.literal = true
	out = append(out, forC)
	if !cc.NoDict && cc.Elem != clayout.ElemRow && cc.Elem != clayout.ElemBool {
		out = append(out, packed(bfW(d-1), d-1, 0, clayout.CodingDict, d*uint64(dictEntry(cc.Signed, lo, hi))))
	}
	return out
}

func cmpPair(a, b [2]uint64) int {
	if a[0] != b[0] {
		return cmpU(a[0], b[0])
	}
	return cmpU(a[1], b[1])
}

func cmpU(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func literalOf(k clayout.CellKind) clayout.Coding {
	switch k {
	case clayout.CellFloat32, clayout.CellFloat64:
		return clayout.CodingRaw
	case clayout.CellString:
		return clayout.CodingLengths
	}
	return clayout.CodingFOR
}

// dictEntry is a dictionary entry's bytes: signed when the values are and one is negative (CL-06).
func dictEntry(signed bool, lo, hi uint64) int {
	l, h := int64(lo^1<<63), int64(hi^1<<63)
	if signed && l >= 0 {
		hi = uint64(h)
	}
	for _, b := range []int{1, 2, 4} {
		fits := hi < 1<<(8*b)
		if signed && l < 0 {
			fits = l >= -(1<<(8*b-1)) && h < 1<<(8*b-1)
		}
		if fits {
			return b
		}
	}
	return 8
}

func allExact32(bitsList []uint64) bool {
	for _, b := range bitsList {
		f := math.Float64frombits(b)
		if math.IsNaN(f) || math.Float64bits(float64(float32(f))) != b {
			return false
		}
	}
	return true
}

func bfIdentity(rows []int, ords []uint64) (bool, bool) {
	row, rank := true, true
	for i, r := range rows {
		row = row && ords[i]-uint64(r) == ords[0]-uint64(rows[0])
		rank = rank && ords[i]-uint64(i) == ords[0]
	}
	return row, rank
}

// bfBest is the brute force's choice: the fewest bytes, ties to the first in form then coding order.
func bfBest(cands []bfCand) bfCand {
	best := cands[0]
	for _, c := range cands[1:] {
		if c.cost < best.cost {
			best = c
		}
	}
	return best
}

func columnBytes(c *clayout.Column) uint64 {
	total := 0
	for _, a := range c.Arrays {
		total += a.Size()
	}
	return uint64(total)
}

// checkChoice chooses cc's column and checks it against the brute force: the same (form, coding), its
// arrays holding exactly the brute force's bytes, a step-table entry, and every cell read back.
func checkChoice(t *testing.T, cc clayout.ColumnCase) {
	t.Helper()
	c, pool := clayout.Choose(cc)
	offs, lens := make([]uint64, len(cc.Present)), make([]uint64, len(cc.Present))
	for i := range cc.Present {
		switch {
		case cc.Kind == clayout.CellString:
			offs[i], lens[i] = clayout.PoolOffset(pool, cc.Strs[i]), uint64(len(cc.Strs[i]))
		default:
			offs[i] = cc.Codes[i]
		}
	}
	want := bfBest(bruteForce(cc, offs, lens))
	label := fmt.Sprintf("%+v", cc)
	if c.Form != want.form || c.Coding != want.coding || columnBytes(c) != want.cost {
		t.Fatalf("%s: chose %v/%v in %d B, brute force %v/%v in %d B", label, c.Form, c.Coding, columnBytes(c), want.form, want.coding, want.cost)
	}
	if _, ok := clayout.Steps(c.Form, c.Coding, c.Elem); !ok {
		t.Fatalf("%s: %v/%v/%d is in no step table entry", label, c.Form, c.Coding, c.Elem)
	}
	if want := dictLength(c); c.Dict != want {
		t.Fatalf("%s: dictionary length %d, its arrays hold %d", label, c.Dict, want)
	}
	for r, p := range cc.Present {
		gp, code, n := cellAt(c, r)
		if gp != p || p && (code != offs[r] || n != lens[r]) {
			t.Fatalf("%s: row %d read %v %d+%d, want %v %d+%d", label, r, gp, code, n, p, offs[r], lens[r])
		}
	}
}

// dictLength is the entries of a column's dictionary arrays, 0 for a coding with none (CL-22).
func dictLength(c *clayout.Column) int {
	if c.Coding != clayout.CodingDict && c.Coding != clayout.CodingFloatDict && c.Coding != clayout.CodingPairs {
		return 0
	}
	return c.Arrays[0].Count
}

// smallKind is a kind of column and the cell values the exhaustive search draws from.
type smallKind struct {
	name   string
	kind   clayout.CellKind
	elem   clayout.Elem
	signed bool
	codes  []uint64
}

var smallValues = []smallKind{
	{"int", clayout.CellCode, clayout.ElemCode, false, []uint64{0, 1, 5, 1 << 60}},
	{"signed", clayout.CellCode, clayout.ElemCode, true, []uint64{0, 7, uint64(1<<64 - 3), uint64(1<<64 - 1<<62)}},
	{"bool", clayout.CellCode, clayout.ElemBool, false, []uint64{0, 1}},
	{"row", clayout.CellCode, clayout.ElemRow, false, []uint64{0, 1, 2, 3}},
	{"float", clayout.CellFloat64, clayout.ElemFloat, false, []uint64{math.Float64bits(1.5), math.Float64bits(-2), math.Float64bits(1e300)}},
	{"float32", clayout.CellFloat32, clayout.ElemFloat, false, []uint64{uint64(math.Float32bits(1.5)), uint64(math.Float32bits(-0.25))}},
	{"string", clayout.CellString, clayout.ElemString, false, []uint64{0, 1, 2, 3}},
}

var smallStrings = []string{"", "ab", "b", "xab"}

// CODEGEN.md §8a.2 CL-05-CL-08, CL-16 (CT-12): the fewest bytes over every (form, coding), ties in order, by brute force.
func TestChooserMinimal(t *testing.T) {
	cases := 0
	for _, kv := range smallValues {
		for n := 1; n <= 4; n++ {
			cases += exhaustive(t, kv, n)
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		checkChoice(t, randomCase(rng))
		cases++
	}
	t.Logf("%d columns", cases)
}

// exhaustive checks every column of n cells over a kind's values, alone, after an equal bitmap, and after it
// with its rank directory; it returns how many it checked.
func exhaustive(t *testing.T, kv smallKind, n int) int {
	t.Helper()
	total := 1
	for range n {
		total *= len(kv.codes) + 1
	}
	for m := range total {
		for _, before := range beforeVariants(smallCase(kv, n, m)) {
			checkChoice(t, before)
		}
	}
	return total * 3
}

// smallCase is the m-th column of n cells over a kind's codes, digit 0 an absent cell.
func smallCase(kv smallKind, n, m int) clayout.ColumnCase {
	cc := clayout.ColumnCase{Kind: kv.kind, Elem: kv.elem, Signed: kv.signed}
	for range n {
		d := m % (len(kv.codes) + 1)
		m /= len(kv.codes) + 1
		cc.Present = append(cc.Present, d > 0)
		code := uint64(0)
		if d > 0 {
			code = kv.codes[d-1]
		}
		cc.Codes = append(cc.Codes, code)
		if kv.kind == clayout.CellString {
			cc.Strs = append(cc.Strs, smallStrings[code])
		}
	}
	return cc
}

// beforeVariants are cc alone, after an equal presence bitmap, and after it with its rank directory.
func beforeVariants(cc clayout.ColumnCase) []clayout.ColumnCase {
	presence := make([]uint64, (len(cc.Present)+63)/64)
	for r, p := range cc.Present {
		if p {
			presence[r/64] |= 1 << (r % 64)
		}
	}
	shared, ranked := cc, cc
	shared.Before = [][]uint64{presence}
	ranked.Before, ranked.Ranked = [][]uint64{presence}, true
	return []clayout.ColumnCase{cc, shared, ranked}
}

// randomCase is a column of up to 300 cells of a random kind, its codes in a random span, some absent.
func randomCase(rng *rand.Rand) clayout.ColumnCase {
	kv := smallValues[rng.IntN(len(smallValues))]
	n, absent := rng.IntN(300)+1, rng.IntN(4)
	spread := []uint64{1, 3, 200, 70000, 1 << 40, math.MaxUint64}[rng.IntN(6)]
	cc := clayout.ColumnCase{Kind: kv.kind, Elem: kv.elem, Signed: kv.signed, NoDict: rng.IntN(5) == 0}
	span := codeSpan{base: rng.Uint64(), spread: spread}
	for r := range n {
		p := absent == 0 || rng.IntN(absent+1) != 0
		code := randomCode(rng, kv, span, r)
		cc.Present, cc.Codes = append(cc.Present, p), append(cc.Codes, code)
		if kv.kind == clayout.CellString {
			cc.Strs = append(cc.Strs, fmt.Sprintf("s%d", code%uint64(min(spread, 50))))
		}
	}
	return cc
}

// codeSpan is where a random column's codes lie: from base, spread wide.
type codeSpan struct {
	base, spread uint64
}

func randomCode(rng *rand.Rand, kv smallKind, span codeSpan, r int) uint64 {
	kind, elem, base, spread := kv.kind, kv.elem, span.base, span.spread
	switch {
	case elem == clayout.ElemBool:
		return rng.Uint64N(2)
	case elem == clayout.ElemRow && rng.IntN(2) == 0:
		return uint64(r) + base%5
	case kind == clayout.CellFloat32:
		return uint64(math.Float32bits(float32(rng.IntN(int(min(spread, 1000)))) / 4))
	case kind == clayout.CellFloat64 && spread < 1<<40:
		return math.Float64bits(float64(rng.Uint64N(spread)) / 8)
	case kind == clayout.CellFloat64:
		return math.Float64bits(rng.NormFloat64())
	}
	if spread == math.MaxUint64 {
		return rng.Uint64()
	}
	return base + rng.Uint64N(spread)
}
