package cgen_test

import (
	"bytes"
	"encoding/binary"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

const (
	// fuzzHeadAt, fuzzSchemaAt and fuzzSchemaFirst are the head's size, the schema's length and its first byte (BINARY.md §5.2, §5.3).
	fuzzHeadAt, fuzzSchemaAt, fuzzSchemaFirst = 16, 24, 26
	// fuzzEntryBytes, fuzzCrcAt, fuzzHeadTail and fuzzAlign are a directory entry, its CRC's place in it, the head's last bytes (its CRC, a zero word) and the alignment (§5.4, §5.8).
	fuzzEntryBytes, fuzzCrcAt, fuzzHeadTail, fuzzAlign = 8, 4, 8, 8
	// fuzzVerdictLine starts the entry's line per input, fuzzAccepted is the one of an accepted input, fuzzChecksum in a refusal's text names a checksum.
	fuzzVerdictLine, fuzzAccepted, fuzzChecksum = "verdict ", "ok", "checksum"
	// fuzzReseals is the variant of an input that bit 0 alone reseals.
	fuzzReseals = 1
	// fuzzPast is past the file's end, and past its head's checksum.
	fuzzPast = 9
	// fuzzRowPart and fuzzAllPart are the broken files whose last rowEnd cannot be kept.
	fuzzRowPart, fuzzAllPart = "row end", "all"
	// fuzzJunk is what a broken length adds.
	fuzzJunk = "\xaa\xaa\xaa\xaa\xaa\xaa\xaa"
	// fuzzGrowth is what a grown row adds: as many as the alignment, so that the cut leaves them.
	fuzzGrowth = fuzzJunk + "\xaa"
)

// fuzzFramed is where a good file's framing lies (BINARY.md §5.2 to §5.4).
type fuzzFramed struct{ head, chunks, dir, rows int }

// fuzzFrameOf reads the framing of a good file.
func fuzzFrameOf(b []byte) fuzzFramed {
	f := fuzzFramed{head: int(binary.LittleEndian.Uint32(b[fuzzHeadAt:])), chunks: 1, rows: 1}
	if b[fuzzKindAt] != 0 {
		f.rows = int(binary.LittleEndian.Uint32(b[fuzzRowsAt:]))
		f.chunks = (f.rows + rowsPerChunk - 1) / rowsPerChunk
	}
	f.dir = (fuzzSchemaFirst + int(binary.LittleEndian.Uint16(b[fuzzSchemaAt:])) + fuzzAlign - 1) / fuzzAlign * fuzzAlign
	return f
}

// lastEnd is where the last chunk's end lies, lastRowEnd where its last rowEnd does.
func (f fuzzFramed) lastEnd() int { return f.dir + fuzzEntryBytes*(f.chunks-1) }

func (f fuzzFramed) lastRowEnd(b []byte) int {
	start := f.head
	if f.chunks > 1 {
		start = int(binary.LittleEndian.Uint32(b[f.lastEnd()-fuzzEntryBytes:]))
	}
	return start + 4*(f.rows-rowsPerChunk*(f.chunks-1)-1)
}

// fuzzVerdicts are the entry's verdicts over inputs, in order.
func fuzzVerdicts(t *testing.T, prog string, inputs [][]byte) []string {
	t.Helper()
	var out []string
	for line := range strings.Lines(fuzzRun(t, prog, writeSeeds(t, t.TempDir(), inputs)...)) {
		if v, ok := strings.CutPrefix(line, fuzzVerdictLine); ok {
			out = append(out, strings.TrimSuffix(v, "\n"))
		}
	}
	if len(out) != len(inputs) {
		t.Fatalf("%d verdicts for %d inputs", len(out), len(inputs))
	}
	return out
}

// fuzzReframed are files after the entry's reseal, or its mending, alone.
func fuzzReframed(t *testing.T, prog, mode string, files [][]byte) [][]byte {
	t.Helper()
	paths := writeSeeds(t, t.TempDir(), files)
	fuzzRun(t, prog, append([]string{mode}, paths...)...)
	out := make([][]byte, len(paths))
	for i, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = b
	}
	return out
}

// fuzzStale is good with its checksums wrong: the head's, or each chunk's (which the head's covers).
func fuzzStale(good []byte, head bool) []byte {
	b, f := slices.Clone(good), fuzzFrameOf(good)
	if head {
		b[f.head-fuzzHeadTail] ^= 1
		return b
	}
	for c := range f.chunks {
		b[f.dir+fuzzEntryBytes*c+fuzzCrcAt] ^= 1
	}
	return b
}

