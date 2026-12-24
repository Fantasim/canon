package cgen

import (
	"strconv"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// constTexts writes a constant's literal by its kind (CODEGEN.md §8a.4 CS-07, CS-08).
var constTexts = map[types.Kind]func(*gen, *ir.Const) (string, error){
	types.Bool: boolConst, types.Int: intConst, types.Float: floatConst, types.String: stringConst,
	types.LitUnion: stringConst, types.Duration: durationConst, types.Enum: enumConst, types.VariantKind: kindConst,
}

// stepOps render CL-14's read steps, by op; the code-to-position's search loop is rendered by its own template (CL-17).
// floatArrays are the array kinds whose elements are float or double literals (CL-12).
var floatArrays = map[clayout.ArrayKind]bool{clayout.ArrayFloat32: true, clayout.ArrayFloat64: true}

var stepOps = map[clayout.Op]func(*reading, clayout.Step) error{
	clayout.OpLiteral: opLiteral, clayout.OpWindow: opWindow, clayout.OpAdd: opAdd, clayout.OpBit: opBit, clayout.OpPair: opPair,
	clayout.OpWord: opWord, clayout.OpRank: opRank, clayout.OpSentinel: opSentinel, clayout.OpDict: opDict,
	clayout.OpEnds: opEnds, clayout.OpCount: opCount,
}

// presenceForms are the forms whose first bit is a cell's presence, or a list's non-empty bit (CL-06, CL-09).
var presenceForms = map[clayout.Form]bool{
	clayout.FormBitmapDense: true, clayout.FormBitmapRank: true, clayout.FormBitmapConstant: true, clayout.FormSparseEnds: true,
}

// The constants stored like a value without a container, and their elements' kinds (CS-08).
var (
	storedConsts = map[types.Kind]bool{types.List: true, types.Map: true}
	leafConst    = map[types.Kind]bool{
		types.Bool: true, types.Int: true, types.Float: true, types.String: true, types.LitUnion: true, types.Duration: true,
		types.Enum: true, types.VariantKind: true, types.Ref: true,
	}
)

// constantForms hold no code: a lookup's cells in them are defined in .gen.c (CS-25; CL-06, CL-09).
var constantForms = map[clayout.Form]bool{clayout.FormConstant: true, clayout.FormEmpty: true}

// containedKinds are the kinds of a value with a container (CS-04, CS-10): records, variants and collections.
var containedKinds = map[types.Kind]bool{
	types.Record: true, types.Variant: true, types.List: true, types.Map: true, types.DepMap: true, types.Table: true,
}

// fixedCTypes are the kinds of one C type and its alignment on LP64 (CS-07, CS-14, CS-20).
var fixedCTypes = map[types.Kind]fixedCType{
	types.Bool: {boolType, 1}, types.String: {strType, alignPointer}, types.LitUnion: {strType, alignPointer},
	types.Duration: {durationType, alignPointer}, types.List: {listType, alignPointer}, types.Table: {listType, alignPointer},
	types.Map: {mapType, alignPointer}, types.DepMap: {mapType, alignPointer},
}

// cTypes are the C types of the getters of named kinds (CS-08, CS-15, CS-20); a kind neither table holds is not written by this generator.
var cTypes map[types.Kind]func(*gen, ir.TypeRef) (string, int, error)

// leafPrints print a driver's leaf expression of each kind in the dump's form (CONFORMANCE.md §9.2; ADR-0030 §7.2 CT-02).
var leafPrints map[types.Kind]func(*driver, *ir.TypeRef, string) string

func init() {
	leafPrints = map[types.Kind]func(*driver, *ir.TypeRef, string) string{
		types.Bool: boolPrint, types.Duration: millisPrint, types.String: strPrint, types.Int: intPrint, types.Float: floatPrint,
		types.Enum: enumPrint, types.Ref: refPrint, types.LitUnion: unionPrint,
	}
	cTypes = map[types.Kind]func(*gen, ir.TypeRef) (string, int, error){
		types.Enum: enumCType, types.VariantKind: kindCType, types.Ref: refCType, types.Record: viewCType, types.Variant: viewCType,
	}
}

// packedKinds are the arrays of packed codes, typed uint64_t past 57 bits (CL-05, CL-12).
var packedKinds = map[clayout.ArrayKind]bool{
	clayout.ArrayCodes: true, clayout.ArrayLengths: true, clayout.ArrayPairOffsets: true, clayout.ArrayPairLengths: true, clayout.ArrayIndex: true,
}

// The texts of C's booleans, as generated code writes them.
var trueText, falseText = strconv.FormatBool(true), strconv.FormatBool(false)

// judges check a value of no class written as its own bytes, by its type's kind (BINARY.md §4, §6.3); loads read it into a view's member and skips step over it (CODEGEN.md §8a.12 CBR-02, CBR-04). Stage E refuses a map whose types depend on its key in a data emit (E8019, DECISIONS 783 (3)).
var (
	judges map[types.Kind]func(*judging, int, *ir.TypeRef) string
	loads  map[types.Kind]func(*fill, int, string, *ir.TypeRef)
	skips  map[types.Kind]func(*reader, *writer, int, *ir.TypeRef)
)

func init() {
	judges = map[types.Kind]func(*judging, int, *ir.TypeRef) string{
		types.Bool: judgeBool, types.Int: judgeInt, types.Duration: judgeDuration, types.Float: judgeFloat, types.String: judgeString,
		types.Enum: judgeEnum, types.LitUnion: judgeUnion, types.Ref: judgeRef, types.TypeApp: judgeDependent,
		types.List: judgeList, types.Map: judgeMap, types.Table: judgeTable,
	}
	loads = map[types.Kind]func(*fill, int, string, *ir.TypeRef){
		types.Bool: loadBool, types.Int: loadInt, types.Duration: loadInt, types.Float: loadFloat, types.String: loadString,
		types.Enum: loadEnum, types.LitUnion: loadUnion, types.Ref: loadRef, types.Record: loadClass, types.Variant: loadClass,
		types.TypeApp: loadDependent, types.List: loadCollection, types.Map: loadCollection, types.Table: loadCollection,
	}
	skips = map[types.Kind]func(*reader, *writer, int, *ir.TypeRef){
		types.Bool: skipBool, types.Int: skipVarint, types.Duration: skipVarint, types.Float: skipFloat, types.String: skipString,
		types.Enum: skipVarint, types.LitUnion: skipUnion, types.Ref: skipRef, types.Record: skipClass, types.Variant: skipClass,
		types.TypeApp: skipDependent, types.List: skipCollection, types.Map: skipCollection, types.Table: skipCollection,
	}
}

// binHelper is a part of the source a data emit's functions need before them: its stem, and what writes it from the refusal table's rows.
type binHelper struct {
	stem  string
	write func(r *reader, refusals string) string
}

// binHelpers are those parts in their order, each after what it calls (CODEGEN.md §8a.12 CBR-13).
var binHelpers = []binHelper{
	{binStemPlain, plainSource},
	{binStemText, textsSource},
	{binStemRefusals, refuseSource},
	{binStemRefuse, refuseWith(binStemRefuse, &binRefuseText)},
	{binStemRefuseText, refuseWith(binStemRefuseText, &binRefuseTextText)},
	{binStemRefuseNumber, refuseWith(binStemRefuseNumber, &binRefuseNumberText)},
	{binStemRefuseArm, refuseAlone(binStemRefuseArm, &binRefuseArmText)},
	{binStemRefuseRow, refuseAlone(binStemRefuseRow, &binRefuseRowText)},
	{binStemOutside64, outsideSource(binStemOutside64, bits64)},
	{binStemOutside32, outsideSource(binStemOutside32, bits32)},
	{binStemLiteral, literalsSource},
	{binStemIsLiteral, isLiteralSource},
	{binStemDefine, definesSource},
	{binStemPresent, refuseAlone(binStemPresent, &binPresentText)},
	{binStemSeen, refuseAlone(binStemSeen, &binSeenText)},
	{binStemHold, refuseAlone(binStemHold, &binHoldText)},
	{binStemLevels, levelsSource},
	{binStemAbove, aboveSource},
	{binStemCompareStrs, refuseAlone(binStemCompareStrs, &binCompareStrsText)},
	{binStemCompareVarints, refuseAlone(binStemCompareVarints, &binCompareVarintsText)},
}

// The parameters a class's functions take beside the ones every one has, given to a part that uses them.
var (
	binScratchParameter = parameter{binScratchDeclare, binScratchVar}
	binKeysParameter    = parameter{binKeysDeclare, binKeysVar}
	binHeadsParameter   = parameter{binHeadsDeclare, binHeadsVar}
	binFirstParameter   = parameter{binFirstDeclare, binFirstVar}
	binBitsParameter    = parameter{binBitsParam, binBitsVar}
	binWordsParameter   = parameter{binWordsParam, binWordsVar}
	binFileParameter    = parameter{binFileDeclare, binFileVar}
	binLevelsParameter  = parameter{binLevelsParam, binLevelsVar}
	binLeftParameter    = parameter{binLeftParam, binLeftVar}
	binEndParameter     = parameter{"const uint8_t *end", binEndVar}
	binFromParameter    = parameter{"const uint8_t *from", "from"}
	binLevelParameter   = parameter{"uint32_t *w", "w"}
)

// A data driver's collections: what opens each kind but a list, and the accessor by index of an element or of a pair's value, the one filling a view for a class.
var (
	bdOpens     = map[types.Kind]string{types.Map: mapOpen, types.Table: tableOpen}
	bdElemWords = map[bdElemWord]string{
		{}: cruntime.CAt, {view: true}: cruntime.CReadAt, {pair: true}: cruntime.CValueAt, {pair: true, view: true}: cruntime.CReadValueAt,
	}
)

// binCarried are what a step over a value is passed on: the end of the bytes, where the levels of a recursive value go, and how many may.
var binCarried = []parameter{binEndParameter, binLevelsParameter, binLeftParameter}

// binTakes are the reads of a handle's bytes, by the read of a row's each stands for (DECISIONS 784).
var binTakes = map[string]string{
	cruntime.BinGetSigned: cruntime.BinTakeSigned, cruntime.BinGetUnsigned: cruntime.BinTakeUnsigned, cruntime.BinGetStr: cruntime.BinTakeStr,
	cruntime.BinGetFloatFormat: cruntime.BinTakeFloatFormat, cruntime.BinGetBool: cruntime.BinTakeBool,
}

// The step functions of a recursive type's cycle (data_cycle.go): those that check a value, its places offsets in the file, and those that step over one, its places offsets from its first byte.
var (
	judgeForm = stepForm{base: "c->file", text: &binStepJudgeText, params: []parameter{binLevelParameter, binScratchParameter, binKeysParameter, binHeadsParameter}}
	skipForm  = stepForm{base: "from", leave: "*pp = p;\n", text: &binStepSkipText, params: []parameter{binFromParameter, binLevelParameter, binEndParameter, binLevelsParameter, binLeftParameter}}
)

// What a head says of a data value (BINARY.md §5.1, §5.5): its kind, the form of its key column by the kind its keys are written as, Never for none, and the test that a row's own key differs from the column's.
var (
	binFileKinds = map[types.Kind]string{types.Table: "CANON_BIN_KIND_TABLE", types.List: "CANON_BIN_KIND_KEYED", types.Record: "CANON_BIN_KIND_VALUE"}
	binKeysForms = map[types.Kind]string{
		types.Never: "CANON_BIN_KEYS_NONE", types.String: "CANON_BIN_KEYS_STRING", types.Int: "CANON_BIN_KEYS_INTEGER", types.Enum: "CANON_BIN_KEYS_ORDINAL",
	}
	binKeyDiffers = map[types.Kind]string{
		types.String: "!canon_str_eq(canon_bin_get_str(&key), canon_bin_key_str(&h->k, k.first + j))",
		types.Int:    "canon_bin_get_svarint(&key) != canon_bin_key_int(&h->k, k.first + j)",
		types.Enum:   "(int64_t)canon_bin_get_uvarint(&key) != canon_bin_key_int(&h->k, k.first + j)",
	}
)
