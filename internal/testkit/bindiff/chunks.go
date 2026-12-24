package bindiff

import "github.com/fantasim/canonlang/internal/binwire"

// lateRow is the first row of the last chunk of a file of n rows, 0 for one of a single chunk: what the changes below damage, one per check of a chunk (BINARY.md §5.4, §6.2), which a reader that makes it of the first chunk alone misses, and which have no place in a file of one.
func lateRow(n int) int { return (n - 1) / binwire.ChunkRows * binwire.ChunkRows }

// latePad is the first padding byte of the last chunk past the first that has one; lateRowByte the first byte of the last chunk's rows.
func latePad(_ []byte, pl *placed) int {
	for c := len(pl.padAt) - 1; c > 0; c-- {
		if pl.padAt[c] >= 0 {
			return pl.padAt[c]
		}
	}
	return -1
}

func lateRowByte(_ []byte, pl *placed) int {
	if row := lateRow(len(pl.rowAt)); row > 0 {
		return pl.rowAt[row]
	}
	return -1
}

// lateEndBack writes the rowEnd of the last chunk's second row below its first's.
func lateEndBack(b []byte, pl *placed) ([]byte, bool) {
	row := lateRow(len(pl.rowEndAt))
	if row == 0 || row+1 == len(pl.rowEndAt) || u32(b, pl.rowEndAt[row]) == 0 {
		return b, false
	}
	put32(b, pl.rowEndAt[row+1], u32(b, pl.rowEndAt[row])-1)
	return b, true
}

// lateEndPast writes the last chunk's last rowEnd one past it; endInNext the first chunk's, whose row then ends in the second, inside the file.
func lateEndPast(b []byte, pl *placed) ([]byte, bool) {
	row := lateRow(len(pl.rowEndAt))
	if row == 0 {
		return b, false
	}
	put32(b, pl.rowEndAt[len(pl.rowEndAt)-1], len(b)-pl.rowAt[row]+1)
	return b, true
}

func endInNext(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.chunkAt) < pair {
		return b, false
	}
	put32(b, pl.rowEndAt[binwire.ChunkRows-1], pl.chunkAt[1]-pl.rowAt[0]+1)
	return b, true
}

// lateShort cuts the last chunk to its first bytes, fewer than its rowEnd table takes.
func lateShort(b []byte, pl *placed) ([]byte, bool) {
	c, row := len(pl.chunkAt)-1, lateRow(len(pl.rowAt))
	if row == 0 || u32Bytes*(len(pl.rowAt)-row) <= align {
		return b, false
	}
	end := pl.chunkAt[c] + align
	put32(b, pl.dirAt+entryBytes*c, end)
	return b[:end], true
}

// lateGrow ends the last chunk with bytes past its padding; lateRowGrow its first row with a byte past its value.
func lateGrow(m *model) bool {
	row := lateRow(len(m.rows))
	m.extra, m.extraAt = make([]byte, align), row/binwire.ChunkRows
	return row > 0
}

func lateRowGrow(m *model) bool {
	row := lateRow(len(m.rows))
	if row > 0 {
		m.rows[row] = append(m.rows[row], 0)
	}
	return row > 0
}

// lateOther gives the last chunk's first row the bytes of the row before it, the last of another chunk: its key field or code field then differs from the key its own head holds, and a value that has neither holds two equal rows, which is no fault.
func lateOther(m *model) bool {
	row := lateRow(len(m.rows))
	if row > 0 {
		m.rows[row] = m.rows[row-1]
	}
	return row > 0
}
