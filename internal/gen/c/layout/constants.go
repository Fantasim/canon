package clayout

// CL-16's string forms, one for every package until the measurement fixes one: (a) and (b).
const (
	LengthColumn StringForm = iota
	LengthPrefix
)

// What a column holds for its position (CL-03).
const (
	RoleValue Role = iota
	RolePresence
	RoleKind
	RoleBranch
	RoleEnds
	RoleRow
	RoleRetired
	RoleKey
)

// What a column's cells code (CL-04).
const (
	CellCode CellKind = iota
	CellFloat32
	CellFloat64
	CellString
)

// The forms this package writes: every cell present, or a presence bitmap beside them (CL-06).
const (
	FormDense Form = iota
	FormBitmapDense
)

// What one array holds: presence, codes or offsets, lengths (CL-16 a), raw float bits.
const (
	ArrayBitmap ArrayKind = iota
	ArrayCodes
	ArrayLengths
	ArrayFloat32
	ArrayFloat64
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

// Widths, and the bytes each packed array reads past its last code (CL-05, CL-11).
const (
	bitsPerByte   = 8
	bitsPerWord   = 64
	wordBytes     = 8
	float32Bytes  = 4
	float32Bits   = 32
	window32Width = 25
	window32Tail  = 3
	window64Width = 57
	window64Tail  = 7
)

// The words of positions and array names.
const (
	sepClass   = "_"
	sepField   = "."
	elemMark   = "[]"
	keyMark    = "key"
	valueMark  = "value"
	callMark   = "()"
	nameBitmap = "bitmap"
	nameCodes  = "codes"
	nameLength = "lengths"
	nameFloats = "floats"
)

// Formats: a wrapped error, a value's, a row's, an array's name.
const (
	fmtAt    = "%w: %v"
	fmtWrap  = "%s: %w"
	fmtRow   = "row %d: %w"
	fmtArray = "%s#%s#%d#%s"
)
