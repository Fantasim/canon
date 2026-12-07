package bindiff

import (
	"encoding/binary"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
)

// keyForm is the form of a key column (BINARY.md §5.5): none, String keys, i64 integers and codes, u32 enum ordinals.
type keyForm uint8

// sections are the head's sections after the directory (BINARY.md §5.5-§5.7): the key column in its form, the order, the retired bits (kind 3), the package functions' row (flag bit 0).
type sections struct {
	form           keyForm
	keyed          bool
	keys           [][]byte
	order          []int
	retired        []byte
	fns            []byte
	hasRet, hasFns bool
}

// secPlaced is where the sections went: the key column, the package functions' rowEnd and row (−1 without them),
// and each padded section's first padding byte, in order.
type secPlaced struct {
	keyAt, fnsAt, fnsRowAt, fnsPad int
	pads                           []int
}

// at is p moved by off.
func (p secPlaced) at(off int) secPlaced {
	out := secPlaced{
		keyAt: off + p.keyAt, fnsAt: shifted(p.fnsAt, off), fnsRowAt: shifted(p.fnsRowAt, off),
		fnsPad: shifted(p.fnsPad, off),
	}
	for _, x := range p.pads {
		out.pads = append(out.pads, off+x)
	}
	return out
}

// shifted is x moved by off, −1 kept.
func shifted(x, off int) int {
	if x < 0 {
		return x
	}
	return x + off
}

// reader reads a section's bytes, failing once past them.
type reader struct {
	b   []byte
	pos int
	bad bool
}

func (r *reader) take(n int) []byte {
	if n < 0 || r.pos+n > len(r.b) {
		r.bad = true
		return nil
	}
	r.pos += n
	return r.b[r.pos-n : r.pos]
}

func (r *reader) u32() int {
	b := r.take(u32Bytes)
	if b == nil {
		return 0
	}
	return int(binary.LittleEndian.Uint32(b))
}

// pad skips to the next multiple of 8: the sections start at one (BINARY.md §5.2).
func (r *reader) pad() { r.take(pad8(r.pos) - r.pos) }

// parseSections cuts the head's sections of a file of kind, R rows and flags, its keys in form.
func parseSections(mid []byte, kind, rows int, flags byte, form keyForm) (*sections, error) {
	s := &sections{
		form: form, keyed: kind >= binwire.KindKeyed, hasRet: kind == binwire.KindTable,
		hasFns: flags&binwire.FlagFns != 0,
	}
	r := &reader{b: mid}
	if s.keyed {
		s.keys = readKeys(r, form, rows)
		for range rows {
			s.order = append(s.order, r.u32())
		}
		r.pad()
	}
	if s.hasRet {
		s.retired = slices.Clone(r.take((rows + bitsPerByte - 1) / bitsPerByte))
		r.pad()
	}
	if s.hasFns {
		s.fns = slices.Clone(r.take(r.u32()))
		r.pad()
	}
	if r.bad || r.pos != len(mid) {
		return nil, errSections
	}
	return s, nil
}

// readKeys reads a key column of rows keys in form, then its padding.
func readKeys(r *reader, form keyForm, rows int) [][]byte {
	var keys [][]byte
	if form == keyString {
		ends := make([]int, rows)
		for i := range ends {
			ends[i] = r.u32()
		}
		prev := 0
		for _, end := range ends {
			keys = append(keys, slices.Clone(r.take(end-prev)))
			prev = end
		}
	} else {
		for range rows {
			keys = append(keys, slices.Clone(r.take(keyWidths[form])))
		}
	}
	r.pad()
	return keys
}

// clone is a copy of s that shares no slice with it; nil for nil.
func (s *sections) clone() *sections {
	if s == nil {
		return nil
	}
	c := *s
	c.keys = nil
	for _, k := range s.keys {
		c.keys = append(c.keys, slices.Clone(k))
	}
	c.order, c.retired, c.fns = slices.Clone(s.order), slices.Clone(s.retired), slices.Clone(s.fns)
	return &c
}

// write is the sections' bytes, each padded, and where each went from their first byte.
func (s *sections) write() ([]byte, secPlaced) {
	p := secPlaced{fnsAt: -1, fnsRowAt: -1, fnsPad: -1}
	var b []byte
	if s.keyed {
		b = s.appendKeys(b, &p)
		for _, o := range s.order {
			b = binary.LittleEndian.AppendUint32(b, word(o))
		}
		b = p.padded(b)
	}
	if s.hasRet {
		b = p.padded(append(b, s.retired...))
	}
	if s.hasFns {
		p.fnsAt = len(b)
		b = binary.LittleEndian.AppendUint32(b, word(len(s.fns)))
		p.fnsRowAt = len(b)
		b = append(b, s.fns...)
		if pad8(len(b)) > len(b) {
			p.fnsPad = len(b)
		}
		b = p.padded(b)
	}
	return b, p
}

// appendKeys writes the key column: String keys as their keyEnds then their bytes, other keys as written.
func (s *sections) appendKeys(b []byte, p *secPlaced) []byte {
	if s.form == keyString {
		end := 0
		for _, k := range s.keys {
			end += len(k)
			b = binary.LittleEndian.AppendUint32(b, word(end))
		}
	}
	for _, k := range s.keys {
		b = append(b, k...)
	}
	return p.padded(b)
}

// padded pads b to a multiple of 8, noting its first padding byte when there is one.
func (p *secPlaced) padded(b []byte) []byte {
	if pad8(len(b)) > len(b) {
		p.pads = append(p.pads, len(b))
	}
	return zeroPad(b)
}
