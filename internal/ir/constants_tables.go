package ir

import (
	resyntax "regexp/syntax"
	"strings"
	"unicode/utf8"
)

// The code points of `.` (all but `\n`: the Perl flags lack DotNL) and of any, as rune pairs.
var (
	anyRuneNotNL = []rune{0, '\n' - 1, '\n' + 1, utf8.MaxRune}
	anyRune      = []rune{0, utf8.MaxRune}
)

// instStates convert each instruction a reachable state can be, indexed by its op; nil is refused.
var instStates = [...]func(*automatonBuilder, *resyntax.Inst) PatternState{
	resyntax.InstMatch: (*automatonBuilder).accept, resyntax.InstFail: (*automatonBuilder).fail,
	resyntax.InstAlt: (*automatonBuilder).split, resyntax.InstEmptyWidth: (*automatonBuilder).anchor,
	resyntax.InstRune: (*automatonBuilder).runes, resyntax.InstRune1: (*automatonBuilder).rune1,
	resyntax.InstRuneAny: (*automatonBuilder).any, resyntax.InstRuneAnyNotNL: (*automatonBuilder).anyNotNL,
}

// patternEmpty maps Go's assertions to the ones an automaton keeps; any other (multi-line anchors, word boundaries) has no state.
var patternEmpty = []struct {
	op uint32
	at PatternAt
}{{uint32(resyntax.EmptyBeginText), PatternAtBegin}, {uint32(resyntax.EmptyEndText), PatternAtEnd}}

// The names of a TypeScript module that are not the package's (CODEGEN.md §3.4, §8.2): reserved words, predefined type names, and the helper units the generator may write, runtime block and decoders.
var (
	tsReserved   = strings.Fields("await break case catch class const continue debugger default delete do else enum export extends false finally for function if import in instanceof new null return super switch this throw true try typeof var void while with yield implements interface let package private protected public static undefined NaN Infinity arguments eval")
	tsPredefined = strings.Fields("string number boolean symbol bigint object any unknown never void")
	tsHelpers    = strings.Fields("CanonEvalError canonFail canonInt canonAdd canonSub canonMul canonDiv canonMod canonNeg canonAbs canonClamp canonF canonMinF canonMaxF canonClampF canonToInt canonFloor canonCeil canonRound canonDivDuration canonSqrt canonPow canonBitAnd canonBitOr canonBitXor canonBitNot canonShiftCount canonShiftLeft canonShiftRight canonCheckRange canonCheckWidth canonBig canonAddBig canonSubBig canonMulBig canonDivBig canonModBig canonNegBig canonAbsBig canonMinBig canonMaxBig canonClampBig canonToIntBig canonFloorBig canonCeilBig canonRoundBig canonDivDurationBig canonF32OfBig canonPowBig canonShiftCountBig canonShiftLeftBig canonShiftRightBig canonCheckRangeBig canonCheckWidthBig canonCheckIntBig canonNum canonBigOf canonF32 canonFround canonAllZero canonFixed canonIntFixed canonHex canonSpec canonDurationText canonIntFixedBig canonHexBig canonDurationTextBig canonLayout canonCeilDiv canonF32Text canonAt canonKeyNotFound CanonMap CanonTable canonTable CanonRow canonFreeze canonList canonIndex canonFromCode canonLive decOrder decTokenKey decToken decText decDecimal decSame decKeys decFail decEntry decGet decIsObject decObject decArray decAt decEmptyObject decEmptyArray decBool decBit decInt decBig decIn decInBig decStrIn decCountIn decUnique decFloat decCompare decHalf decF32 decString decDuration decEnumSets decEnum decCodeMaps decCode decCoded decBits decKeyed decList decTable decIntKey decBigKey decMap decPairs decParse CanonRange CanonFetchRange CanonData canonHeadSize canonFetchHead canonBinFail binChunkRows binMinHead binMaxFile binMaxCount binMaxDepth binMaxSchema binHeadProbe BinCursor binBytes binMagicAt binLength binHeadAt binU32At binI64At binI64Big binCrcTable binCrc binPad binFit binUv binShort binRange binU binS binInt binIntBig binDur binOrd binByte01 binF64 binF32 binFloatAt binFinite binUtf8 binText binUtf8Out binEncoder binStr binBitArea binBit binCount binDown binMask binUnion binArray binOne binOpt binEach binOpts binBools binFirstRepeat binRepeat binKeys binKeyed binMap binNested BinDomain binBefore binLookup binDep BinSpec BinHead binHead binSchema binDirectory binKeyColumn binStringKeys binUtf8Keys binIntKeys binOrdKeys binOrder binNoRow binKeyEnd binKeyCmp binKey binKeyInt binKeyBig binKeyOrd binRetired binSearch binFindKey binFindInt binOrdinals binFindOrd binValue BinTable binFinders binFindBy")
)

// goTestBinds are the names gen/go's conformance test binds around a split pure's call (gen/go text/conformance.txt): its vectors and loop variable, got and code, its *testing.T and the testing import (CODEGEN.md §5.10).
var goTestBinds = append(strings.Fields("v vectors got code"), goTestingLocal, goTesting)

// The valid modes of the go, ts, cpp and c targets: under a refused mode, a collision is reported only when the plan of each has it (decision 213, log-2026-11-01).
var (
	goModes  = []Mode{ModeBaked, ModeData, ModeTypes}
	tsModes  = []Mode{ModeBaked, ModeEmbedded, ModeData, ModeTypes}
	cppModes = []Mode{ModeBaked, ModeData, ModeTypes}
	cModes   = []Mode{ModeBaked, ModeData, ModeTypes}
)

// Self-evident conditions' tables: self-comparison, mirror, `x op c` as spans, chain folds (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
var (
	selfCompared = map[Op]bool{OpEq: true, OpLe: true, OpGe: true, OpNe: false, OpLt: false, OpGt: false}
	mirrored     = map[Op]Op{OpEq: OpEq, OpNe: OpNe, OpLt: OpGt, OpLe: OpGe, OpGt: OpLt, OpGe: OpLe}
	spanForms    = map[Op]func(below, at, above span) []span{
		OpEq: func(_, at, _ span) []span { return []span{at} },
		OpNe: func(below, _, above span) []span { return []span{below, above} },
		OpLt: func(below, _, _ span) []span { return []span{below} },
		OpLe: func(below, at, _ span) []span { return []span{below, at} },
		OpGt: func(_, _, above span) []span { return []span{above} },
		OpGe: func(_, at, above span) []span { return []span{at, above} },
	}
	realForms = map[Op]func(c float64) []realSpan{
		OpEq: func(c float64) []realSpan { return []realSpan{{lo: c, hi: c}} },
		OpNe: func(c float64) []realSpan { return []realSpan{belowReal(c, true), aboveReal(c, true)} },
		OpLt: func(c float64) []realSpan { return []realSpan{belowReal(c, true)} },
		OpLe: func(c float64) []realSpan { return []realSpan{belowReal(c, false)} },
		OpGt: func(c float64) []realSpan { return []realSpan{aboveReal(c, true)} },
		OpGe: func(c float64) []realSpan { return []realSpan{aboveReal(c, false)} },
	}
)
