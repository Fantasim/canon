package clayout

import (
	"fmt"
	"math/bits"
)

// encodeValue writes every column of v as its arrays, strings placed in the pool.
func (p *Pool) encodeValue(v *Value) {
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			p.encode(s.Position, c)
		}
	}
	if v.Keys != nil {
		p.encode(v.Name, v.Keys)
	}
}

// encode writes column c in its dense form: a presence bitmap when a cell is absent, then its codes, a
// string's offsets and, in a length column, its lengths. LAYOUT-FORMS's chooser takes this seam (CL-06).
func (p *Pool) encode(position string, c *Column) {
	name := func(what string) string { return fmt.Sprintf(fmtArray, position, c.Path, c.Role, what) }
	c.Arrays, c.Form = nil, FormDense
	if c.Kind == CellString {
		for i, x := range c.cells {
			c.cells[i].code, c.cells[i].length = p.offset(x.str), count(len(x.str))
		}
	}
	if bm, absent := bitmap(c.cells); absent {
		c.Form = FormBitmapDense
		c.Arrays = append(c.Arrays, &Array{Name: name(nameBitmap), Kind: ArrayBitmap, Count: len(c.cells), Words: bm})
	}
	switch c.Kind {
	case CellFloat32, CellFloat64:
		a := packed(c.cells, codeOf, true)
		a.Name, a.Kind, a.Width, a.Bytes, a.Words = name(nameFloats), floatKind(c.Kind), 0, nil, floatWords(c.cells)
		c.Arrays = append(c.Arrays, a)
	case CellString:
		a := packed(c.cells, codeOf, true)
		a.Name = name(nameCodes)
		c.Arrays = append(c.Arrays, a)
		if p.Form == LengthColumn {
			l := packed(c.cells, lengthOf, false)
			l.Name, l.Kind = name(nameLength), ArrayLengths
			c.Arrays = append(c.Arrays, l)
		}
	case CellCode:
		a := packed(c.cells, codeOf, false)
		a.Name = name(nameCodes)
		c.Arrays = append(c.Arrays, a)
	}
}

func codeOf(x cell) uint64   { return x.code }
func lengthOf(x cell) uint64 { return x.length }

func floatKind(k CellKind) ArrayKind {
	if k == CellFloat32 {
		return ArrayFloat32
	}
	return ArrayFloat64
}

// floatWords are the raw bits of every row, absent rows 0.
func floatWords(cells []cell) []uint64 {
	out := make([]uint64, len(cells))
	for i, x := range cells {
		if x.present {
			out[i] = x.code
		}
	}
	return out
}

// bitmap is the presence of every row, bit r of word r/64 (CL-07), and whether a row is absent.
func bitmap(cells []cell) ([]uint64, bool) {
	out := make([]uint64, (len(cells)+bitsPerWord-1)/bitsPerWord)
	absent := false
	for r, x := range cells {
		if x.present {
			out[r/bitsPerWord] |= 1 << (r % bitsPerWord)
		}
		absent = absent || !x.present
	}
	return out, absent
}

// packed is the frame of reference of every row's code (from 0 when fromZero), absent rows 0: W(hi − lo)-bit
// codes, a code's least significant bit first (CL-11), with the tail its window reads, or 64-bit words past
// 57 bits (CL-05).
func packed(cells []cell, val func(cell) uint64, fromZero bool) *Array {
	lo, hi, seen := uint64(0), uint64(0), false
	for _, x := range cells {
		if v := val(x); x.present {
			lo, hi, seen = minFirst(lo, v, seen, fromZero), max(hi, v), true
		}
	}
	a := &Array{Kind: ArrayCodes, Base: lo, Count: len(cells), Width: bits.Len64(hi - lo)}
	codes := make([]uint64, len(cells))
	for i, x := range cells {
		if x.present {
			codes[i] = val(x) - lo
		}
	}
	if a.Width > window64Width {
		a.Words = codes
		return a
	}
	a.Bytes = pack(codes, a.Width)
	return a
}

func minFirst(lo, v uint64, seen, fromZero bool) uint64 {
	if fromZero || seen && lo <= v {
		return lo
	}
	return v
}

// pack writes codes of width w from bit 0, code i at bit i·w, bit b of the stream bit b mod 8 of byte b/8.
func pack(codes []uint64, w int) []byte {
	if w == 0 {
		return nil
	}
	tail := window32Tail
	if w > window32Width {
		tail = window64Tail
	}
	out := make([]byte, (len(codes)*w+bitsPerByte-1)/bitsPerByte+tail)
	for i, c := range codes {
		for b := range w {
			if c>>b&1 == 1 {
				at := i*w + b
				out[at/bitsPerByte] |= 1 << (at % bitsPerByte)
			}
		}
	}
	return out
}
