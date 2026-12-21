package clayout

import "errors"

// What Layout refuses: a value the IR should never hold, never a finding.
var (
	ErrValue  = errors.New("clayout: value does not fit its type")
	ErrKind   = errors.New("clayout: type of no baked kind")
	ErrBranch = errors.New("clayout: dependent value selects no branch")
	ErrCycle  = errors.New("clayout: class holds itself outside the class graph")
)

// What a refusal names.
const (
	whyCase   = "no case of its variant"
	whyDomain = "a lookup without finite domains"
	whyCells  = "a lookup's cells"
	whyRef    = "a ref key of no key type"
	whyNamed  = "a named type of no declaration"
	whyEntry  = "a ref key no entry holds"
	whyDefine = "a define key its table lacks"
)
