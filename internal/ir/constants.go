package ir

import "regexp"

// The emit targets of CODEGEN.md §2.1.
const (
	TargetGo Target = iota
	TargetCpp
	TargetTS
	TargetJSON
	TargetView
	TargetText
	TargetBin
	targetCount
)

// The modes of a code target; json and view emits have none. ModeDefines is the cpp target's alone (DECISIONS 569 (D-CPPDEFINESONLY)).
const (
	ModeNone Mode = iota
	ModeBaked
	ModeEmbedded
	ModeData
	ModeTypes
	ModeDefines
)

// The @cpp(access:) modes of a legacy struct (CPP-01); AccessNone is a generated class.
const (
	AccessNone Access = iota
	AccessFields
	AccessBoth
	AccessGetters
)

// The kinds of export fn (SPEC §9.4).
const (
	FnPrecomputed FnKind = iota
	FnLookup
	FnTranslated
)

const (
	KeyIndex KeyForm = iota
	KeyGet
	KeyHas
)

// The operators of the portable subset (CONFORMANCE.md §2.2).
const (
	OpAdd Op = iota
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot
	OpAnd
	OpOr
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
)

// The built-in functions of the portable subset (CONFORMANCE.md §2.2; DECISIONS 532 (D-POWINT), 537 (D-BITS)).
const (
	BuiltinFloat Builtin = iota
	BuiltinInt
	BuiltinMin
	BuiltinMax
	BuiltinAbs
	BuiltinClamp
	BuiltinFloor
	BuiltinCeil
	BuiltinRound
	BuiltinFloat32
	BuiltinSqrt
	BuiltinPow
	BuiltinBitAnd
	BuiltinBitOr
	BuiltinBitXor
	BuiltinBitNot
	BuiltinShiftLeft
	BuiltinShiftRight
)

// The built-in functions and conversions of the portable subset, by name (CONFORMANCE.md §2.2).
const (
	fnMin, fnMax       = "min", "max"
	listLenMethod      = "len"
	convFloat, convInt = "Float", "Int"
	minMinMax          = 2
	clampArity         = 3
	workCap            = 1_000_000 // the most work of a translated loop no other encloses (CONFORMANCE.md §2.5)
)

const (
	ctxValue readCtx = iota
	ctxIs
)

// The line and composite formats of canon-fp v2, one per line kind and per form (FINGERPRINT.md §4.2, §4.4, §4.5).
const (
	fpHeader      = "canon-fp v2\n"
	fpRootLine    = "root %s\n"
	fpFnLine      = "%sfn %s %s\n"
	fpRecordHead  = "type @%d record params=%d\n"
	fpVariantHead = "type @%d variant tag=%s\n"
	fpEnumHead    = "type @%d enum wire=%s codes=%s\n"
	fpIDHead      = "type @%d id codes=%s\n"
	fpCaseLine    = "  case %s\n"
	fpMemberLine  = "  member %s code=%s\n"
	fpFieldLine   = "%sfield %s %s opt=%s none=%s unit=%s enc=%s\n"
	fpMap         = "map(%s)"
	fpKeyed       = "keyed(%s,%s)"
	fpDep         = "dep(%s,%s%s)"
	fpArm         = ",%s=%s"
	fpCaseType    = "case(%s,%s)"
	fpPairs       = "pairs(%s,%s,%d)"
	fpNamed       = "@%d"
	fpNamedArgs   = "@%d<%s>"
	fpPath        = "[%s]"
)

const (
	fpWireString, fpWireCode = "string", "code"
	fpInline                 = "inline"
	fpOptNo, fpOptYes        = "0", "1"
	fpNone                   = "-"
	fpNull                   = "null"
	fpNever                  = "never"
	fpEncInt                 = "int"
	fpComma                  = ","
	fpIndent                 = "  "
	fpAt                     = "@"
	fpDollar                 = "$"
	fpHashChars              = 8 // FINGERPRINT.md §2.1: the first 8 hex digits of the SHA-256
	decimalBase              = 10
)

// Paths, separators and names stage E composes.
const (
	curDir         = "."
	qnameSep       = "."
	parentDir      = ".." // the path segment above a directory
	severalCopies  = 2    // the fewest copies an emit with a list out writes (CODEGEN.md §2.1)
	pathSep        = "/"
	cppScope       = "::"
	docSep         = "\n\n" // GRAMMAR.md §9.1: package docs of several files
	boolFalse      = "false"
	boolTrue       = "true"
	cppReservedRun = "__"
	canonSelf      = "self"
	selfPrefix     = canonSelf + underscore
	presenceMark   = "?"
	boundStem      = "opt"
)

