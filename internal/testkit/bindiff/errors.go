package bindiff

import "errors"

// The Go errors of the package: a file whose framing it cannot cut, a good file Hostile cannot start from, a driver that failed or broke the protocol (ADR-0028 §9.6 Decision 1), results that do not pair up, a snapshot Snapshot cannot judge.
var (
	errFraming   = errors.New("bindiff: the file's framing does not hold")
	errVerdict   = errors.New("bindiff: binwire.Verdict failed with a Go error that is no refusal")
	ErrNotGood   = errors.New("bindiff: not a good file of the value")
	ErrDriver    = errors.New("bindiff: the driver failed")
	ErrProtocol  = errors.New("bindiff: the driver broke the protocol")
	ErrUnpaired  = errors.New("bindiff: results of other files")
	ErrRequest   = errors.New("bindiff: a request the protocol cannot carry")
	ErrChained   = errors.New("bindiff: a value of the snapshot is keyed by a ref into another of its values, one with no codes")
	errSections  = errors.New("bindiff: the head's sections do not hold")
	errNoPackage = errors.New("bindiff: no package")
)

// The texts the errors above are wrapped with.
const (
	whyLine     = "a line before its `==` line"
	whyStatus   = "no `OK` or `ERR` line"
	whyAfterErr = "a line after an `ERR` line"
	whyAlloc    = "no `alloc <bytes>` line"
	whyEnd      = "a line without its newline"
	whyCount    = "%d blocks for %d files"
	whyPath     = "block %d is %q, want %q"
	whyStderr   = "%w: %w: %s\nstdout: %s"
	whyOutput   = "%w\nstdout: %s\nstderr: %s"
	whyWrap     = "%w: %w"
	whyQuoted   = "%q"
	whyWrapText = "%w: %s"
)
