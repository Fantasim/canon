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

// ErrDataLevelState is a recursive type whose reader would not fit the state of a level in its word (CODEGEN.md §8a.12 CBR-07, DECISIONS 784 (3)), wrapped with the type and what takes the bits.
var ErrDataLevelState = errors.New("cgen: a recursive type too large for the state of a level, a word of 32 bits")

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

	fmtLevelState = "%w: %s needs %d, for %d classes on its cycle, a class read in %d functions and %d places to go on from below one"
)

// What a data driver says of a request it does not serve, a file it does not read, and a reader that traps (ADR-0031 §5.2).
const (
	driverUnknownText = "no such value "
	driverModeText    = "no such mode "
	driverNoPathText  = "a request without a path"
	driverUnreadText  = "a file it cannot read"
	driverTrappedText = "the reader trapped"
	driverMemoryText  = "out of memory"
	driverOtherText   = "names no value of the snapshot, or one given before"
	driverMissingText = "no file of another value of its snapshot"
	driverScratchText = "needs more scratch than the driver holds"
	driverLongText    = "a request too long"
	driverFieldText   = "no field of one value to scan"
	driverScanText    = "no rows to scan"
)
