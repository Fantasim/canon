package eval

import "errors"

// errInconsistent is a state the checked program excludes, met during evaluation: a compiler
// bug (API.md ErrInternal, exit 3), never a finding of the program.
var errInconsistent = errors.New("evaluation met a state the checker excludes")

// ErrNotFresh is RecordTests on an evaluator that has evaluated: tests force values afresh (CONFORMANCE.md §6.1).
var ErrNotFresh = errors.New("eval: test calls need a fresh evaluator")

// ErrNoPackage is RecordTests on a package the program does not hold.
var ErrNoPackage = errors.New("eval: no such package")

// errNoWorld is an `expect package` whose world could not be built: the test's Builder is no
// PackageBuilder, its host serves no world, or a value holds a node no let holds.
var errNoWorld = errors.New("eval: expect package built no world")

// Why Method gave no value (API.md N2, X2); a cancelled run gives the context's error.
var (
	ErrNotRunnable    = errors.New("eval: not a sound method without parameters on a record")
	ErrMethodBudget   = errors.New("eval: the method's free run reached the budget's size")
	ErrMethodFailed   = errors.New("eval: the method's run stopped at a finding or a poisoned value")
	ErrMethodInternal = errors.New("eval: the method's run met an internal error")
)
