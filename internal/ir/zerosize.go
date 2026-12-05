package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// ZeroSize reports a type whose values the binary encoding writes in no byte, which a list may not hold (BINARY.md §4.7, §4.13; E8151 zeroSize): a record or case type with no stored function whose non-input fields are all non-optional, not Bool and zero-size; a record with no field is one. A record or case met again while it is judged counts as zero-size, so that its other fields decide and a recursive type terminates.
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
	if slices.ContainsFunc(fns, isStoredFn) {
		return false
	}
	for _, f := range fields {
		if f.Input == nil && (f.Optional || f.Type.Kind == types.Bool || !zeroSize(&f.Type, met)) {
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
