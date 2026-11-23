package std

// The receiver families of STDLIB.md §1.2, and the free functions.
const (
	famFree family = iota
	famList
	famKeyed
	famMap
	famString
	famRange
	famCount
)

// The arithmetic operators of TYPES.md §7.1.
const (
	OpAdd Op = iota
	OpSub
	OpMul
	OpDiv
	OpMod
)

// The built-in names of STDLIB.md.
const (
	bLen        = "len"
	bIsEmpty    = "isEmpty"
	bFirst      = "first"
	bLast       = "last"
	bContains   = "contains"
	bIndexOf    = "indexOf"
	bMap        = "map"
	bFilter     = "filter"
	bFlatMap    = "flatMap"
	bFlatten    = "flatten"
	bReverse    = "reverse"
	bSortBy     = "sortBy"
	bUnique     = "unique"
	bDuplicates = "duplicates"
	bEnumerate  = "enumerate"
	bPairs      = "pairs"
	bZip        = "zip"
	bIntersect  = "intersect"
	bUnion      = "union"
	bDiff       = "diff"
	bGroupBy    = "groupBy"
	bToMap      = "toMap"
	bJoin       = "join"
	bAny        = "any"
	bAll        = "all"
	bCount      = "count"
	bIsUnique   = "isUnique"
	bSum        = "sum"
	bMin        = "min"
	bMax        = "max"
	bMinBy      = "minBy"
	bMaxBy      = "maxBy"
	bGet        = "get"
	bFind       = "find"
	bHasKey     = "hasKey"
	bAt         = "at"
	bKeys       = "keys"
	bValues     = "values"
	bActive     = "active"
	bStartsWith = "startsWith"
	bEndsWith   = "endsWith"
	bSplit      = "split"
	bTrim       = "trim"
	bLower      = "lower"
	bUpper      = "upper"
	bReplace    = "replace"
	bMatches    = "matches"
	bInt        = "Int"
	bFloat      = "Float"
	bFloat32    = "Float32"
	bString     = "String"
	bAbs        = "abs"
	bClamp      = "clamp"
	bFloor      = "floor"
	bCeil       = "ceil"
	bRound      = "round"
	bSqrt       = "sqrt"
	bPow        = "pow"
	bReachable  = "reachable"
	bCycles     = "cycles"
	bTopoSort   = "topoSort"
	bPositional = "positional"
	bBitAnd     = "bitAnd"
	bBitOr      = "bitOr"
	bBitXor     = "bitXor"
	bBitNot     = "bitNot"
	bShiftLeft  = "shiftLeft"
	bShiftRight = "shiftRight"
)

// The parameter names of STDLIB.md, for arguments given by name.
const (
	pX     = "x"
	pY     = "y"
	pA     = "a"
	pB     = "b"
	pF     = "f"
	pI     = "i"
	pK     = "k"
	pS     = "s"
	pRe    = "re"
	pSep   = "sep"
	pPred  = "pred"
	pLo    = "lo"
	pHi    = "hi"
	pFrom  = "from"
	pNext  = "next"
	pXs    = "xs"
	pOther = "other"
	pKeyF  = "keyF"
	pValF  = "valF"
	pN     = "n"
)

// The text of numbers (STDLIB.md §9.5) and ASCII case mapping (§7).
const (
	minus           = "-"
	plus            = "+"
	point           = "."
	comma           = ","
	zero            = "0"
	zeroDigits      = "0.,"
	exponent        = "e"
	space           = " "
	asciiSpace      = " \t\n\v\f\r"
	decimalBase     = 10
	hexBase         = 16
	groupSize       = 3
	halfDenominator = 2
	upperA          = 'A'
	upperZ          = 'Z'
	lowerA          = 'a'
	lowerZ          = 'z'
	caseBit         = 0x20
)

// The positions of clamp's bounds.
const (
	argLo = 1
	argHi = 2
)

// The Int range as floats: Int(f) needs -2^63 <= f < 2^63 (EVALUATION.md §6.2).
const (
	minIntFloat = -9223372036854775808.0
	maxIntFloat = 9223372036854775808.0
)

// The real form of pow, correctly rounded (STDLIB.md §2.2): Ziv's accuracies, series cut-off, exact cases, bounds.
const (
	powBits      = 128     // Ziv's first accuracy, in bits beyond the error bound's guard
	powMaxBits   = 1 << 16 // past it powZiv fails, an internal error: powDyadic left no tie or exact value
	zivGrowth    = 2       // each Ziv round doubles the accuracy
	powCutGuard  = 8       // a series stops at a term at most 2^-(prec + 8) of its sum
	powLn2Bits   = 1024    // ln 2 is computed once at 1024 bits and rounded to each context up to it
	powHalf      = 0.5     // y = 0.5 is IEEE squareRoot
	powHalving   = 2       // the Int steps halve |y|
	lnTwo        = 2       // ln 2 is lnMant(2)
	atanhStep    = 2       // atanh's odd denominators 1, 3, 5...
	powExpLimit  = 800     // |y × ln x| > 800: e^t is far past 2^1024 (709.8) or below 2^-1075 (-745.1)
	powYSlack    = 820     // the error bound's guard: bitlen(⌈|y|⌉ + 820) + bitlen(|e| + 2) + 1
	powESlack    = 2       // see powYSlack
	powWSlack    = 14      // the bound's own term: bitlen(prec + 14)
	mantBits     = 53      // a binary64 significand
	powMaxShift  = 16      // |e| < 2^11, so 2^k divides a nonzero e only for small k
	powMaxRoot   = 5       // an odd c ≥ 3 has c^(2^k) ≤ 2^53 only for k ≤ 5
	powExactBits = 128     // c^p past it has an odd part too wide for a binary64 or a midpoint
	powExactSpan = 4096    // |p| clamp: 2^(q × p) is past the range on the same side
	powTopExp    = 1025    // num × 2^e ≥ 2^1025 rounds to +Inf
	powBottomExp = -1075   // num × 2^e < 2^-1076 rounds to 0
)

// maxShift is the largest shift count; a count outside 0..maxShift is E4109 (STDLIB.md §2.5).
const maxShift = 63

// float32Max is the smallest magnitude that rounds to an infinity in binary32 (TYPES.md §7.3).
const float32Max = 3.4028235677973366e+38

// The methods, per receiver family, that keep at most one element of their receiver (ADR-0018).
var peekers = map[family]map[string]bool{
	famList:  {bLen: true, bIsEmpty: true, bGet: true, bContains: true},
	famKeyed: {bLen: true, bIsEmpty: true, bGet: true, bContains: true, bHasKey: true},
	famMap:   {bLen: true, bIsEmpty: true, bGet: true, bContains: true},
}
