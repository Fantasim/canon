package clayout

import (
	"cmp"
	"math/bits"
	"slices"
)

// stream is one array of codes a coding writes: the value of each present cell (by its index among the
// present cells), its base, its width (a typed element's bits when raw), and the sentinel's value.
type stream struct {
	kind     ArrayKind
	what     string
	base     uint64
	width    int
	raw      bool
	val      func(i int) uint64
	sentinel uint64
}

// streamers write a coding's code arrays over st's present cells in a form, and the dictionary arrays it
// emits before them (CL-06's order; DECISIONS 26).
var streamers [codingCount]func(*stats, *coder, CellKind, Form) ([]stream, []*Array)

func init() {
	streamers = [codingCount]func(*stats, *coder, CellKind, Form) ([]stream, []*Array){
		CodingIdentity: (*stats).identityStreams, CodingFOR: (*stats).forStreams, CodingDict: (*stats).dictStreams,
		CodingFloatDict: (*stats).dictStreams, CodingRaw: (*stats).rawStreams, CodingLengths: (*stats).lengthStreams,
		CodingPairs: (*stats).pairStreams,
	}
}

func (st *stats) streams(cd *coder, kind CellKind, form Form) ([]stream, []*Array) {
	return streamers[cd.id](st, cd, kind, form)
}

// identityStreams are the identity's base alone: the rank's in the bitmap + rank form, else the row's.
func (st *stats) identityStreams(_ *coder, _ CellKind, form Form) ([]stream, []*Array) {
	base := st.ords[0] - count(st.rows[0])
	if form == FormBitmapRank {
		base = st.ords[0]
	}
	return []stream{{kind: ArrayCodes, what: nameCodes, base: base, val: zero}}, nil
}

func zero(int) uint64 { return 0 }

func (st *stats) forStreams(cd *coder, _ CellKind, _ Form) ([]stream, []*Array) {
	s := stream{kind: ArrayCodes, what: nameCodes, base: st.lo ^ st.flip, width: cd.width, sentinel: cd.top + 1}
	s.val = func(i int) uint64 { return st.ords[i] - st.lo }
	return []stream{s}, nil
}

func (st *stats) dictStreams(cd *coder, kind CellKind, _ Form) ([]stream, []*Array) {
	return []stream{st.indexStream(cd, st.distinct)}, []*Array{st.dictionary(cd, kind)}
}

func (st *stats) rawStreams(cd *coder, kind CellKind, _ Form) ([]stream, []*Array) {
	return []stream{st.rawStream(cd, kind)}, nil
}

// indexStream codes each present cell by its position among sorted keys.
func (st *stats) indexStream(cd *coder, keys []uint64) stream {
	return stream{kind: ArrayCodes, what: nameCodes, width: cd.width, sentinel: cd.top + 1, val: func(i int) uint64 {
		at, _ := slices.BinarySearch(keys, st.ords[i])
		return count(at)
	}}
}

// rawStream is a typed float array, binary32 at 4 bytes a cell for a Float column.
func (st *stats) rawStream(cd *coder, kind CellKind) stream {
	s := stream{kind: ArrayFloat64, what: nameFloats, width: float64Bits, raw: true, val: func(i int) uint64 { return st.ords[i] }}
	if cd.raw == float32Bytes {
		s.kind, s.width = ArrayFloat32, float32Bits
		if kind == CellFloat64 {
			s.val = func(i int) uint64 { return binary32(st.ords[i]) }
		}
	}
	return s
}

// dictionary is a dictionary's typed array: integers at their narrowest, or floats at the raw size (CL-06).
func (st *stats) dictionary(cd *coder, kind CellKind) *Array {
	a := &Array{Kind: ArrayDict, Width: cd.entry * bitsPerByte, Count: len(st.distinct), Words: make([]uint64, len(st.distinct))}
	if cd.id == CodingFloatDict {
		a.Kind = ArrayFloat64
		if cd.entry == float32Bytes {
			a.Kind = ArrayFloat32
		}
		for i, o := range st.distinct {
			a.Words[i] = o
			if a.Kind == ArrayFloat32 && kind == CellFloat64 {
				a.Words[i] = binary32(o)
			}
		}
		return a
	}
	_, a.Signed = st.entryBytes()
	for i, o := range st.distinct {
		a.Words[i] = truncate(o^st.flip, a.Width)
	}
	return a
}

// truncate is x's low w bits: a typed element of w bits.
func truncate(x uint64, w int) uint64 {
	if w >= bitsPerWord {
		return x
	}
	return x & (uint64(1)<<w - 1)
}

// lengthStreams are CL-16 (a)'s offset column from 0 and length column from the smallest length.
func (st *stats) lengthStreams(cd *coder, _ CellKind, _ Form) ([]stream, []*Array) {
	minLen := slices.Min(st.lens)
	return []stream{
		{kind: ArrayCodes, what: nameCodes, width: cd.width, sentinel: cd.top + 1, val: func(i int) uint64 { return st.ords[i] }},
		{kind: ArrayLengths, what: nameLength, base: minLen, width: cd.second, val: func(i int) uint64 { return st.lens[i] - minLen }},
	}, nil
}

