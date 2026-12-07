package bindiff

import (
	"bytes"
	"encoding/binary"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
)

// sealed is a candidate of one raw change, resealed; stale one whose checksums it leaves as they are.
func sealed(name string, fn func(b []byte, pl *placed) ([]byte, bool)) candidate {
	return candidate{name: name, pokes: []poke{{fn: fn}}, row: -1}
}

func stale(name string, fn func(b []byte, pl *placed) ([]byte, bool)) candidate {
	return candidate{name: name, pokes: []poke{{fn: fn, stale: true}}, row: -1}
}

// edited is a candidate of one change to the model, its framing fixed by write.
func edited(name string, fn func(m *model) bool) candidate {
	return candidate{name: name, edit: fn, row: -1}
}

// inTS is c directed at a TypeScript reader (BINARY.md §6.4).
func inTS(c candidate) candidate {
	c.mode = binwire.TypeScript
	return c
}

// setByte sets the byte at at to x.
func setByte(at int, x byte) func(b []byte, _ *placed) ([]byte, bool) {
	return func(b []byte, _ *placed) ([]byte, bool) {
		b[at] = x
		return b, true
	}
}

// xorByte flips the bits of x in the byte at at.
func xorByte(at int, x byte) func(b []byte, _ *placed) ([]byte, bool) {
	return func(b []byte, _ *placed) ([]byte, bool) {
		b[at] ^= x
		return b, true
	}
}

// setSchemaLen writes L as x (BINARY.md §5.3).
func setSchemaLen(x uint16) func(b []byte, _ *placed) ([]byte, bool) {
	return func(b []byte, _ *placed) ([]byte, bool) {
		binary.LittleEndian.PutUint16(b[schemaAt:], x)
		return b, true
	}
}

// setWord writes the u32 the function gives at at.
func setWord(at int, x func(b []byte, pl *placed) int) func(b []byte, pl *placed) ([]byte, bool) {
	return func(b []byte, pl *placed) ([]byte, bool) {
		put32(b, at, x(b, pl))
		return b, true
	}
}

// appended adds n zero bytes; cut keeps the first n.
func appended(n int) func(b []byte, _ *placed) ([]byte, bool) {
	return func(b []byte, _ *placed) ([]byte, bool) { return append(b, make([]byte, n)...), true }
}

func cut(n int) func(b []byte, _ *placed) ([]byte, bool) {
	return func(b []byte, _ *placed) ([]byte, bool) { return b[:n], true }
}

// atFlip flips bit 0 of the byte at the place where gives.
func atFlip(where func(b []byte, pl *placed) int) func(b []byte, pl *placed) ([]byte, bool) {
	return func(b []byte, pl *placed) ([]byte, bool) {
		at := where(b, pl)
		if at < 0 || at >= len(b) {
			return b, false
		}
		b[at] ^= 1
		return b, true
	}
}

// atPlace sets the byte at the place where gives (false for −1) to x.
func atPlace(where func(b []byte, pl *placed) int, x byte) func(b []byte, pl *placed) ([]byte, bool) {
	return func(b []byte, pl *placed) ([]byte, bool) {
		at := where(b, pl)
		if at < 0 || at >= len(b) {
			return b, false
		}
		b[at] = x
		return b, true
	}
}

// The places of the head's directed files (BINARY.md §5.2-§5.7).
func headPlus4(b []byte, _ *placed) int { return u32(b, headSizeAt) + headSizeStep }
func headLast(_ []byte, pl *placed) int { return pl.h - headTail - 1 }
func nextVersion([]byte, *placed) int   { return binwire.Version + 1 }
func pastLen(b []byte, _ *placed) int   { return len(b) + align }
func atSign(b []byte, _ *placed) int {
	return schemaFirst + bytes.IndexByte(b[schemaFirst:schemaFirst+schemaLen(b)], schemaSep)
}

func schemaPad(b []byte, _ *placed) int {
	if end := schemaFirst + schemaLen(b); end%align != 0 {
		return end
	}
	return -1
}
func sectionPad(_ []byte, pl *placed) int { return first(pl.sec.pads) }
func fnsPad(_ []byte, pl *placed) int     { return pl.sec.fnsPad }
func chunkPad(_ []byte, pl *placed) int   { return first(pl.padAt) }
func rowByte(_ []byte, pl *placed) int    { return first(pl.rowAt) }

// first is xs's first element, −1 for none.
func first(xs []int) int {
	if len(xs) == 0 {
		return -1
	}
	return xs[0]
}

// zeroWordOne writes 1 in the head checksum's zero word, the u32 at H − 4 (BINARY.md §5.8).
func zeroWordOne(b []byte, pl *placed) ([]byte, bool) {
	put32(b, pl.h-u32Bytes, 1)
	return b, true
}

// hexDigit changes the identifier's first fingerprint digit, another value's identifier of the same length.
func hexDigit(b []byte, pl *placed) ([]byte, bool) {
	at := atSign(b, pl) + 1
	if at <= schemaFirst || at >= len(b) {
		return b, false
	}
	if b[at] == digitZero {
		b[at] = digitOne
	} else {
		b[at] = digitZero
	}
	return b, true
}

