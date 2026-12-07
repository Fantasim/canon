package bindiff

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// item is one line of a good file's listing (binwire.Listing): its offset and length, its value path, what it is.
type item struct {
	at, n      int
	path, what string
}

// parseListing reads a listing's item lines (binwire.Listing: `<offset>  <bytes>  <path>: <what>`), each item's
// length the distance to the next, the last one's to the file's size.
func parseListing(text []byte, size int) []item {
	lines := strings.Split(strings.TrimSuffix(string(text), lineEnd), lineEnd)
	var out []item
	for _, l := range lines[1:] {
		parts := strings.SplitN(l, listSep, listParts)
		at, err := strconv.ParseInt(parts[0], hexBase, intBits)
		if err != nil || len(parts) < listParts {
			continue
		}
		path, what, _ := strings.Cut(parts[listParts-1], pathSep)
		out = append(out, item{at: int(at), path: path, what: what})
	}
	for i := range out {
		end := size
		if i+1 < len(out) {
			end = out[i+1].at
		}
		out[i].n = end - out[i].at
	}
	return out
}

// formOf is the key column's form the listing shows (BINARY.md §5.5): its first item a keyEnd for String keys, else an 8-byte key for integers and codes, a 4-byte one for enum ordinals; String when the column is empty.
func formOf(items []item) keyForm {
	i := slices.IndexFunc(items, func(it item) bool { return strings.HasPrefix(it.what, whatKey) })
	switch {
	case i < 0 || items[i].what != whatKey:
		return keyString
	case items[i].n == u64Bytes:
		return keyWide
	}
	return keyEnum
}

// literalsOf are the literals of every literal union v's type reaches, in the order a walk meets them.
func literalsOf(v *ir.Value) []string {
	w := &litWalk{seen: map[any]bool{}}
	w.typ(&v.Type)
	return w.out
}

// litWalk walks types once per named type.
type litWalk struct {
	seen map[any]bool
	out  []string
}

func (w *litWalk) typ(t *ir.TypeRef) {
	if t == nil {
		return
	}
	for _, l := range t.Literals {
		if !slices.Contains(w.out, l) {
			w.out = append(w.out, l)
		}
	}
	w.typ(t.Elem)
	w.typ(t.Key)
	if t.Case != nil {
		w.class(t.Case.Fields, t.Case.Methods)
	}
	if t.Named != nil && !w.seen[t.Named] {
		w.seen[t.Named] = true
		w.named(t.Named)
	}
}

func (w *litWalk) named(n ir.Type) {
	switch x := n.(type) {
	case *ir.Record:
		w.class(x.Fields, x.Methods)
	case *ir.Variant:
		for _, c := range x.Cases {
			w.class(c.Fields, c.Methods)
		}
	case *ir.Dependent:
		for _, b := range x.Branches {
			w.typ(&b.Type)
		}
	}
}

func (w *litWalk) class(fields []*ir.Field, fns []*ir.ExportFn) {
	for _, f := range fields {
		w.typ(&f.Type)
	}
	for _, fn := range fns {
		w.typ(&fn.Result)
	}
}

// slot is one item of a row the item operators change: its index in the listing, its row (fnsLoc for the package
// functions' row), its offset in that row's bytes, and the range of the listing's items in that row.
type slot struct {
	h        *hostile
	i        int
	it       item
	loc, rel int
	row      []byte
	lo, hi   int
}

// itemCandidates are the item operators applied to the first itemsPerRow items of each of the file's first rows and of its package functions' row (BINARY.md §6.3's items; ADR-0028 §9.2's row files).
func (h *hostile) itemCandidates() []candidate {
	var out []candidate
	seen := map[int]int{}
	for i, it := range h.items {
		loc, start, ok := h.locate(it)
		if !ok || seen[loc] == itemsPerRow {
			continue
		}
		seen[loc]++
		row := *h.base.rowOf(loc)
		s := slot{h: h, i: i, it: it, loc: loc, rel: it.at - start, row: row, lo: h.itemAt(start), hi: h.itemAt(start + len(row))}
		for _, op := range itemOps {
			out = append(out, op(s)...)
		}
	}
	return out
}

// locate is the row holding it, among the first itemRows rows and the package functions' row, and that row's first
// byte in the file.
func (h *hostile) locate(it item) (int, int, bool) {
	if at := h.pl.sec.fnsRowAt; h.base.sec != nil && h.base.sec.hasFns && within(it, at, len(h.base.sec.fns)) {
		return fnsLoc, at, true
	}
	for j, at := range h.pl.rowAt[:min(len(h.pl.rowAt), itemRows)] {
		if within(it, at, len(h.base.rows[j])) {
			return j, at, true
		}
	}
	return 0, 0, false
}

// itemAt is the index of the listing's first item at or past offset at.
func (h *hostile) itemAt(at int) int {
	i, _ := slices.BinarySearchFunc(h.items, at, func(it item, at int) int { return it.at - at })
	return i
}

// within reports an item inside the n bytes from at.
func within(it item, at, n int) bool { return it.at >= at && it.at+it.n <= at+n && it.n > 0 }

// rowOf is the row at loc: the package functions' row for fnsLoc.
func (m *model) rowOf(loc int) *[]byte {
	if loc == fnsLoc {
		if m.sec == nil || !m.sec.hasFns {
			return nil
		}
		return &m.sec.fns
	}
	if loc >= len(m.rows) {
		return nil
	}
	return &m.rows[loc]
}

// replace is the candidate writing with over n bytes from at of s's row, its framing fixed.
func (s slot) replace(name string, at, n int, with []byte) candidate {
	loc := s.loc
	edit := func(m *model) bool {
		row := m.rowOf(loc)
		if row == nil || at+n > len(*row) {
			return false
		}
		*row = slices.Concat((*row)[:at], with, (*row)[at+n:])
		return true
	}
	if loc == fnsLoc {
		name += dot + opFnsRow
	}
	return candidate{name: name, edit: edit, row: loc + 1, at: at}
}

// bytesOf are the bytes of s's item.
func (s slot) bytesOf() []byte { return s.row[s.rel : s.rel+s.it.n] }

// span is the range of the listing's items under path in s's row (path itself and every item below it), its first
// and last item's indexes; false when none is.
func (s slot) span(path string) (int, int, bool) {
	start := slices.IndexFunc(s.h.items[s.lo:s.hi], func(it item) bool { return under(it.path, path) })
	if start < 0 {
		return 0, 0, false
	}
	return s.lo + start, s.spanFrom(s.lo + start), true
}

// spanFrom is the last of the row's items from j on that lie at or below item j's path.
func (s slot) spanFrom(j int) int {
	end := j
	for end+1 < s.hi && under(s.h.items[end+1].path, s.h.items[j].path) {
		end++
	}
	return end
}

// under reports a path at or below path: path, then a field, an element or a map's key or value step.
func under(p, path string) bool {
	if !strings.HasPrefix(p, path) {
		return false
	}
	rest := p[len(path):]
	return rest == "" || strings.ContainsRune(pathSteps, rune(rest[0]))
}

// bytesIn are the bytes of items from to to of s's row, and their first byte in it; false when they leave the row.
func (s slot) bytesIn(from, to int) ([]byte, int, bool) {
	at := s.it.at - s.rel
	lo, hi := s.h.items[from].at-at, s.h.items[to].at+s.h.items[to].n-at
	if lo < 0 || hi > len(s.row) || lo > hi {
		return nil, 0, false
	}
	return s.row[lo:hi], lo, true
}
