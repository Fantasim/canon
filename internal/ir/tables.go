package ir

import (
	_ "embed"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

var defineKinds = []types.Kind{types.Int, types.Enum, types.Bool, types.String}

// cppRuntimeNames are the runtime headers' identifiers, which a define cannot take (CODEGEN.md §7.9).
var cppRuntimeNames = sync.OnceValue(func() map[string]bool { return nameSet(cppruntime.Identifiers()...) })

// The C name sets gen/c/runtime holds, read, never copied (CODEGEN.md §3.4 CN-06, §3.5 CN-08; DECISIONS 722, 733, 739): C23's and C++20's keywords together, which a derived C name may not be (E8011 cReserved); C23's keywords C++20 lacks, which a define of a package with a C emit may not be, beside cRuntimeNames, in a run with a C data emit and without; the C library list (E8011 cLibrary).
var (
	cKeywords = sync.OnceValue(func() map[string]bool {
		return nameSet(slices.Concat(cruntime.C23Keywords(), cruntime.Cpp20Keywords())...)
	})
	cOnlyKeywords  = sync.OnceValue(func() map[string]bool { return cOnly(cruntime.C23Keywords(), nameSet(cruntime.Cpp20Keywords()...)) })
	cHeaderNames   = sync.OnceValue(func() map[string]bool { return nameSet(cRuntimeNames(false)...) })
	cDataNames     = sync.OnceValue(func() map[string]bool { return nameSet(cRuntimeNames(true)...) })
	cLibraryNames  = sync.OnceValue(func() map[string]bool { return nameSet(cruntime.CLibrary()...) })
	cReservedShape = regexp.MustCompile(cruntime.CReservedPattern)
)

// The helper words of C types and constants (CODEGEN.md §3.3 CN-02, §8a.4 CS-08, CS-09): an enum's, a kind enum's, an id's, and a list or map constant's, stored like a value without a container.
var (
	cEnumHelpers  = []string{cruntime.CToName, cruntime.CToWire, cruntime.CFromWire, cruntime.CIsRetired, cruntime.CMember}
	cKindHelpers  = []string{cruntime.CToName, cruntime.CToWire, cruntime.CFromWire}
	cIDHelpers    = []string{cruntime.CToWire, cruntime.CFromWire, cruntime.CIsRetired}
	cConstHelpers = map[types.Kind][]string{types.List: {cruntime.CLen, cruntime.CAt}, types.Map: {cruntime.CLen, cruntime.CKeyAt, cruntime.CValueAt, cruntime.CFind}}
)

// The own words of a collection position below a value's root and at it, by kind, a keyed list's apart (CODEGEN.md §8a.5 CS-10, CS-14); the kinds of a structured fn result, stored as a value (§8a.2 CL-19), and of a value with a container (CS-10); CN-06's shapes an appended _ cannot clear (§3.4).
var (
	cCollWords = map[types.Kind]cWordSet{
		types.List:   {[]string{cruntime.CLen, cruntime.CBegin, cruntime.CNext}, []string{cruntime.CLen, cruntime.CAt}},
		types.Table:  {[]string{cruntime.CLen, cruntime.CFind, cruntime.CKey, cruntime.CRetired, cruntime.CBegin, cruntime.CNext}, []string{cruntime.CLen, cruntime.CAt, cruntime.CFind, cruntime.CKey, cruntime.CRetired}},
		types.Map:    {[]string{cruntime.CLen, cruntime.CKeyAt, cruntime.CFind, cruntime.CBegin, cruntime.CNext}, []string{cruntime.CLen, cruntime.CKeyAt, cruntime.CFind}},
		types.DepMap: {[]string{cruntime.CLen, cruntime.CKeyAt, cruntime.CFind, cruntime.CBegin, cruntime.CNext}, []string{cruntime.CLen, cruntime.CKeyAt, cruntime.CFind}},
	}
	cKeyedWords      = cWordSet{[]string{cruntime.CLen, cruntime.CFind, cruntime.CBegin, cruntime.CNext}, []string{cruntime.CLen, cruntime.CAt, cruntime.CFind}}
	cStructuredKinds = map[types.Kind]bool{types.Record: true, types.Variant: true, types.List: true, types.Map: true, types.DepMap: true, types.Table: true, types.TypeApp: true}
	cContainedKinds  = map[types.Kind]bool{types.Record: true, types.Variant: true, types.List: true, types.Map: true, types.DepMap: true, types.Table: true}
	cMemberShape     = regexp.MustCompile(cruntime.CMemberPattern)
	cMethodWrites    = []string{cruntime.CParamView, cruntime.CParamRow, cruntime.CParamCells} // a finite method's receiver and cells parameters, its cell reader's included (CS-11, CS-20; DECISIONS 759 (1))
	cCellWrites      = []string{cruntime.CParamView, cruntime.CParamCells}                     // a data emit's cell reader's, the one form a finite method has there (CS-20, CS-23)
	cOpenParams      = []string{                                                               // a data emit's opens' and scratch sizes' parameters (§5.11, §8a.12 CBR-01)
		cruntime.CParamBytes, cruntime.CParamLen, cruntime.CParamScratch, cruntime.CParamScratchBytes, cruntime.CParamNeed, cruntime.CParamErr, cruntime.CParamSnapshot, cruntime.CParamFiles,
	}
	cResultLocals = map[types.Kind]string{ // the local a lookup's or method's body writes by its result's kind, a row's and a collection handle's (CS-06, CS-14; DECISIONS 762)
		types.Record: cruntime.CLocalRow, types.Variant: cruntime.CLocalRow,
		types.List: cruntime.CLocalEl, types.Map: cruntime.CLocalEl, types.DepMap: cruntime.CLocalEl, types.Table: cruntime.CLocalEl,
	}
)

//go:embed text/cpp_std_names.txt
var cppStdNameText string

//go:embed text/shell_reserved.txt
var shellReservedText string

// shellReservedNames are SH-17's reserved names, by target: the section of the file named by the target's word, a line ending in `_` reserving every name it starts.
var shellReservedNames = sync.OnceValue(func() map[Target][]string {
	sections := parseSections(shellReservedText)
	return map[Target][]string{TargetBash: sections[check.TargetBash], TargetEnv: sections[check.TargetEnv]}
})

// cppStdNames are the standard-library names generated code writes and the runtime headers do not, which a define cannot take either (CODEGEN.md §7.9): the file's name lines.
var cppStdNames = sync.OnceValue(func() map[string]bool {
	return nameSet(parseSections(cppStdNameText)[macroStdSection]...)
})

// nameSet is the set of the given names.
func nameSet(names ...string) map[string]bool {
	s := make(map[string]bool, len(names))
	for _, n := range names {
		s[n] = true
	}
	return s
}

// kindSet is the set of the given kinds.
func kindSet(kinds ...types.Kind) map[types.Kind]bool {
	s := make(map[types.Kind]bool, len(kinds))
	for _, k := range kinds {
		s[k] = true
	}
	return s
}

// The portable subset's kinds: arithmetic, scalar, result, a checked range, template (CONFORMANCE.md §2.1, §2.2).
var (
	numericKinds = kindSet(types.Int, types.Float, types.Duration)
	floatKinds   = kindSet(types.Float)
	intKinds     = kindSet(types.Int)
	scalarKinds  = kindSet(types.Bool, types.Int, types.Float, types.String, types.Duration,
		types.Enum)
	resultKinds = kindSet(types.Bool, types.Int, types.Float, types.String, types.Duration,
		types.Enum, types.Ref)
	checkedRanges = kindSet(types.Int, types.Float, types.Duration)
	// templateKinds are the kinds a template interpolates; a ref only into a public table (DECISIONS 539 (D-FPTEXT), 646 (D-TPLBOOLREF)).
	templateKinds = kindSet(types.String, types.Int, types.Enum, types.Bool, types.Ref, types.Float, types.Duration)
	// recordValueKinds are the values read only through their fields: E9001 `record` when used whole (DECISIONS 524 (D-STRUCTPARAM)).
	recordValueKinds = kindSet(types.Record, types.Variant, types.Case, types.Ref)
)

// portableBuiltins are the portable built-ins and their argument kinds (CONFORMANCE.md §2.2): pow takes a Float and an Int exponent, its Float-exponent row E9001 `realExponent`; bitAnd, bitOr and bitXor take two or more, like min and max (DECISIONS 532 (D-POWINT), 537 (D-BITS)).
var portableBuiltins = map[string]builtinSpec{
	fnMin:        {fn: BuiltinMin, arity: minMinMax, variadic: true, kinds: numericKinds},
	fnMax:        {fn: BuiltinMax, arity: minMinMax, variadic: true, kinds: numericKinds},
	"abs":        {fn: BuiltinAbs, arity: 1, kinds: numericKinds},
	"clamp":      {fn: BuiltinClamp, arity: clampArity, kinds: numericKinds},
	"floor":      {fn: BuiltinFloor, arity: 1, kinds: floatKinds},
	"ceil":       {fn: BuiltinCeil, arity: 1, kinds: floatKinds},
	"round":      {fn: BuiltinRound, arity: 1, kinds: floatKinds},
	"sqrt":       {fn: BuiltinSqrt, arity: 1, kinds: floatKinds},
	"pow":        {fn: BuiltinPow, pos: []map[types.Kind]bool{floatKinds, intKinds}, realRow: true},
	"bitAnd":     {fn: BuiltinBitAnd, arity: minMinMax, variadic: true, kinds: intKinds},
	"bitOr":      {fn: BuiltinBitOr, arity: minMinMax, variadic: true, kinds: intKinds},
	"bitXor":     {fn: BuiltinBitXor, arity: minMinMax, variadic: true, kinds: intKinds},
	"bitNot":     {fn: BuiltinBitNot, arity: 1, kinds: intKinds},
	"shiftLeft":  {fn: BuiltinShiftLeft, pos: intPair},
	"shiftRight": {fn: BuiltinShiftRight, pos: intPair},
}

// intPair is the argument kinds of a shift: the value and the count, both integers (STDLIB.md §2.5).
var intPair = []map[types.Kind]bool{intKinds, intKinds}

// keyMethods are the methods that read a value by key, with the collections that read by key through each (STDLIB.md §5, §6; DECISIONS 317, 531 (D-KEYREAD)): `contains` on a table or keyed list tests an element.
var keyMethods = map[string]keyMethod{
	"get": {form: KeyGet, keyed: true, mapped: true}, "find": {form: KeyGet, keyed: true},
	"hasKey": {form: KeyHas, keyed: true}, "contains": {form: KeyHas, mapped: true},
}

// keyHelperPrefixes start each key read's helper name, by form (KeyHelperName); keyKinds are the kinds of key a key read takes.
var (
	keyHelperPrefixes = [...]string{KeyIndex: "keyAt", KeyGet: "keyGet", KeyHas: "keyHas"}
	keyKinds          = kindSet(types.String, types.Int, types.Enum)
)

// portableConversions are `Float(i)`, `Float32(x)` and `Int(f)` with the kinds each reads (CONFORMANCE.md §3); widthConversion takes a Float32 argument.
var portableConversions = map[string]builtinSpec{
	convFloat:                  {fn: BuiltinFloat, arity: 1, kinds: kindSet(types.Int)},
	types.Float32Type.String(): {fn: BuiltinFloat32, arity: 1, kinds: kindSet(types.Int, types.Float)},
	convInt:                    {fn: BuiltinInt, arity: 1, kinds: floatKinds},
}

// binaryOps are the portable binary operators by token (CONFORMANCE.md §2.2).
var binaryOps = map[syntax.TokenKind]Op{
	syntax.TokPlus: OpAdd, syntax.TokMinus: OpSub, syntax.TokStar: OpMul, syntax.TokSlash: OpDiv,
	syntax.TokPercent: OpMod, syntax.KwAnd: OpAnd, syntax.KwOr: OpOr, syntax.TokEq: OpEq,
	syntax.TokNe: OpNe, syntax.TokLt: OpLt, syntax.TokLe: OpLe, syntax.TokGt: OpGt, syntax.TokGe: OpGe,
}

// compoundOps are the operators of `x op= e` (GRAMMAR.md §5.10 has no `%=`).
var compoundOps = map[syntax.TokenKind]Op{
	syntax.TokAddAssign: OpAdd, syntax.TokSubAssign: OpSub, syntax.TokMulAssign: OpMul, syntax.TokDivAssign: OpDiv,
}

// unaryOps are the portable unary operators with their operand kinds.
var unaryOps = map[syntax.TokenKind]unarySpec{
	syntax.TokMinus: {op: OpNeg, kinds: numericKinds},
	syntax.KwNot:    {op: OpNot, kinds: kindSet(types.Bool)},
}

// fpComposites is the form of each composite type of FINGERPRINT.md §4.4 but the keyed list, one %s for its arguments.
var fpComposites = map[types.Kind]string{
	types.List: "list(%s)", types.Table: "table(%s)", types.Optional: "opt(%s)", types.Map: fpMap,
	types.DepMap: fpMap, types.Ref: "ref(%s)", types.LitUnion: "union(%s)",
}

// fpEncNames is `enc=` of a field (FINGERPRINT.md §4.5).
var fpEncNames = [...]string{types.EncPlain: fpNone, types.EncInt: fpEncInt, types.EncBits: "bits"}

var fpSources = [...]string{types.ArgField: "field%s", types.ArgParam: "param%s", types.ArgKey: "key(%s)"}

// The words of targets, modes, @cpp(access:) and a c emit's header (CODEGEN.md §2.1, CPP-01, §8a.3 CS-05), by value.
var (
	targetWords = [...]string{
		TargetGo: check.TargetGo, TargetCpp: check.TargetCpp, TargetTS: check.TargetTS,
		TargetJSON: check.TargetJSON, TargetView: check.TargetView, TargetText: check.TargetText,
		TargetBin: check.TargetBin, TargetBash: check.TargetBash, TargetEnv: check.TargetEnv, TargetC: check.TargetC,
	}
	modeWords = [...]string{
		ModeNone: "", ModeBaked: check.ModeBaked, ModeEmbedded: check.ModeEmbedded,
		ModeData: check.ModeData, ModeTypes: check.ModeTypes, ModeDefines: check.ModeDefines,
	}
	accessWords  = append([]string{""}, syntax.AccessModes()...) // indexed by Access
	cHeaderWords = [...]string{CHeaderInline: check.HeaderInline, CHeaderStable: check.HeaderStable}
)

// wayOf is the way out an E8019 finding names for each refusal kind (DECISIONS 305, 320; ERRORS.md §1.4, the Way rows).
var wayOf = map[diag.Kind]diag.Kind{
	diag.KindCaseField: diag.KindWayCaseField, diag.KindDefineKey: diag.KindWayDefineKey,
	diag.KindDependentDefault: diag.KindWayDependentDefault, diag.KindDependentOutsideField: diag.KindWayDependentOutsideField,
	diag.KindDependentConstant: diag.KindWayDependentConstant, diag.KindDependentType: diag.KindWayDependentType, diag.KindDependentEnclosingTable: diag.KindWayDependentEnclosingTable,
	diag.KindFieldlessCaseExportFn:   diag.KindWayFieldlessCaseExportFn,
	diag.KindForeignResolvedRef:      diag.KindWayForeignResolvedRef,
	diag.KindForeignTableLookupParam: diag.KindWayForeignTableLookupParam, diag.KindInlineFoldedKey: diag.KindWayInlineFoldedKey,
	diag.KindInputField: diag.KindWayInputField, diag.KindLegacyStruct: diag.KindWayLegacyStruct,
	diag.KindNeverDependent:      diag.KindWayNeverDependent,
	diag.KindUnselectedTableRead: diag.KindWayUnselectedTableRead, diag.KindOpenEnum: diag.KindWayOpenEnum, diag.KindOpenEnumFn: diag.KindWayOpenEnumFn, diag.KindOptionalConstant: diag.KindWayOptionalConstant,
	diag.KindRecordConstant: diag.KindWayRecordConstant, diag.KindRecordCycleThroughMethod: diag.KindWayRecordCycleThroughMethod,
	diag.KindRecordFieldCycle: diag.KindWayRecordFieldCycle, diag.KindRecursiveVariantCase: diag.KindWayRecursiveVariantCase,
	diag.KindRefConstant:          diag.KindWayRefConstant,
	diag.KindResolvedLookupResult: diag.KindWayResolvedLookupResult,
	diag.KindSelfReadNotAPath:     diag.KindWaySelfReadNotAPath, diag.KindTableField: diag.KindWayTableField,
	diag.KindVariantMethod: diag.KindWayVariantMethod,
	diag.KindShellVariant:  diag.KindWayShellVariant, diag.KindShellNestedCollection: diag.KindWayShellNestedCollection,
	diag.KindShellCollection: diag.KindWayShellCollection,
	diag.KindCTranslatedFn:   diag.KindWayCTranslatedFn, diag.KindCInputField: diag.KindWayCInputField,
	diag.KindCLongString: diag.KindWayCLongString, diag.KindCStructuredConstant: diag.KindWayCStructuredConstant,
	diag.KindCRefNoId: diag.KindWayCRefNoId,
}

// cScalarKinds are the kinds a list or map constant of c holds in its elements and keys, stored beside it (CODEGEN.md §8a.4 CS-08, §8a.9; DECISIONS 759 (3)): scalars, Strings, enums and ids.
var cScalarKinds = map[types.Kind]bool{
	types.Bool: true, types.Int: true, types.Float: true, types.String: true, types.LitUnion: true, types.Duration: true,
	types.Enum: true, types.VariantKind: true, types.Ref: true,
}

// The parts SH-13 refuses, each with its E8019 kind pair (ERRORS.md §1.4, DECISIONS 714), and the E8151 row's.
var (
	shellVariant       = &shellPart{what: diag.KindShellVariant, way: diag.KindWayShellVariant}
	shellCase          = &shellPart{what: diag.KindCaseField, way: diag.KindWayShellCase}
	shellNested        = &shellPart{what: diag.KindShellNestedCollection, way: diag.KindWayShellNestedCollection}
	shellEnvCollection = &shellPart{what: diag.KindShellCollection, way: diag.KindWayShellCollection}
	shellRecordCycle   = &shellPart{what: diag.KindRecordFieldCycle, way: diag.KindWayShellRecordCycle}
)

// shellCollections are the kinds SH-11 writes as arrays; noShellKinds those SH-13's last row refuses (E8151), as WIRE.md §5.9 refuses them in JSON.
var (
	shellCollections = kindSet(types.List, types.Map, types.DepMap, types.Table)
	noShellKinds     = kindSet(types.Range, types.Func, types.Pair, types.VariantKind, types.Define)
)

// The characters rule B refuses beyond the controls (SHELL.md SH-23): anywhere, and at an end beside white space.
var (
	envRefusedAnywhere = runeSet('"', '\'', '`', '$', '\\', '#')
	envRefusedAtEnd    = runeSet('\ufeff')
)

// runeSet is the set of the given characters.
func runeSet(rs ...rune) map[rune]bool {
	s := make(map[rune]bool, len(rs))
	for _, r := range rs {
		s[r] = true
	}
	return s
}

// shellNameFindings is the E8011 variant of each name problem of a shell plan (SHELL.md SH-15, SH-17).
var shellNameFindings = map[GoProblemKind]func(span source.Span, name, origin, target string) *diag.Builder{
	ShellNameStart: diag.E8011.AtShellName, ShellNameChar: diag.E8011.AtDerived, ShellReservedName: diag.E8011.AtShellReserved,
}

// unbuiltAlt is, for each mode a target's generator does not write yet, the mode an E8019 `unbuilt` finding offers instead (DECISIONS 320; owed for v0.2): baked, the one mode that always holds (CODEGEN.md §2.2); ModeNone for a mode that is built.
var unbuiltAlt = [...][len(modeWords)]Mode{
	TargetGo:  {ModeEmbedded: ModeBaked},
	TargetCpp: {ModeEmbedded: ModeBaked},
	TargetC:   {ModeEmbedded: ModeBaked}, // DECISIONS 721, 769
}

// branchKinds are the kinds a dependent type's branch may have (CODEGEN.md §5.6, E8017).
var branchKinds = kindSet(types.Bool, types.Int, types.Float, types.String, types.Duration,
	types.Enum, types.Ref)

// recordKinds are the kinds whose values are records: a record, a variant, a case.
var recordKinds = kindSet(types.Record, types.Variant, types.Case)

// goInitialisms is the closed initialism list of GoCap (CODEGEN.md §3.2).
var goInitialisms = nameSet("id", "url", "api", "http", "json", "ui", "db", "ip", "hp", "mp", "ts", "sql")

// goPredeclared are Go's predeclared identifiers (CODEGEN.md §3.4).
var goPredeclared = nameSet("any", "append", "bool", "byte", "cap", "clear", "close",
	"comparable", "complex", "complex64", "complex128", "copy", "delete", "error", boolFalse,
	"float32", "float64", "imag", "int", "int8", "int16", "int32", "int64", "iota", "len", "make",
	"max", "min", "new", "nil", "panic", "print", "println", "real", "recover", "rune", "string",
	boolTrue, "uint", "uint8", "uint16", "uint32", "uint64", "uintptr")

// goImportNames are the package names generated Go files import (CODEGEN.md §3.4).
var goImportNames = nameSet(GoRT, goJSON, goFmt, goIter, "os", "filepath", goAtomic, goSync,
	goTime, goErrors, goStrconv, goStrings, goMath, goRegexp, "embed", goSlices, goUTF8)

// cppOwnNames are the namespaces generated C++ declares itself, beside check's (CODEGEN.md §3.4).
var cppOwnNames = nameSet(cppDetail, cppConformance)

// cppWrittenIdents are the identifiers generated C++ writes unqualified beside the plan's names, an integer type or a helper: a constant named so is escaped (CODEGEN.md §3.4), as gen/cpp escapes a parameter of that name.
var cppWrittenIdents = nameSet(append(strings.Fields("int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t size_t double float bool"), CppToName, CppToWire, CppIsRetired, CppIsKnown, CppToCode)...)

// The fixed members of gen/cpp's classes and conformance namespace (CODEGEN.md §5, §7.2).
var (
	cppEntryMembers     = []string{"GetId", "id_", "GetRetired", "retired_"} // §5.3
	cppContainerMembers = []string{GoLen, GoAt, GoAll, GoFind, "rows_"}      // §5.9
	cppConformanceOwn   = []string{"g_code", "Capture"}                      // CONFORMANCE.md §7.2
	cppStoreMembers     = []string{storeCurrent, storeReload, "current_"}    // §5.11
	cppJSONHooks        = []string{"to_json", "from_json"}                   // §5.3
	cppEnumOverloads    = []string{CppToName, CppToWire, CppIsRetired}       // §5.2
	cppAccessMembers    = []string{cppDataStruct, cppBuild, GoGet}           // §7.3: a baked emit's access struct
)

// The names of a class's optional storage (§7.2) and of a data container (§5.9, §7.6).
var (
	cppOptMembers  = []string{CppOptMember, CppOptClass}
	cppHeadMembers = []string{"heads_", "heads_guard_"} // the access struct's, §5.9
	cppReadState   = []string{"area", "ba", "deps"}     // a <T>ReadState's bit area and judgements, §7.6
	cppBinHelpers  = []binHelper{                       // §7.6, in gen/cpp's order
		{(*CppNamePlan).looksUpHeads, []string{"KeyAt", "HasKey"}},
		{(*CppNamePlan).judgesRepeats, []string{"KeysDistinct"}},
		{(*CppNamePlan).looksUpDefines, []string{"DefineAt"}},
	}
)

// cppInputHelper is a set of §7.7 helpers with the input kinds that use it; nil kinds: always.
type cppInputHelper struct {
	kinds []types.Kind
	names []string
}

// cppInputHelpers are CODEGEN.md §7.7's helpers in gen/cpp's order; an enum uses <E>FromWire.
var cppInputHelpers = []cppInputHelper{
	{nil, []string{CppEnvText}},
	{[]types.Kind{types.Int, types.Float, types.Duration}, []string{"IsDecDigit", "AllDigits"}},
	{[]types.Kind{types.Int}, []string{"ParseIntLiteral"}},
	{[]types.Kind{types.Float}, []string{"ParseFloatLiteral"}},
	{[]types.Kind{types.String}, []string{"ParseStringLiteral"}},
	{[]types.Kind{types.Bool}, []string{"ParseBoolLiteral"}},
	{[]types.Kind{types.Duration}, []string{"DurationDigits", "ParseDurationLiteral"}},
}

// inputKinds name `not a valid <Kind>` of a LoadInputs failure line, a Float32 reading Float.
var inputKinds = map[types.Kind]string{
	types.Int: convInt, types.Float: convFloat, types.Bool: "Bool", types.Duration: "Duration",
	types.String: "String",
}

// The fixed Go names and imports of generated code (CODEGEN.md §2.8, §5.2–§5.11, §6.2).
var (
	goStdImports = []string{
		GoRT, goTime, goIter, goSync, goStrconv, goMath, goJSON, goFmt,
		goStrings, goSlices, goAtomic, goErrors, goRegexp, goTesting, goUTF8,
	}
	goDataImports  = []string{GoRT, goJSON, goFmt, goStrings, goSlices}
	goStoreMembers = []string{"current", storeCurrent, storeReload}
	// log-2026-09-24 "Loader parity".
	goJSONHelpers = []string{
		"jsonObject", "jsonKeys", "jsonNeed", "jsonMay", "jsonCell",
		"jsonRead", "jsonInt", "jsonSlot", "jsonSame",
	}
	goDataLocals = []string{
		"name", "path", "raw", goOut, "obj", "err", "f", GoRows, goValues,
		"keys", "i", GoIDStore, GoRetiredStore, "dir", "s", "ctx", "tag", "c", "key", "k", "r",
		"ok", "bad", goWant, "dst", "n", "lo", "hi", "v", "kr", "vr", "hasK", "hasV", "first",
		"empty", "marker", "a", "m", "af", "mf", "at", "disc", "unit",
	}
	goVectorCode       = "code"
	goCheckedOps       = map[Op]bool{OpAdd: true, OpSub: true, OpMul: true, OpDiv: true, OpMod: true}
	goVariantMembers   = []string{GoKindStore, GoCaseStore, GoKind}
	goIDEnumMethods    = []string{GoString, goMarshalText, goUnmarshalText, GoRetired} // CODEGEN.md §5.2, §5.3 (DECISIONS 379)
	goIDMethods        = append(slices.Clone(goIDEnumMethods), goPosition)
	goCodedIDMethods   = append(slices.Clone(goIDMethods), GoCode)
	goEnumMethods      = []string{GoString, GoWire, GoRetired}     // @codes and open enums keep these (DECISIONS 194, 379)
	goTextEnumMethods  = append(slices.Clone(goIDMethods), GoWire) // a closed enum without @codes, a kind enum
	goBranchMethods    = []string{GoString, goMarshalText, goUnmarshalText, goPosition}
	goCodesEnumMethods = append(slices.Clone(goEnumMethods), GoCode)
	goOpenEnumMethods  = append(slices.Clone(goEnumMethods), GoKnown) // DECISIONS 339
	goOpenCodesMethods = append(slices.Clone(goOpenEnumMethods), GoCode)
	goContainerMembers = []string{GoRows, GoLen, GoAt, GoAll, GoFind}
	textKinds          = kindSet(types.Bool, types.Int, types.Float, types.String, types.LitUnion, types.Duration, // what Decode<Fn>File reads (DECISIONS 340)
		types.Enum, types.Ref, types.Record, types.Variant, types.List, types.Map, types.Optional)
	goPointerKinds = kindSet(types.Record, types.Variant, types.Case, types.TypeApp) // nil marks absent (CODEGEN.md §4.3)
	goWalkedFns    = []FnKind{FnPrecomputed}                                         // whose results' refs a loader resolves once it has read them (CODEGEN.md §5.8, E8019 ResolvedLookupResult)
	goResolvedFns  = []FnKind{FnPrecomputed, FnLookup}                               // whose results' refs a data reader resolves as it reads them
	goStdOfKind    = map[types.Kind]string{
		types.List: GoRT, types.Map: GoRT, types.DepMap: GoRT, types.Duration: goTime,
	}
	cppReservedStart = regexp.MustCompile(cppReservedPattern)
	tsIdentPattern   = regexp.MustCompile(TSIdentPattern)
)

// The decoder's failure prefixes of a refinement (CODEGEN.md §5.15), each the run of E8154's variant between its site and its bound: one source for the text in every target.
var (
	FailValue = diag.RangeFailPrefix(variantValue)
	FailBytes = diag.RangeFailPrefix(variantByteLength)
	FailCount = diag.RangeFailPrefix(variantElementCount)
)
