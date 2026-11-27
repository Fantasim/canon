package tsgen

import (
	"regexp"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Files and headers (CODEGEN.md §2.3–§2.5).
const (
	conformanceSuffix         = ".conformance.test.ts"
	jsExt                     = ".js"
	importTypeFormat          = "import type * as %s from \"%s\";"
	importValueFormat         = "import * as %s from \"%s\";"
	importPureFormat          = "import { %s } from \"%s\";\n"
	importAliasFormat         = "%s as %s"
	importNodeTest            = "import { test } from \"node:test\";"
	importNodeAssert          = "import * as assert from \"node:assert/strict\";"
	helperOrigin              = "the helper block"
	importOrigin              = "an import of %s"
	bannerLines               = 3
	identPattern              = `^[A-Za-z_$][A-Za-z0-9_$]*$`
	declPattern               = `^(?:export )?(?:class|function|interface|type|const) ([A-Za-z_$][A-Za-z0-9_$]*)`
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
	pathSep      = "/"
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
	tsNumber         = "number"
	tsString         = "string"
	tsBoolean        = "boolean"
	tsBigint         = "bigint"
	tsNull           = "null"
	tsUndefined      = "undefined"
	unionConstPrefix = "$union"
	expectedNumber   = "expected a number"
	spreadMark       = "..."
	tsUnknown        = "unknown"
	tsNever          = "never"
	boolKeys         = "\"false\" | \"true\""
	boolKeyList      = "[\"false\", \"true\"]"
	identityWire     = "($k) => $k"
	codeWireFormat   = "($k) => String(%s[$k])"
	objectType       = "Record<string, unknown>"
	mathObject       = "Math"
	mathAbs          = "abs"
	mathFround       = "fround"
	stringFn         = "String"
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
	canonTableName                                      = "canonTable"
	canonEnvelopeName                                   = "canonEnvelope"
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
	rowsRawFormat  = "decGet($doc, \"rows\", %s)"
	rowKeyFormat   = "($e) => $e.%s"
)

// Declaration shapes (CODEGEN.md §5, §8.3).
const (
	// pureCall precedes every call or `new` that builds a top-level value, so a bundler drops the declaration when nothing reads it (CODEGEN.md §8.1).
	pureCall             = "/*#__PURE__*/ "
	unionFormat          = "export type %s = %s;\n"
	openUnionFormat      = "export type %s = %s | (string & {});\n"
	arrayConstFormat     = "const %s: ReadonlyArray<%s> = %s;\n"
	openFunctionsFormat  = "\nexport function %[1]s(v: %[2]s): v is %[3]s {\n  return Object.prototype.hasOwnProperty.call(%[4]s, v);\n}\n\nexport function %[5]s(v: %[2]s): string {\n  return %[1]s(v) ? %[4]s[v] : v;\n}\n"
	unionOpenFormat      = "export type %s =\n"
	unionMemberFormat    = "  | %s\n"
	membersFormat        = "export const %s: ReadonlyArray<%s> = " + pureCall + "Object.freeze([%s]);\n"
	recordConstFormat    = "export const %s: Readonly<Record<%s, %s>> = " + pureCall + "Object.freeze({ %s });\n"
	privateIndexFormat   = "const %s = " + pureCall + "%s(%s);\n"
	interfaceFormat      = "export interface %s {\n%s}\n"
	emptyInterfaceFormat = "export interface %s {}\n"
	propFormat           = "  readonly %s: %s;\n"
	dependentFormat      = "export type %s =\n%s;\n"
	branchArmFormat      = "  | { readonly branch: %s; readonly value: %s }"
	bareCaseFormat       = "{ readonly kind: %s }"
	bareLitFormat        = "{ kind: %s }"
	constFormat          = "export const %s = %s;\n"
	typedConstFormat     = "export const %s: %s = %s;\n"
	privateConstFormat   = "const %s: %s = %s;\n"
	freezeFormat         = pureCall + "%s<%s>(%s)"
	freezeBareFormat     = pureCall + "%s(%s)"
	frozenConstFormat    = "const %[1]s: %[2]s = " + pureCall + "%[3]s<%[2]s>(%[4]s);\n"
	getterFormat         = "export function %s(): %s {\n  return %s;\n}\n"
	tableFormat          = "export const %[1]s: CanonTable<%[2]s, %[3]s>%[6]s = " + pureCall + "canonTable(%[4]s, ($e) => $e.%[5]s%[7]s);\n"
	findSigFormat        = "%s(%s: %s): %s | null"
	findReadFormat       = "%s: %s"
	findersTypeFormat    = " & { %s }"
	findersArgFormat     = ", { %s }"
	findSep              = "; "
	lookupBodyFormat     = "  return %s[%s];\n"
	offsetFormat         = "(%s - %s)"
	offsetUpFormat       = "(%s + %s)"
	strideFormat         = "%s * %d"
	boolOrdinalFormat    = "(%s ? 1 : 0)"
	indexOfFormat        = "%s[%s]"
	readonlyArrayFormat  = "ReadonlyArray<%s>"
	readonlyMapFormat    = "ReadonlyMap<%s, %s>"
	readonlyRecordFormat = "Readonly<Record<%s, %s>>"
	mapEntryFormat       = "[%s, %s]"
	newMapFormat         = pureCall + "new CanonMap<%s, %s>(%s)"
	canonListFormat      = pureCall + "%s<%s>(($r) => %s)"
	listItemFormat       = "$r(%s)"
	entryTypeFormat      = "readonly [%s, %s]"
	branchValueFormat    = "{ branch: %s, value: %s }"
)

// Translated functions (CONFORMANCE.md §2.3, §3).
const (
	functionFormat  = "export function %s(%s): %s {\n%s}\n"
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
	rawParam            = "$raw"
	pathParam           = "$path"
	rowIDLocal          = "$rowId"
	jsonParam           = "json"
	objVar              = "$o"
	discVar             = "$disc"
	tagVar              = "$tag"
	localPrefix         = "$v"
	rawPrefix           = "$r"
	optionalMark        = "?"
	lambdaRaw           = "$x"
	lambdaPath          = "$p"
	lambdaKey           = "$k"
	pairRawA            = "$a"
	pairRawB            = "$b"
	pairPathA           = "$pa"
	pairPathB           = "$pb"
	dollarKey           = "$"
	unknownCaseFormat   = "\"unknown case \" + %s"
	defaultedFormat     = "%s === undefined ? %s : %s"
	nullOrFormat        = "%s === null ? null : %s"
	orNullFormat        = "(%s ?? null)"
	lambdaFormat        = "($x, $p) => %s"
	tableLambdaFormat   = "($x, $p, $rowId) => %s"
	keyLambdaFormat     = "($k, $p) => %s"
	pairsLambdaFormat   = "($a, $b, $pa, $pb) => ({ %s })"
	typeArgsFormat      = "<%s>"
	readerFormat        = "function %s(%s): %s {\n%s}\n"
	variantBodyFormat   = "  const %s = %s;\n  const %s = %s;\n  switch (%s) {\n%s    default:\n      return %s;\n  }\n"
	caseArmFormat       = "    case %s:\n      return %s;\n"
	caseLabelFormat     = "    case %s:\n"
	branchReturnFormat  = "      return %s;\n"
	publicDecoderFormat = "export function %s(json: unknown): %s {\n  return %s(%s);\n}\n"
	idReadFormat        = "$rowId ?? decString(decGet($o, \"$id\", $path + \".$id\"), $path + \".$id\")"
	retiredReadFormat   = "decGet($o, \"$retired\") === undefined ? false : (decGet($o, \"$retired\") === true || decFail($path + \".$retired\", \"expected true\"))"
	dependentBodyFormat = "  switch ($disc) {\n%s    default:\n      return decFail($path, \"no branch for this value\");\n  }\n"
	tableDecoderFormat  = "export function %[1]s(json: unknown): %[2]s {\n  const $doc = canonEnvelope(json, %[3]s, %[4]s);\n  return canonTable(canonFreeze(%[5]s), ($e) => $e.%[6]s%[7]s);\n}\n"
	tableTypeFormat     = "CanonTable<%s, %s>"
	rowTypeFormat       = "CanonRow<%s, %s>"
	ownRowFormat        = "%[1]s" + asKw + "%[2]s"
	foreignRowFormat    = "{\n    const $o = decObject($x, $p);\n    return { ...%s($o, $p), id: %s, retired: decGet($o, \"$retired\") === undefined ? false : (decGet($o, \"$retired\") === true || decFail($p + \".$retired\", \"expected true\")) };\n  }"
	foreignRowID        = "decString(decGet($o, \"$id\", $p + \".$id\"), $p + \".$id\")"
	looseIDFormat       = "$rowId === undefined ? undefined : "
	looseEntryFormat    = "...(%s === undefined ? {} : { id: %s, retired: %s })"
	valueRawFormat      = "decGet($doc, \"value\", %s)"
	rootFormat          = "%s: $"
	rowsPathFormat      = "%s: rows"
	valuePathFormat     = "%s: value"
	parseFormat         = "export function %[1]s(text: string): %[2]s {\n  return %[3]s(decParse(text, %[4]s, %[5]s));\n}\n"
	parsePrefix         = "parse"
	decParseName        = "decParse"
	valueDecoderFormat  = "export function %[1]s(json: unknown): %[2]s {\n  const $doc = canonEnvelope(json, %[3]s, %[4]s);\n  return canonFreeze(%[5]s);\n}\n"
	retiredFormat       = "%sRetired."
	elseFormat          = "%s} else {\n"
	unknownKindFormat   = "unknown kind %d"
	localFormat         = "const %s = %s;"
	typedLocalFormat    = "const %s: %s = %s;"
)

// Conformance test shapes (CONFORMANCE.md §7.2).
const (
	testFormat = `test("%[1]s conformance", () => {
  const vectors: ReadonlyArray<readonly [%[2]s]> = [
%[3]s
  ];
  for (const [%[4]s] of vectors) {
    const [got, gotCode] = canonCatch(() => %[5]s);
    assert.equal(gotCode, code, %[6]s);
    if (code === "") assert.ok(Object.is(got, want), %[7]s);
  }
});
`
	messageFormat    = "`%s(%s)`"
	failureFormat    = "`%s(%s) = ${got}, canon says ${want}`"
	shownFormat      = "%s=${%s}"
	paramTypeFormat  = "Parameters<typeof %s>[%d]"
	returnTypeFormat = "ReturnType<typeof %s> | undefined"
)

// kindNames name a kind in a message.
var kindNames = [...]string{
	types.Bool: "Bool", types.Int: "Int", types.Float: "Float", types.String: "String", types.Duration: "Duration",
	types.Enum: "enum", types.Record: "record", types.Variant: "variant", types.Case: "case", types.VariantKind: "variant kind",
	types.Optional: "optional", types.List: "list", types.Map: "map", types.DepMap: "dependent map", types.Table: "table",
	types.Ref: "ref", types.LitUnion: "literal union", types.Never: "Never", types.Range: "Range", types.Func: "function",
	types.TypeApp: "dependent type",
}

// alwaysUnits are the helper units every file holds (CODEGEN.md §8.2).
var alwaysUnits = []string{canonEvalErrorName, canonTableInterface}

// nativeOps are the operators TypeScript runs natively (CONFORMANCE.md §3).
var nativeOps = map[ir.Op]string{
	ir.OpEq: "===", ir.OpNe: "!==", ir.OpLt: "<", ir.OpLe: "<=", ir.OpGt: ">", ir.OpGe: ">=", ir.OpAnd: "&&", ir.OpOr: "||",
}

// intOps are the checked helpers of Int and Duration arithmetic; floatOps the operators of Float arithmetic.
var (
	intOps = map[ir.Op]string{
		ir.OpAdd: "canonAdd", ir.OpSub: "canonSub", ir.OpMul: "canonMul", ir.OpDiv: "canonDiv", ir.OpMod: "canonMod",
	}
	floatOps = map[ir.Op]string{ir.OpAdd: "+", ir.OpSub: "-", ir.OpMul: "*", ir.OpDiv: "/", ir.OpMod: "%"}
)

// builtinInt and builtinFloat are the helpers of the built-in functions by operand kind; min and max on integers are Math's.
var (
	builtinInt = map[ir.Builtin]string{
		ir.BuiltinMin: "min", ir.BuiltinMax: "max", ir.BuiltinAbs: "canonAbs", ir.BuiltinClamp: "canonClamp",
		ir.BuiltinFloor: "canonFloor", ir.BuiltinCeil: "canonCeil", ir.BuiltinRound: "canonRound", ir.BuiltinInt: "canonToInt",
	}
	builtinFloat = map[ir.Builtin]string{ir.BuiltinMin: "canonMinF", ir.BuiltinMax: "canonMaxF", ir.BuiltinClamp: "canonClampF"}
)

// reservedLoop are the names of a conformance test's own variables.
var reservedLoop = []string{"got", "want", "code", "gotCode", "vectors", "test", "assert", "canonCatch"}

// wantColumn matches the expected-value columns of a record or optional result, which a loop declares.
var wantColumn = regexp.MustCompile(`^want(Ok|[0-9]*)$`)

// reservedWords are the names a top-level binding or a parameter may not take (CODEGEN.md §3.4): stage E's list.
var reservedWords = ir.TSReservedWords()

// need is how a field's key is read: as is, as a required one (absent is `missing`, null is `null`), or as one a default stands in for when absent (null is `null`) (WIRE.md §5.4, §5.5; CODEGEN.md §5.13).
type need int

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
	testColumnsFormat = `test("%[1]s conformance", () => {
  const vectors: ReadonlyArray<readonly [%[2]s]> = [
%[3]s
  ];
  for (const [%[4]s] of vectors) {
    const [got, gotCode] = canonCatch(() => %[5]s);
    assert.equal(gotCode, code, %[6]s);
    if (code === "") {
%[7]s    }
  }
});
`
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
	keyFnFormat          = "function %s(" + lambdaKey + ": %s): %s {\n%s}\n"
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
