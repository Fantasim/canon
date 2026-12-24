package bindiff

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
)

// model is a file cut along its framing (BINARY.md §5.2-§5.4); write puts it back with H, the directory, every rowEnd, every padding and both checksums recomputed: a splice with its framing fixed. sec, when set, replaces middle (§5.5-§5.7); tail is bytes before the head checksum, word the u32 at H − 4, extra bytes past chunk extraAt.
type model struct {
	fixed   []byte
	schema  []byte
	middle  []byte
	sec     *sections
	tail    []byte
	word    []byte
	rows    [][]byte
	extra   []byte
	extraAt int
}

// placed is where write put a model's parts: H, the directory, the sections, each chunk's start and first byte past
// its rows (−1 when none), each row's rowEnd entry and first byte.
type placed struct {
	h, dirAt, midAt int
	chunkAt, padAt  []int
	rowEndAt, rowAt []int
	sec             secPlaced
}

// frame is what a file's fixed header says of its framing (BINARY.md §5.2-§5.4), checked against its length.
type frame struct {
	n, h, l, r, kind  int
	dirAt, midAt, chs int
}

// frameOf reads b's framing: H, L, R, the kind, the directory and the chunk count, errFraming when they do not fit.
func frameOf(b []byte) (frame, error) {
	if len(b) < binwire.MinHeadBytes {
		return frame{}, errFraming
	}
	f := frame{n: len(b), h: u32(b, headSizeAt), l: schemaLen(b), r: u32(b, rowCountAt), kind: int(b[kindAt])}
	f.dirAt = pad8(schemaFirst + f.l)
	f.chs = chunkCount(f.kind, f.r)
	f.midAt = f.dirAt + entryBytes*f.chs
	if f.h%align != 0 || f.h < binwire.MinHeadBytes || f.h > f.n || f.kind > binwire.KindTable ||
		f.r > binwire.MaxCount || f.midAt > f.h-headTail {
		return frame{}, errFraming
	}
	return f, nil
}

// chunkCount is C (BINARY.md §5.4): 1 for kind 0, else ⌈R / 256⌉.
func chunkCount(kind, r int) int {
	if kind == binwire.KindValue {
		return 1
	}
	return (r + binwire.ChunkRows - 1) / binwire.ChunkRows
}

// parseModel cuts file along its framing; errFraming when the framing does not hold or does not write back to file.
func parseModel(file []byte) (*model, error) {
	f, err := frameOf(file)
	if err != nil {
		return nil, err
	}
	m := &model{
		fixed: slices.Clone(file[:schemaFirst]), schema: slices.Clone(file[schemaFirst : schemaFirst+f.l]),
		middle: slices.Clone(file[f.midAt : f.h-headTail]), word: slices.Clone(file[f.h-u32Bytes : f.h]),
	}
	if err := m.readChunks(file, f); err != nil {
		return nil, err
	}
	if out, _ := m.write(); !bytes.Equal(out, file) {
		return nil, errFraming
	}
	return m, nil
}

// readChunks cuts each chunk the directory names into its rows (BINARY.md §5.4).
func (m *model) readChunks(b []byte, f frame) error {
	start := f.h
	for c := range f.chs {
		end := u32(b, f.dirAt+entryBytes*c)
		if end <= start || end > f.n {
			return errFraming
		}
		rows, err := chunkRows(b[start:end], rowsIn(f, c))
		if err != nil {
			return err
		}
		m.rows = append(m.rows, rows...)
		start = end
	}
	if start != f.n {
		return errFraming
	}
	return nil
}

// rowsIn is the row count of chunk c (BINARY.md §5.4).
func rowsIn(f frame, c int) int {
	if f.kind == binwire.KindValue {
		return 1
	}
	return min(binwire.ChunkRows, f.r-binwire.ChunkRows*c)
}

// chunkRows are the m rows of chunk, by its rowEnd table.
func chunkRows(chunk []byte, m int) ([][]byte, error) {
	table := u32Bytes * m
	if table > len(chunk) {
		return nil, errFraming
	}
	rows := make([][]byte, 0, m)
	prev := 0
	for j := range m {
		end := u32(chunk, u32Bytes*j)
		if end < prev || table+end > len(chunk) {
			return nil, errFraming
		}
		rows = append(rows, slices.Clone(chunk[table+prev:table+end]))
		prev = end
	}
	return rows, nil
}

// clone is a copy of m that shares no slice with it.
func (m *model) clone() *model {
	c := &model{
		fixed: slices.Clone(m.fixed), schema: slices.Clone(m.schema), middle: slices.Clone(m.middle),
		sec: m.sec.clone(), tail: slices.Clone(m.tail), word: slices.Clone(m.word), extra: slices.Clone(m.extra), extraAt: m.extraAt,
	}
	for _, r := range m.rows {
		c.rows = append(c.rows, slices.Clone(r))
	}
	return c
}

