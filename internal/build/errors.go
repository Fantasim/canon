package build

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrUnknownLayer is a layer name no loaded package has a file for (API.md O4).
	ErrUnknownLayer = errors.New("unknown layer")
	// ErrLoad is a load form or option the load package does not read yet (DECISIONS 196).
	ErrLoad = errors.New("load is not supported by this compiler yet")
	// ErrInternal is a compiler bug met by a build: the evaluator's, a stage's or a placement's.
	ErrInternal    = errors.New("internal compiler error")
	ErrNotSelected = errors.New("a view model of a package the analysis did not select")
	// ErrReadOnly is a build that must write through a file system without WriteFS's methods.
	ErrReadOnly = errors.New("the project's file system cannot be written")
	// ErrNotConsumerRoot and ErrOnlyRootAdopt refuse a BuildOptions.OnlyRoot (DECISIONS 343).
	ErrNotConsumerRoot = errors.New("--only-root names no consumer root of the project")
	ErrOnlyRootAdopt   = errors.New("--only-root cannot adopt a file")
	// ErrStale is a build whose sources changed between its snapshot and its writer locks (DECISIONS 352).
	ErrStale = errors.New("sources changed while the build ran")

	// ErrBadFile is a file `canon decode` cannot take: it has no place, cannot be stat'ed or read, or is a directory (CLI.md §3.20, a usage error).
	ErrBadFile = errors.New("the file cannot be read")

	errNoPlace       = errors.New("the name has no place on disk")
	errIsDir         = errors.New("it is a directory")
	errNoProgram     = errors.New("the checker returned no program")
	errLinkLoop      = errors.New("too many levels of symbolic links")
	errNoLoadSite    = errors.New("a forced load expression is in no file of the program")
	errTwoCounts     = errors.New("the evaluator cannot spend the folder's step counter")
	errRootMissing   = errors.New("the root's directory does not exist, and canon never creates a root outside the project")
	errRenameSources = errors.New("a directory holding a package's sources would be renamed")
)

// internalError is a build's ErrInternal, its text the cause's alone (API.md §15 X1).
type internalError struct {
	cause error
}

func (e *internalError) Error() string { return e.cause.Error() }

func (e *internalError) Unwrap() []error { return []error{ErrInternal, e.cause} }

func internal(cause error) error {
	return &internalError{cause: cause}
}

// StaleError is ErrStale naming the files that changed, display paths in byte order (DECISIONS 352).
type StaleError struct {
	Files []string
}

func (e *StaleError) Error() string {
	return fmt.Sprintf(fmtStale, ErrStale, strings.Join(e.Files, listJoin))
}

// Unwrap is ErrStale.
func (e *StaleError) Unwrap() error { return ErrStale }
