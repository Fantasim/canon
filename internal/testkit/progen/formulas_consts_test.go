package progen_test

import (
	"math"
	"slices"
	"time"

	"github.com/fantasim/canonlang/internal/ir"
)

// The formula suite's sizes (DECISIONS 546 (D-FUZZFORMULAS): about 12 fns a package, 6 test
// calls a fn, 8 packages a batch, 1 batch of 4 in make check, at most 200 shrink tries).
const (
	testFormulas         = "TestFormulas"
	suiteFormulas        = "formulas"
	propFormulas         = "differential"
	shortFormulas        = 4
	formulasBatch        = 8
	badShardFormat       = "-progen.shard %d of -progen.shards %d with -progen.from %d: want a shard in [0, shards) and no -progen.from"
	shardFormat          = "shard %d of %d: cases [%d, %d)"
	lateSig              = "written-by-another-shard" // TestFormulaKeptSeenLate's signature
	variantName          = "two-variants"             // TestFormulaKeptVariants' operator
	variantSigA          = kindExtra + " shape/a"
	variantSigB          = kindExtra + " shape/b"
	formulaShrinkTries   = 200
	formulaReplayTimeout = 10 * time.Minute // a replay builds and runs one target, C++ or tsc included
	detailLimit          = 4000
	minFormulaFns        = 10
	maxFormulaFns        = 14
	formulaCalls         = 6
	formulaRecvs         = 2
	maxFormulaEnums      = 2
	minMembers           = 2
	maxMembers           = 4
	recordOneIn          = 4 // one package in four has no record, so no method
	preEvery             = 8 // case i has precomputed methods when i%preEvery is preCase
	preCase              = 3
	maxPre               = 2
	optionalOneIn        = 4
	rangeTries           = 4
	maxSubFields         = 3
	minFields            = 2
	maxFields            = 5
	maxFormulaParams     = 3
	maxFormulaDepth      = 3
	maxFormulaStmts      = 3
	maxLookupParams      = 2
	lookupSpan           = 12 // a lookup's Int parameter is Int(0..=k), k at most this
	lookupDepth          = 2
	lookupOneIn          = 7
	methodOneIn          = 3
	ifElseOneIn          = 3
	literalOneIn         = 4
	selfCompareOneIn     = 6 // a variable compared with itself (CODEGEN.md §5.10 (GEN-TAUTOLOGY))
	evidentOneIn         = 4 // a logic shape every target writes as what it decides (GEN-TAUTOLOGY)
	refineChoices        = 4 // a sized type, a range, else (two in four) a plain Int
	rangeSpan            = 20
	scaleForms           = 3
	safeArithOps         = 3 // + - *: arithOps' first three
	maxInterpolations    = 3
	bodyIntMax           = 1000
	bodyDurMax           = 5000
	smallValue           = 50
	hundredths           = 100000
	percent              = 100
	intValueForms        = 4
	floatValueForms      = 5
	maxDurMs             = 9_223_372_036_854 // TYPES.md §7.2: a stored Duration's milliseconds
	drawShift            = 33
	drawLow              = 17
	floatBits            = 64
)

// The generated text's names.
const (
	formulaPkgPrefix = "c"
	formulaEnum      = "E"
	formulaRecord    = "Rec"
	formulaRecv      = "r"
	formulaField     = "f"
	formulaFn        = "fn"
	formulaMethod    = "m"
	formulaLookup    = "lk"
	formulaLet       = "x"
	formulaSelf      = "self."
	formulaSub       = "Sub"
	formulaSubField  = "h"
	formulaVariant   = "Var"
	formulaPre       = "pm"
	canonExt         = ".canon"
	emitGo           = "\nemit go { out: \"@out/go/%s/\", mode: baked }\n"
	emitCpp          = "emit cpp { out: \"@out/cpp/%s/\", mode: baked }\n"
	emitTS           = "emit ts { out: \"@out/ts/%s.generated.ts\", mode: baked }\n"
	emitCppWord      = "emit cpp "
	durUnit          = "ms"
)

// The shapes of a constant statement condition: the bare literals and a literal in the `!`/`and`/`or` skeleton (CODEGEN.md §6, DECISIONS 320).
var constConds = []string{"true", "false", "not false", "not true"}

const (
	constCondOdds   = 4
	constCondOrTrue = "%s or true"
	constCondAndNot = "%s and not false"
)

// variantSrc is the variant a field of the record may hold: varCases, the first two with a field.
const variantSrc = `
/// Var.
variant Var {
  /// alpha.
  alpha {
    /// g0.
    g0: Int
  }
  /// beta.
  beta {
    /// g1.
    g1: Float
  }
  /// gamma.
  gamma
}
`

// formulaProjectSrc is every case's project: one out root, mapped to a Go module.
const formulaProjectSrc = `project formulas {
  canon: "0.2"
  budget: 50_000_000
  roots {
    out: "out"
  }
  go_module {
    out: "` + formulaModule + `"
  }
}
`

