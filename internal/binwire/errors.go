package binwire

import (
	"errors"
	"fmt"
)

// Encode refuses what stage E refuses before it (E8151) and a value unlike its type.
var (
	ErrNoForm   = errors.New("binwire: no binary form for this type")
	ErrInternal = errors.New("binwire: internal error")
)

// Limit names the limit of BINARY.md §7 a value passes (E8155).
type Limit uint8

// The limits of BINARY.md §5.3 and §7, E8155's variants.
const (
	LimitFile Limit = iota
	LimitCount
	LimitDepth
	LimitSchema
)

// limitNames are E8155's variants, for LimitError's text.
var limitNames = [...]string{LimitFile: "fileSize", LimitCount: "count", LimitDepth: "depth", LimitSchema: "schema"}

// LimitError is a value past a limit of the binary encoding (BINARY.md §5.3, §7): N against Max at Path.
type LimitError struct {
	What   Limit
	N, Max int64
	Path   string
}

func (e *LimitError) Error() string {
	return fmt.Sprintf(fmtLimit, limitNames[e.What], e.Path, e.N, e.Max)
}

// The texts of Encode's Go errors.
const (
	fmtLimit    = "binwire: %s limit at %s: %d past %d"
	fmtAt       = "%w: %s"
	fmtWrap     = "%w: %w"
	fmtKind     = "%w: kind %d"
	fmtValue    = "%w: %T for kind %d"
	fmtCount    = "%w: %d values for %d"
	whyFns      = "package functions given for a value that does not carry them"
	whySchema   = "schema identifier not a generated-file marker"
	whyEntry    = "a discriminant path crosses a ref the package cannot resolve"
	whyArm      = "the discriminant's arm does not fit the value"
	whyMember   = "no discriminant member"
	whyRange    = "a number outside its type"
	whyText     = "a string that is not UTF-8"
	whyCode     = "a key that is no code of its coded table"
	whyKeys     = "two rows with one key"
	whyDomain   = "a lookup domain the format cannot write"
	whyStored   = "stored results unlike the record's stored functions"
	whyInput    = "no value or no package to encode"
	whyBinder   = "a dependent-map key read with another dependent map's key in scope"
	whyZeroSize = "a list of a zero-size type"
	whyValue    = "no value to decode against"
)
