package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// resultsOf are, by kind, the stored results the binary encoding writes in a value besides its wire parts: a record's, a case's or every case of a variant's stored export fns, each result in the body or as a lookup's cells (BINARY.md §4.5, §4.12); nil for a kind that has none.
var resultsOf [types.Error + 1]func(*stage, types.Type) []types.Type

func init() {
	resultsOf[types.Record], resultsOf[types.Case], resultsOf[types.Variant] = (*stage).classResults, (*stage).classResults, (*stage).variantResults
}

// checkZeroSize is E8151 `zeroSize`, once per value emit bin writes: no list of a zero-size record (ZeroSize) wherever the encoding writes one, and, in the package's `$fns` carrier, none in a package fn's result (BINARY.md §4.7, §4.13, §5.7; WIRE.md §8.6). The finding names the first such list.
func (s *stage) checkZeroSize(u *unit, es *emitSite) {
	for _, v := range selectedValues(u, es.e) {
		seen := map[types.Type]bool{}
		found := s.zeroFind(v.t, seen)
		if found == nil && v.v.Name == u.p.FnsValue {
			found = s.zeroFindIn(s.storedResults(u.p.Fns), seen)
		}
		if found != nil {
			u.report(diag.E8151.AtZeroSize(v.span().span(), v.v.Name, found))
		}
	}
}

// zeroFind is the first list in t whose element type is zero-size, through every position the encoding writes: the fields, elements, keys, values and dependent arms of wireParts, and the stored results of resultsOf; nil when there is none. A type met again is not walked again.
func (s *stage) zeroFind(t types.Type, seen map[types.Type]bool) types.Type {
	b := t.Base()
	if seen[b] {
		return nil
	}
	seen[b] = true
	if l, ok := b.(*types.ListType); ok && s.zeroElem(l.Elem) {
		return t
	}
	parts := wireParts(b)
	if results := resultsOf[b.Kind()]; results != nil {
		parts = slices.Concat(parts, results(s, b))
	}
	return s.zeroFindIn(parts, seen)
}

// zeroFindIn is zeroFind of each of ts in order, the first found.
func (s *stage) zeroFindIn(ts []types.Type, seen map[types.Type]bool) types.Type {
	for _, t := range ts {
		if found := s.zeroFind(t, seen); found != nil {
			return found
		}
	}
	return nil
}

// zeroElem reports a zero-size list element type: only a record or a case can be one (ZeroSize).
func (s *stage) zeroElem(elem types.Type) bool {
	k := elem.Base().Kind()
	return (k == types.Record || k == types.Case) && ZeroSize(s.refPtr(elem))
}

// classResults are the stored results of a record's or a case's export fns.
func (s *stage) classResults(b types.Type) []types.Type {
	_, fns := classBody(s.declOf(b))
	return s.storedResults(fns)
}

// variantResults are the stored results of the export fns of every case of a variant.
func (s *stage) variantResults(b types.Type) []types.Type {
	v, _ := s.named[b].(*Variant)
	if v == nil {
		return nil
	}
	var out []types.Type
	for _, c := range v.Cases {
		out = append(out, s.storedResults(c.Methods)...)
	}
	return out
}

// storedResults are the result types of the stored fns of fns, in order (isStoredFn: a translated fn writes nothing; noCell: a lookup with no cell writes no result).
func (s *stage) storedResults(fns []*ExportFn) []types.Type {
	var out []types.Type
	for _, fn := range fns {
		if site := s.fnObjs[fn]; site != nil && site.sig != nil && site.sig.Result != nil && isStoredFn(fn) && !noCell(fn) {
			out = append(out, site.sig.Result)
		}
	}
	return out
}
