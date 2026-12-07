package bindiff_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"hash/crc32"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// fnv1 is 64-bit FNV-1 written out (offset basis, then multiply and xor per byte), independent of hash/fnv.
func fnv1(b []byte) uint64 {
	h := uint64(0xcbf29ce484222325)
	for _, x := range b {
		h *= 0x100000001b3
		h ^= uint64(x)
	}
	return h
}

// ADR-0028 §9.6: seed = fnv64(caseSeed, sha256(file), k), FNV-1 over the eight bytes of caseSeed, the SHA-256 and the eight bytes of k, little-endian: equal to the formula computed by hand, and changed by any of the three.
func TestSeed(t *testing.T) {
	file := sampleNamed(t, "vec.scalars").file
	sum := sha256.Sum256(file)
	in := slices.Concat(binary.LittleEndian.AppendUint64(nil, 7), sum[:], binary.LittleEndian.AppendUint64(nil, 2))
	if got, want := bindiff.Seed(7, file, 2), fnv1(in); got != want {
		t.Errorf("Seed = %#x, want %#x", got, want)
	}
	other := slices.Clone(file)
	other[len(other)-1] ^= 1
	seeds := []uint64{bindiff.Seed(7, file, 2), bindiff.Seed(8, file, 2), bindiff.Seed(7, other, 2), bindiff.Seed(7, file, 3)}
	for i := range seeds {
		for j := range i {
			if seeds[i] == seeds[j] {
				t.Errorf("seeds %d and %d are equal", i, j)
			}
		}
	}
}

// ADR-0028 §9.6: a mutant is a function of its seed: the same file, caseSeed and k give the same bytes and operators, and never change the file given.
func TestMutateDeterministic(t *testing.T) {
	for _, s := range samples(t) {
		before := slices.Clone(s.file)
		for i := range uint64(16) {
			a, b := bindiff.Mutate(s.file, i, 3), bindiff.Mutate(s.file, i, 3)
			if !bytes.Equal(a.File, b.File) || !slices.Equal(a.Ops, b.Ops) || a.Stale != b.Stale || a.Seed != b.Seed {
				t.Fatalf("%s caseSeed %d: two mutants differ", s.name, i)
			}
		}
		if !bytes.Equal(before, s.file) {
			t.Fatalf("%s: Mutate changed the file given", s.name)
		}
	}
}

// ADR-0028 §9.6: k = 1 to 3 faults: mutant i of Mutants has 1 + i mod 3 operators and caseSeed i.
func TestMutantsFaults(t *testing.T) {
	file := sampleNamed(t, "coded.badges").file
	for i, m := range bindiff.Mutants(file, 9) {
		if len(m.Ops) != 1+i%3 || m.Seed != bindiff.Seed(uint64(i), file, 1+i%3) {
			t.Errorf("mutant %d: %d operators, seed %#x", i, len(m.Ops), m.Seed)
		}
	}
}

// crcsHold reports a file whose head checksum and every chunk checksum the directory names are right (BINARY.md §5.4, §5.8), or false when its framing cannot be read.
func crcsHold(b []byte) (bool, bool) {
	if len(b) < 32 {
		return false, false
	}
	le := binary.LittleEndian
	h, l, r, kind := int(le.Uint32(b[16:])), int(le.Uint16(b[24:])), int(le.Uint32(b[20:])), b[12]
	if h < 32 || h > len(b) || h%8 != 0 {
		return false, false
	}
	table := crc32.MakeTable(crc32.Castagnoli)
	ok := crc32.Checksum(b[:h-8], table) == le.Uint32(b[h-8:])
	chunks := (r + 255) / 256
	if kind == 0 {
		chunks = 1
	}
	dir, start := (26+l+7)&^7, h
	for c := range chunks {
		at := dir + 8*c
		if at+8 > h-8 {
			return ok, false
		}
		end := int(le.Uint32(b[at:]))
		if end < start || end > len(b) {
			return ok, false
		}
		ok = ok && crc32.Checksum(b[start:end], table) == le.Uint32(b[at+4:])
		start = end
	}
	return ok, true
}

// ADR-0028 §9.6: "recompute both CRCs after every mutation except the stale 1 in 20": every mutant not left stale whose framing reads has right checksums; 1 in 20 is left stale (between 3% and 7% of the corpus), and some of those have a checksum Reseal would change.
func TestResealAfterEveryFault(t *testing.T) {
	var all, stale, wrong int
	for _, s := range samples(t) {
		for _, m := range bindiff.Mutants(s.file, 64) {
			all++
			crcs, framed := crcsHold(m.File)
			resealed := bytes.Equal(m.File, bindiff.Reseal(slices.Clone(m.File)))
			switch {
			case m.Stale && !resealed:
				stale, wrong = stale+1, wrong+1
			case m.Stale:
				stale++
			case framed && !crcs:
				t.Errorf("%s seed %#x %v: checksums not resealed", s.name, m.Seed, m.Ops)
			}
		}
	}
	if stale*100 < all*3 || stale*100 > all*7 || wrong == 0 {
		t.Errorf("%d stale of %d, %d with a stale checksum: want about 1 in 20", stale, all, wrong)
	}
}

// BINARY.md §5.4, §5.8: Reseal makes a file's checksums right again after a byte of its head and of a chunk changed, and leaves a good file as it is.
func TestReseal(t *testing.T) {
	for _, s := range samples(t) {
		if !bytes.Equal(bindiff.Reseal(slices.Clone(s.file)), s.file) {
			t.Errorf("%s: Reseal changed a good file", s.name)
		}
		b := slices.Clone(s.file)
		b[13] ^= 2
		b[len(b)-1] ^= 1
		if ok, _ := crcsHold(b); ok {
			t.Fatalf("%s: the changed file still holds", s.name)
		}
		if ok, framed := crcsHold(bindiff.Reseal(b)); !ok || !framed {
			t.Errorf("%s: Reseal left a wrong checksum", s.name)
		}
	}
}

// ADR-0028 §9.6: the operators reach every kind of fault: each of the eight is drawn over the corpus, and a row splice keeps the framing readable.
func TestMutatorsDrawn(t *testing.T) {
	drawn := map[string]int{}
	for _, s := range samples(t) {
		for _, m := range bindiff.Mutants(s.file, 64) {
			for _, op := range m.Ops {
				drawn[op]++
			}
			if _, framed := crcsHold(m.File); slices.Equal(m.Ops, []string{"splice"}) && !m.Stale && !framed {
				t.Errorf("%s seed %#x: a splice broke the framing", s.name, m.Seed)
			}
		}
	}
	for _, op := range []string{"byte", "bit", "interesting", "headWord", "rowEnd", "splice", "truncate", "grow"} {
		if drawn[op] == 0 {
			t.Errorf("operator %s never drawn", op)
		}
	}
}