// pairStreams are CL-16 (a)'s pair dictionary, its offsets and lengths, and the code column indexing it.
func (st *stats) pairStreams(cd *coder, _ CellKind, _ Form) ([]stream, []*Array) {
	pairs := st.pairs()
	minLen := slices.Min(st.lens)
	offs, lens := make([]uint64, len(pairs)), make([]uint64, len(pairs))
	for i, p := range pairs {
		offs[i], lens[i] = p.off, p.n-minLen
	}
	off := packArray(offs, width(slices.Max(offs)))
	off.Kind = ArrayPairOffsets
	ln := packArray(lens, width(slices.Max(lens)))
	ln.Kind, ln.Base = ArrayPairLengths, minLen
	s := stream{kind: ArrayCodes, what: nameCodes, width: cd.width, sentinel: cd.top + 1, val: func(i int) uint64 {
		at, _ := slices.BinarySearchFunc(pairs, strPair{st.ords[i], st.lens[i]}, comparePairs)
		return count(at)
	}}
	return []stream{s}, []*Array{off, ln}
}

// strPair is a string cell's offset and length.
type strPair struct {
	off, n uint64
}

// pairs are the distinct (offset, length) pairs, sorted by offset then length (CL-16).
func (st *stats) pairs() []strPair {
	out := make([]strPair, len(st.ords))
	for i := range st.ords {
		out[i] = strPair{st.ords[i], st.lens[i]}
	}
	slices.SortFunc(out, comparePairs)
	return slices.Compact(out)
}

func comparePairs(a, b strPair) int {
	if c := cmp.Compare(a.off, b.off); c != 0 {
		return c
	}
	return cmp.Compare(a.n, b.n)
}

// materialize writes a stream in a form: every row (absent ones 0, or the sentinel in the sentinel form), the
// present rows only, or a literal (CL-06).
func (st *stats) materialize(s stream, form Form, first bool) *Array {
	sentinel := form == FormSentinel && first
	if form == FormConstant || form == FormBitmapConstant || s.width == 0 && !s.raw && !sentinel {
		return &Array{Kind: s.kind, Base: s.base + s.val(0), Count: st.n}
	}
	vals := make([]uint64, 0, st.n)
	if form == FormBitmapRank {
		for i := range st.rows {
			vals = append(vals, s.val(i))
		}
	} else {
		vals = st.everyRow(s, sentinel)
	}
	if s.raw {
		return &Array{Kind: s.kind, Width: s.width, Count: len(vals), Words: vals}
	}
	w := s.width
	if sentinel {
		w = width(s.sentinel)
	}
	a := packArray(vals, w)
	a.Kind, a.Base = s.kind, s.base
	if sentinel {
		a.Sentinel = s.sentinel
	}
	return a
}

// everyRow is a stream's value at every row: absent rows 0, or the sentinel.
func (st *stats) everyRow(s stream, sentinel bool) []uint64 {
	vals := make([]uint64, st.n)
	if sentinel {
		for r := range vals {
			vals[r] = s.sentinel
		}
	}
	for i, r := range st.rows {
		vals[r] = s.val(i)
	}
	return vals
}

// packArray packs codes of width w, least significant bit first, with the tail its window reads; past 57
// bits, typed 64-bit words (CL-05, CL-11).
func packArray(codes []uint64, w int) *Array {
	a := &Array{Kind: ArrayCodes, Width: w, Count: len(codes)}
	switch {
	case w == 0:
	case w > window64Width:
		a.Words = slices.Clone(codes)
	default:
		a.Bytes = pack(codes, w)
	}
	return a
}

// pack writes codes of width w from bit 0, code i at bit i·w, bit b of the stream bit b mod 8 of byte b/8.
func pack(codes []uint64, w int) []byte {
	tail := window32Tail
	if w > window32Width {
		tail = window64Tail
	}
	out := make([]byte, (len(codes)*w+bitsPerByte-1)/bitsPerByte+tail)
	for i, c := range codes {
		for b := range w {
			if c>>b&1 == 1 {
				at := i*w + b
				out[at/bitsPerByte] |= 1 << (at % bitsPerByte)
			}
		}
	}
	return out
}

// rankWords are CL-08's directory of a bitmap of k set bits: the set bits before each word.
func rankWords(bm []uint64, k int) *Array {
	a := &Array{Kind: ArrayRank, Width: rankBytes(k) * bitsPerByte, Count: len(bm), Words: make([]uint64, len(bm))}
	total := uint64(0)
	for j, w := range bm {
		a.Words[j] = total
		total += count(bits.OnesCount64(w))
	}
	return a
}
