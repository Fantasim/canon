package clayout

// What a column holds for its position (CL-03), its id block (CL-18) or its enum tables (CS-08).
const (
	RoleValue Role = iota
	RolePresence
	RoleKind
	RoleBranch
	RoleEnds
	RoleRow
	RoleRetired
	RoleKey
	RoleMask
	RoleCode
	RoleName
	RoleWire
	// RoleDefine is a ref into a load.defines table's define value, beside its key (CS-20; DECISIONS 750 (6)).
	RoleDefine
)

// What a column's cells code (CL-04).
const (
	CellCode CellKind = iota
	CellFloat32
	CellFloat64
	CellString
)

// The forms: a column's (CL-06) and a list's ends (CL-09), each group in tie-break order; a code-to-position's
// (CL-17); a boundary lookup's sorted index or none (CL-17); a map's Find (CS-14).
const (
	FormConstant Form = iota
	FormDense
	FormSentinel
	FormBitmapDense
	FormBitmapRank
	FormBitmapConstant
	FormEmpty
	FormEnds
	FormSparseEnds
	FormOffset
	FormDirect
	FormSearch
	FormInOrder
	FormSorted
	FormLinear
	FormPermutation
	formCount
)

// The codings of a column's cells (CL-06, CL-16), in tie-break order.
const (
	CodingIdentity Coding = iota
	CodingFOR
	CodingDict
	CodingRaw
	CodingFloatDict
	CodingLengths
	CodingPairs
	codingCount
)

// What a getter reads (CL-14's element kinds): ElemFloat32 a 4-byte float array, ElemFloat an 8-byte one,
// ElemMask a bits list's Len (CL-10), ElemCodedRef a ref into a coded table, its position then its code.
const (
	ElemCode Elem = iota
	ElemBool
	ElemRow
	ElemFloat
	ElemString
	ElemEnds
	ElemFloat32
	ElemMask
	ElemCodedRef
	ElemPosition
	elemCount
)

// What one array holds; ArrayCodeTable is no array of a value: a read step's name for the code table of
// the coded table a ref names (CL-18).
const (
	ArrayBitmap ArrayKind = iota
	ArrayCodes
	ArrayLengths
	ArrayFloat32
	ArrayFloat64
	ArrayRank
	ArrayDict
	ArrayPairOffsets
	ArrayPairLengths
	ArrayIndex
	ArrayCodeTable
	arrayKindCount
)

// Where a read step reads: at the row, at the row's rank, at the code read before it, at the argument.
const (
	AtRow At = iota
	AtRank
	AtCode
	AtArg
)

// The read steps (CL-14): the base; a bitmap word's bit; a rank counter plus the word's lower bits (CL-08); a
// packed code (CL-11); a typed element; a base added; the sentinel tested; a dictionary entry; a pair's offset
// and length; a list's end and the one before; CL-17's search loop; the population count of a code (a mask's Len).
const (
	OpLiteral Op = iota
	OpBit
	OpRank
	OpWindow
	OpWord
	OpAdd
	OpSentinel
	OpDict
	OpPair
	OpEnds
	OpSearch
	OpCount
)

// The slots of a row type.
const (
	slotLeaf slotKind = iota
	slotRecord
	slotVariant
	slotRow
	slotColl
	slotCells
	slotDep
	slotCount
)

// Widths, and the bytes each packed array reads past its last code (CL-05, CL-11); a rank block is a bitmap word (CL-08).
const (
	bitsPerByte   = 8
	bitsPerWord   = 64
	wordBytes     = 8
	float32Bytes  = 4
	float32Bits   = 32
	float64Bits   = 64
	window32Width = 25
	window32Tail  = 3
	window64Width = 57
	window64Tail  = 7
	signBit       = 1 << (bitsPerWord - 1)
)

// CS-14's linear Find up to this many pairs; CL-17's search form saves at least one tenth.
const (
	mapLinearMax  = 16
	searchShareOf = 10
)

// The words of positions and array names.
const (
	sepClass    = "_"
	sepField    = "."
	elemMark    = "[]"
	keyMark     = "key"
	valueMark   = "value"
	callMark    = "()"
	nameBitmap  = "bitmap"
	nameRank    = "rank"
	nameCodes   = "codes"
	nameLength  = "lengths"
	nameFloats  = "floats"
	nameDict    = "dict"
	namePairOff = "pairoffsets"
	namePairLen = "pairlengths"
	nameFind    = "find"
	nameFindBy  = "findby"
	nameOfCode  = "ofcode"
	nameOrder   = "order"
	nameEnum    = "enum"
	nameResult  = "Result"
	noShare     = "-"
)

// Formats: a wrapped error, a value's, a row's, an array's and a lookup's name, a record line.
const (
	fmtAt     = "%w: %v"
	fmtWrap   = "%s: %w"
	fmtBoth   = "%w: %w"
	fmtRow    = "row %d: %w"
	fmtArray  = "%s#%s#%d#%s"
	fmtLookup = "%s#%s#%s"
	fmtRecord = "%s form=%s coding=%s width=%d base=%d count=%d dict=%d shares=%s\n"
)

// entrySizes are the widths, in bytes, a rank directory or a dictionary narrows to (CL-06, CL-08); past them, 8.
var entrySizes = []int{1, 2, 4}

// The names of forms and codings in the layout record (CL-22).
var (
	formNames = [formCount]string{
		FormConstant: "constant", FormDense: "dense", FormSentinel: "sentinel", FormBitmapDense: "bitmap+dense",
		FormBitmapRank: "bitmap+rank+present", FormBitmapConstant: "bitmap+constant", FormEmpty: "empty", FormEnds: "ends",
		FormSparseEnds: "sparse-ends", FormOffset: "offset", FormDirect: "direct", FormSearch: "search",
		FormInOrder: "in-order", FormSorted: "sorted", FormLinear: "linear", FormPermutation: "permutation",
	}
	codingNames = [codingCount]string{
		CodingIdentity: "identity", CodingFOR: "for", CodingDict: "dict", CodingRaw: "raw", CodingFloatDict: "float-dict",
		CodingLengths: "lengths", CodingPairs: "pairs",
	}
)
