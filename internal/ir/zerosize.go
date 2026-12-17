package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// ZeroSize reports a type whose values the binary encoding writes in no byte, which a list may not hold (BINARY.md §4.7, §4.13; E8151 zeroSize; DECISIONS 694): a record or case type whose non-input fields and stored results, a lookup's cells included, are all non-optional, not Bool and zero-size (writesNothing); a record with no field is one. A record or case met again while it is judged counts as zero-size, so that its other parts decide and a recursive type, through a field or a stored result, terminates.
func ZeroSize(t *TypeRef) bool {
	return zeroSize(t, map[any]bool{})
}

// zeroSize is ZeroSize with the records and cases met so far.
func zeroSize(t *TypeRef, met map[any]bool) bool {
	class := sizedClass(t)
	if class == nil {
		return false
	}
	if met[class] {
		return true
	}
	met[class] = true
	fields, fns := classBody(class)
	for _, f := range fields {
		if f.Input == nil && (f.Optional || !zeroSize(&f.Type, met)) {
			return false
		}
	}
	for _, fn := range fns {
		if isStoredFn(fn) && !writesNothing(fn, met) {
			return false
		}
	}
	return true
}

// sizedClass is the record or case t names, the only types that can be zero-size; nil for any other.
func sizedClass(t *TypeRef) any {
	if t == nil {
		return nil
	}
	if r, ok := t.Named.(*Record); ok && t.Kind == types.Record {
		return r
	}
	if t.Kind == types.Case && t.Case != nil {
		return t.Case
	}
	return nil
}

// isStoredFn reports a stored export fn, a precomputed one or a lookup, never a translated one (WIRE.md §5.11).
func isStoredFn(fn *ExportFn) bool { return fn.Kind != FnTranslated }

// writesNothing reports a stored fn that writes no byte (BINARY.md §4.5, §4.12; DECISIONS 694): a lookup with a ref or an integer parameter writes that parameter's count, so never; one of enums and Bools only, when it has no cell; else when its result is zero-size.
func writesNothing(fn *ExportFn, met map[any]bool) bool {
	switch {
	case fn.Kind == FnLookup && slices.ContainsFunc(fn.Params, countedParam):
		return false
	case noCell(fn):
		return true
	}
	return zeroSize(&fn.Result, met)
}

// countedParam reports a lookup parameter whose domain the encoding writes with a count: a ref's keys, an integer's first value and count (BINARY.md §4.12).
func countedParam(p *Param) bool { return p.Type.Kind == types.Ref || p.Type.Kind == types.Int }

// noCell reports a lookup one of whose domains is empty, whose table writes no cell (BINARY.md §4.12, DECISIONS 694); a lookup with no Domains has its cells judged.
func noCell(fn *ExportFn) bool {
	return fn.Kind == FnLookup && slices.ContainsFunc(fn.Domains, func(d []value.Value) bool { return len(d) == 0 })
}
