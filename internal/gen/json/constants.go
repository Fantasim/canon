package jsongen

// The wrapping of this package's errors.
const (
	fmtNamed   = "%w: %s"
	fmtContext = "%s: %w"
	fmtCount   = "%w: %q with %d values"
	fmtFile    = "%w: %s written to %s"
	fmtWrapped = "%w: %w"
	fmtSchema  = "%w: %s, the file has %s"
)
