package binwire_test

import (
	"encoding/binary"
	"hash/crc32"
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

const fixturesProject = "testdata/fixtures"

// castagnoli is CRC-32C's table (BINARY.md §3).
var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// sample is one value's file, its package and value.
type sample struct {
	p    *ir.Package
	v    *ir.Value
	file []byte
}

// samples are the files of the vectors and the fixtures, by `<package>.<value>`.
func samples(t *testing.T) map[string]sample {
	t.Helper()
	out := map[string]sample{}
	for _, p := range slices.Concat(analyze(t, vectorsDir, nil), analyze(t, fixturesProject, nil)) {
		for _, v := range p.Values {
			b, err := binwire.Encode(inputOf(t, p, v))
			if err != nil {
				t.Fatalf("%s.%s: %v", p.Name, v.Name, err)
			}
			out[p.Name+"."+v.Name] = sample{p: p, v: v, file: b}
		}
	}
	return out
}

// decodeSample is Decode of file against s's value, which also passes through Verdict (throughVerdict).
func decodeSample(s sample, file []byte) (*binwire.Doc, error) {
	return throughVerdict(file, s.p, s.v, nil)
}

func u32(b []byte, at int) int        { return int(binary.LittleEndian.Uint32(b[at:])) }
func put32(b []byte, at int, x int)   { binary.LittleEndian.PutUint32(b[at:], uint32(x)) }
func pad8(n int) int                  { return (n + 7) &^ 7 }
func put64(b []byte, at int, x int64) { binary.LittleEndian.PutUint64(b[at:], uint64(x)) }

// headSize, dirAt and chunkCount locate a file's head, directory and chunks (BINARY.md §5.2-§5.4).
func headSize(b []byte) int { return u32(b, 16) }

func dirAt(b []byte) int { return pad8(26 + int(binary.LittleEndian.Uint16(b[24:]))) }

func chunkCount(b []byte) int {
	if b[12] == binwire.KindValue {
		return 1
	}
	return (u32(b, 20) + binwire.ChunkRows - 1) / binwire.ChunkRows
}

// reseal recomputes every chunk's checksum in the directory, then the head's (BINARY.md §5.4, §5.8).
func reseal(b []byte) []byte {
	h, dir := headSize(b), dirAt(b)
	if h < 32 || h > len(b) {
		return b
	}
	start := h
	for i := range chunkCount(b) {
		if dir+8*i+8 > h-8 {
			break
		}
		end := u32(b, dir+8*i)
		if end <= len(b) && start <= end {
			put32(b, dir+8*i+4, int(crc32.Checksum(b[start:end], castagnoli)))
		}
		start = end
	}
	put32(b, h-8, int(crc32.Checksum(b[:h-8], castagnoli)))
	return b
}

// setByte is file with byte at set to x, resealed.
func setByte(at int, x byte) func([]byte) []byte {
	return func(b []byte) []byte {
		b[at] = x
		return reseal(b)
	}
}

// rowOf is the bytes of the single row of a value file (kind 0).
func rowOf(b []byte) []byte {
	h := headSize(b)
	return b[h+4 : h+4+u32(b, h)]
}

// withRow is a value file (kind 0) whose row is row: its chunk rebuilt, the directory and checksums updated.
func withRow(row []byte) func([]byte) []byte {
	return func(b []byte) []byte {
		h := headSize(b)
		chunk := binary.LittleEndian.AppendUint32(nil, uint32(len(row)))
		chunk = append(chunk, row...)
		chunk = append(chunk, make([]byte, pad8(len(chunk))-len(chunk))...)
		out := append(slices.Clone(b[:h]), chunk...)
		put32(out, dirAt(out), len(out))
		return reseal(out)
	}
}

// editRow is a value file whose row f edits.
func editRow(f func(row []byte) []byte) func([]byte) []byte {
	return func(b []byte) []byte { return withRow(f(slices.Clone(rowOf(b))))(b) }
}

// sortedNames are the samples' names in order.
func sortedNames(all map[string]sample) []string { return slices.Sorted(maps.Keys(all)) }

// mustSample is the sample named name.
func mustSample(t *testing.T, all map[string]sample, name string) sample {
	t.Helper()
	s, ok := all[name]
	if !ok {
		t.Fatalf("no sample %s", name)
	}
	return s
}
