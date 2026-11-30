package progen_test

import "math"

// The v0.4 constructs' sizes (DECISIONS 546 (D-FUZZFORMULAS)): `for` over 0..k with k at most 8, a
// refined parameter's range of span at most 16 or a list parameter; small `pow` exponents.
const (
	fnWorkCap      = 300 // a fn's work (CONFORMANCE.md §2.5) at most: far below E9010, cheap per vector
	stmtTries      = 4
	maxLoopNest    = 2
	minLoopBudget  = 3
	maxLoopStmts   = 3
	maxArmStmts    = 2
	maxArmPatterns = 2
	maxRangeCount  = 8
	maxParamSpan   = 16
	maxListRun     = 8 // a vector's list: a test list (maxListLen) or a count bound plus one
	maxListLen     = 5
	maxCountLo     = 2
	maxCountSpan   = 5
	rangeHeadForms = 3
	paramHeadForms = 3
	rangeStartSpan = 3
	blankOneIn     = 4
	wildOneIn      = 3
	f32StoreOneIn  = 4
	f32SourceOneIn = 3
	powF32OneIn    = 4
	powVarOneIn    = 5
	powExpMin      = -6
	powExpSpan     = 19
	maxShift       = 63
	listParamOneIn = 5
	sizedElemOneIn = 4
	countOneIn     = 2
	indexSpan      = 3
	specOneIn      = 2
	hexOneIn       = 3
	maxSpecWidth   = 30
	maxSpecDigits  = 20 // GRAMMAR.md §2.6: at most 20 digits after `.`
	minRowFields   = 1
	maxRowFields   = 3
	maxItemFields  = 2
	minEntries     = 2
	maxEntries     = 6
	keySpan        = 8
	float32Bits    = 32
	wellTypedSeed  = 25770804092 // seed 1000003, case 313
	wellTypedCase  = 313
	optionalSeed   = 25769805498 // seed 1, case 1721
	optionalCase   = 1721
	rangedCases    = 400
)

// Whether a match has a `_` arm: never, always, or now and then.
const (
	wildNo = iota
	wildYes
	wildMaybe
)

// The v0.4 generated text's names.
const (
	formulaVar       = "v"
	formulaBinder    = "i"
	blankBinder      = "_"
	formulaRow       = "Row"
	formulaItem      = "Item"
	formulaRowField  = "r"
	formulaItemField = "q"
	formulaKeyField  = "id"
	formulaEntry     = "k"
	formulaTable     = "tb0"
	formulaKeyed     = "kl0"
	formulaMap       = "mp0"
	collTable        = "Table"
	collKeyed        = "Keyed"
	collMap          = "Map"
	assignPlain      = "="
	f32Call          = "Float32("
)

// The v0.4 constructs the coverage judge requires of a run (DECISIONS 546, 261).
const (
	tagVar               = "var"
	tagVarTyped          = "varTyped"
	tagForRange          = "forRange"
	tagForParam          = "forParam"
	tagForList           = "forList"
	tagBreak             = "break" // also the statement's keyword
	tagContinue          = "continue"
	tagLoopReturn        = "loopReturn"
	tagMatchExpr         = "matchExpr"
	tagMatchWildExpr     = "matchExprWild"
	tagMatchStmt         = "matchStmt"
	tagMatchWildStmt     = "matchStmtWild"
	tagF32Store          = "f32Store"
	tagF32OfInt          = "Float32Int"
	tagF32OfFloat        = "Float32Float"
	tagWiden             = "widen"
	tagMixed             = "mixed"
	tagSqrt              = "sqrt"
	tagPow               = "pow"
	tagPowVar            = "powVar"
	tagBitNot            = "bitNot"
	tagShiftLeft         = "shiftLeft"
	tagShiftRight        = "shiftRight"
	tagTemplateFloat     = "templateFloat"
	tagTemplateF32       = "templateFloat32"
	tagTemplateSpec      = "templateSpec"
	tagTemplateSpecFloat = "templateSpecFloat"
	tagTemplateHex       = "templateHex"
	tagHas               = "has"
	tagContains          = "contains"
	tagIn                = "in"
	tagListLen           = "listLen"
	tagListIndex         = "listIndex"
	tagList              = "List"
	tagRead              = "read"
	methodGet            = "get"
	methodFind           = "find"
)