// BINARY.md §5.2 to §5.4, §5.8 (ADR-0031 §5.3): a good file with stale checksums is accepted with bit 0 set and refused at a checksum without it; a byte changed inside a chunk is refused at a checksum as it is, and resealed is judged past it.
func fuzzResealPasses(t *testing.T, prog string) {
	t.Helper()
	values := fuzzValues(t)
	for _, name := range values {
		good := fuzzValue(t, name).bytes
		changed := slices.Clone(good)
		head := fuzzFrameOf(good).head
		changed[head+(len(good)-head)/2] ^= 1
		files := [][]byte{fuzzStale(good, true), fuzzStale(good, false), changed}
		var inputs [][]byte
		for _, f := range files {
			inputs = append(inputs, fuzzInput(values, name, 0, f), fuzzInput(values, name, fuzzReseals, f))
		}
		got := fuzzVerdicts(t, prog, inputs)
		for i := range files {
			plain, sealed := got[2*i], got[2*i+1]
			if !strings.Contains(plain, fuzzChecksum) {
				t.Errorf("%s, file %d: not refused at a checksum as it is: %s", name, i, plain)
			}
			if stale := i < len(files)-1; stale && sealed != fuzzAccepted || strings.Contains(sealed, fuzzChecksum) {
				t.Errorf("%s, file %d: resealed: %s", name, i, sealed)
			}
		}
	}
}

// fuzzBounds are good with its framing at the reseal's bounds: the head's size at 0, one under the smallest, the smallest, the length, past it and at 2^32-1; the row count at 0, 1 and 2^32-1; a file cut inside its chunks.
func fuzzBounds(good []byte) [][]byte {
	at := func(offset int, v uint32) []byte {
		b := slices.Clone(good)
		binary.LittleEndian.PutUint32(b[offset:], v)
		return b
	}
	n := uint32(len(good))
	var out [][]byte
	for _, h := range []uint32{0, binwire.MinHeadBytes - 1, binwire.MinHeadBytes, n, n + 1, n + fuzzPast, math.MaxUint32} {
		out = append(out, at(fuzzHeadAt, h))
	}
	for _, rows := range []uint32{0, 1, math.MaxUint32} {
		out = append(out, at(fuzzRowsAt, rows))
	}
	head := fuzzFrameOf(good).head
	return append(out, slices.Clone(good[:head+(len(good)-head)/2]))
}

// BINARY.md §5.2 to §5.4 (ADR-0031 §5.3): the entry's reseal meets each bound of the framing as bindiff.Reseal does, byte for byte (a head size outside the file leaves it alone), and read with bit 0 set none draws a sanitizer report.
func fuzzResealBounds(t *testing.T, prog string) {
	t.Helper()
	values := fuzzValues(t)
	var files, inputs [][]byte
	for _, name := range values {
		for _, f := range fuzzBounds(fuzzValue(t, name).bytes) {
			files = append(files, f)
			inputs = append(inputs, fuzzInput(values, name, fuzzReseals, f))
		}
	}
	for i, got := range fuzzReframed(t, prog, "-reseal", files) {
		if want := bindiff.Reseal(slices.Clone(files[i])); !bytes.Equal(got, want) {
			t.Errorf("file %d: the entry's reseal and bindiff.Reseal differ", i)
		}
	}
	fuzzVerdicts(t, prog, inputs)
}

// fuzzBroken are good with each part of the framing that the mending mends broken, and all at once.
func fuzzBroken(good []byte) map[string][]byte {
	f := fuzzFrameOf(good)
	rowEnd := f.lastRowEnd(good)
	end := func(b []byte) []byte {
		binary.LittleEndian.PutUint32(b[f.lastEnd():], 0)
		return b
	}
	row := func(b []byte) []byte {
		binary.LittleEndian.PutUint32(b[rowEnd:], math.MaxUint32)
		return b
	}
	word := func(b []byte) []byte {
		binary.LittleEndian.PutUint32(b[f.head-fuzzHeadTail/2:], math.MaxUint32)
		return b
	}
	return map[string][]byte{
		"sound":     slices.Clone(good),
		"length":    append(slices.Clone(good), fuzzJunk...),
		"chunk end": end(slices.Clone(good)),
		"zero word": word(slices.Clone(good)),
		fuzzRowPart: row(slices.Clone(good)),
		"checksums": fuzzStale(fuzzStale(good, false), true),
		fuzzAllPart: append(word(row(end(fuzzStale(good, false)))), fuzzJunk...),
	}
}

