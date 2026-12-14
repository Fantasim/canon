package gogen

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	// ErrTarget is an emit whose target is not go.
	ErrTarget = errors.New("gogen: not a go emit")
	// ErrMalformed is an IR that stage E should not have produced.
	ErrMalformed = errors.New("gogen: malformed IR")
	// errNameCollision is two generated names equal in one Go scope: stage E reports it first (malformed IR).
	errNameCollision = fmt.Errorf("%w: generated name collision", ErrMalformed)
	errFormat        = errors.New("gogen: generated Go does not format")
)

// DetailError names, in Subject and Index, what a sentinel refused: a caller compares fields, never the message (go.md §3).
type DetailError struct {
	Subject string
	Index   int

	err     error
	message string
}

func newDetail(err error, subject, format string, args ...any) *DetailError {
	return &DetailError{Subject: subject, Index: -1, err: err, message: fmt.Sprintf(format, args...)}
}

func (e *DetailError) Error() string { return e.err.Error() + ": " + e.message }

func (e *DetailError) Unwrap() error { return e.err }

// noPlanCallFormat is a call of a translated fn the name plan holds no pure function for (ir declares one for every translated fn).
const noPlanCallFormat = "translated fn %s, called in %s, has no plan"

// What data mode finds malformed (ErrMalformed: stage E refuses it first, DECISIONS 320) and the collision its name check finds.
const (
	packageFnFormat      = "package-level export fn %s in data mode (CODEGEN.md §5.10)"
	lookupParamFormat    = "%s: a finite parameter that is not an enum or a Bool, in data mode (CODEGEN.md §5.10)"
	lookupRefFormat      = "%s: a finite-parameter method whose result holds a ref resolved at load, in data mode"
	dataValueFormat      = "data value %s that is not a table, a keyed list or a record (CODEGEN.md §2.2)"
	unionMalformedFormat = "%s: a literal union whose other arm is not string-wired"
	inlineFormat         = "%s: an optional or non-variant @json(inline) field, in data mode"
	noKeyedRecordFormat  = "a keyed list of no record at %s"
	bitsNoCodesFormat    = "bits on a list of no @codes enum at %s"
	noDefinesFormat      = "%s refs a load.defines table the package's IR does not hold"
	noVariantFormat      = "%s has no variant %s"
	foldFormat           = "%s: an inline variant key equal to another key of its parent but for letter case, in data mode"
	noneMarkerFormat     = "%s: the none marker %s, a non-empty object or array, in data mode"
	dataCollisionFormat  = "%s declares %s twice in data mode"
	caseNoVariantFormat  = "a case %s without its variant"
)

// What types mode finds malformed (ErrMalformed: stage E refuses it first, CODEGEN.md §2.2, §5.13).
const (
	typesStoredFnFormat = "%s: a precomputed or lookup export fn, in types mode, which has no data to read"
	typesComputedFormat = "%s: a computed default, in types mode, which has no data to read"
	typesInputFormat    = "%s: an input field, in types mode, which writes no LoadInputs"
)

// What a translated body's control flow writes and finds malformed (CODEGEN.md §5.10, CONFORMANCE.md §2.5; DECISIONS 520-522).
const (
	noMemberFormat     = "panic(&%s.EvalError{Code: %q, Message: %q})\n"
	forFormat          = "for %[1]s := %[2]s; %[1]s < %[3]s; %[1]s++ {\n"
	labelFormat        = "%s:\n"
	breakLine          = "break\n"
	breakLabelFormat   = "break %s\n"
	continueLine       = "continue\n"
	matchOnFormat      = "a match on a value of kind %s in %s"
	noClauseFormat     = "a match arm that names no member and is no default in %s"
	noBodyFormat       = "a block that is missing in %s"
	outsideFormat      = "a %s outside a loop in %s"
	afterDefaultFormat = "a match arm after the `_` arm, or a second `_` arm, in %s"
	repeatedFormat     = "a match arm naming member %d that an earlier arm names, in %s"
	unlabelledFormat   = "a break through a switch of a loop ir did not label in %s"
	noLocalFormat      = "an assignment to %s, which no var binds, in %s"
	forOverFormat      = "a for over something that is not a list in %s"
	breakWord          = "break"
	continueWord       = "continue"
)

