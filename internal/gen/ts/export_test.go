package tsgen

import "errors"

// DeclPattern is the pattern that splits the helper texts into units, for the external tests.
const DeclPattern = declPattern

// DocCommentText is the doc comment of a doc text at no indent, as gen/ts writes it.
func DocCommentText(doc string) string { return docComment("", doc) }

// PureCall is the bundler directive that precedes a top-level construction (CODEGEN.md §2.5 T22).
const PureCall = pureCall

// ErrNotFinite is a float written at a slot that holds no such value, ErrUnsupported a construct this generator does not emit, for the external tests.
var ErrNotFinite, ErrUnsupported = errNotFinite, errUnsupported

// NotFiniteAt is the item a notFiniteError in err names, and whether err holds one.
func NotFiniteAt(err error) (at string, ok bool) {
	var e *notFiniteError
	if !errors.As(err, &e) {
		return "", false
	}
	return e.at, true
}
