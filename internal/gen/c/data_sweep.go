package cgen

import (
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// sweep is a collection being stepped over, a handle given its places as they are met when lv names one (ADR-0031 §4.4's table; CODEGEN.md §8a.12 CBS-06).
type sweep struct {
	r     *reader
	w     *writer
	depth int
	lv    string
}

// skipCollection steps over a collection: through a function of its own where the collections nested in it, itself among them, are a multiple of binNestLevels and no value of the cycle being written is in it, so that what steps over many levels, as the accessors to each one do, writes a few.
func skipCollection(r *reader, w *writer, depth int, t *ir.TypeRef) {
	if nestLevels(t)%binNestLevels != 0 || r.steps.holds(t) {
		(&sweep{r: r, w: w, depth: depth}).collection(t)
		return
	}
	name := r.nestSkipper(t)
	w.text(depth, r.checked(fmt.Sprintf(binSkipCallFormat, name, r.pass(name))))
}

// nestLevels is the most collections one in another that a value of type t is, outside any class.
func nestLevels(t *ir.TypeRef) int {
	if classOf(t) != nil {
		return 0
	}
	most := 0
	for _, part := range inner(t) {
		most = max(most, nestLevels(part))
	}
	if containedKinds[t.Kind] {
		most++
	}
	return most
}

// nestSkipper is the function stepping over collection t, written once.
func (r *reader) nestSkipper(t *ir.TypeRef) string {
	key := fnKey{word: binStemNest, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	name := r.name(binStemNest)
	r.made[key] = name
	var body writer
	r.apart(binLeaveFalse, func() { (&sweep{r: r, w: &body, depth: 1}).collection(t) })
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binSkipText, name, r.levelled(name, body.String()), body.String()))
	return name
}

// loadCollection steps over a collection and gives its handle its places.
func loadCollection(f *fill, depth int, lv string, t *ir.TypeRef) {
	(&sweep{r: f.r, w: &f.w, depth: depth, lv: lv}).collection(t)
}

// collection steps over a list or a keyed list, whose handle starts at its elements, or a map or a table field, whose handle starts at its keys, or its retired bits, and tells where its values start.
func (s *sweep) collection(t *ir.TypeRef) {
	n := fmt.Sprintf(freshFormat, nestedVar, s.depth)
	s.w.text(s.depth, blockOpen)
	s.depth++
	s.w.line(s.depth, declFormat, countType, n)
	s.w.text(s.depth, s.r.checked(fmt.Sprintf(cruntime.BinNextFormat, cruntime.BinNextCount, n)))
	s.start(n)
	if t.Kind == types.List {
		s.run(t.Elem, n)
	} else {
		key := t.Key
		if t.Kind == types.Table {
			key = &ir.TypeRef{Kind: types.String}
			s.r.skipSet(s.w, s.depth, n)
		}
		s.r.skipRun(s.w, s.depth, key, n)
		if s.lv != "" {
			s.w.line(s.depth, "%[1]s.at_ = (uint32_t)(p - %[1]s.p_);", s.lv)
		}
		s.r.skipRun(s.w, s.depth, t.Elem, n)
	}
	s.depth--
	s.w.text(s.depth, blockClose)
}

// start gives the handle its first place and its count.
func (s *sweep) start(n string) {
	if s.lv != "" {
		s.w.line(s.depth, assignFormat, placeOf(s.lv), "p")
		s.w.line(s.depth, assignFormat, fmt.Sprintf(handleCountFormat, s.lv), n)
	}
}

// run steps over the n elements of a list, or a method's cells, whose handle tells where the first one present is.
func (s *sweep) run(t *ir.TypeRef, n string) {
	if s.lv != "" {
		first := zeroRow
		if t.Kind == types.Optional {
			first = fmt.Sprintf(binSetBytesFormat, n)
		}
		s.w.line(s.depth, assignFormat, fmt.Sprintf(handleAtFormat, s.lv), first)
	}
	s.r.skipRun(s.w, s.depth, t, n)
}

// loadCells steps over finite method fn's cells and gives their handle its places.
func (s *sweep) loadCells(fn *ir.ExportFn) {
	n := countText(cellCount(fn))
	s.start(n)
	s.run(&fn.Result, n)
}

// loadMask steps over a list's mask, which read reads, and gives its handle its place, and how many bits it sets as its count.
func (s *sweep) loadMask(read string) {
	s.start(fmt.Sprintf(binMaskCountFormat, read))
	s.w.line(s.depth, assignFormat, fmt.Sprintf(handleAtFormat, s.lv), zeroRow)
}

// skipSet steps over a set of n bits.
func (r *reader) skipSet(w *writer, depth int, n string) {
	w.text(depth, r.passed(fmt.Sprintf(binSetBytesFormat, n)))
}

// skipRun steps over n values of type t written as a list's elements (BINARY.md §4.7): a Bool's bit set, an optional's presence bits and the values there, else each value.
func (r *reader) skipRun(w *writer, depth int, t *ir.TypeRef, n string) {
	switch t.Kind {
	case types.Bool:
		r.skipSet(w, depth, n)
	case types.Optional:
		r.skipSet(w, depth, n)
		if step := r.skip(depth, t.Elem); step != "" {
			r.skipEach(w, depth, t.Elem, r.present("p - "+fmt.Sprintf(binSetBytesFormat, n), n))
		}
	default:
		r.skipEach(w, depth, t, n)
	}
}

// skipEach steps over n values of type t, each written as its own bytes: at once when all have one size.
func (r *reader) skipEach(w *writer, depth int, t *ir.TypeRef, n string) {
	switch t.Kind {
	case types.Bool:
		w.text(depth, r.passed(n))
	case types.Float:
		w.text(depth, r.passed(fmt.Sprintf("(uint64_t)%s * %du", n, width(*t)/bitsPerByte)))
	default:
		words, left, open := r.steps.held(), fmt.Sprintf(freshFormat, indexVar, depth), binLoopText
		if r.steps.holds(t) {
			left, open = r.steps.word(), binStepLoopText
		}
		step := r.skip(depth+1, t)
		r.steps.back(words)
		if step == "" {
			return
		}
		w.textf(depth, open, left, n)
		w.write(step)
		w.text(depth, blockClose)
	}
}