// The oracle's toolchains and files.
const (
	formulaModule      = "example.com/fz"
	formulaOutPrefix   = "@out/"
	formulaTempPattern = "progen-formulas-*"
	goModFile          = "go.mod"
	goTool             = "go"
	goTargetName       = "go/"
	goV1               = "v1"
	goV3               = "v3"
	goBuildFailed      = "[build failed]"
	goSetupFailed      = "[setup failed]"
	gxx                = "g++"
	clangxx            = "clang++"
	nodeTargetName     = "node"
	familyGo           = "go"
	familyCpp          = "cpp"
	familyTS           = "ts"
	canonTarget        = "canon"
	cppDir             = "cpp"
	cppMain            = cppDir + "/main.cpp"
	cppGlob            = "*.gen.cpp"
	cppConformSuffix   = "_conformance.gen.cpp"
	goConformSuffix    = "_conformance_test.go"
	tsConformSuffix    = ".conformance.test.ts"
	cppBinPrefix       = "conformance-"
	mainHead           = "// Generated by TestFormulas.\n"
	outputFlag         = "-o"
	tsDir              = "ts"
	tsExt              = ".ts"
	jsDir              = "js"
	packageJSON        = "package.json"
	moduleJSON         = "{\"type\":\"module\"}\n"
	testJSSuffix       = ".test.js"
	runTimeout         = 2 * time.Minute
	exitTimeout        = "timeout"
	goOKLine           = "ok "
	goNoTestLine       = "? "
	exitNotRun         = "not run"
)

// The verdicts' kinds and shapes.
const (
	kindFormulaFindings = "findings"  // the build of a well-typed package reported a finding
	kindFormulaCompile  = "compile"   // a target does not build the generated code
	kindFormulaConform  = "conform"   // a target's result differs from the evaluator's
	kindFormulaMissing  = "noconform" // a package lacks a target's conformance file
	shapeValue          = "value"
	shapeCode           = "code"
	shapeFault          = "fault"
	shapeFail           = "fail"
	shapeJoin           = "+"
	canonSays           = "canon says"
	assertionError      = "AssertionError"
	floatEnvironment    = "float environment"
	sigOps              = "ops"
)

// The constructs the coverage judge requires of a run (DECISIONS 546, 261).
const (
	tagMethod      = "method"
	tagLookup      = "lookup"
	tagLookupCall  = "lookupCall"
	tagCall        = "call"
	tagLet         = "let"
	tagLetTyped    = "letTyped"
	tagEarlyReturn = "earlyReturn"
	tagIfElse      = "ifElse"
	tagIfExpr      = "ifExpr"
	tagParam       = "param"
	tagResult      = "result"
	tagSized       = "Sized"
	tagRanged      = "Ranged"
	tagScale       = "scale"
	tagRatio       = "ratio"
	tagNeg         = "neg"
	tagAbs         = "abs"
	tagMin         = "min"
	tagMax         = "max"
	tagClamp       = "clamp"
	tagToFloat     = "Float"
	tagCompare     = "compare"
	tagAnd         = "and"
	tagOr          = "or"
	tagNot         = "not"
	tagTemplate    = "template"
	tagElseIf      = "elseIf"
	tagOptional    = "optionalRead"
	tagIs          = "is"
	tagNested      = "nestedRead"
	tagPre         = "precomputed"
	tagPreRead     = "precomputedRead"
	tagRange       = "range"
	tagBoolCompare = "boolCompare"
)

// resultChoice is a result's kind and, for an Int, its refineAs choice (-1: none drawn).
type resultChoice struct {
	kind   fkind
	refine int
}

// resultChoices are the result types a package's round holds: plain, sized and refined Int, and
// every other kind.
var resultChoices = []resultChoice{{fkInt, refineChoices - 1}, {fkInt, 0}, {fkInt, 1}, {fkFloat, -1}, {fkF32, -1}, {fkBool, -1}, {fkDur, -1}, {fkString, -1}, {fkEnum, -1}}

// arithOp is a binary operator: its construct and its text between two operands.
type arithOp struct{ tag, format string }

// sizedInt is a sized integer type and its range.
type sizedInt struct {
	name   string
	lo, hi int64
}

