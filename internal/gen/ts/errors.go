package tsgen

import (
	"errors"
	"fmt"
)

var (
	// ErrTarget is an emit whose target is not ts.
	ErrTarget = errors.New("tsgen: not a ts emit")
	// errUnsupported is a construct this generator does not emit.
	errUnsupported = errors.New("tsgen: not supported")
	// ErrMalformed is an IR that stage E should not have produced.
	ErrMalformed = errors.New("tsgen: malformed IR")
	// errCollision is two generated names equal in the module: stage E reports E8005 first (malformed IR).
	errCollision = fmt.Errorf("%w: generated name collision", ErrMalformed)
	// errNotFinite is a float written at a slot that holds no such value: a NaN, an infinity, or at a Float32 slot a number that is no binary32 value (malformed IR).
	errNotFinite = fmt.Errorf("%w: a float slot", ErrMalformed)
)

// notFiniteError is errNotFinite for one float: its value, the width of its slot and the item being written.
type notFiniteError struct {
	f    float64
	bits int
	at   string
}

// Error names the float, the width it is not a finite value of, and the item.
func (e *notFiniteError) Error() string {
	return fmt.Sprintf(malformedNonFinite, errNotFinite, e.f, e.bits, e.at)
}

// Unwrap is errNotFinite, so errors.Is finds it and ErrMalformed.
func (e *notFiniteError) Unwrap() error { return errNotFinite }

// The int32 forms of the bit functions (CONFORMANCE.md §4, Bit functions): a shift's argument count, the counts JavaScript's 32-bit shifts and Canon's 64-bit ones take (ADR-0027 §22.1, constants room).
const (
	shiftArgs  = 2
	maxShift32 = 31
	maxShift64 = 63
)

// What this generator refuses or finds malformed.
const (
	unsupportedKind      = "the type kind %s of %s"
	unsupportedDriver    = "a binary driver of the ts emit %s, whose mode is not data"
	unsupportedNoDisc    = "a dependent value whose discriminant the decoder does not hold (in a map, a literal union or a fn result, or read through a ref), at %s"
	malformedPairs       = "a pairs field whose record is not a two-field record, at %s"
	malformedNoElem      = "a list, optional or table without its element type, at %s"
	malformedNoKey       = "a map or ref without its key type, at %s"
	malformedValue       = "a %T where %s expects %s"
	malformedDecl        = "a record, variant or enum kind without its declaration, at %s"
	malformedKeyField    = "a keyed list without its key field, at %s"
	malformedNoImport    = "package %s is used but has no ts emit"
	malformedFn          = "translated fn %s without its body or plan"
	malformedNonFinite   = "%v: %v is not a finite binary%d value, at %s"
	malformedVector      = "a vector of %s does not match its signature"
	malformedExpr        = "the expression %T in %s"
	malformedBranch      = "a dependent value of %s whose discriminant selects no branch"
	malformedDependent   = "a dependent type %s without its discriminant or branches"
	malformedNoDisc      = "a dependent field %s whose discriminant is not read from earlier required fields"
	malformedTableIDs    = "table %s has %d ids for %d entries"
	malformedTable       = "the table of %s is not a table of its record"
	collisionFormat      = "%s and %s are both %s"
	malformedNoneMark    = "the none marker %s, a non-empty object or array, at %s"
	malformedCase        = "case %d of a variant, at %s"
	malformedDataValue   = "data value %s that is not a table, a keyed list or a record"
	malformedDomain      = "a %T as a finite parameter value, at %s"
	malformedDomainType  = "a finite parameter that is not an enum, a Bool or a table ref, at %s"
	malformedFields      = "a record value of %d fields for a type of %d, at %s"
	malformedMarker      = "the none marker %s is not JSON, at %s"
	malformedMember      = "member %d of an enum, at %s"
	malformedMemberName  = "member %s of an enum, at %s"
	malformedNoIdent     = "a table row without its identity, at %s"
	malformedBinVariant  = "a binary refusal variant %s the catalogue lacks, at %s"
	malformedNoInstance  = "no precomputed result of %s for a receiver, at %s"
	malformedNoTable     = "no table of %s, at %s"
	malformedNoTag       = "variant %s without a tag"
	malformedNoValue     = "%s without its value, at %s"
	malformedNoWire      = "field %s without a wire path, at %s"
	malformedRead        = "a read of %s that the type does not hold, at %s"
	malformedVariant     = "a variant value that is no case, at %s"
	malformedVectorValue = "a vector value %T for a %s, at %s"
	unsupportedFinite    = "a finite parameter that is not an enum, a Bool or a ref into a table whose ids the file knows, at %s"
)

