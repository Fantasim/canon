package cgen

import "errors"

// What Generate refuses: an emit that is no built C emit, a plan with problems stage E reports first, IR no valid
// program gives, and a construct this generator does not write (a list or map constant, another package's type, a
// package fn C writes as a function, a define's value, a finite method's ref or integer parameter).
var (
	ErrEmit      = errors.New("cgen: not a c emit in a built mode")
	ErrNames     = errors.New("cgen: the C name plan has problems")
	errMalformed = errors.New("cgen: malformed IR")
	ErrUnbuilt   = errors.New("cgen: construct not written by this generator")
)

// ErrDataReload is what a data emit's reader is not written for yet (ADR-0031 §9: GEN-C-BINSNAP), wrapped with the value's name.
var ErrDataReload = errors.New("cgen: an @reload data value, whose snapshot is not written yet")

// The texts the errors wrap.
const (
	fmtWrap      = "%w: %s"
	fmtKindOf    = "%w: kind %v"
	fmtForm      = "%w: form %v coding %v at %s"
	fmtValue     = "%w: %s holds %T"
	fmtFloat     = "%w: %v is no binary%d value"
	fmtKind      = "%w: %s of kind %v"
	fmtForeign   = "%w: %s names %s of package %s"
	fmtDefine    = "%w: define %s"
	fmtDefineKey = "%w: define of key %s, which the table's id lacks"
	fmtColumn    = "%w: no column %q of role %d"
)