// Structured parameters, optionals, lists and record results of a translated fn (CODEGEN.md §5.10; CONFORMANCE.md §2.3, §2.6; DECISIONS 524-527): templates, lines, and what is malformed.
const (
	fnTemplate       = "fn"
	pairResultFormat = "(%s, bool)"
	definePairFormat = "%s, %s := %s\n"
	ifPairFormat     = "if %s, %s := %s; %s {\n"
	nilTest          = " != nil"
	blank            = "_"
	nilEqual         = " == nil"
	lenFormat        = "int64(%s.Len())"
	allCall          = ".All()"
	indexHelper      = "Index"
	rangeBareFormat  = "for range %s {\n"
	switchBareFormat = "switch {\n"
	noneArm          = -1
	noGetterFormat   = "a read of %s, which a value of kind %s does not hold, in %s"
	noSelfFormat     = "a read of self in the package fn %s"
	noCaseSelfFormat = "a presence or case read of self in a method of a case, in %s"
	pairMidFormat    = "an optional scalar in the middle of a read path, in %s"
	optionalFormat   = "the optional expression %T in %s"
	optReadFormat    = "optional read %d of %s"
	paramFormat      = "optional parameter %d of %s"
	noOptionalFormat = "a read of %s, which no let or var binds to an optional, in %s"
	recordFormat     = "a record literal of kind %s in %s"
	noHookFormat     = "a record literal of %s, whose make hook is not written, in %s"
	fieldIndexFormat = "field %d of the record literal of %s, in %s"
	storedFnFormat   = "a record literal of %s, which holds a stored export fn, in %s"
)

// A coded table whose id holds another number of codes than of entries (CODEGEN.md §5.3, DECISIONS 619): malformed IR.
const codedCountFormat = "coded table %s: %d codes for %d entries"

// How a getter marks what it reads absent (CODEGEN.md §4.3, §5.5): it cannot, returns `(T, bool)`, returns nil, or is a variant's As<Case>.
const (
	stepPlain stepKind = iota
	stepPair
	stepNilable
	stepCase
)

// The test of a result that is its own columns (CONFORMANCE.md §7.2; DECISIONS 527, 528): the call, the code check, each column's comparison and its report.
const (
	columnsTemplate    = "conformanceColumns"
	gotName            = "got"
	gotOK              = "gotOk"
	codeMessage        = " fails with %q, canon says %q"
	columnMessage      = " = %v, canon says %v"
	presenceMessage    = " is present = %v, canon says %v"
	optionalMessage    = " = %v [present %v], canon says %v [present %v]"
	columnCallFormat   = "got, code := canonCatch(func() %s { return %s })\n"
	columnWrongFormat  = "%[1]s.Errorf(%[2]s, %[3]s%[4]s, %[5]s)\n"
	columnReportFormat = "%[1]s.Errorf(%[2]s, %[3]s%[4]s, %[5]s, %[6]s, %[7]s)\n"
	bitsDiffFormat     = "%s.%s(%s) != %s.%s(%s)"
	wantPathFormat     = "an expected value without the field at %s, in %s"
	cloneCall          = ".Clone()"
)

// The causes of the dependent-type refusals, each ErrMalformed: a caller tells them apart with errors.Is (go.md §3).
var (
	errDependentNoDisc   = fmt.Errorf("%w", ErrMalformed)
	errDependentDisc     = fmt.Errorf("%w", ErrMalformed)
	errDependentNested   = fmt.Errorf("%w", ErrMalformed)
	errDependentValue    = fmt.Errorf("%w", ErrMalformed)
	errDependentNoBranch = fmt.Errorf("%w", ErrMalformed)
	errDependentNever    = fmt.Errorf("%w", ErrMalformed)
	errDependentUnion    = fmt.Errorf("%w", ErrMalformed)
)

// Map fields (CODEGEN.md §5.9, WIRE.md §5.8; DECISIONS 312): the key-path helper, its local, and the check that a ref key names an entry.
const (
	helperKeyPath    = "jsonKeyPath"
	tempPath         = "kp"
	differs          = " != "
	andSep           = " && "
	canonicalKeyText = "expected a canonical decimal integer key"
	parsedKeyFormat  = "%[1]s, %[2]s := %[3]s(%[4]s)\n"
	findKeyFormat    = "_, %[1]s := %[2]s(%[3]s)\n"
)

// Dependent types (CODEGEN.md §5.6): what stage E refuses first (E8019 DependentType; E8012 for a define ref), so meeting one is ErrMalformed, each its own text (decision 194).
const (
	dependentNoDiscFormat   = "%s: a dependent type without its Bool or enum discriminant"
	dependentDiscFormat     = "%s: a dependent value whose discriminant is not read from earlier required fields of its record (ir.DiscFields)"
	dependentNestedFormat   = "%s: a dependent value outside a field of its record and that field's list elements"
	dependentValueFormat    = "%s: a define branch of a dependent type whose define table or key the IR does not hold"
	dependentNoBranchFormat = "%s: a dependent type every arm of which is Never"
	dependentNeverFormat    = "%s: a dependent value whose discriminant selects a Never arm"
	dependentUnionFormat    = "%s: a literal union over a dependent type, in data mode"
)