// A @ts(bigint) fn in TypeScript: the helpers the generator names, the conversions at its edges, its own forms (CONFORMANCE.md §4; DECISIONS 540 (D-TSBIGFN), 597; ADR-0027 §22.1, constants room).
const (
	canonNumName            = "canonNum"
	canonBigOfName          = "canonBigOf"
	canonAddBigName         = "canonAddBig"
	canonNegBigName         = "canonNegBig"
	canonDivDurationBigName = "canonDivDurationBig"
	canonCheckRangeBigName  = "canonCheckRangeBig"
	canonCheckWidthBigName  = "canonCheckWidthBig"
	canonCheckIntBigName    = "canonCheckIntBig"
	numberFn                = "Number"
	bigintFn                = "BigInt"
	toBigFormat             = bigintFn + "(%s(%s))"
	toNumberFormat          = numberFn + "(%s)"
	listToBigFormat         = "(" + elemVar + ") => " + bigintFn + "(%s(" + elemVar + "))"
	optToNumFormat          = "((%[1]s: %[2]s): %[3]s => %[1]s === null ? null : %[4]s(%[1]s))(%[5]s)"
	bigLengthFormat         = bigintFn + "(%s.length)"
	nextOneBig              = "1n"
	canonF32OfBigName       = "canonF32OfBig"
)

// Failure texts: what generated code reports when a read fails (CODEGEN.md §5.13), and a kind's name in this package's errors.
const (
	expectedNumber    = "expected a number"
	unknownCaseFormat = "\"unknown case \" + %s"
	unknownKindFormat = "unknown kind %d"
)

// The binary readers' refusals (BINARY.md §6, E8154): the variants a generated reader renders with its site, from diag's templates, and the TypeScript of their checks.
const (
	binTsUnsafe         = "tsUnsafe"
	binValueVariant     = "value"
	binByteLength       = "byteLength"
	binElementCount     = "elementCount"
	binNoneArg          = "noneArg"
	binArmMismatch      = "armMismatch"
	binUnknownValue     = "unknownValue"
	binNoEntry          = "noEntry"
	binDomainVariant    = "domain"
	binDomainOrder      = "domainOrder"
	binIfFailFormat     = "if (%s) canonBinFail(%s);"
	binOpenCountFormat  = "  if (%s) canonBinFail(%s, 20, %s, %s, %s);\n"
	binIsBigFormat      = "typeof %s === \"bigint\""
	binLess             = " < "
	binMore             = " > "
	binMoreEq           = " >= "
	binIsNull           = " === null"
	binCheckAt          = "$at"
	binMarkStmt         = "const $mark = $c.deps.length;"
	binForgetStmt       = "$c.deps.length = $mark;"
	binNoNone           = "-1"
	binPushFormat       = "$c.deps.push(%d, $c.base + $a, 0);"
	binDepFormat        = "binDep($c, %s, %s)"
	binDepReaderFormat  = "binDep($c, %s, %s, %s)"
	binCheckCaseFormat  = "      case %d:\n"
	binCheckFailFormat  = "        %s\n"
	binBreakLine        = "        break;\n"
	binTagLine          = "    const $m = $c.deps[$k + 2];\n"
	binCaseFormat       = "    case %d:\n"
	binDefaultLine      = "    default:\n"
	binCaseLabel        = "case %d"
	binDefault          = "default"
	binBoolArmFormat    = "($m === 1) !== %s"
	binEnumArmFormat    = "%s[$m] !== %s"
	binOwnFormat        = "Object.prototype.hasOwnProperty.call(%s, %s)"
	binFindKeyFormat    = "binFindKey($c.h, %s)"
	binFindIntFormat    = "binFindInt($c.h, %s)"
	binFindOrdFormat    = "binFindOrd($c.h, %s, %s)"
	binSelfFormat       = "$c.h.name === %s && %s < 0"
	unsupportedCodedRef = "a ref into a coded table whose id this file does not declare, at %s"
)
