package binwire

import (
	"encoding/binary"
	"hash/crc32"
)

// pager is the bytes an encoder wrote, n of them, in pages of pageBytes but the last, so a file up to MaxFileBytes (BINARY.md §7) grows without a copy and is copied once.
type pager struct {
	pages [][]byte
	n     int
	tmp   []byte
}

// put appends b to p: in the last page when it has room, else page by page.
func put[T string | []byte](p *pager, b T) {
	if t := p.tail(len(b)); t != nil {
		*t, p.n = append(*t, b...), p.n+len(b)
		return
	}
	for len(b) > 0 {
		if len(p.pages) == 0 || len(p.pages[len(p.pages)-1]) == pageBytes {
			p.pages = append(p.pages, nil)
		}
		last := &p.pages[len(p.pages)-1]
		k := min(len(b), pageBytes-len(*last))
		if len(p.pages) > 1 && *last == nil {
			*last = make([]byte, 0, pageBytes)
		}
		*last = append(*last, b[:k]...)
		b, p.n = b[k:], p.n+k
	}
}

// tail is the last page when it has room for k more bytes, nil otherwise: the fast path of a short write.
func (p *pager) tail(k int) *[]byte {
	if len(p.pages) == 0 || len(p.pages[len(p.pages)-1])+k > pageBytes {
		return nil
	}
	return &p.pages[len(p.pages)-1]
}

// putVarint appends x as add writes it, a uvarint or a svarint (BINARY.md §3): in the last page when it has room.
func putVarint[T int64 | uint64](p *pager, x T, add func([]byte, T) []byte) {
	t := p.tail(binary.MaxVarintLen64)
	if t == nil {
		p.tmp = add(p.tmp[:0], x)
		put(p, p.tmp)
		return
	}
	before := len(*t)
	*t = add(*t, x)
	p.n += len(*t) - before
}

// putU32 writes x as a u32 at offset at, which a page boundary may cross.
func (p *pager) putU32(at int, x uint32) {
	p.tmp = binary.LittleEndian.AppendUint32(p.tmp[:0], x)
	for i, c := range p.tmp {
		p.pages[(at+i)/pageBytes][(at+i)%pageBytes] = c
	}
}

// pad appends the zeros that end its bytes at a multiple of 8 (BINARY.md §5.2).
func (p *pager) pad() { put(p, make([]byte, padLen(p.n))) }

// crc is the CRC-32C of the bytes from offset from to the end.
func (p *pager) crc(from int) uint32 {
	var sum uint32
	for i := from / pageBytes; i < len(p.pages); i++ {
		page := p.pages[i]
		if i == from/pageBytes {
			page = page[from%pageBytes:]
		}
		sum = crc32.Update(sum, crcTable, page)
	}
	return sum
}

// appendTo is b with the bytes appended, page by page.
func (p *pager) appendTo(b []byte) []byte {
	for _, page := range p.pages {
		b = append(b, page...)
	}
	return b
}