var (
	codeTargets   = []ir.Target{ir.TargetGo, ir.TargetCpp, ir.TargetTS}
	typeKinds     = []fkind{fkInt, fkInt, fkInt, fkFloat, fkFloat, fkF32, fkF32, fkBool, fkDur, fkString, fkEnum}
	openKinds     = []fkind{fkInt, fkFloat, fkF32, fkDur, fkString}
	templateKinds = []fkind{fkInt, fkString, fkEnum, fkDur, fkFloat, fkF32}
	paramNames    = []string{"a", "b", "c"}
	memberNames   = []string{"alpha", "beta", "gamma", "delta"}
	varCases      = []string{"alpha", "beta", "gamma"}
	varFields     = []string{"g0", "g1"}
	sizedInts     = []sizedInt{{"Int8", math.MinInt8, math.MaxInt8}, {"Int16", math.MinInt16, math.MaxInt16}, {"Int32", math.MinInt32, math.MaxInt32}, {"UInt8", 0, math.MaxUint8}, {"UInt16", 0, math.MaxUint16}, {"UInt32", 0, math.MaxUint32}}
	kindTags      = map[fkind]string{fkInt: "Int", fkFloat: "Float", fkBool: "Bool", fkDur: "Duration", fkString: "String", fkEnum: "Enum", fkF32: "Float32"}
	arithOps      = map[fkind][]arithOp{
		fkInt:   {{"add", "%s + %s"}, {"sub", "%s - %s"}, {"mul", "%s * %s"}, {"div", "%s / %s"}, {"mod", "%s %% %s"}},
		fkFloat: {{"add", "%s + %s"}, {"sub", "%s - %s"}, {"mul", "%s * %s"}, {"div", "%s / %s"}},
		fkF32:   {{"add", "%s + %s"}, {"sub", "%s - %s"}, {"mul", "%s * %s"}, {"div", "%s / %s"}},
		fkDur:   {{"add", "%s + %s"}, {"sub", "%s - %s"}},
	}
	intConversions = []string{"Int", "floor", "ceil", "round"}
	equalityOps    = []string{"==", "!="}
	pairSides      = []string{"left", "right"} // the two comparisons of evident's pair
	evidentShapes  = []evidentShape{repeatedOf, negationOf, pairOf, literalOf}
	templateFrags  = []string{"", "v", "x=", " ", "é", "日", "-", ":"}
	formulaStrings = []string{"", "a", "xyz", "Ab9", "héllo", "a b", "日本", "1.5", "-"}
	bodyFloats     = []float64{0, 1, -1, 0.5, -0.5, 2.5, 0.1, 3, 1e300, 1e-300, 100.25, math.Copysign(0, -1), 1e15}
	intType        = ftype{kind: fkInt}
	floatType      = ftype{kind: fkFloat}
	boolType       = ftype{kind: fkBool}
	durType        = ftype{kind: fkDur}
)

// The case counts and shard counts TestFormulaShards splits: none, fewer cases than a batch or
// than the shards, whole batches, remainders, and the gate's 2,000.
var (
	shardCaseCounts = []int{0, 1, 4, 7, 8, 9, 16, 17, 63, 2000, 2001}
	shardCounts     = []int{1, 2, 3, 4, 7, 8, 300}
	shardRefusals   = []struct{ shard, shards, from int }{{-1, 2, 0}, {2, 2, 0}, {0, 0, 0}, {1, 1, 0}, {0, 2, formulasBatch}}
)

// failMarks are what a line of a failed run holds when it names the failing package.
var failMarks = []string{"FAIL", "--- ", canonSays, "error"}

// opWords are the tokens a signature names as operations, callWords those it names when called
// (formulaSig): `Int(f)`, not the type of a parameter.
var (
	opWords   = []string{"+", "-", "*", "/", "%", "<", "<=", ">", ">=", "==", "!=", "and", "or", "not", "if", tagTemplate, "match", "for", tagIn, "??", "+=", "-=", "*=", "/=", tagBreak, tagContinue}
	callWords = []string{"min", "max", "abs", "clamp", "Int", "Float", "floor", "ceil", "round", "Float32", tagSqrt, tagPow, "bitAnd", "bitOr", "bitXor", tagBitNot, tagShiftLeft, tagShiftRight, "len", methodGet, methodFind, "hasKey", tagContains}
)

// formulaConstructs is the coverage table: every construct of the v0.3 portable subset the
// generator writes, each a tag of genFormulaPkg.
var formulaConstructs = []string{
	tagMethod, tagLookup, tagLookupCall, tagCall, tagLet, tagLetTyped, tagEarlyReturn, tagIfElse, tagIfExpr,
	tagElseIf, tagOptional, tagIs, tagNested, tagPre, tagPreRead, tagRange, tagBoolCompare,
	"add", "sub", "mul", "div", "mod", tagScale, tagRatio, tagNeg, tagAbs, tagMin, tagMax, tagClamp,
	"Int", "floor", "ceil", "round", tagToFloat, tagCompare, tagAnd, tagOr, tagNot, tagTemplate,
	tagParam + "Int", tagParam + tagSized, tagParam + tagRanged, tagParam + "Float", tagParam + "Bool",
	tagParam + "Enum", tagParam + "Duration", tagParam + "String",
	tagResult + "Int", tagResult + tagSized, tagResult + tagRanged, tagResult + "Float", tagResult + "Bool",
	tagResult + "Enum", tagResult + "Duration", tagResult + "String",
}

// formulaCoverage is the whole coverage table: the v0.3 subset's constructs, v0.4's, the owed rows (DECISIONS 640).
var formulaCoverage = slices.Concat(formulaConstructs, v04Constructs, owedConstructs)
