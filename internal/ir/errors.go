package ir

import (
	"errors"
	"fmt"
)

// ErrInternal is a stage-E invariant broken: a translated fn left without a body, and no error reported that explains it (decision 196).
var ErrInternal = errors.New("ir: internal error")

// ErrFingerprint is a type the canon-fp v1 grammar cannot print: a malformed TypeRef or a kind with no wire form (E8151).
var ErrFingerprint = errors.New("ir: type has no canon-fp v1 form")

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

const goLookupKeys, goLookupAt, noMemberKindFormat, loopLabelPrefix = "lookupKeys", "lookupAt", "Kind(%s)", "loop" // loopLabelPrefix starts LoopLabel; noMemberKindFormat is E8304's typ for a variant's case kind; a lookup's enum tables lookupKeys_<E>, lookupAt_<E> (CODEGEN.md §5.10)

const (
	fmtUntranslated = "%w: translated fn %s has no body and no finding explains it"
	fmtEndlessChain = "%w: stored fn %s met its own receiver's declaration below its results, though refused as cyclic"
	fmtPatternParse = "%w: %w"
	fmtPatternInst  = "%w: instruction %v has no automaton state"
	fmtNoText       = "%w: package %s: @text fn %s has no value of its result type"
	fmtTextWire     = "%w: package %s: @text fn %s: %w"
	fmtStored       = "ir: export fn without its stored results: %s"
	failValue       = "expected a value in "
	failBytes       = "expected a byte length in "
	failCount       = "expected an element count in "
)

var inputReasons = [...]string{
	InputNotSet:       "not set",
	InputNotValid:     "not a valid %s",
	InputOutsideRange: "outside its refinement range",
	InputNoMatch:      "does not match its pattern",
	InputNotMember:    "not a member of %s",
}
