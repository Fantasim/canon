package ir

// The emit targets of CODEGEN.md §2.1.
const (
	TargetGo Target = iota
	TargetCpp
	TargetTS
	TargetJSON
	TargetView
	TargetText
	TargetBin
	TargetBash
	TargetEnv
	TargetC
	targetCount
)

// The header forms of a c emit (CODEGEN.md §8a.3 CS-05): inline accessors, the default, or prototypes only.
const (
	CHeaderInline CHeader = iota
	CHeaderStable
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

// The shapes of a variable a bash or env file writes (SHELL.md SH-09, SH-11).
const (
	ShellScalar ShellVarKind = iota
	ShellIndexed
	ShellAssoc
	ShellKeys
	ShellLen
	ShellRetired
)

// How an associative array's or a _KEYS array's keys are read from its collection (SHELL.md SH-11).
const (
	ShellKeyNone ShellKeyForm = iota
	ShellKeyEntry
	ShellKeyField
	ShellKeyMap
)

// A bash or env file's fixed spellings and limits (SHELL.md SH-11, SH-14, SH-24, SH-25).
const (
	shellKeys, shellLen, shellRetired = "_KEYS", "_LEN", "_RETIRED"
	upperSnake                        = "upper_snake" // U, WIRE.md §5.5.2's conversion
	envLineMax                        = 65535         // an env line's most bytes
	shellElementsWarn                 = 100_000       // W8032: the most element assignments a bash file writes unwarned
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
	fpHeader                    = "canon-fp v2\n"
	fpRootLine                  = "root %s\n"
	fpFnLine                    = "%sfn %s %s\n"
	fpRecordHead, fpVariantHead = "type @%d record params=%d\n", "type @%d variant tag=%s\n"
	fpEnumHead, fpIDHead        = "type @%d enum wire=%s codes=%s\n", "type @%d id codes=%s\n"
	fpCaseLine, fpMemberLine    = "  case %s\n", "  member %s code=%s\n"
	fpFieldLine                 = "%sfield %s %s opt=%s none=%s unit=%s enc=%s\n"
	fpMap, fpKeyed, fpDep       = "map(%s)", "keyed(%s,%s)", "dep(%s;%s%s)"
	fpNoneArgs                  = "nn(%s;%s)"
	fpArm                       = ",%s=%s"
	fpCaseType, fpPairs         = "case(%s,%s)", "pairs(%s,%s,%d)"
	fpNamed, fpNamedArgs        = "@%d", "@%d<%s>"
	fpPath                      = "[%s]"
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
	curDir              = "."
	qnameSep            = "."
	parentDir           = ".."
	severalCopies       = 2 // the fewest copies an emit with a list out writes (CODEGEN.md §2.1)
	pathSep             = "/"
	cppScope            = "::"
	docSep              = "\n\n" // GRAMMAR.md §9.1: package docs of several files
	boolFalse, boolTrue = "false", "true"
	cppReservedRun      = "__"
	cppReservedPattern  = "^_[A-Z]" // a C++ name reserved to the implementation starts `_[A-Z]` (CODEGEN.md §3.4)
	canonSelf           = "self"
	selfPrefix          = canonSelf + underscore
	presenceMark        = "?"
	boundStem           = "opt"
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

// Generated C++ names gen/cpp declares (CODEGEN.md §3.3, §5, §7.2, CONFORMANCE.md §7.2); CppLoad is the static Load of records, containers and the snapshot and detail's Load<V>, cppShow the conformance file's printer of an optional input.
const (
	cppDetail        = "detail"
	cppConformance   = "conformance"
	cppConstPrefix   = "k"
	cppFromWire      = "FromWire"
	cppKey, cppKeys  = "Key", "Keys"
	CppLoad          = "Load"
	cppByPrefix      = "by"
	cppShow          = "Show"
	CppDecode        = "Decode" // detail's decoder overloads (CODEGEN.md §7.2), Decode<Alias>
	CppParse         = "Parse"  // types mode's public static Parse (CODEGEN.md §5.13, DECISIONS 361)
	CppResolve       = "Resolve"
	CppVariantMember = "value_" // a variant's or dependent type's std::variant (§5.5, §5.6)
	CppToPosition    = "ToPosition"
	CppOpenWire      = "wire_"
	CppMatchPattern  = "MatchPattern" // §7.7's pattern search, the input helper a loader calls by name
	CppEnvText       = "EnvText"      // §7.7's variable reader, the input helper each LoadInputs block calls
	// An enum's detail tables and helpers (CODEGEN.md §5.2): a closed @codes enum's k<E>Codes, k<E>CodeOrdinals, <E>Ordinal; <E>OrdinalOfCode and k<E>CodeSlots of a code to a position (DECISIONS 620); an opened enum's k<E>Wires, k<E>WireNames, k<E>WireCodes of its .gen.cpp, and its helpers IsKnown, ToCode, IsRetired, one overload per enum (DECISIONS 362).
	cppCodes, cppCodeOrdinals, cppOrdinal = "Codes", "CodeOrdinals", "Ordinal"
	cppOrdinalOfCode, cppCodeSlots        = "OrdinalOfCode", "CodeSlots"
	cppWires, cppWireNames, cppWireCodes  = "Wires", "WireNames", "WireCodes"
	CppToName, CppToWire                  = "ToName", "ToWire"
	CppIsKnown, CppToCode, CppIsRetired   = "IsKnown", "ToCode", "IsRetired"
)

// The optional storage's and the data readers' names, which gen/cpp writes (CODEGEN.md §7.2, §7.6).
const (
	CppOptMember, CppOptClass      = "opt", "opt_t"
	CppPresenceMember              = "presence"
	CppGetPrefix, CppSetPrefix     = "get_", "set_"
	CppOpen                        = "Open"
	CppReadState                   = "ReadState"
	CppMinRow                      = "MinRow"
	CppAllocPerByte                = "AllocPerByte"
	CppOrderMember, CppRowOfMember = "order_", "rowOf_"
	cppNoDefaults                  = "NoDefaults" // detail::<P>NoDefaults, the tag of the constructor writers build a class with (CODEGEN.md §5.14, §7.2)
	CppNoDefaultsNew               = "New"        // its static New<T>(), which builds T through that constructor
)

// How another package's same C++ name meets a name: only overloads, TU-locals, namespaces pass.
const (
	meetsNever cppMeet = iota
	meetsOverload
	meetsLocal
	meetsNamespace
)

// The fixed Go names the plan declares and gen/go's templates write (CODEGEN.md §5.2–§6.2); GoID, GoKind and GoGet also form an id type's and a key getter's, a kind enum's and an accessor's names.
const (
	GoID                                   = "ID"
	GoRetired                              = "Retired"
	GoKind                                 = "Kind"
	GoString                               = "String"
	GoWire                                 = "Wire"
	goMarshalText                          = "MarshalText" // CODEGEN.md §5.2, §5.3 (DECISIONS 379)
	goUnmarshalText                        = "UnmarshalText"
	goPosition                             = "Position"
	goPositionField                        = "position" // the baked id struct's field (CODEGEN.md §5.3)
	GoCode                                 = "Code"
	GoKnown                                = openKnown
	GoLen                                  = "Len"
	GoAt                                   = "At"
	GoAll                                  = "All"
	GoFind                                 = "Find"
	GoGet                                  = "Get"
	GoRows                                 = "rows"
	GoIDStore, GoRetiredStore, GoKindStore = "id", "retired", "kind"
	GoCaseStore                            = "value"
	GoPresentBits                          = "present_bits" // a record's presence bits (CODEGEN.md §6.1, DECISIONS 628)
	GoOrderStore                           = "order"
	GoFileStore                            = "file"
	GoRowOfStore                           = "rowOf" // a coded data-mode table's index from id position to row (CODEGEN.md §5.9)
)

// Generated Go names and the reference layout's own names (CODEGEN.md §3.3, §5.2–§6.2); goAsPrefix pairs C++'s, goFindByPrefix TypeScript's.
const (
	goAsPrefix, cppAsPrefix        = "As", "As"
	goParsePrefix                  = "Parse"
	goMembersSuffix                = "Members"
	liveMembersSuffix              = "LiveMembers"
	fromCodeSuffix                 = "FromCode"
	goCountSuffix                  = "Count"
	goFindByPrefix, tsFindByPrefix = "FindBy", "findBy"
	goIndexSuffix                  = "Index"
	goTableSuffix                  = "Table"
	goDataSuffix                   = "Data"
	goValuesSuffix                 = "Values"
	goBuildPrefix                  = "build"
	goDataLocal                    = "d"
	goPluralSuffix                 = "s"
	goSelf                         = "self"
	goScopePackage                 = "package"
	goParamsSuffix                 = "()"
	// The package-level tables an enum's methods read, by role; the type's name follows after an underscore (DECISIONS 393).
	GoTableNames, GoTableWires, GoTableKeys     = "enumNames", "enumWires", "enumKeys"
	GoTableByWire, GoTableCodes, GoTableMembers = "enumByWire", "enumCodes", "enumMembers"
	GoTableNumbers, GoTableByCode, GoTableRank  = "enumNumbers", "enumByCode", "enumRank"
	GoTableCodeOf, GoTableCodeSlots             = "enumCodeOf", "enumCodeSlots" // a coded id's codes in entry order; a direct strategy's slots (DECISIONS 620)
)

// The standard packages generated Go imports, by the name code uses; GoRT names the runtime's directory too (CODEGEN.md §2.3, §2.8).
const (
	GoRT                          = "rt"
	goTime, goIter, goSync        = "time", "iter", "sync"
	goStrconv, goMath, goJSON     = "strconv", "math", "json"
	goFmt, goErrors, goStrings    = "fmt", "errors", "strings"
	goAtomic, goTesting, goSlices = "atomic", "testing", "slices"
	goRegexp                      = "regexp"
	goUTF8                        = "utf8" // unicode/utf8: a types-mode decoder's document is UTF-8 (WIRE.md §3.1)
)

// Names both generators' stores and loaders write (CODEGEN.md §5.11, §6.1).
const (
	storeCurrent, storeReload = "Current", "Reload"
	goOut, goValues           = "out", "values"
)

// Runtime inputs: LoadInputs, Go's input_<T>_<store>, C++'s detail::<P>Inputs (CODEGEN.md §5.12).
const (
	loadInputs                            = "LoadInputs"
	goInputPrefix                         = "input_"
	goInputOKSuffix, goInputPatternSuffix = "_OK", "_Pattern"
	goInputsLoaded                        = "inputsLoaded_"
	goInputErrs                           = "errs"
	branchWord                            = "Branch" // dependent types (§5.6): TBranch, Go's Branch, C++'s GetBranch
	goBranchStore                         = "branch"
	asValueSuffix                         = "Value"       // As<Branch>Value of a ref into a load.defines table
	defineValueSuffix                     = asValueSuffix // a define ref's value getter, <F>Value (CODEGEN.md §5.8)
	goDefinesPrefix                       = "defines"
	goJSONDefine                          = "jsonDefine"
	cppDefinesSuffix                      = "Defines"
	cppBranchesSuffix                     = "Branches" // detail::k<T><F>Branches (CODEGEN.md §5.6, DECISIONS 350)
)

// Data mode's generated names and its loaders' fixed locals (CODEGEN.md §3.3, §5.9–§6.1); goStoreSuffix also names the store variable.
const (
	goSchemaSuffix, tsSchemaSuffix                = "Schema", "Schema"
	goLoadPrefix                                  = "Load"
	goDecodePrefix                                = "decode"
	branchesPrefix                                = "branches" // a build-time branch table, Go and TS (CODEGEN.md §5.6, DECISIONS 350)
	goSnapshotSuffix                              = "Snapshot"
	goStoreSuffix                                 = "Store"
	goBinPrefix                                   = "bin"
	goMinRowPrefix                                = "binMinRow"
	goMembersPrefix                               = "members"
	goOpenPrefix, tsOpenPrefix                    = "Open", "open"
	goAllocSuffix, tsAllocSuffix                  = "AllocPerByte", "AllocPerByte"
	goJSONRowID, goJSONTable, goJSONMap           = "jsonRowID", "jsonTable", "jsonMap"
	goJSONKeyPath, goJSONDocument, goJSONDuration = "jsonKeyPath", "jsonDocument", "jsonDuration"
	goPublicDecode                                = CppDecode // types mode's public Decode<T> (CODEGEN.md §5.13)
	goTextFileSuffix                              = "File"    // a @text fn's types-mode Decode<Fn>File (DECISIONS 340)
	goPkgSuffix                                   = "pkg"     // the alias of an import Go-named like a predeclared identifier, maxpkg (CODEGEN.md §3.4)
	goInt64Bits                                   = 64
	goRankPrefix, goExpectPrefix                  = "rank", "binExpect"
)

// How a data reader checks a ref (GoNamePlan.RefCheck; BINARY.md §6.3): not at all; in the file read, its target alone holding the class or one of several; in its target's file of the snapshot.
const (
	GoRefUnchecked GoRefCheck = iota
	GoRefOwnFile
	GoRefHolderFile
	GoRefSnapshot
)

var goBinLocals = []string{ // the fixed locals of data mode's binary readers and openers (CODEGEN.md §3.4, decision 182)
	"r", goOut, "ctx", "dst", "f", "err", "i", "c", "s", "dir", "path", "label", "b", "n", GoRows, "area", "later", "areaAt", "hold", "key", GoIDStore,
}

// Make hooks, rows and readers of other packages' classes (CODEGEN.md §2.8, §5.9, §5.14; DECISIONS 323).
const (
	hookMake                = "Make"  // Go Make_<T> and MakeCase_<V>_<Case>, C++ detail::<P>Make
	hookCase                = "Case"  // a case-type hook: Go MakeCase_<V>_<Case>, C++ Case_<V>_<Case>
	hookEntry               = "Entry" // an entry hook: Go MakeEntry_<T>, C++ Entry_<T>
	rowSuffix               = "Row"
	goRecord, goRecordStore = "Record", "record"
	cppReadPrefix           = "Read"                // a C++ reader of another package's class, Read_<Seg1>_…_<T>
	goHookPrefix            = hookMake + underscore // Make_: the interior _ keeps hooks apart from §3.3's names
)

// Translated fns and the conformance file (CODEGEN.md §3.3, §5.10; CONFORMANCE.md §7).
const (
	goTestPrefix, goConformanceSuffix = "Test", "Conformance"
	goOKSuffix                        = "Ok"
	goTestingLocal                    = "t"
	goWant                            = "want" // a vector's expected value, and a loader's local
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

const (
	tsModuleScope                               = "module"
	tsPureMark                                  = "$"
	TSIdentPattern                              = `^[A-Za-z_$][A-Za-z0-9_$]*$` // a TypeScript identifier as generated code spells it; gen/ts compiles the same text
	tsIDSuffix, tsKindSuffix, tsBranchSuffix    = "Id", "Kind", "Branch"
	tsDecodePrefix, tsParsePrefix, tsReadPrefix = "decode", "parse", "read"
	tsLiveMembers                               = liveMembersSuffix
	tsMembersName, tsNamesName, tsIndexName     = "Members", "Names", "Index"
	tsCodesName                                 = "Codes"
	tsIsPrefix                                  = "is"    // is<E>Known of an opened enum (DECISIONS 362)
	openKnown                                   = "Known" // an opened enum's known check: Go's Known method, TypeScript's <E>Known (DECISIONS 339, 362)
	tsContainerScope                            = "container "
	tsNameSuffix                                = "Name"
	tsIDProp, tsRetiredProp, tsKindProp         = "id", "retired", "kind"
	tsCanonRowScope                             = "CanonRow of " // the scope of a row of another package's record (CanonRow<T, K>)
)

// The names a baked cpp emit adds (CODEGEN.md §5.3, §5.10, §7.3; decision 293).
const (
	cppIDSuffix                                    = "Id"
	cppRefData                                     = "_ref"
	cppCellsSuffix                                 = "Cells"
	cppDataStruct, cppBuild                        = "Data", "Build"
	CppBulkMinElems, cppBulkPrefix, cppElemsSuffix = 8, "kBulk", "Elems" // gen/cpp's fewest array elements, kBulk<N>, k<NAME>Elems (DECISIONS 392)
	cppNestedIndex, cppTempPrefix                  = "n", "t"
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

// The words of bound constants and range texts, and a Float bound's width, the same bytes in every target (CODEGEN.md §5.15).
const (
	boundElem, boundKey, boundValue = "Elem", "Key", "Value"
	rangeFloatBits                  = 64
	boundMin, boundMax, boundEnd    = "Min", "Max", "End"
	rangeExclusive, rangeInclusive  = "..", "..="
)

const variantValue, variantByteLength, variantElementCount = "value", "byteLength", "elementCount"

const goLookupKeys, goLookupAt = "lookupKeys", "lookupAt" // a lookup's enum tables lookupKeys_<E>, lookupAt_<E> (CODEGEN.md §5.10)

const noMemberKindFormat = "Kind(%s)" // E8304's typ for a variant's case kind

const loopLabelPrefix = "loop" // starts LoopLabel

// A pure function's caller beside the conformance test, the wording both generators share (DECISIONS 644 (D-FNRESULT)).
const PureCallerMethod, PureCallerFn = "The method", "The public function"

// The words of C names (CODEGEN.md §3.3 CN-02, CN-05, CN-11; DECISIONS 678, 722): gen/c writes every name from the plan and these, declaring none of its own.
const (
	CToName, CToWire, CFromWire      = CppToName, CppToWire, cppFromWire
	CIsRetired, CMember, CLiveMember = CppIsRetired, "Member", "LiveMember"
	CFromCode, CToPosition, CView    = fromCodeSuffix, CppToPosition, "View"
	CKind, CBranch, CID              = GoKind, branchWord, cppIDSuffix
	CLen, CAt, CReadAt               = GoLen, GoAt, "ReadAt"
	CGet, CGetID, CFind              = GoGet, "GetId", GoFind
	CFindBy, CKey, CRetired          = goFindByPrefix, cppKey, GoRetired
	CRead, CReadRec, CBegin          = cppReadPrefix, "ReadRec", "Begin"
	CNext, CKeyAt, CValueAt          = "Next", "KeyAt", "ValueAt"
	CReadValueAt, CAtValue, CGetKind = "ReadValueAt", "AtValue", "GetKind"
	CAs, CValue, CRow                = cppAsPrefix, asValueSuffix, rowSuffix
	CElem, CCell, CResult            = boundElem, "Cell", "Result"
)

// C names' own parts: a count's and a code index's words, reference layout's d_, the include guard's ends (CODEGEN.md §3.3 CN-02, §3.5 CN-08), C's reserved shapes (_X, __ and C17 §7.31's library shapes) and the word CN-01 keeps for canon.
const (
	cCount, cLiveCount, cOrdinalOfCode = goCountSuffix, "LiveCount", cppOrdinalOfCode
	cDetail, cGuardStart, cGuardEnd    = "d", "CANON_C_GEN_", "_H"
	cReservedPattern                   = `^(_[A-Z]|E[0-9A-Z]|(is|to|str|mem|wcs)[a-z])|__`
	cCanon                             = "canon"
)