// Messages of the generator's errors, and the texts generated code reports when a read fails.
const (
	kindFormat       = "%s: a value of kind %s"
	unknownKind      = "an unknown kind"
	unknownMode      = "an unknown mode"
	noKeyType        = "a ref without a key type"
	noFieldPkg       = "a ref through the let path %s.%s.%s without the package declaring its field"
	noEnumFormat     = "an enum type without its enum at %s"
	noTableRefFormat = "a template part of a ref that is not a table ref at %s"
	memberFormat     = "member %d of enum %s"
	unknownValueText = "unknown value %s"
	unknownCodeText  = "unknown value %d"
	unknownCaseText  = "unknown case %s"
	noBranchText     = "no branch for this value"
	noEntryText      = "no entry %v"
	unknownBitsText  = "unknown bits %#x"

	tableEntryFormat = "an entry of a table field without its key at %s"
	tableFieldFormat = "%s: a table field of a record of another package, or of a baked table value's record"
)

// modeNames name the modes in messages (CODEGEN.md §2.1).
var modeNames = [...]string{ir.ModeNone: "none", ir.ModeBaked: "baked", ir.ModeEmbedded: "embedded", ir.ModeData: "data", ir.ModeTypes: "types"}

// kindNames name the type kinds in messages (TYPES.md §2).
var kindNames = [...]string{
	types.Bool: "Bool", types.Int: "Int", types.Float: "Float", types.String: "String",
	types.Duration: "Duration", types.Enum: "enum", types.Record: "record", types.Variant: "variant",
	types.Case: "case", types.VariantKind: "variant kind", types.Optional: "optional",
	types.List: "list", types.Map: "map", types.DepMap: "dependent map", types.Table: "table",
	types.Ref: "ref", types.LitUnion: "literal union", types.Never: "Never", types.Range: "Range",
	types.Func: "function", types.Pair: "pair", types.TypeApp: "dependent type",
	types.DepUnion: "dependent union", types.Define: "define", types.Any: "Any", types.None: "None",
	types.Error: "error",
}

// Optional list elements and map values (CODEGEN.md §4.2, DECISIONS 385): `*T`, nil for none, a present scalar through rt.Ptr.
const (
	ptrFormat      = "%s.Ptr[%s](%s)"
	ifNotNilFormat = "if %s != nil {\n"
	derefFormat    = "(*%s)"
)

// The expressions of an enum's index and by-wire search (CODEGEN.md §5.2, DECISIONS 430): a value's index is the value converted (uint), or with codes dense in declaration order the code minus the first in uint64; Parse finds a member from its by-wire index i, a member of an opaque type by its position, of a dense enum by its code, of a sparse one in its sorted codes.
const (
	goUint            = "uint"
	convFormat        = "%s(%s)"
	denseIndexFormat  = "%[1]s(%[2]s(%[3]s) - %[4]s)"
	negFirstFormat    = "(%d)"
	foundOpaqueFormat = "%s{%s[i]}"
	foundDenseFormat  = "%[1]s(%[2]s(%[3]s[i]) + %[4]s)"
	foundSparseFormat = "%s[%s[i]]"
	keyedItemFormat   = "%s[%s]"
	codeParam         = "code"
)

// The build and its parts (CODEGEN.md §2.11, §5.9, §6.2): build<Last> makes the data; a body over the budget calls build<Last>_<N> parts that take it. buildWholeLines are the lines the uncut body holds outside its statements: the data's allocation and the return.
const (
	buildWholeLines     = 2
	buildCallFormat     = "%s(%s)\n"
	buildPartOpenFormat = "func %s(%s *%s) {\n"
)

// A class's decoder and its parts (CODEGEN.md §2.11, §5.13): decode<T> opens the object, calls decode<T>_<N> parts that take the object (when it binds one) and the value (and the whole document for an inline variant), each holding whole fields and ending with `return nil`. decodeReturnLines is that return, which the uncut decoder holds beside its object and key case, and each part adds.
const (
	decodeReturnLines = 1
	partFuncFormat    = "func %s(%s) error {\n"
	partNameParams    = "%s, %s string"
	partRawParam      = "%s %s"
	partObjParam      = "%s map[string]%s"
	partOutParam      = "%s *%s"
)

