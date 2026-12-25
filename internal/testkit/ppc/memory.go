package ppc

import (
	"encoding/binary"
	"fmt"
)

// region is a run of memory: its first address, its bytes and what may be done with them.
type region struct {
	base        uint32
	data        []byte
	write, exec bool
}

// within gives the n bytes at addr, or false when they are not all in r.
func (r *region) within(addr, n uint32) ([]byte, bool) {
	off := addr - r.base
	if addr < r.base || uint64(off)+uint64(n) > uint64(len(r.data)) {
		return nil, false
	}
	return r.data[off : off+n], true
}

// access gives the n bytes at addr, to be written when store: the stack, the heap or a segment. Otherwise it fails the
// run and gives a word's bytes at most of its own, so that the instruction ends without touching the program's and a
// system call's length costs nothing before it is checked.
func (m *machine) access(addr, n uint32, store bool) []byte {
	if b, ok := m.stack.within(addr, n); ok {
		return b
	}
	if b, ok := m.heap.within(addr, n); ok {
		return b
	}
	for i := range m.segs {
		if b, ok := m.segs[i].within(addr, n); ok && (!store || m.segs[i].write) {
			return b
		}
	}
	verb := "read"
	if store {
		verb = "write"
	}
	m.fail(fmt.Errorf("%w: a %s of %d bytes at %#08x", ErrFault, verb, n, addr))
	return make([]byte, min(n, wordBytes))
}

// load is the n bytes at addr, the most significant first, as a word.
func (m *machine) load(addr, n uint32) uint32 {
	var w [wordBytes]byte
	copy(w[wordBytes-n:], m.access(addr, n, false))
	return binary.BigEndian.Uint32(w[:])
}

// store puts v's low n bytes at addr, the most significant first.
func (m *machine) store(addr, n, v uint32) {
	var w [wordBytes]byte
	binary.BigEndian.PutUint32(w[:], v)
	copy(m.access(addr, n, true), w[wordBytes-n:])
}

// reversed is v's n bytes, a half or a word, in the other order.
func reversed(v, n uint32) uint32 {
	var b [wordBytes]byte
	binary.BigEndian.PutUint32(b[:], v)
	return binary.LittleEndian.Uint32(b[:]) >> ((wordBytes - n) * byteWidth)
}

// fetch is the instruction at pc, which must be in an executable segment on a word boundary.
func (m *machine) fetch() instruction {
	if off := m.pc - m.text.base; m.pc >= m.text.base && int(off) <= len(m.text.data)-wordBytes && off%wordBytes == 0 {
		return instruction(binary.BigEndian.Uint32(m.text.data[off:]))
	}
	return m.fetchSegment()
}

// fetchSegment is fetch from a segment other than the last one fetched from, which it becomes.
func (m *machine) fetchSegment() instruction {
	for i := range m.segs {
		if b, ok := m.segs[i].within(m.pc, wordBytes); ok && m.segs[i].exec && m.pc%wordBytes == 0 {
			m.text = m.segs[i]
			return instruction(binary.BigEndian.Uint32(b))
		}
	}
	m.fail(fmt.Errorf("%w: a fetch", ErrFault))
	return 0
}