// fuzzUnpadded is good with its last rowEnd at its rows' end less the zeros the file ends in, seven at most: what the mending makes of a rowEnd it cannot keep, good itself unless its last row ends in zero.
func fuzzUnpadded(good []byte) []byte {
	b, at := slices.Clone(good), fuzzFrameOf(good).lastRowEnd(good)
	zeros := len(good) - len(bytes.TrimRight(good, "\x00"))
	binary.LittleEndian.PutUint32(b[at:], uint32(len(good)-at-4-min(zeros, fuzzAlign-1)))
	return bindiff.Reseal(b)
}

// fuzzGrown is good with bytes added to its last row, its framing told of them: what the mending makes of the same bytes added to good untold.
func fuzzGrown(good []byte) []byte {
	f := fuzzFrameOf(good)
	at := f.lastRowEnd(good)
	b := append(slices.Clone(good), fuzzGrowth...)
	binary.LittleEndian.PutUint32(b[f.lastEnd():], uint32(len(b)))
	binary.LittleEndian.PutUint32(b[at:], uint32(len(b)-at-4))
	return bindiff.Reseal(b)
}

// fuzzZeroEnded is good with zeros added to its last row, twice as many as the alignment, its chunk told of them and its rowEnd broken: the mending leaves out of the row seven of them, the most that padding holds.
func fuzzZeroEnded(good []byte) []byte {
	f := fuzzFrameOf(good)
	b := append(slices.Clone(good), make([]byte, 2*fuzzAlign)...)
	binary.LittleEndian.PutUint32(b[f.lastEnd():], uint32(len(b)))
	binary.LittleEndian.PutUint32(b[f.lastRowEnd(good):], math.MaxUint32)
	return b
}

// fuzzTwoChunks is a sound file of the framing alone, a table of one row past a chunk, each row's bytes not zero.
func fuzzTwoChunks() []byte {
	const head, rows = 56, rowsPerChunk + 1
	first := 4*rowsPerChunk + rowsPerChunk
	b := make([]byte, head+first+fuzzAlign)
	b[fuzzKindAt] = fuzzKindTable
	put := func(at, v int) { binary.LittleEndian.PutUint32(b[at:], uint32(v)) }
	put(fuzzHeadAt, head)
	put(fuzzRowsAt, rows)
	dir := fuzzFrameOf(b).dir
	put(dir, head+first)
	put(dir+fuzzEntryBytes, len(b))
	for j := range rowsPerChunk {
		put(head+4*j, j+1)
		b[head+4*rowsPerChunk+j] = 1
	}
	put(head+first, fuzzAlign-4)
	copy(b[head+first+4:], fuzzJunk)
	return bindiff.Reseal(b)
}

// ADR-0031 §5.3: the mending gives back each value's good file, and a file of two chunks, from one with its length, its last chunk's end, its zero word or its checksums broken, and leaves a sound one alone; bytes added at the end join the last row (fuzzGrown), at most seven zeros are padding (fuzzZeroEnded), and a last rowEnd that cannot be kept goes to fuzzUnpadded's.
func fuzzMends(t *testing.T, prog string) {
	t.Helper()
	goods := map[string][]byte{"two chunks": fuzzTwoChunks()}
	for _, name := range fuzzValues(t) {
		goods[name] = fuzzValue(t, name).bytes
	}
	var names []string
	var files, want [][]byte
	for _, name := range slices.Sorted(maps.Keys(goods)) {
		good := goods[name]
		names, files, want = append(names, name+": grown"), append(files, append(slices.Clone(good), fuzzGrowth...)), append(want, fuzzGrown(good))
		zeros := fuzzZeroEnded(good)
		names, files, want = append(names, name+": zeros"), append(files, zeros), append(want, fuzzUnpadded(zeros))
		parts := fuzzBroken(good)
		for _, part := range slices.Sorted(maps.Keys(parts)) {
			broken := parts[part]
			made := good
			if part == fuzzRowPart || part == fuzzAllPart {
				made = fuzzUnpadded(good)
			}
			names, files, want = append(names, name+": "+part), append(files, broken), append(want, made)
		}
	}
	for i, got := range fuzzReframed(t, prog, "-mend", files) {
		if !bytes.Equal(got, want[i]) {
			t.Errorf("%s: the mending gives another file", names[i])
		}
	}
}
