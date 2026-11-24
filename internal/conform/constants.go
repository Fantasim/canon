package conform

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The limits that can cut a vector's evaluation short (CONFORMANCE.md §6.5).
const (
	NoLimit Limit = iota
	StepLimit
	DepthLimit
)

const (
	// stepCap is each vector's own step budget (CONFORMANCE.md §6.5); tsSafeInt is TypeScript's largest exact integer (§4).
	stepCap   int64 = 1_000_000
	tsSafeInt int64 = 1<<53 - 1
	// maxProduct is the largest cartesian product kept whole (CONFORMANCE.md §6.3).
	maxProduct = 256
	// maxGenerated and maxTestValues are the caps of CONFORMANCE.md §6.3 and §6.2; rankSpan is d−1's divisor.
	maxGenerated  = 4096
	maxTestValues = 16
	rankSpan      = maxTestValues - 1
	// maxCopies is the longest list of a count bound's zeros in the [T] row: lists of b−1, b, b+1 copies only when b+1 ≤ maxCopies (DECISIONS 592).
	maxCopies = 64
	// half, tenth and huge are the fractional and large float candidates of CONFORMANCE.md §6.2.
	half  = 0.5
	tenth = 0.1
	huge  = 1e300
)

// toLower and toUpper are the directions math.Nextafter steps a Float bound (DECISIONS 204).
const (
	toLower = -1
	toUpper = 1
)

// floatSeeds are the Float candidates of every parameter but -0.0, added apart (CONFORMANCE.md §6.2).
var floatSeeds = [...]float64{0, 1, -1, tenth, -tenth, half, -half, huge, -huge}

// basicRules are the candidates of each scalar kind a translated parameter may have (CONFORMANCE.md §6.2).
var basicRules = map[types.Kind]candidateRule{
	types.Int: intCandidates, types.Duration: intCandidates, types.Float: floatCandidates,
	types.Bool: boolCandidates, types.String: stringCandidates,
}

// intSeeds are the integer and Duration candidates of every parameter besides its type range.
var intSeeds = [...]int64{0, 1, -1}

// The key of a value in a deduplicating set: a kind prefix, the value, then keyEnd.
const (
	keyInt    = "i"
	keyDur    = "d"
	keyFloat  = "f"
	keyStr    = "s"
	keyBool   = "b"
	keyMember = "m"
	keyCase   = "c"
	keyNone   = "n"
	keyList   = "l"
	keyLen    = ":"
	keyEnd    = ";"
	hexBase   = 16
	decBase   = 10
)

// ownerSep joins a variant and its case in an owner name, and an owner and its fn in a label.
const ownerSep = "."

const (
	fmtCanceled = "conform: %w"
	fmtNamed    = "%w: %s"
)

// columnKinds are the kinds of a §7.2 expected-value column besides a ref (CONFORMANCE.md §7.2).
var columnKinds = []types.Kind{types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum}

// The kinds of parameter an operation edge goes to (CONFORMANCE.md §6.2.1): an integer type, Float, Float32; classNone for any other.
const (
	classNone paramClass = iota
	classInt
	classFloat
	classFloat32
	classCount
)

// The integers of CONFORMANCE.md §6.2.1's bit, conversion and pow rows.
const (
	two31      int64 = 1 << 31
	two32      int64 = 1 << 32
	shift31          = 31
	shift32          = 32
	shift63          = 63
	shift64          = 64
	f32Rounded int64 = 1<<24 + 1
	f64Rounded int64 = 1<<53 + 1
	f32Twice   int64 = 1<<53 + 1<<29 + 1
	powSquare        = 2
	powCube          = 3
)

// The floats of CONFORMANCE.md §6.2.1's Float32, sqrt and template rows.
const (
	f32Subnormal   = 1.401298464324817e-45
	f32MinNormal   = 1.1754943508222875e-38
	f32IntEdge     = 16777216
	f32IntNext     = 16777218
	f32Third       = 0.3333333432674408
	sqrtTwo        = 2.0
	tieEighth      = 0.125
	tieHalf        = 2.5
	tieCents       = 2.675
	sixthPlace     = 1e-6
	seventhPlace   = 1e-7
	jsExponent     = 1e21
	jsExponentHalf = 1.5e21
	jsBelowExp     = 999999999999999900000
)

// The values each row of CONFORMANCE.md §6.2.1 adds.
var (
	bitEdges      = [...]int64{-two32, -two31 - 1, -two31, two31 - 1, two31, two32 - 1, two32, shift31, shift32, shift63, shift64}
	toFloatEdges  = [...]int64{f32Rounded, -f32Rounded, f64Rounded, -f64Rounded, f32Twice, -f32Twice}
	float32Edges  = [...]float64{f32Subnormal, -f32Subnormal, f32MinNormal, -f32MinNormal, f32IntEdge, -f32IntEdge, f32IntNext, -f32IntNext, f32Third, -f32Third}
	powEdges      = [...]int64{powSquare, powCube}
	sqrtEdges     = [...]float64{sqrtTwo}
	templateEdges = [...]float64{
		tieEighth, -tieEighth, tieHalf, -tieHalf, tieCents, -tieCents, sixthPlace, -sixthPlace,
		seventhPlace, -seventhPlace, jsExponent, -jsExponent, jsExponentHalf, -jsExponentHalf, jsBelowExp, -jsBelowExp,
	}
)

// The operators of CONFORMANCE.md §2.2's arithmetic, Float32 operands of which are §6.2.1's Float32 arithmetic.
var arithOps = [...]ir.Op{ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpDiv, ir.OpNeg}

// bitBuiltins are the bit builtins of CONFORMANCE.md §6.2.1 (STDLIB.md §2.5; DECISIONS 537 (D-BITS)).
var bitBuiltins = [...]ir.Builtin{ir.BuiltinBitAnd, ir.BuiltinBitOr, ir.BuiltinBitXor, ir.BuiltinBitNot, ir.BuiltinShiftLeft, ir.BuiltinShiftRight}

// The fusion vectors' values (CONFORMANCE.md §6.3.1): x = y = s and z = ∓t, s·s rounding to t at the width and not when fused.
var (
	fuseWide   = fusePair{s: 1 + 0x1p-30, t: 1 + 0x1p-29}
	fuseNarrow = fusePair{s: 1 + 0x1p-13, t: 1 + 0x1p-12}
)