// rowCount writes R = 2 on a value file, else one past the largest count (BINARY.md §6.1 step 10).
func rowCount(b []byte, _ *placed) ([]byte, bool) {
	r := binwire.MaxCount + 1
	if b[kindAt] == binwire.KindValue {
		r = valueRowsBad
	}
	put32(b, rowCountAt, r)
	return b, true
}

// dirFit claims the most rows a table may hold, a directory past H − 8 (BINARY.md §6.1 step 12).
func dirFit(b []byte, _ *placed) ([]byte, bool) {
	if b[kindAt] == binwire.KindValue {
		return b, false
	}
	put32(b, rowCountAt, binwire.MaxCount)
	return b, true
}

// fnsFit writes the package functions' rowEnd past the head.
func fnsFit(b []byte, pl *placed) ([]byte, bool) {
	if pl.sec.fnsAt < 0 {
		return b, false
	}
	put32(b, pl.sec.fnsAt, pl.h)
	return b, true
}

// endOdd moves chunk 0's end off a multiple of 8; endBack writes chunk 1's end equal to chunk 0's.
func endOdd(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.chunkAt) == 0 {
		return b, false
	}
	put32(b, pl.dirAt, u32(b, pl.dirAt)+1)
	return b, true
}

func endBack(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.chunkAt) < pair {
		return b, false
	}
	put32(b, pl.dirAt+entryBytes, u32(b, pl.dirAt))
	return b, true
}

// lastEndPast writes the last chunk's end past the file, which a TypeScript reader does not hold (BINARY.md §6.4).
func lastEndPast(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.chunkAt) == 0 {
		return b, false
	}
	put32(b, pl.dirAt+entryBytes*(len(pl.chunkAt)-1), len(b)+align)
	return b, true
}

// keyEndBack writes the second keyEnd below the first.
func keyEndBack(b []byte, pl *placed) ([]byte, bool) {
	at := pl.sec.keyAt + u32Bytes
	if u32(b, pl.sec.keyAt) == 0 || at+u32Bytes > pl.h {
		return b, false
	}
	put32(b, at, u32(b, pl.sec.keyAt)-1)
	return b, true
}

// rowEndBack writes row 1's rowEnd below row 0's; rowEndPast writes row 0's past its chunk.
func rowEndBack(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.rowEndAt) < pair || u32(b, pl.rowEndAt[0]) == 0 {
		return b, false
	}
	put32(b, pl.rowEndAt[1], u32(b, pl.rowEndAt[0])-1)
	return b, true
}

func rowEndPast(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.rowEndAt) == 0 {
		return b, false
	}
	put32(b, pl.rowEndAt[0], len(b))
	return b, true
}

// The model's directed changes (BINARY.md §5.5-§5.7, §6.1 step 12, §6.2).
func keyByte(m *model) bool {
	if !m.keyedIn(keyString) {
		return false
	}
	i := slices.IndexFunc(m.sec.keys, func(k []byte) bool { return len(k) > 0 })
	if i < 0 {
		return false
	}
	m.sec.keys[i][0] = notUTF8
	return true
}

func keyBig(m *model) bool { return m.setWide(0, keyPastInt32) || m.setEnum(0, keyPastMembers) }

func key60(m *model) bool { return m.setWide(0, keyUnsafe) }

// keyFree writes the last key as the least code the column lacks, a code no member holds.
func keyFree(m *model) bool {
	if !m.keyedIn(keyWide) {
		return false
	}
	var codes []uint64
	for _, k := range m.sec.keys {
		codes = append(codes, binary.LittleEndian.Uint64(k))
	}
	free := uint64(0)
	for slices.Contains(codes, free) {
		free++
	}
	return m.setWide(len(codes)-1, free)
}

func orderPastR(m *model) bool {
	if m.sec == nil || len(m.sec.order) == 0 {
		return false
	}
	m.sec.order[0] = len(m.sec.order)
	return true
}

func keyDup(m *model) bool {
	if m.sec == nil || len(m.sec.keys) < pair {
		return false
	}
	m.sec.keys[1] = slices.Clone(m.sec.keys[0])
	return true
}

func orderSwap(m *model) bool {
	if m.sec == nil || len(m.sec.order) < pair {
		return false
	}
	m.sec.order[0], m.sec.order[1] = m.sec.order[1], m.sec.order[0]
	return true
}

func retiredPastR(m *model) bool {
	r := len(m.rows)
	if m.sec == nil || !m.sec.hasRet || r%bitsPerByte == 0 {
		return false
	}
	m.sec.retired[r/bitsPerByte] |= 1 << (r % bitsPerByte)
	return true
}

func headGrow(m *model) bool  { m.tail = make([]byte, align); return true }
func chunkGrow(m *model) bool { m.extra = make([]byte, align); return true }

func rowGrow(m *model) bool {
	if len(m.rows) == 0 {
		return false
	}
	m.rows[0] = append(m.rows[0], 0)
	return true
}

func fnsGrow(m *model) bool {
	if m.sec == nil || !m.sec.hasFns {
		return false
	}
	m.sec.fns = append(m.sec.fns, 0)
	return true
}
