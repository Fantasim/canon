package progen_test

// The rates of the owed productions (DECISIONS 640).
const (
	unclampOneIn    = 16
	f32RangedOneIn  = 3
	f32RangedForms  = 3
	f32OperandForms = 6
	edgeKeyOneIn    = 3
	edgeValueOneIn  = 3
	f32RangeMid     = 2
	owedFocusAt     = 2 * minFormulaFns
	calleeWorkCap   = fnWorkCap / 2
)

// The forms f32RangedExpr writes at a ranged Float32 position.
const (
	formF32Any = iota
	formF32Branch
	formF32Coalesce
)

// The owed rows' constructs (rows 61, 82, 99, 100).
const (
	tagF32RangedBranch   = "f32RangedBranch"
	tagF32RangedArg      = "f32RangedArg"
	tagF32RangedCoalesce = "f32RangedCoalesce"
	tagKeyNext           = "keyNext"
	tagKeyPrev           = "keyPrev"
	tagPreNoCpp          = "precomputedReadNoCpp"
	tagUnclamped         = "callUnclamped"
	tagF32RangedParam    = "f32RangedParam"
	tagUnclampCallee     = "unclampCallee"
	tagEdgeKeys          = "edgeKeys"
	edgeNext             = "(%s + 1)"
	edgePrev             = "(%s - 1)"
)

// owedConstructs are the owed coverage rows: row 61's three places, row 82's two edges, row 99, row 100.
var owedConstructs = []string{
	tagF32RangedBranch, tagF32RangedArg, tagF32RangedCoalesce, tagKeyNext, tagKeyPrev, tagPreNoCpp, tagUnclamped,
}

// f32range is a Float32 range refinement: its bounds ("" for an open end), the upper one exclusive when excl.
type f32range struct {
	lo, hi string
	excl   bool
}

// f32Ranges are row 61's refinements: exact and rounded (0.1) bounds, exclusive and open ends, the largest magnitude.
var f32Ranges = []f32range{
	{"0.0", "1.0", false}, {"-0.5", "0.5", false}, {"0.1", "2.5", false}, {"-100.25", "3.0", true},
	{"-1.0", "16777216.0", false}, {"1e-30", "1e30", true}, {"-3.4028235e38", "0.0", false}, {"", "0.1", false},
	{"0.0", "", false},
}

// edgeForm is a computed key's format and construct.
type edgeForm struct{ format, tag string }

// edgeForms are row 82's computed keys.
var edgeForms = []edgeForm{{edgeNext, tagKeyNext}, {edgePrev, tagKeyPrev}}