// Limits and fixed spellings stage E composes.
const (
	NoBranch, NoDecimals = -1, -1    // a discriminant member whose arm is Never; FormatSpec.Decimals without `.N` (syntax.NoDecimals)
	maxSafeInt           = 1<<53 - 1 // Number.MAX_SAFE_INTEGER (CODEGEN.md §4.1, E8101)
	JSONExt              = ".json"   // a file-mode JSON out's and every directory-mode file name's end (WIRE.md §8.1)
	underscore           = "_"
	pairsOpen            = "{" // a pairs: key template's slot index, {i} (WIRE.md §5.14)
	pairsClose           = "}"
)

// CodeIndexOf's strategies, from a code to a position, and a direct table's limits (CODEGEN.md §5.2, DECISIONS 620).
const (
	CodeOffset CodeIndexKind = iota
	CodeDirect
	CodeSearch
	CodeDirectSlotsPerMember = 8
	CodeDirectMaxSlots       = 1 << 20
)

const (
	unvisited = iota
	visiting
	visited
)

// identPattern is a plain identifier: a letter or `_`, then letters, digits or `_` (E8011).
var identPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// A C++ name reserved to the implementation starts `_[A-Z]` or holds cppReservedRun (CODEGEN.md §3.4).
var cppReservedStart = regexp.MustCompile(`^_[A-Z]`)

// Generated C++ names gen/cpp declares (CODEGEN.md §3.3, §5, §7.2, CONFORMANCE.md §7.2).
const (
	cppDetail        = "detail"
	cppConformance   = "conformance"
	cppAsPrefix      = "As"
	cppConstPrefix   = "k"
	cppFromWire      = "FromWire"
	cppCodes         = "Codes" // a closed @codes enum's detail::k<E>Codes, k<E>CodeOrdinals, <E>Ordinal (CODEGEN.md §5.2)
	cppCodeOrdinals  = "CodeOrdinals"
	cppOrdinal       = "Ordinal"
	cppOrdinalOfCode = "OrdinalOfCode" // detail::<E>OrdinalOfCode and k<E>CodeSlots of a code to a position (§5.2, DECISIONS 620)
	cppCodeSlots     = "CodeSlots"
	cppWires         = "Wires" // an opened enum's detail::k<E>Wires, k<E>WireNames, k<E>WireCodes of its .gen.cpp (§5.2)
	cppWireNames     = "WireNames"
	cppWireCodes     = "WireCodes"
	cppKey, cppKeys  = "Key", "Keys"
	CppLoad          = "Load" // static Load of records, containers, the snapshot; detail's Load<V>
	cppByPrefix      = "by"
	cppShow          = "Show"   // the conformance file's printer of an optional input
	CppDecode        = "Decode" // detail's decoder overloads (CODEGEN.md §7.2), Decode<Alias>
	CppParse         = "Parse"  // types mode's public static Parse (CODEGEN.md §5.13, DECISIONS 361)
	CppResolve       = "Resolve"
	CppVariantMember = "value_" // a variant's or dependent type's std::variant (§5.5, §5.6)
	CppToName        = "ToName" // the enum helpers, one overload per enum (CODEGEN.md §5.2)
	CppToWire        = "ToWire"
	CppIsKnown       = "IsKnown" // an opened enum's helpers, one overload per enum (DECISIONS 362)
	CppToCode        = "ToCode"
	CppIsRetired     = "IsRetired"
	CppToPosition    = "ToPosition"
	CppOpenWire      = "wire_"
	CppMatchPattern  = "MatchPattern" // §7.7's pattern search, the input helper a loader calls by name
	CppEnvText       = "EnvText"      // §7.7's variable reader, the input helper each LoadInputs block calls
)

// The optional storage's and the data readers' names, which gen/cpp writes (CODEGEN.md §7.2, §7.6).
const (
	CppOptMember      = "opt"
	CppOptClass       = "opt_t"
	CppPresenceMember = "presence"
	CppGetPrefix      = "get_"
	CppSetPrefix      = "set_"
	CppOpen           = "Open"
	CppReadState      = "ReadState"
	CppMinRow         = "MinRow"
	CppAllocPerByte   = "AllocPerByte"
	CppOrderMember    = "order_"
	CppRowOfMember    = "rowOf_"
)

