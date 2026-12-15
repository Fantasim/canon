package tsgen

import "regexp"

// Files and headers (CODEGEN.md §2.3–§2.5).
const (
	conformanceSuffix         = ".conformance.test.ts"
	jsExt                     = ".js"
	importTypeFormat          = "import type * as %s from \"%s\";"
	importValueFormat         = "import * as %s from \"%s\";"
	importAliasFormat         = "%s as %s"
	importNodeTest            = "import { test } from \"node:test\";"
	importNodeAssert          = "import * as assert from \"node:assert/strict\";"
	helperOrigin              = "the helper block"
	importOrigin              = "an import of %s"
	bannerLines               = 3
	identPattern              = `^[A-Za-z_$][A-Za-z0-9_$]*$`
	declPattern               = `^(?:export )?(?:class|function|interface|type|const|let) ([A-Za-z_$][A-Za-z0-9_$]*)`
	canonEvalErrorName        = "CanonEvalError"
	canonTableInterface       = "CanonTable"
	canonRowName              = "CanonRow"
	cellsPerLine              = 16
	maxSafeInt          int64 = 1<<53 - 1
)

// Punctuation and layout.
const (
	newline      = "\n"
	indent       = "  "
	space        = " "
	dot          = "."
	comma        = ","
	semicolon    = ";"
	listSep      = ", "
	listEnd      = ",\n"
	keyValueSep  = ": "
	underscore   = "_"
	parentDir    = ".."
	currentDir   = "./"
	lparen       = "("
	rparen       = ")"
	lbrace       = "{"
	rbrace       = "}"
	lbracket     = "["
	rbracket     = "]"
	plusSep      = " + "
	orSep        = " || "
	unionSep     = " | "
	assignSep    = " = "
	strictEq     = " === "
	notOp        = "!"
	minus        = "-"
	optionalDot  = "?."
	coalesceOp   = " ?? "
	coalesceNull = " ?? null"
	asKw         = " as "
	emptyObject  = "{}"
	emptyString  = `""`
	zeroLit      = "0"
	bigSuffix    = "n"
	// branchTableFormat, branchEntryFormat and branchGetFormat write and read a build-time branch table (CODEGEN.md §5.6, DECISIONS 350).
	branchTableFormat = "const %s: ReadonlyMap<%s, %s> = " + pureCall + "new Map<%s, %s>(%s);"
	branchEntryFormat = "[%s, %s]"
	branchGetFormat   = "%s.get(%s)!"
	negativeZero      = "-0"
	decimal           = 10
	float32Bits       = 32
	float64Bits       = 64
	int64Bits         = 64
	pairFields        = 2
	vectorWant        = "want"
	vectorCode        = "code"
	vectorTail        = 2
)

// Doc comments (CODEGEN.md §2.6).
const (
	docOpen           = "/**"
	docClose          = "*/"
	docEnd            = " */"
	docStar           = " * "
	docStarEmpty      = " *"
	commentEnd        = "*/"
	commentEndEscaped = "*\\/"
)

// A Duration read as an integer count of its unit, in milliseconds (WIRE.md §5.1).
const durationScaleFormat = "(%s * %s)"

// TypeScript types and literals.
const (
	tsNumber                       = "number"
	tsString                       = "string"
	tsBoolean                      = "boolean"
	tsBigint                       = "bigint"
	tsNull                         = "null"
	tsUndefined                    = "undefined"
	unionConstPrefix               = "$$union"
	spreadMark                     = "..."
	tsUnknown                      = "unknown"
	tsNever                        = "never"
	boolKeys                       = "\"false\" | \"true\""
	boolKeyList                    = "[\"false\", \"true\"]"
	identityWire                   = "($k) => $k"
	codeWireFormat                 = "($k) => String(%s[$k])"
	objectType                     = "Record<string, unknown>"
	mathObject                     = "Math"
	mathAbs                        = "abs"
	mathMin, mathMax               = "min", "max"
	mathFround                     = "fround"
	stringFn                       = "String"
	kindStringName                 = stringFn // the type String, named as its kind
	kindBoolName, kindDurationName = "Bool", "Duration"
	kindCaseName                   = "case"
)

