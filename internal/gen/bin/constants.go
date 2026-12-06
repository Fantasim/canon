package bingen

import "github.com/fantasim/canonlang/internal/types"

// ext is the extension of every file written (WIRE.md §8.6).
const ext = types.BinaryDataExt

// The wrapping of this package's errors.
const (
	fmtNamed    = "%w: %s"
	fmtContext  = "%s: %w"
	fmtWrapped  = "%w: %w"
	fmtDeclared = "%w: %s is not %s"
)