// How another package's same C++ name meets a name: only overloads, TU-locals, namespaces pass.
const (
	meetsNever cppMeet = iota
	meetsOverload
	meetsLocal
	meetsNamespace
)

// The fixed Go names the plan declares and gen/go's templates write (CODEGEN.md §5.2–§6.2).
const (
	GoID            = "ID" // the ID method, and the suffix of an id type and a key getter
	GoRetired       = "Retired"
	GoKind          = "Kind" // the Kind method, and the suffix of a kind enum
	GoString        = "String"
	GoWire          = "Wire"
	goMarshalText   = "MarshalText" // CODEGEN.md §5.2, §5.3 (DECISIONS 379)
	goUnmarshalText = "UnmarshalText"
	goPosition      = "Position"
	goPositionField = "position" // the baked id struct's field (CODEGEN.md §5.3)
	GoCode          = "Code"
	GoKnown         = openKnown
	GoLen           = "Len"
	GoAt            = "At"
	GoAll           = "All"
	GoFind          = "Find"
	GoGet           = "Get" // a table container's Get, and the prefix of an accessor
	GoRows          = "rows"
	GoIDStore       = "id"
	GoRetiredStore  = "retired"
	GoKindStore     = "kind"
	GoCaseStore     = "value"
)

// Generated Go names and the reference layout's own names (CODEGEN.md §3.3, §5.2–§6.2).
const (
	goAsPrefix        = "As"
	goParsePrefix     = "Parse"
	goMembersSuffix   = "Members"
	liveMembersSuffix = "LiveMembers"
	fromCodeSuffix    = "FromCode"
	goCountSuffix     = "Count"
	goFindByPrefix    = "FindBy"
	goIndexSuffix     = "Index"
	goTableSuffix     = "Table"
	goDataSuffix      = "Data"
	goValuesSuffix    = "Values"
	goBuildPrefix     = "build"
	goDataLocal       = "d"
	goPluralSuffix    = "s"
	goSelf            = "self"
	goScopePackage    = "package"
	goParamsSuffix    = "()"
	// The package-level tables an enum's methods read, by role; the type's name follows after an underscore (DECISIONS 393).
	GoTableNames, GoTableWires, GoTableKeys, GoTableByWire      = "enumNames", "enumWires", "enumKeys", "enumByWire"
	GoTableCodes, GoTableMembers, GoTableNumbers, GoTableByCode = "enumCodes", "enumMembers", "enumNumbers", "enumByCode"
	GoTableCodeOf, GoTableCodeSlots                             = "enumCodeOf", "enumCodeSlots" // a coded id's codes in entry order; a direct strategy's slots (DECISIONS 620)
)

// The standard packages generated Go imports, by the name code uses; GoRT names the runtime's directory too (CODEGEN.md §2.3, §2.8).
const (
	GoRT      = "rt"
	goTime    = "time"
	goIter    = "iter"
	goSync    = "sync"
	goStrconv = "strconv"
	goMath    = "math"
	goJSON    = "json"
	goFmt     = "fmt"
	goErrors  = "errors"
	goStrings = "strings"
	goAtomic  = "atomic"
	goTesting = "testing"
	goSlices  = "slices"
	goRegexp  = "regexp"
	goUTF8    = "utf8" // unicode/utf8: a types-mode decoder's document is UTF-8 (WIRE.md §3.1)
)

// Names both generators' stores and loaders write (CODEGEN.md §5.11, §6.1).
const (
	storeCurrent = "Current"
	storeReload  = "Reload"
	goOut        = "out"
	goValues     = "values"
)

// Runtime inputs: LoadInputs, Go's input_<T>_<store>, C++'s detail::<P>Inputs (CODEGEN.md §5.12).
const (
	loadInputs           = "LoadInputs"
	inputLineSep         = ": "
	goInputPrefix        = "input_"
	goInputOKSuffix      = "_OK"
	goInputPatternSuffix = "_Pattern"
	goInputsLoaded       = "inputsLoaded_"
	goInputErrs          = "errs"
	branchWord           = "Branch" // dependent types (§5.6): TBranch, Go's Branch, C++'s GetBranch
	goBranchStore        = "branch"
	asValueSuffix        = "Value"       // As<Branch>Value of a ref into a load.defines table
	defineValueSuffix    = asValueSuffix // a define ref's value getter, <F>Value (CODEGEN.md §5.8)
	goDefinesPrefix      = "defines"
	goJSONDefine         = "jsonDefine"
	cppDefinesSuffix     = "Defines"
	cppBranchesSuffix    = "Branches" // detail::k<T><F>Branches (CODEGEN.md §5.6, DECISIONS 350)
)