// Names of generated items (CODEGEN.md §3.3).
const (
	kindSuffix    = "Kind"
	branchSuffix  = "Branch"
	idSuffix      = "Id"
	membersSuffix = "Members"
	namesSuffix   = "Names"
	indexSuffix   = "Index"
	codesSuffix   = "Codes"
	schemaSuffix  = "Schema"
	kindProp      = "kind"
	idProp        = "id"
	protoKey      = "__proto__"
	retiredProp   = "retired"
	pureMark      = "$"
	escapeMark    = pureMark // the suffix of an escaped parameter or local (CODEGEN.md §3.4)
	selfParam     = "self"
	readPrefix    = "read"
	decodePrefix  = "decode"
)

// The helper units of CODEGEN.md §8.2 the generator references.
const (
	canonMapName                                        = "CanonMap"
	canonFreezeName                                     = "canonFreeze"
	canonListName                                       = "canonList"
	canonIndexName                                      = "canonIndex"
	canonFromCodeName                                   = "canonFromCode"
	canonLiveName                                       = "canonLive"
	canonTableName                                      = "canonTable"
	canonIntName                                        = "canonInt"
	canonNegName                                        = "canonNeg"
	canonFName                                          = "canonF"
	canonF32Name                                        = "canonF32"
	canonFroundName                                     = "canonFround"
	canonF32TextName, canonFixedName, canonIntFixedName = "canonF32Text", "canonFixed", "canonIntFixed"
	canonHexName, canonSpecName, canonDurationTextName  = "canonHex", "canonSpec", "canonDurationText"
	bigHelperSuffix                                     = "Big"
	canonFailName                                       = "canonFail"
	canonDivDurationName                                = "canonDivDuration"
	canonCheckRangeName                                 = "canonCheckRange"
	canonCheckWidthName                                 = "canonCheckWidth"
)

// The decoder helper units of text/decode.ts.txt.
const (
	decAtName          = "decAt"
	decBigName         = "decBig"
	decBitName         = "decBit"
	decBitsName        = "decBits"
	decBoolName        = "decBool"
	decCodeName        = "decCode"
	decEntryName       = "decEntry"
	decDurationName    = "decDuration"
	decEmptyArrayName  = "decEmptyArray"
	decEmptyObjectName = "decEmptyObject"
	decEnumName        = "decEnum"
	decF32Name         = "decF32"
	decFailName        = "decFail"
	decFloatName       = "decFloat"
	decGetName         = "decGet"
	decIntKeyName      = "decIntKey"
	decBigKeyName      = "decBigKey"
	decInName          = "decIn"
	decInBigName       = "decInBig"
	decIntName         = "decInt"
	decKeyedName       = "decKeyed"
	decListName        = "decList"
	decMapName         = "decMap"
	decObjectName      = "decObject"
	decPairsName       = "decPairs"
	decSameName        = "decSame"
	decStringName      = "decString"
	decStrInName       = "decStrIn"
	decTableName       = "decTable"
	decCountInName     = "decCountIn"
	decUniqueName      = "decUnique"
)

// Refinements at run time and bound constants (CODEGEN.md §2.5 T19, §5.15).
const (
	tsInfinity     = "Infinity"
	tsNegInfinity  = "-Infinity"
	boundDocFormat = "/** The %s of %s, from its refinement %s. */\n"
	rowKeyFormat   = "($e) => $e.%s"
)

