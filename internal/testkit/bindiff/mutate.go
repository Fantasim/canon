package bindiff

import (
	"crypto/sha256"
	"encoding/binary"
	"hash/fnv"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
)

// Mutant is one mutated file (ADR-0028 §9.6): its bytes, its seed, the operators applied in order, and whether its checksums were left stale.
type Mutant struct {
	File  []byte
	Seed  uint64
	Ops   []string
	Stale bool
}

// Seed is a mutant's seed, fnv64(caseSeed, sha256(file), k) (ADR-0028 §9.6): 64-bit FNV-1 over caseSeed's eight bytes, little-endian, the file's SHA-256, then k's eight bytes, so no iteration order reaches it.
func Seed(caseSeed uint64, file []byte, k int) uint64 {
	faults := uint64(0)
	if k >= 0 {
		faults = uint64(k)
	}
	sum := sha256.Sum256(file)
	h := fnv.New64()
	_, _ = h.Write(slices.Concat(binary.LittleEndian.AppendUint64(nil, caseSeed), sum[:], binary.LittleEndian.AppendUint64(nil, faults)))
	return h.Sum64()
}

// Mutate applies k faults to a copy of file, each operator and place drawn from Seed(caseSeed, file, k), and recomputes both checksums after every fault (Reseal), except in 1 file in 20, left stale (ADR-0028 §9.6).
func Mutate(file []byte, caseSeed uint64, k int) Mutant {
	seed := Seed(caseSeed, file, k)
	r := &rng{s: seed}
	mu := Mutant{File: slices.Clone(file), Seed: seed, Stale: r.intn(staleOneIn) == 0}
	for range k {
		op := mutators[r.intn(len(mutators))]
		out, ok := op.apply(mu.File, r)
		if !ok {
			op = mutators[0]
			out, _ = op.apply(mu.File, r)
		}
		mu.File, mu.Ops = out, append(mu.Ops, op.name)
		if !mu.Stale {
			mu.File = Reseal(mu.File)
		}
	}
	return mu
}

// Mutants are n mutants of file: mutant i has caseSeed i and 1 + i mod 3 faults (ADR-0028 §9.6: k = 1 to 3).
func Mutants(file []byte, n int) []Mutant {
	out := make([]Mutant, 0, n)
	for i := range n {
		out = append(out, Mutate(file, uint64(i), 1+i%maxFaults))
	}
	return out
}

// mutator is one operator of ADR-0028 §9.6: its name and its fault; false when the file has no place for it.
type mutator struct {
	name  string
	apply func(b []byte, r *rng) ([]byte, bool)
}

// rng is SplitMix64: a generator fixed here, so a seed gives the same mutant under every Go release.
type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s += mixGamma
	z := r.s
	z = (z ^ z>>mixShift1) * mixMul1
	z = (z ^ z>>mixShift2) * mixMul2
	return z ^ z>>mixShift3
}

// intn is a draw below n, 0 for n ≤ 0.
func (r *rng) intn(n int) int {
	if n <= 0 {
		return 0
	}
	x := r.next() % uint64(n)
	if x > math.MaxInt {
		return 0
	}
	return int(x)
}

// byte is a random byte: the low byte of a draw.
func (r *rng) byte() byte {
	var b [u64Bytes]byte
	binary.LittleEndian.PutUint64(b[:], r.next())
	return b[0]
}

// randomByte sets a byte to a random value.
func randomByte(b []byte, r *rng) ([]byte, bool) {
	if len(b) == 0 {
		return grow(b, r)
	}
	b[r.intn(len(b))] = r.byte()
	return b, true
}

// flipBit flips one bit.
func flipBit(b []byte, r *rng) ([]byte, bool) {
	if len(b) == 0 {
		return b, false
	}
	b[r.intn(len(b))] ^= 1 << r.intn(bitsPerByte)
	return b, true
}

// interestingByte sets a byte to one a reader judges at a boundary.
func interestingByte(b []byte, r *rng) ([]byte, bool) {
	if len(b) == 0 {
		return b, false
	}
	b[r.intn(len(b))] = interesting[r.intn(len(interesting))]
	return b, true
}

// headWord moves a u32 of the head by ±1, ±4 or ±8, or sets it to 0, its maximum or the file's length.
func headWord(b []byte, r *rng) ([]byte, bool) {
	end := min(len(b), headWordsEnd)
	if len(b) >= binwire.MinHeadBytes && u32(b, headSizeAt) <= len(b) {
		end = u32(b, headSizeAt)
	}
	words := (end - versionAt) / u32Bytes
	if words <= 0 {
		return b, false
	}
	at := versionAt + u32Bytes*r.intn(words)
	e := wordEdits[r.intn(len(wordEdits))]
	x := u32(b, at) + e.add
	if e.set >= 0 {
		x = e.set
	}
	if e.toLen {
		x = len(b)
	}
	put32(b, at, x)
	return b, true
}

// rowEnd moves a row's rowEnd by ±1 or ±4 (BINARY.md §5.4).
func rowEnd(b []byte, r *rng) ([]byte, bool) {
	m, err := parseModel(b)
	if err != nil || len(m.rows) == 0 {
		return b, false
	}
	_, pl := m.write()
	at := pl.rowEndAt[r.intn(len(pl.rowEndAt))]
	put32(b, at, u32(b, at)+rowEndMoves[r.intn(len(rowEndMoves))])
	return b, true
}

// spliceRow inserts, deletes or repeats a few bytes of a row, its framing fixed (rowEnds, padding, directory).
func spliceRow(b []byte, r *rng) ([]byte, bool) {
	m, err := parseModel(b)
	if err != nil || len(m.rows) == 0 {
		return b, false
	}
	i := r.intn(len(m.rows))
	row := m.rows[i]
	at, n := r.intn(len(row)+1), 1+r.intn(maxSplice)
	switch r.intn(spliceKinds) {
	case spliceInsert:
		ins := make([]byte, n)
		for j := range ins {
			ins[j] = r.byte()
		}
		row = slices.Insert(row, at, ins...)
	case spliceDelete:
		row = slices.Delete(row, at, min(at+n, len(row)))
	default:
		row = slices.Insert(row, at, row[at:min(at+n, len(row))]...)
	}
	m.rows[i] = row
	out, _ := m.write()
	return out, true
}

// truncate cuts the file to a shorter length.
func truncate(b []byte, r *rng) ([]byte, bool) {
	if len(b) == 0 {
		return b, false
	}
	return b[:r.intn(len(b))], true
}

// grow appends up to 16 bytes, zero or random.
func grow(b []byte, r *rng) ([]byte, bool) {
	n, random := 1+r.intn(maxGrow), r.intn(pair) == 0
	for range n {
		x := byte(0)
		if random {
			x = r.byte()
		}
		b = append(b, x)
	}
	return b, true
}