// assignOp is an assignment's construct and operator; scale marks `*=` and `/=`, whose right side
// is an Int on a Duration.
type assignOp struct {
	tag, text string
	scale     bool
}

var (
	assignNumeric = []assignOp{{"assign", assignPlain, false}, {"assignAdd", "+=", false}, {"assignSub", "-=", false}, {"assignMul", "*=", true}, {"assignDiv", "/=", true}}
	assignOps     = map[fkind][]assignOp{
		fkInt: assignNumeric, fkFloat: assignNumeric, fkF32: assignNumeric, fkDur: assignNumeric,
		fkBool: assignNumeric[:1], fkString: assignNumeric[:1], fkEnum: assignNumeric[:1],
	}
	assignKinds      = []fkind{fkInt, fkFloat, fkF32}
	f32Type          = ftype{kind: fkF32}
	formulaGateSeeds = []uint64{1, 1_000_003, 2_000_029} // the Makefile's FORMULAS_SEEDS: keep the two equal
	bitFns           = []string{"bitAnd", "bitOr", "bitXor"}
	listKinds        = []fkind{fkInt, fkInt, fkFloat, fkF32, fkBool, fkDur, fkString, fkEnum}
	collKinds        = []fkind{fkInt, fkFloat, fkF32, fkBool, fkDur, fkString, fkEnum}
	keyKinds         = []fkind{fkInt, fkString, fkEnum}
	readTags         = map[string]string{collTable: tagRead + collTable, collKeyed: tagRead + collKeyed, collMap: tagRead + collMap}
	getMethods       = map[string][]string{collTable: {methodGet, methodFind}, collKeyed: {methodGet, methodFind}, collMap: {methodGet}}
	bodyFloats32     = []float64{0, 1, -1, 0.5, -0.5, 2.5, 0.1, 3, 1e-300, 100.25, math.Copysign(0, -1), 1e15} // bodyFloats inside binary32
	bodyFloat32s     = []float32{0, 1, -1, 0.5, -0.5, 2.5, 0.1, 3, 1e30, 1e-30, 100.25, float32(math.Copysign(0, -1)), 16777216, math.SmallestNonzeroFloat32, math.MaxFloat32}
)

// v04Constructs are the coverage table's v0.4 rows (ADR-0027 §12.5's Generator list).
var v04Constructs = []string{
	tagVar, tagVarTyped, "assign", "assignAdd", "assignSub", "assignMul", "assignDiv",
	tagForRange, tagForParam, tagForList, tagBreak, tagContinue, tagLoopReturn,
	tagMatchExpr, tagMatchWildExpr, tagMatchStmt, tagMatchWildStmt,
	"addFloat32", "subFloat32", "mulFloat32", "divFloat32", "negFloat32", "absFloat32", "minFloat32", "maxFloat32", "clampFloat32",
	tagF32OfInt, tagF32OfFloat, tagF32Store, tagWiden, tagMixed, tagSqrt, tagSqrt + "Float32", tagPow, tagPowVar,
	"bitAnd", "bitOr", "bitXor", tagBitNot, tagShiftLeft, tagShiftRight,
	tagTemplateFloat, tagTemplateF32, tagTemplateSpec, tagTemplateSpecFloat, tagTemplateHex,
	tagRead + collTable, tagRead + collTable + methodGet, tagRead + collTable + methodFind,
	tagRead + collKeyed, tagRead + collKeyed + methodGet, tagRead + collKeyed + methodFind,
	tagRead + collMap, tagRead + collMap + methodGet, tagHas + collTable, tagHas + collKeyed, tagContains, tagIn,
	tagListLen, tagListIndex, tagParam + "Float32", tagParam + tagList, tagResult + "Float32",
}