// Declaration shapes (CODEGEN.md §5, §8.3).
const (
	// pureCall precedes every call or `new` that builds a top-level value, so a bundler drops the declaration when nothing reads it (CODEGEN.md §8.1).
	pureCall               = "/*#__PURE__*/ "
	unionFormat            = "export type %s = %s;\n"
	openUnionFormat        = "export type %s = %s | (string & {});\n"
	arrayConstFormat       = "const %s: ReadonlyArray<%s> = %s;\n"
	membersFormat          = "export const %s: ReadonlyArray<%s> = " + pureCall + "Object.freeze([%s]);\n"
	recordConstFormat      = "export const %s: Readonly<Record<%s, %s>> = " + pureCall + "Object.freeze({ %s });\n"
	emptyRecordConstFormat = "export const %s: Readonly<Record<%s, %s>> = " + pureCall + "Object.freeze({});\n"
	codedMembersFormat     = "export const %[1]s: ReadonlyArray<%[2]s> = " + pureCall + "Object.freeze(" + pureCall + "Object.keys(%[3]s) as %[2]s[]);\n"
	codedLiveFormat        = "export const %s: ReadonlyArray<%s> = " + pureCall + "%s(%s, [%s]);\n"
	fromCodeFormat         = "export const %s: (code: %s) => %s | null = " + pureCall + "%s(%s);\n"
	privateIndexFormat     = "const %s = " + pureCall + "%s(%s);\n"
	emptyInterfaceFormat   = "export interface %s {}\n"
	propFormat             = "  readonly %s: %s;\n"
	branchArmFormat        = "  | { readonly branch: %s; readonly value: %s }"
	bareCaseFormat         = "{ readonly kind: %s }"
	bareLitFormat          = "{ kind: %s }"
	constFormat            = "export const %s = %s;\n"
	typedConstFormat       = "export const %s: %s = %s;\n"
	freezeFormat           = pureCall + "%s<%s>(%s)"
	freezeBareFormat       = pureCall + "%s(%s)"
	frozenConstFormat      = "const %[1]s: %[2]s = " + pureCall + "%[3]s<%[2]s>(%[4]s);\n"
	tableFormat            = "export const %[1]s: CanonTable<%[2]s, %[3]s>%[6]s = " + pureCall + "canonTable(%[4]s, ($e) => $e.%[5]s%[7]s);\n"
	codedTableFormat       = "export const %s: CanonTable<%s, %s>%s = " + pureCall + "%s;\n"
	canonTableCallFormat   = "canonTable(%s, ($e) => $e.%s%s)"
	codedWrapFormat        = "(($t) => %[1]sObject.freeze({ ...$t, %[2]s: ($code: %[3]s): %[4]s | null => { const $id = %[5]s($code); return $id === null ? null : $t.find($id); } }))(%[1]s%[6]s)"
	findSigFormat          = "%s(%s: %s): %s | null"
	findReadFormat         = "%s: %s"
	findersTypeFormat      = " & { %s }"
	findersArgFormat       = ", { %s }"
	findSep                = "; "
	offsetFormat           = "(%s - %s)"
	offsetUpFormat         = "(%s + %s)"
	strideFormat           = "%s * %d"
	boolOrdinalFormat      = "(%s ? 1 : 0)"
	indexOfFormat          = "%s[%s]"
	readonlyArrayFormat    = "ReadonlyArray<%s>"
	readonlyMapFormat      = "ReadonlyMap<%s, %s>"
	readonlyRecordFormat   = "Readonly<Record<%s, %s>>"
	mapEntryFormat         = "[%s, %s]"
	newMapFormat           = pureCall + "new CanonMap<%s, %s>(%s)"
	canonListFormat        = pureCall + "%s<%s>(($r) => %s)"
	listItemFormat         = "$r(%s)"
	entryTypeFormat        = "readonly [%s, %s]"
	branchValueFormat      = "{ branch: %s, value: %s }"
)

// Translated functions (CONFORMANCE.md §2.3, §3).
const (
	callFormat      = "%s(%s)"
	call2Format     = "%s(%s, %s)"
	checkFormat     = "%s(%s, %s, %s)"
	letFormat       = "%sconst %s = %s;\n"
	returnFormat    = "%sreturn %s;\n"
	ifOpenFormat    = "%sif (%s) {\n"
	elseIfFormat    = "%s} else if (%s) {\n"
	condFormat      = "%s ? %s : %s"
	nullGuardFormat = "%s === null ? null : %s(%s)"
)

// Control flow of translated functions (CONFORMANCE.md §2.5, CODEGEN.md §5.10); `$<N><role>` names a temporary, `loop<N>` a label.
const (
	varFormat        = "%slet %s: %s = %s;\n"
	assignFormat     = "%s%s = %s;\n"
	voidFormat       = "%svoid %s;\n"
	switchOpenFormat = "%sswitch (%s) {\n"
	caseLabelLine    = "%scase %s:\n"
	caseOpenFormat   = "%scase %s: {\n"
	defaultOpen      = "%sdefault: {\n"
	breakLine        = "%sbreak;\n"
	breakLabelLine   = "%sbreak %s;\n"
	continueLine     = "%scontinue;\n"
	failLine         = "%s%s;\n"
	forOpenFormat    = "%s%sfor (let %s = %s; %s < %s; %s++) {\n"
	labelSep         = ": "
	tempFormat       = "$%d%s"
	nextOne          = " + 1"
	tempLow          = "lo"
	tempHigh         = "hi"
	tempIndex        = "i"
	tempMatch        = "m"
	failFormat       = "%s(%s, %s)"
	caseSep          = " "
	switchDefault    = "default:"
	iifeFormat       = "((%[1]s: %[2]s): %[3]s => { switch (%[1]s) { %[4]s} })(%[5]s)"
	iifeOptFormat    = "((%[1]s: %[2]s): %[3]s => { if (%[1]s === null) { return %[6]s; } switch (%[1]s) { %[4]s} })(%[5]s)"
	fnQNameFormat    = "%s.%s"
)

