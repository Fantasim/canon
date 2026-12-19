package ir

import (
	"errors"
	"fmt"
	"regexp"
)

// ErrInternal is a stage-E invariant broken: a translated fn left without a body, and no error reported that explains it (decision 196).
var ErrInternal = errors.New("ir: internal error")

// ErrFingerprint is a type the canon-fp v2 grammar cannot print: a malformed TypeRef or a kind with no wire form (E8151).
var ErrFingerprint = errors.New("ir: type has no canon-fp v2 form")

// ErrEmitValues is an emit whose values list names no public value of the package, or one twice, or a package that declares one twice (WIRE.md §8.1).
var ErrEmitValues = errors.New("ir: values do not select public values once each")

// ErrPattern is a pattern CompilePattern has no automaton for: one outside EVALUATION.md §11.3's portable subset, which check refuses first (E1904).
var ErrPattern = errors.New("ir: pattern outside the portable subset")

// StoredError is a stored export fn without its result, its lookup table or a receiver's instance, which DataMethods and PackageFns cannot write as data (WIRE.md §5.11): an IR stage E never builds.
type StoredError struct {
	Fn string
}

func (e *StoredError) Error() string { return fmt.Sprintf(fmtStored, e.Fn) }

const cppNames, cppByWire, cppCodeAt, cppRows, cppPool = "Names", "ByWire", "CodeAt", "Rows", "Pool" // .gen.cpp tables: an enum's k<E>Names, k<E>ByWire, k<E>CodeAt (CODEGEN.md §5.2), a lookup's k<C><Lookup>Rows (§5.9); a conformance list input's k<Fn><Input>Pool (CONFORMANCE.md §7.2)

// PartLines is the most lines between a generated function's braces, a part's own `return` and call lines included: the budget every target cuts a body that grows with the data's rows or a record's fields to (CODEGEN.md §2.11, DECISIONS 435).
const PartLines = 1000

const (
	fmtUntranslated = "%w: translated fn %s has no body and no finding explains it"
	fmtEndlessChain = "%w: stored fn %s met its own receiver's declaration below its results, though refused as cyclic"
	fmtPatternParse = "%w: %w"
	fmtPatternInst  = "%w: instruction %v has no automaton state"
	fmtNoText       = "%w: package %s: @text fn %s has no value of its result type"
	fmtTextWire     = "%w: package %s: @text fn %s: %w"
	fmtStored       = "ir: export fn without its stored results: %s"
	fmtEmitNamed    = "%w: %s"
	fmtEmitPackage  = "%w: public values of %s"
)

var inputReasons = [...]string{
	InputNotSet:       "not set",
	InputNotValid:     "not a valid %s",
	InputOutsideRange: "outside its refinement range",
	InputNoMatch:      "does not match its pattern",
	InputNotMember:    "not a member of %s",
}

// The reasons an input fails (E8302, E8304).
const (
	InputNotSet InputReason = iota
	InputNotValid
	InputOutsideRange
	InputNoMatch
	InputNotMember
)

// The separator of an input's line and a template's placeholder `{name}`, which failure fills (E8302, E8304).
const (
	inputLineSep          = ": "
	inputFieldPlaceholder = "{%s}"
)

// The problems of a generated Go or C++ name that a plan reports (E8005, E8011, W8006).
const (
	GoCollision GoProblemKind = iota
	GoNotIdentifier
	GoUnexported
	GoOverrideInvalid
	goMacroName
	ShellCollision    // E8005 shell (SHELL.md SH-16)
	ShellNameStart    // E8011 shellName: a name that starts with a digit or is empty (SH-15)
	ShellNameChar     // E8011 derived: a wire name's character outside A-Za-z0-9_ (SH-15)
	ShellReservedName // E8011 shellReserved, per target (SH-17)
)

// Why stage E refuses a string of a bash or env file (SHELL.md SH-25), in SH-25's precedence; shellOK writes it.
const (
	shellOK shellRefusal = iota
	refuseNul
	refuseEmptyKey
	refuseEnvChar
	refuseEnvEnd
	refuseEnvLine
)

// The characters rule B refuses beyond the controls: anywhere, and at an end beside white space (SHELL.md SH-23).
const (
	envRefused    = "\"'`$\\#"
	byteOrderMark = '\ufeff'
)

// The words of the decoders' refinement failures, the same bytes in every target (CODEGEN.md §5.15).
const (
	textLower, textUpper, textExclusive      = "lower bound", "upper bound", "exclusive upper bound"
	textEachElem, textEachKey, textEachValue = "each element of ", "each key of ", "each value of "
	boundBytesText, boundCountText           = "the byte length of ", "the element count of "
)

// identPattern is a plain identifier: a letter or `_`, then letters, digits or `_` (E8011).
var identPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
