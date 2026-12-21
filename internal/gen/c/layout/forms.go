package clayout

import "math"

// shared are the bitmaps a segment has emitted, each with its rank directory once emitted (CL-07, CL-08).
type shared struct {
	maps []*sharedMap
}

type sharedMap struct {
	words        []uint64
	bitmap, rank string
}

func (s *shared) find(words []uint64) *sharedMap {
	for _, m := range s.maps {
		if equalWords(m.words, words) {
			return m
		}
	}
	return nil
}

func equalWords(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// bitmapCost is CL-06's B: 0 when an equal bitmap is already emitted in the segment.
func (s *shared) bitmapCost(words []uint64) uint64 {
	if s.find(words) != nil {
		return 0
	}
	return wordBytes * count(len(words))
}

// rankCost is CL-06's R: 0 when that bitmap's directory is already emitted.
func (s *shared) rankCost(words []uint64, k int) uint64 {
	if m := s.find(words); m != nil && m.rank != "" {
		return 0
	}
	return count(rankBytes(k) * len(words))
}

// rankBytes is the narrowest of 1, 2 or 4 bytes that holds k (CL-08).
func rankBytes(k int) int {
	for _, b := range entrySizes {
		if count(k) < uint64(1)<<(bitsPerByte*b) {
			return b
		}
	}
	return entrySizes[len(entrySizes)-1]
}

// formCosts cost a column's form under one coding: its bytes, or false when the form does not apply (CL-06).
var formCosts [FormBitmapConstant + 1]func(*stats, *coder, *shared, Elem) (uint64, bool)

func init() {
	formCosts = [...]func(*stats, *coder, *shared, Elem) (uint64, bool){
		FormConstant: (*stats).costConstant, FormDense: (*stats).costDense, FormSentinel: (*stats).costSentinel,
		FormBitmapDense: (*stats).costBitmapDense, FormBitmapRank: (*stats).costBitmapRank,
		FormBitmapConstant: (*stats).costBitmapConstant,
	}
}

func (st *stats) costConstant(cd *coder, _ *shared, _ Elem) (uint64, bool) {
	return 0, cd.literal && (st.k() == 0 || st.k() == st.n && st.equal)
}

// costDense is P(n, w), a Bool's bitmap of its values (CL-06, CL-07).
func (st *stats) costDense(cd *coder, sh *shared, e Elem) (uint64, bool) {
	ok := st.k() == st.n && st.n > 0 && (cd.id != CodingIdentity || cd.byRow)
	if e == ElemBool && cd.id == CodingFOR {
		return sh.bitmapCost(st.values()), ok
	}
	return cd.codes(st.n) + cd.extra, ok
}

func (st *stats) costSentinel(cd *coder, _ *shared, _ Elem) (uint64, bool) {
	c, ok := cd.sentinelCodes(st.n)
	return c + cd.extra, ok && st.sparse()
}

func (st *stats) costBitmapDense(cd *coder, sh *shared, _ Elem) (uint64, bool) {
	ok := st.sparse() && (cd.id != CodingIdentity || cd.byRow)
	return sh.bitmapCost(st.presence) + cd.codes(st.n) + cd.extra, ok
}

func (st *stats) costBitmapRank(cd *coder, sh *shared, _ Elem) (uint64, bool) {
	ok := st.sparse() && (cd.id != CodingIdentity || cd.byRank)
	return sh.bitmapCost(st.presence) + sh.rankCost(st.presence, st.k()) + cd.codes(st.k()) + cd.extra, ok
}

func (st *stats) costBitmapConstant(cd *coder, sh *shared, _ Elem) (uint64, bool) {
	return sh.bitmapCost(st.presence), cd.literal && st.sparse() && st.equal
}

// sparse reports a column with present and absent cells, which the sentinel and bitmap forms need.
func (st *stats) sparse() bool { return st.k() > 0 && st.k() < st.n }

// values is a Bool column's bitmap of its codes from lo, its dense form (CL-06).
func (st *stats) values() []uint64 {
	out := make([]uint64, len(st.presence))
	for i, r := range st.rows {
		out[r/bitsPerWord] |= (st.ords[i] - st.lo) << (r % bitsPerWord)
	}
	return out
}

// choose is the fewest bytes over every (form, coding) pair, ties in CL-06's form order, then the codings'
// order; a forced pair is taken wherever it applies.
func (st *stats) choose(cds []coder, sh *shared, e Elem, force *choice) (choice, *coder, uint64) {
	var best choice
	var bestCoder *coder
	cost := uint64(math.MaxUint64)
	for f := FormConstant; f <= FormBitmapConstant; f++ {
		for i := range cds {
			c, ok := formCosts[f](st, &cds[i], sh, e)
			if !ok {
				continue
			}
			if force != nil && *force == (choice{f, cds[i].id}) {
				return *force, &cds[i], c
			}
			if c < cost {
				best, bestCoder, cost = choice{f, cds[i].id}, &cds[i], c
			}
		}
	}
	return best, bestCoder, cost
}

// allBinary32 reports Float bits every one exactly a binary32, so that a 4-byte array holds them (CL-06).
func allBinary32(codes []uint64) bool {
	for _, b := range codes {
		f := math.Float64frombits(b)
		if math.IsNaN(f) || math.Float64bits(float64(float32(f))) != b {
			return false
		}
	}
	return true
}

// binary32 is the binary32 bits of Float bits that are exactly one.
func binary32(b uint64) uint64 {
	return uint64(math.Float32bits(float32(math.Float64frombits(b))))
}
