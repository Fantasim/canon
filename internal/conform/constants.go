package conform

import "github.com/fantasim/canonlang/internal/types"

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
	// half and huge are the fractional and large float candidates of CONFORMANCE.md §6.2.
	half = 0.5
	huge = 1e300
)

// toLower and toUpper are the directions math.Nextafter steps a Float bound (DECISIONS 204).
const (
	toLower = -1
	toUpper = 1
)

// floatSeeds are the Float candidates of every parameter but -0.0, added apart (CONFORMANCE.md §6.2).
var floatSeeds = [...]float64{0, 1, -1, half, -half, huge, -huge}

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