// write is the model's bytes and where each part went, H, the directory, the rowEnds, the paddings and both checksums recomputed (BINARY.md §5.2-§5.8); the row count and the kind are the model's own.
func (m *model) write() ([]byte, *placed) {
	b := zeroPad(append(slices.Clone(m.fixed), m.schema...))
	groups := m.groups()
	pl := &placed{dirAt: len(b)}
	b = append(b, make([]byte, entryBytes*len(groups))...)
	pl.midAt = len(b)
	b = m.appendMiddle(b, pl)
	b = append(append(append(b, m.tail...), make([]byte, crcBytes)...), m.word...)
	pl.h = len(b)
	put32(b, headSizeAt, pl.h)
	for c, g := range groups {
		b = m.appendChunk(b, pl, c, g)
	}
	sealHead(b, pl.h)
	return b, pl
}

// groups are the rows of each chunk: all of them for kind 0, else 256 per chunk (BINARY.md §5.4).
func (m *model) groups() [][][]byte {
	if m.fixed[kindAt] == binwire.KindValue {
		return [][][]byte{m.rows}
	}
	var out [][][]byte
	for start := 0; start < len(m.rows); start += binwire.ChunkRows {
		out = append(out, m.rows[start:min(start+binwire.ChunkRows, len(m.rows))])
	}
	return out
}

// appendMiddle writes the sections after the directory: sec's when set, else middle as it is.
func (m *model) appendMiddle(b []byte, pl *placed) []byte {
	if m.sec == nil {
		return append(b, m.middle...)
	}
	mid, sp := m.sec.write()
	pl.sec = sp.at(pl.midAt)
	return append(b, mid...)
}

// appendChunk writes chunk c of rows: its rowEnds, its rows, its padding, the extra bytes when they are its; its directory entry.
func (m *model) appendChunk(b []byte, pl *placed, c int, rows [][]byte) []byte {
	start := len(b)
	pl.chunkAt = append(pl.chunkAt, start)
	b = append(b, make([]byte, u32Bytes*len(rows))...)
	total := 0
	for j, r := range rows {
		pl.rowEndAt, pl.rowAt = append(pl.rowEndAt, start+u32Bytes*j), append(pl.rowAt, len(b))
		b = append(b, r...)
		total += len(r)
		put32(b, start+u32Bytes*j, total)
	}
	past := len(b)
	b = zeroPad(b)
	if c == m.extraAt {
		b = append(b, m.extra...)
	}
	pl.padAt = append(pl.padAt, firstPast(past, len(b)))
	entry := pl.dirAt + entryBytes*c
	put32(b, entry, len(b))
	binary.LittleEndian.PutUint32(b[entry+u32Bytes:], crc32.Checksum(b[start:], castagnoli))
	return b
}

// firstPast is a chunk's first byte past its rows, −1 when the chunk ends with them.
func firstPast(past, end int) int {
	if past == end {
		return -1
	}
	return past
}

// Reseal recomputes, in place, the checksum of each chunk the directory names, then the head's (BINARY.md §5.4, §5.8); a part whose bounds b does not hold is left as it is. It returns b.
func Reseal(b []byte) []byte {
	if len(b) < binwire.MinHeadBytes {
		return b
	}
	h := u32(b, headSizeAt)
	if h < binwire.MinHeadBytes || h > len(b) {
		return b
	}
	dirAt := pad8(schemaFirst + schemaLen(b))
	start := h
	for c := range chunkCount(int(b[kindAt]), u32(b, rowCountAt)) {
		entry := dirAt + entryBytes*c
		if entry+entryBytes > h-headTail {
			break
		}
		end := u32(b, entry)
		if end < start || end > len(b) {
			break
		}
		binary.LittleEndian.PutUint32(b[entry+u32Bytes:], crc32.Checksum(b[start:end], castagnoli))
		start = end
	}
	sealHead(b, h)
	return b
}

// sealHead writes the head checksum, the CRC of bytes 0 to H − 9 at H − 8 (BINARY.md §5.8).
func sealHead(b []byte, h int) {
	binary.LittleEndian.PutUint32(b[h-headTail:], crc32.Checksum(b[:h-headTail], castagnoli))
}

// schemaLen is L, the schema's length (BINARY.md §5.3).
func schemaLen(b []byte) int { return int(binary.LittleEndian.Uint16(b[schemaAt:])) }

func u32(b []byte, at int) int { return int(binary.LittleEndian.Uint32(b[at:])) }

func put32(b []byte, at, x int) { binary.LittleEndian.PutUint32(b[at:], word(x)) }

// word is x as a u32, modulo 2^32: a field moved below 0 or past its maximum wraps, as the bytes do.
func word(x int) uint32 {
	x = (x%wordRange + wordRange) % wordRange
	if x < 0 || x > math.MaxUint32 {
		return 0
	}
	return uint32(x)
}

// pad8 is n rounded up to a multiple of 8 (BINARY.md §3).
func pad8(n int) int { return (n + align - 1) &^ (align - 1) }

// zeroPad is b padded with zero bytes to a multiple of 8 (BINARY.md §3).
func zeroPad(b []byte) []byte { return append(b, make([]byte, pad8(len(b))-len(b))...) }
