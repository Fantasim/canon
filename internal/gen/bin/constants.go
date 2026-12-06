package bingen

import "github.com/fantasim/canonlang/internal/types"

// ext is the extension of every file written (WIRE.md §8.6).
const ext = types.BinaryDataExt

// The wrapping of this package's errors.
const (
	fmtNamed    = "%w: %s"
	fmtPackage  = "%w: public values of %s"
	fmtContext  = "%s: %w"
	fmtInternal = "%w: %s: %w"
)
