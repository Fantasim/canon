package clayout

import "fmt"

// encoder writes every column of a package as its arrays (CL-06): strings placed in the pool, each
// segment's bitmaps shared (CL-07), and a choice that overrides the chooser's where valid (nil for none).
type encoder struct {
	pool  *Pool
	force *choice
}

// value writes every segment of v, drops what CL-10's masks replaced, then computes v's lookups.
func (e *encoder) value(v *Value) {
	for _, s := range v.Segments {
		if !s.dropped {
			e.segment(v, s)
		}
	}
	prune(v)
	e.lookups(v)
}

// segment writes s's columns in column order, the first column with a bitmap paying for it (CL-07, CL-21).
func (e *encoder) segment(v *Value, s *Segment) {
	sh := &shared{}
	for i, c := range s.Columns {
		if c.Role == RoleEnds {
			s.Columns[i] = e.list(v, s.Position, c, sh)
			continue
		}
		e.column(s.Position, c, sh)
	}
}

// arrayName names an array of column c at position.
func arrayName(position string, c *Column, what string) string {
	return fmt.Sprintf(fmtArray, position, c.Path, c.Role, what)
}

// column writes c in the chosen form and coding: its dictionary, its bitmap, its rank directory, its codes (CL-06).
func (e *encoder) column(position string, c *Column, sh *shared) {
	if c.Kind == CellString {
		e.pool.place(c)
	}
	st := newStats(c.cells, c.signed)
	ch, cd, _ := st.choose(st.coders(c), sh, c.Elem, e.force)
	c.Form, c.Coding, c.Arrays, c.Dict = ch.form, ch.coding, nil, 0
	if c.Elem == ElemFloat || c.Elem == ElemFloat32 {
		c.Elem = floatElem(c.Kind, cd)
	}
	if st.k() == 0 {
		return
	}
	streams, dicts := st.streams(cd, c.Kind, ch.form)
	for i, d := range dicts {
		d.Name = arrayName(position, c, dictNames[d.Kind])
		c.Arrays, c.Dict = append(c.Arrays, d), dicts[i].Count
	}
	if bitmapForms[ch.form] {
		c.Arrays = append(c.Arrays, sh.bitmap(arrayName(position, c, nameBitmap), st.presence, st.n))
	}
	if ch.form == FormBitmapRank {
		c.Arrays = append(c.Arrays, sh.rank(arrayName(position, c, nameRank), st.presence, st.k()))
	}
	if c.Elem == ElemBool && ch == (choice{FormDense, CodingFOR}) {
		a := sh.bitmap(arrayName(position, c, nameCodes), st.values(), st.n)
		a.Base = st.lo
		c.Arrays = append(c.Arrays, a)
		return
	}
	for i, s := range streams {
		a := st.materialize(s, ch.form, i == 0)
		a.Name = arrayName(position, c, s.what)
		c.Arrays = append(c.Arrays, a)
	}
}

// floatElem is what a float column's getter reads: a 4-byte array for a Float32, or a Float whose every
// value is exactly a binary32 (CL-06), else an 8-byte one.
func floatElem(kind CellKind, cd *coder) Elem {
	if kind == CellFloat32 || cd.raw == float32Bytes || cd.entry == float32Bytes {
		return ElemFloat32
	}
	return ElemFloat
}

// coders are the codings c's kind allows; a column of no present cell takes the constant form alone.
func (st *stats) coders(c *Column) []coder {
	switch {
	case st.k() == 0:
		return []coder{{id: literalCodings[c.Kind], literal: true}}
	case c.Kind == CellFloat32 || c.Kind == CellFloat64:
		return st.floatCoders(c.Kind)
	case c.Kind == CellString:
		return st.stringCoders()
	}
	return st.codeCoders(c)
}

// bitmap is a bitmap array of n rows: emitted the first time, else reading the first equal one (CL-07).
func (s *shared) bitmap(name string, words []uint64, n int) *Array {
	a := &Array{Name: name, Kind: ArrayBitmap, Width: bitsPerWord, Count: n, Words: words}
	if m := s.emit(words, name); m.bitmap != name {
		a.Shares = m.bitmap
	}
	return a
}

// emit is the shared bitmap equal to words, recorded under name when it is the first.
func (s *shared) emit(words []uint64, name string) *sharedMap {
	if m := s.find(words); m != nil {
		return m
	}
	m := &sharedMap{words: words, bitmap: name}
	s.maps = append(s.maps, m)
	return m
}

// rank is the rank directory of an emitted bitmap: emitted with its first use, else shared (CL-06's R).
func (s *shared) rank(name string, words []uint64, k int) *Array {
	a := rankWords(words, k)
	a.Name = name
	m := s.find(words)
	if m.rank != "" {
		a.Shares = m.rank
		return a
	}
	m.rank = name
	return a
}

// note records the bitmap (and rank) a dry run's choice emits, as column would.
func (s *shared) note(ch choice, words []uint64) {
	if !bitmapForms[ch.form] && ch.form != FormSparseEnds {
		return
	}
	m := s.emit(words, nameBitmap)
	if ch.form == FormBitmapRank || ch.form == FormSparseEnds {
		m.rank = nameRank
	}
}

// prune drops the segments CL-10's masks replaced and renumbers the columns that point at segments.
func prune(v *Value) {
	var kept []*Segment
	at := make([]int, len(v.Segments))
	for i, s := range v.Segments {
		at[i] = len(kept)
		if !s.dropped {
			kept = append(kept, s)
		}
	}
	if len(kept) == len(v.Segments) {
		return
	}
	v.Segments = kept
	for _, s := range kept {
		for _, c := range s.Columns {
			if c.Segment >= 0 {
				c.Segment = at[c.Segment]
			}
		}
	}
}