// Decoders (CODEGEN.md §5.13, §8.1).
const (
	rawParam           = "$raw"
	pathParam          = "$path"
	rowIDLocal         = "$rowId"
	jsonParam          = "json"
	objVar             = "$o"
	discVar            = "$disc"
	tagVar             = "$tag"
	localPrefix        = "$v"
	rawPrefix          = "$r"
	optionalMark       = "?"
	lambdaRaw          = "$x"
	lambdaPath         = "$p"
	lambdaKey          = "$k"
	pairRawA           = "$a"
	pairRawB           = "$b"
	pairPathA          = "$pa"
	pairPathB          = "$pb"
	dollarKey          = "$"
	defaultedFormat    = "%s === undefined ? %s : %s"
	nullOrFormat       = "%s === null ? null : %s"
	orNullFormat       = "(%s ?? null)"
	lambdaFormat       = "($x, $p) => %s"
	tableLambdaFormat  = "($x, $p, $rowId) => %s"
	keyLambdaFormat    = "($k, $p) => %s"
	pairsLambdaFormat  = "($a, $b, $pa, $pb) => ({ %s })"
	typeArgsFormat     = "<%s>"
	caseLabelFormat    = "    case %s:\n"
	branchReturnFormat = "      return %s;\n"
	idReadFormat       = "$rowId ?? decString(decGet($o, \"$id\", $path + \".$id\"), $path + \".$id\")"
	retiredReadFormat  = "decGet($o, \"$retired\") === undefined ? false : (decGet($o, \"$retired\") === true || decFail($path + \".$retired\", \"expected true\"))"
	rowTypeFormat      = "CanonRow<%s, %s>"
	ownRowFormat       = "%[1]s" + asKw + "%[2]s"
	looseIDFormat      = "$rowId === undefined ? undefined : "
	codedIDReadFormat  = "$rowId ?? decString(decGet($o, \"$id\", $path + \".$id\"), $path + \".$id\") as %s"
	looseEntryFormat   = "...(%s === undefined ? {} : { id: %s, retired: %s })"
	rootFormat         = "%s: $"
	parsePrefix        = "parse"
	decParseName       = "decParse"
	retiredFormat      = "%sRetired."
	elseFormat         = "%s} else {\n"
	localFormat        = "const %s = %s;"
	typedLocalFormat   = "const %s: %s = %s;"
)

// Conformance test shapes (CONFORMANCE.md §7.2).
const (
	messageFormat    = "`%s(%s)`"
	failureFormat    = "`%s(%s) = ${got}, canon says ${want}`"
	shownFormat      = "%s=${%s}"
	paramTypeFormat  = "Parameters<typeof %s>[%d]"
	returnTypeFormat = "ReturnType<typeof %s> | undefined"
)

// reservedLoop are the names of a conformance test's own variables.
var reservedLoop = []string{"got", "want", "code", "gotCode", "vectors", "test", "assert", "canonCatch"}

// wantColumn matches the expected-value columns of a record or optional result, which a loop declares.
var wantColumn = regexp.MustCompile(`^want(Ok|[0-9]*)$`)

const (
	readPlain need = iota
	readRequired
	readDefaulted
)