const (
	InputNotSet InputReason = iota
	InputNotValid
	InputOutsideRange
	InputNoMatch
	InputNotMember
)

// inputFieldPlaceholder is a runtime template's placeholder `{name}`, which failure fills (E8302, E8304).
const inputFieldPlaceholder = "{%s}"

// Data mode's generated names and its loaders' fixed locals (CODEGEN.md §3.3, §5.9–§6.1).
const (
	goSchemaSuffix                                     = "Schema"
	goLoadPrefix                                       = "Load"
	goLoadLocalPrefix                                  = "load"
	goDecodePrefix                                     = "decode"
	branchesPrefix                                     = "branches" // a build-time branch table, Go and TS (CODEGEN.md §5.6, DECISIONS 350)
	goResolvePrefix                                    = "resolve"
	goSnapshotSuffix                                   = "Snapshot"
	goStoreSuffix                                      = "Store" // also the store variable
	goBinPrefix                                        = "bin"
	goMembersPrefix                                    = "members"
	goMinRowPrefix                                     = "binMinRow"
	goOpenPrefix, tsOpenPrefix                         = "Open", "open"
	goAllocSuffix, tsAllocSuffix                       = "AllocPerByte", "AllocPerByte"
	goJSONRowID, goJSONTable, goJSONMap, goJSONKeyPath = "jsonRowID", "jsonTable", "jsonMap", "jsonKeyPath"
	goPublicDecode                                     = CppDecode // types mode's public Decode<T> (CODEGEN.md §5.13)
	goTextFileSuffix                                   = "File"    // a @text fn's types-mode Decode<Fn>File (DECISIONS 340)
	goJSONDocument                                     = "jsonDocument"
	goPkgSuffix                                        = "pkg" // the alias of an import Go-named like a predeclared identifier, maxpkg (CODEGEN.md §3.4)
	goJSONDuration                                     = "jsonDuration"
	goInt64Bits                                        = 64
)

// Make hooks, rows and readers of other packages' classes (CODEGEN.md §2.8, §5.9, §5.14; DECISIONS 323).
const (
	hookMake      = "Make"  // Go Make_<T> and MakeCase_<V>_<Case>, C++ detail::<P>Make
	hookCase      = "Case"  // a case-type hook: Go MakeCase_<V>_<Case>, C++ Case_<V>_<Case>
	hookEntry     = "Entry" // an entry hook: Go MakeEntry_<T>, C++ Entry_<T>
	rowSuffix     = "Row"   // <Element>Row, in Go and C++
	goRecord      = "Record"
	goRecordStore = "record"
	cppReadPrefix = "Read"                // a C++ reader of another package's class, Read_<Seg1>_…_<T>
	goHookPrefix  = hookMake + underscore // Make_: the interior _ keeps hooks apart from §3.3's names
)

// Translated fns and the conformance file (CODEGEN.md §3.3, §5.10; CONFORMANCE.md §7).
const (
	goTestPrefix        = "Test"
	goConformanceSuffix = "Conformance"
	goOKSuffix          = "Ok"
	goTestingLocal      = "t"
	goWant              = "want" // a vector's expected value, and a loader's local
)

const (
	// GoCollision is two names equal in one scope (E8005).
	GoCollision GoProblemKind = iota
	// GoNotIdentifier is a generated name that is no Go identifier.
	GoNotIdentifier
	// GoUnexported is a @go(name:) override, an identifier but not exported (E8011).
	GoUnexported
	// GoOverrideInvalid is a @go(name:) override that is no Go identifier at all (E8011 `override`).
	GoOverrideInvalid
	// goMacroName is a generated C++ name that common platform headers define as a macro (W8006).
	goMacroName
)

