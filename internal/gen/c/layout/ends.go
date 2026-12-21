package clayout

// endsStats are a list column's ends (CL-09): every row's end, the total, and the bitmap of non-empty rows.
type endsStats struct {
	ends     []uint64
	total    uint64
	nonEmpty []uint64
	k        int
}

func newEnds(cells []cell) *endsStats {
	st := &endsStats{ends: make([]uint64, len(cells)), nonEmpty: make([]uint64, wordsFor(len(cells)))}
	begin := uint64(0)
	for r, x := range cells {
		st.ends[r] = x.code
		if x.code > begin {
			st.nonEmpty[r/bitsPerWord] |= 1 << (r % bitsPerWord)
			st.k++
		}
		begin = x.code
	}
	if len(st.ends) > 0 {
		st.total = st.ends[len(st.ends)-1]
	}
	return st
}

// choose is CL-09's fewest bytes: empty everywhere, dense ends, sparse ends, ties in that order; a forced
// form wherever it applies.
func (st *endsStats) choose(sh *shared, force *choice) (Form, uint64) {
	w := width(st.total)
	if st.total == 0 {
		return FormEmpty, 0
	}
	dense := packedCost(len(st.ends), w)
	sparse := sh.bitmapCost(st.nonEmpty) + sh.rankCost(st.nonEmpty, st.k) + packedCost(st.k, w)
	if force != nil && force.form == FormSparseEnds || (force == nil || force.form != FormEnds) && sparse < dense {
		return FormSparseEnds, sparse
	}
	return FormEnds, dense
}

// list writes a collection's ends column, or the mask column of a bits list where CL-10 allows it and it
// holds fewer bytes than the ends and the child segment; the column it keeps is returned.
func (e *encoder) list(v *Value, position string, c *Column, sh *shared) *Column {
	st := newEnds(c.cells)
	form, cost := st.choose(sh, e.force)
	if c.mask != nil && e.maskCost(c.mask, sh) < cost+e.segmentCost(v.Segments[c.Segment]) {
		v.Segments[c.Segment].dropped = true
		e.column(position, c.mask, sh)
		return c.mask
	}
	c.Form, c.Coding, c.Dict, c.Arrays = form, CodingFOR, 0, nil
	w := width(st.total)
	switch form {
	case FormEnds:
		a := packArray(st.ends, w)
		a.Name = arrayName(position, c, nameCodes)
		c.Arrays = append(c.Arrays, a)
	case FormSparseEnds:
		var present []uint64
		for r, end := range st.ends {
			if st.nonEmpty[r/bitsPerWord]>>(r%bitsPerWord)&1 == 1 {
				present = append(present, end)
			}
		}
		a := packArray(present, w)
		a.Name = arrayName(position, c, nameCodes)
		c.Arrays = append(c.Arrays, sh.bitmap(arrayName(position, c, nameBitmap), st.nonEmpty, len(st.ends)),
			sh.rank(arrayName(position, c, nameRank), st.nonEmpty, st.k), a)
	default:
	}
	return c
}

// maskCost is the bytes of a mask column in the segment's bitmaps so far.
func (e *encoder) maskCost(m *Column, sh *shared) uint64 {
	st := newStats(m.cells, false)
	_, _, cost := st.choose(st.coders(m), sh, m.Elem, nil)
	return cost
}

// segmentCost is the bytes s's columns would hold, each chosen in column order with s's own bitmaps.
func (e *encoder) segmentCost(s *Segment) uint64 {
	sh := &shared{}
	total := uint64(0)
	for _, c := range s.Columns {
		if c.Kind == CellString {
			e.pool.place(c)
		}
		st := newStats(c.cells, c.signed)
		ch, _, cost := st.choose(st.coders(c), sh, c.Elem, nil)
		if c.Elem == ElemBool && ch == (choice{FormDense, CodingFOR}) {
			sh.emit(st.values(), nameBitmap)
		} else {
			sh.note(ch, st.presence)
		}
		total += cost
	}
	return total
}