// An enum read through the enum's own package (CODEGEN.md §5.10, §5.12, DECISIONS 435): an input reads Parse<E> and refuses a retired member; a lookup's index is the code minus the first (dense codes) or a binary search of the lookup package's sorted keys, whose positions give the declaration index (lookupKeys_<E>, lookupAt_<E>), -1 for another value.
const (
	inputParseEnumFormat = "if %[1]s, %[2]s := %[3]s(%[4]s); %[2]s && !%[1]s.%[5]s() {\n"
	noLookupTablesFormat = "enum %s without the tables its lookups search, at %s"
)

// What a key read finds malformed (ErrMalformed: stage E refuses it first, DECISIONS 531 (D-KEYREAD)).
const (
	keyOptionalElem = "%s: a map of optional values read by index or get (ir refuses it)"
	keyNotOptional  = "%s: a get key read that is not optional"
	keyStepFormat   = "%s: a step of a key read that its form does not admit"
	keyNotGetForm   = "a get key read outside a ?? in %s"
)

// The private helper of a key read (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)): its locals, the runtime function it signals through, and the lines it is made of.
const (
	keyParam        = "k"
	keyEntry        = "e"
	keyOK           = "ok"
	keyStep         = "n"
	keyStepValue    = "x"
	keyStepOK       = "xok"
	keyStepName     = "%s%d"
	keyNotFound     = "KeyNotFound"
	keyFindFormat   = "%s, %s := %s\n"
	keyPresentLine  = "return %s, true\n"
	keyPairLine     = "return %s, %s\n"
	keyAbsentFormat = "return %s, false\n"
	keyConvertCall  = "%s(%s)"
	keyCompareLo    = "%s < %s"
	keyCompareHi    = "%s > %s"
	keyDocIndex     = "%s reads %s at a key and fails as a missing key does when no entry has it (CODEGEN.md §5.10)."
	keyDocGet       = "%s reads %s at a key, absent when no entry has it or an optional step is none (CODEGEN.md §5.10)."
	keyDocHas       = "%s reports whether %s has an entry at a key (CODEGEN.md §5.10)."
)

// The conformance test of a package-level lookup over a bounded integer (CONFORMANCE.md §6, §7.2; DECISIONS 530 (D-INTLOOKUP)): the plan names the tests of translated fns only, so its names are derived here.
const (
	lookupTestPrefix = "Test"
	lookupTestSuffix = "Conformance"
	lookupTestLocal  = "t"
	lookupCodeField  = "code"
	lookupOKSuffix   = "Ok"
)

// intIndexSuffix names the local a lookup binds the index of an integer parameter to.
const intIndexSuffix = "_i"

// What the binary reader's generator finds malformed (ErrMalformed: the plan or stage E refuses it first; CODEGEN.md §2.11, §5.8, §5.9).
const (
	binCutAreaFormat     = "%s: a cut reader judging a Bool field at its bit area"
	binNoSlotFormat      = "%s: no slot of %s"
	binNoHolderArgFormat = "%s passes no holder to a reader taking one"
	binNoCodeFieldFormat = "coded table %s without its code field"
	binNoLookupFormat    = "%s: no table of %s"
	binHoldersRefFormat  = "%s resolves a ref its holders do not share"
	binHolderCheckFormat = "%s checks a ref by its holder in a reader taking none"
	binNoContainerFormat = "%s resolves a ref into no container of %s"
	binNoWireFormat      = "%s keeps no wire text of a key its reader may leave holding no member"
)

// The binary driver's own failures (ADR-0028 §9.6): its texts, on stderr or in a panic, what its generator finds malformed, and its dump's marks ~ (none) and | (stored).
const (
	driverAddrText     = "addr"
	driverUnknownText  = "no value named "
	driverModeText     = "no such mode: "
	driverNoPathText   = "the line holds no path"
	driverUnreadText   = "no such file to read"
	driverNoneText     = "~"
	driverStoredText   = "|"
	driverFaultText    = "a getter of a file its reader accepted gave no value"
	driverValueFormat  = "%s: a value that is no table, keyed list or record"
	driverNoSlotFormat = "%s: no stored slot of %s"
	driverKindFormat   = "%s: no driver form of %s"
	driverDomainFormat = "%s: a lookup over %s is not driven: the driver enumerates the domains of an enum, a Bool and a ref, and an integer parameter's (lo:count) waits for GOLDEN-BINVERDICT (owed 143)"
	driverNoEmitFormat = "%s: package %s has no go emit"
)