// The states of a pattern automaton (EVALUATION.md §11.3); gen/cpp writes each op as its number.
const (
	PatternAccept PatternOp = iota // the search matches
	PatternSplit                   // continue at Out and at Alt, consuming nothing
	PatternAnchor                  // continue at Out where the position is every one of At
	PatternStep                    // consume one code point within Runes, continue at Out
)

const (
	PatternAtBegin PatternAt = 1 << iota // the start of the text: `^`
	PatternAtEnd                         // its end: `$`
)

// tsIdentPattern is a TypeScript identifier as generated code spells it: `$` starts a method's pure function.
var tsIdentPattern = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

const (
	tsModuleScope    = "module"
	tsPureMark       = "$"
	tsIDSuffix       = "Id"
	tsKindSuffix     = "Kind"
	tsBranchSuffix   = "Branch"
	tsDecodePrefix   = "decode"
	tsParsePrefix    = "parse"
	tsReadPrefix     = "read"
	tsSchemaSuffix   = "Schema"
	tsMembersName    = "Members"
	tsLiveMembers    = liveMembersSuffix
	tsNamesName      = "Names"
	tsIndexName      = "Index"
	tsCodesName      = "Codes"
	tsIsPrefix       = "is"    // is<E>Known of an opened enum (DECISIONS 362)
	openKnown        = "Known" // an opened enum's known check: Go's Known method, TypeScript's <E>Known (DECISIONS 339, 362)
	tsFindByPrefix   = "findBy"
	tsContainerScope = "container "
	tsNameSuffix     = "Name"
	tsIDProp         = "id"
	tsCanonRowScope  = "CanonRow of " // the scope of a row of another package's record (CanonRow<T, K>)
	tsRetiredProp    = "retired"
	tsKindProp       = "kind"
)

// The names a baked cpp emit adds (CODEGEN.md §5.3, §5.10, §7.3; decision 293).
const (
	cppIDSuffix                                                                   = "Id"
	cppRefData                                                                    = "_ref"
	cppCellsSuffix                                                                = "Cells"
	cppDataStruct, cppBuild                                                       = "Data", "Build"
	CppBulkMinElems, cppBulkPrefix, cppElemsSuffix, cppNestedIndex, cppTempPrefix = 8, "kBulk", "Elems", "n", "t" // t<N>, a translated body's temporaries; gen/cpp's fewest array elements, kBulk<N>, k<NAME>Elems (DECISIONS 392), the lambda index temporaries n<N>
	// a dependent type's define value storage (DECISIONS 298): Go's carries an interior `_`, C++'s a final one, as every generated member.
	goDefineStore                                   = "define_value"
	cppDefineValue                                  = "defineValue_"
	macroStdSection, macroWarnSection, macroComment = "std", "warn", "#" // the non-name lines of text/cpp_macros.txt
)

const (
	StepElem BoundStep = iota
	StepKey
	StepValue
)

// The sides of a refinement a bound constant names: lower, upper of `..=`, upper of `..` (CODEGEN.md §5.15).
const (
	SideMin BoundSide = iota
	SideMax
	SideEnd
)

// The words of bound constants and range texts, a Float bound's width, and the decoders' refinement failures, the same bytes in every target (CODEGEN.md §5.15).
const (
	boundElem                                = "Elem"
	boundKey                                 = "Key"
	boundValue                               = "Value"
	rangeFloatBits                           = 64
	boundMin, boundMax, boundEnd             = "Min", "Max", "End"
	rangeExclusive, rangeInclusive           = "..", "..="
	textLower, textUpper, textExclusive      = "lower bound", "upper bound", "exclusive upper bound"
	textEachElem, textEachKey, textEachValue = "each element of ", "each key of ", "each value of "
	boundBytesText, boundCountText           = "the byte length of ", "the element count of "
)

const variantValue, variantByteLength, variantElementCount = "value", "byteLength", "elementCount"

const goLookupKeys, goLookupAt, noMemberKindFormat, loopLabelPrefix = "lookupKeys", "lookupAt", "Kind(%s)", "loop" // loopLabelPrefix starts LoopLabel; noMemberKindFormat is E8304's typ for a variant's case kind; a lookup's enum tables lookupKeys_<E>, lookupAt_<E> (CODEGEN.md §5.10)

// A pure function's caller beside the conformance test, the wording both generators share (DECISIONS 644 (D-FNRESULT)).
const PureCallerMethod, PureCallerFn = "The method", "The public function"