// Structured parameters, optionals, lists and record results of translated functions (CONFORMANCE.md §2.3, §2.4, §2.6, §7.2; DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM), 527 (D-RECRESULT), 528 (D-STRUCTVEC)).
const (
	canonAtName      = "canonAt"
	elemVar          = "$0e"
	valueVar         = "$0v"
	notNullOp        = " !== null"
	lengthProp       = ".length"
	isNullFormat     = "%s === null"
	unwrapFormat     = "%s!"
	absentNoneFormat = "(%s ?? null) !== null"
	falseText        = "false"
	mapFormat        = "%s.map(%s)"
	mapStmtFormat    = "%s%s = %s.map((%s) => %s);\n"
	statementFormat  = "%s%s;\n"
	listShownFormat  = "[${%s.join(\", \")}]"
	atFormat         = "%s(%s, %s)"
	objectFormat     = "{ %s }"
	propInitFormat   = "%s: %s"
	freezeObjFormat  = "%s<%s>(%s)"
	nullableFormat   = "%s | null"
	optIIFEFormat    = "((%[1]s: %[2]s): %[2]s => %[3]s)(%[4]s)"
	letIIFEFormat    = "((%[1]s: %[2]s): %[3]s => %[4]s)(%[5]s)"
	forOfFormat      = "%s%sfor (const %s of %s) {\n"
	vectorGot        = "got"
)

// The conformance file's columns for a structured result (CONFORMANCE.md §7.2).
const (
	columnCheckFormat   = "      %sassert.ok(Object.is(%s, %s), %s);\n"
	columnIfFormat      = "if (%s) "
	columnMessageFormat = "`%s%s = ${%s}, canon says ${%s}`"
	columnTypeFormat    = "%s | undefined"
	returnedType        = "NonNullable<ReturnType<typeof %s>>"
	indexedTypeFormat   = "%s[%q]"
	nonNullableFormat   = "NonNullable<%s>"
	andSep              = " && "
)

// noneMember is the member index of a match arm naming `none` (the IR contract of ir.MatchArm; a test holds it equal to check.NoneIndex).
const noneMember = -1

// Key reads of translated fns, one private helper each (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
const (
	canonKeyNotFoundName = "canonKeyNotFound"
	keyBindFormat        = "  const " + keyElem + " = %s;\n"
	keyGuardFormat       = "  if (" + keyElem + " === %s) %s();\n"
	keyReturnFormat      = "  return %s;\n"
	keyMissFormat        = keyElem + " === %s ? null : %s"
	keyFindFormat        = "%s.find(" + lambdaKey + "%s)"
	keyGetFormat         = "%s.get(" + lambdaKey + ")"
	keyHasFormat         = "%s.has(" + lambdaKey + ")"
	keyCastFormat        = " as %s"
	keyElem              = "$e"
	optChain             = "?."
)

// The binary reader (CODEGEN.md §8.3, BINARY.md): its exported API, its heap model (ADR-0028 §8 D4), and the TypeScript its readers write.
const (
	binOpenPrefix, binAllocSuffix               = "open", "AllocPerByte"
	canonDataName                               = "CanonData"
	canonHeadSizeName, canonFetchHeadName       = "canonHeadSize", "canonFetchHead"
	tsSlotBytes                                 = 8
	tsObjectMin                                 = 64
	tsLiteralProps, tsFastProps                 = 127, 1020
	tsAddedPropSlots, tsDictPropSlots           = 2, 7
	tsArrayBytes                                = 56
	tsMapBytes, tsMapEntrySlots                 = 192, 7
	tsNumberBytes, tsBigIntBytes, tsStringBytes = 16, 24, 24
	tsSmiMax, tsBoxedBits                       = 1<<30 - 1, 40
	rowEndBits                                  = 32
	bitsPerByte                                 = 8
	rowProps, branchProps                       = 2, 2
	binFormString, binFormInt, binFormOrd       = 0, 1, 2
	binCaseKind                                 = 1
	driverSuffix                                = "_bindriver.ts"
	driverVar, driverDump, driverVarLine        = "f", "$d%d", "    let %s: any;\n"
	driverConst, driverCall, driverMark         = "  const %s: D = %s;\n", "%s(%s, o)", "    o.t(\"|\");\n"
	binNoBit                                    = -1
	binCursorParam                              = "$c: BinCursor"
	binSiteParam, binSiteParamDecl              = "$s", ", $s: string"
	binRetiredParam                             = "$rowRetired"
	binIParam, binN                             = "$i", "$n"
	binAt, binFile                              = "$c.at", "$c.file"
	binSizeExpr                                 = "$c.size"
	binRowsExpr                                 = "$h.rows"
	binDownStmt, binUpStmt                      = "binDown($c);", "$c.lv--;"
	binFnMark, binCallMark                      = "$", "()"
	binDepAll                                   = "(*)"
	binLambdaFormat                             = "($c) => %s"
	binBlockLambdaFormat                        = "($c) => { %s return %s; }"
	binReadFormat                               = "%s($c)"
	binNestParam, binNestParamDecl              = "$nest", ", $nest: number"
	binCursorArg                                = "$c"
	binFrozenFormat                             = "Object.freeze(%s)"
	binF64Read, binF32Read                      = "binF64($c)", "binF32($c)"
	binOptFormat                                = "binOpt($c, %s)"
	binIntFormat, binIntBigFormat               = "binInt($c, %t, %s)", "binIntBig($c, %t, %s)"
	binSFormat, binUFormat                      = "binS($c, %s, %s, %s)", "binU($c, %s, %s)"
	binMemberFormat                             = "%s[binOrd($c, %d, 0, %s)]"
	binOrdFormat                                = "binOrd($c, %d, %d, %s)"
	binUnionFormat                              = "binUnion($c, [%s], %s, %t, %s)"
	binCountFormat                              = "binCount($c, %t)"
	binEachFormat                               = "binEach($c, %s, %s%s)"
	binZeroFlag                                 = ", true"
	binKeyedFormat                              = "binKeyed($c, %s, %s, ($x) => $x.%s)"
	binMapFormat                                = "binMap($c, %s, %s, ($c, $n) => %s)"
	binNestedFormat                             = "binNested($c, %s, ($c, $rowId, $rowRetired) => %s)"
	binOwnRowFormat                             = "%s($c, %s, %s) as %s"
	binForeignRowFormat                         = "Object.freeze({ id: %s, retired: %s, ...%s($c) }) as %s"
	binAreaFormat, binAreaReadFormat            = "const $a = binBitArea($c, %d%s);", "binBitArea($c, %d%s);"
	binBitFormat                                = "binBit($c, $a, %d)"
	binLetNullFormat, binSetFormat              = "let %s: %s = null;", "  %s = %s;"
	binMaskFormat                               = "binMask<%s>($c, [%s], [%s])"
	binLookupFormat                             = "binLookup($c, [%s], ($c, $n) => %s, %s, %s, %s) as %s"
	binDomainFormat                             = "{ read: %s, want: [%s], keys: [%s], pos: [%s] }"
	binRowParamsFormat, binRowLambdaFormat      = ", $rowId%s: %s, $rowRetired%s: boolean", "($c, $i) => %s"
	binRetiredFormat                            = "binRetired($h, %s)"
	binSameFormat                               = ", ($r, $i) => $r.%s === %s, %t"
	binDataTypeFormat                           = "CanonData<%s, %s>"
	binSpecFormat                               = "{ kind: %d, %s, name: %s }"
	binSpecKeysFormat                           = "form: %d, lo: %v, hi: %v, big: %t, unsafe: %s"
	binSpecCodedFormat                          = ", coded: { fromCode: %s, codes: %s }"
	binKeyStrFormat, binKeyCursorFormat         = "binKey($h, %s)", "binKey($h, %s, $c)"
	binKeyIntFormat, binKeyBigFormat            = "binKeyInt($h, %s)", "binKeyBig($h, %s)"
	binKeyOrdFormat                             = "%s[binKeyOrd($h, %s)]"
	binFindKeyLambda, binFindIntLambda          = "($k) => binFindKey($h, $k)", "($k) => binFindInt($h, $k)"
	binFindOrdLambda                            = "($k) => binFindOrd($h, %s, $k)"
	binCodedSearchFormat                        = "($k) => Object.prototype.hasOwnProperty.call(%s, $k) ? binFindInt($h, %s[$k]) : -1"
	binCodedFindFormat                          = "%s: ($code: %s): %s | null => { const $id = %s($code); return $id === null ? null : $t.find($id); }"
	binFindByFormat                             = "%s: binFindBy($t, %s)"
)

// Module-level names the generator makes begin with `$$`, which no pure name (`$` and a Canon public name) can (CODEGEN.md §3.3), and the texts of the constants a bit area and a read hold once.
const (
	binConstFormat, binConstName              = "const %s%s = %s;", "$$%s%d"
	binBitsPrefix, binBitsType, binReadPrefix = "bits", ": ReadonlyArray<number>", "read"
	binTypedLambda                            = "($c: BinCursor) => %s"
	binDollarPat, binClosedPat                = `\$[A-Za-z_]\w*`, `^[A-Za-z_]\w*[\[(]`
)
