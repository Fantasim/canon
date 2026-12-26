package bindiff

// The file's layout (BINARY.md §3, §5.2-§5.8): the fixed header's fields, the schema, a directory entry, the head's checksum, a bit set's bytes, the widths of the integers.
const (
	versionAt   = 8
	kindAt      = 12
	flagsAt     = 13
	reservedAt  = 15
	headSizeAt  = 16
	rowCountAt  = 20
	schemaAt    = 24
	schemaFirst = 26
	entryBytes  = 8
	headTail    = 8
	align       = 8
	bitsPerByte = 8
	u32Bytes    = 4
	u64Bytes    = 8
	crcBytes    = 4
	pair        = 2
	wordRange   = 1 << 32
)

// outputHead is how many bytes of a driver's stdout (and of its stderr, in a protocol break) a failure of its run quotes.
const outputHead = 2048

// crlf is a line's ending in a Windows C runtime's text-mode stdout; windowsOS is runtime.GOOS there.
const (
	windowsOS = "windows"
	crlf      = "\r\n"
)

// The reasons a value of the vectors is read by binwire alone (BinwireAlone), which the verdicts' reviewed constant of undriven values cites too (ADR-0028 §9.8).
const (
	NoDataEmit  = "package functions: a data emit refuses them, and its package has no code emit; binwire alone reads it"
	notSelected = "a list: a data emit selects only tables, keyed lists and records; binwire alone reads it"
)

// NeverFaults are the two faults of each of NeverFiles: a bit past the area and n's bit, o absent with its value bit and n's bit, n's bit and x's varint cut.
var NeverFaults = []NeverFault{
	{"bitSet before neverPresent", 0x97, false, "bitSet"},
	{"absentBit before neverPresent", 0x1b, false, "absentBit"},
	{"neverPresent before a field's truncated", 0x17, true, "neverPresent"},
}

// NeverOrderValue is the never fixture's value whose bit area NeverFiles sets.
const NeverOrderValue = "m"

// The forms of a key column (BINARY.md §5.5).
const (
	keyString keyForm = iota
	keyWide
	keyEnum
)

// keyWidths are the bytes of an integer key and of an enum key.
var keyWidths = [...]int{keyWide: u64Bytes, keyEnum: u32Bytes}

// The mutator (ADR-0028 §9.6): 1 file in staleOneIn left stale, at most maxFaults faults, a head word among the first headWordsEnd bytes when H is unreadable, a splice of at most maxSplice bytes, at most maxGrow bytes appended.
const (
	staleOneIn   = 20
	maxFaults    = 3
	headWordsEnd = 64
	maxSplice    = 3
	maxGrow      = 16
	spliceKinds  = 3
	spliceInsert = 0
	spliceDelete = 1
)

// SplitMix64's constants.
const (
	mixGamma  = 0x9e3779b97f4a7c15
	mixMul1   = 0xbf58476d1ce4e5b9
	mixMul2   = 0x94d049bb133111eb
	mixShift1 = 30
	mixShift2 = 27
	mixShift3 = 31
)

// interesting are the bytes a reader judges at a boundary: varint ends and continuations, Bool bytes, UTF-8 leads.
var interesting = []byte{0x00, 0x01, 0x02, 0x7f, 0x80, 0x81, 0xc0, 0xff}

// wordEdit is a change to a head u32: add to it, or set it (set ≥ 0), or set it to the file's length.
type wordEdit struct {
	add, set int
	toLen    bool
}

// wordEdits are ADR-0028 §9.6's head u32 changes: ±1, ±4, ±8, 0, the maximum, the length.
var wordEdits = []wordEdit{
	{add: 1, set: -1},
	{add: -1, set: -1},
	{add: 4, set: -1},
	{add: -4, set: -1},
	{add: 8, set: -1},
	{add: -8, set: -1},
	{set: 0},
	{set: 0xffffffff},
	{set: -1, toLen: true},
}

// rowEndMoves are the rowEnd changes: ±1, ±4.
var rowEndMoves = []int{1, -1, 4, -4}

// The mutator's operators.
const (
	opByte        = "byte"
	opBit         = "bit"
	opInteresting = "interesting"
	opHeadWord    = "headWord"
	opRowEnd      = "rowEnd"
	opSplice      = "splice"
	opTruncate    = "truncate"
	opGrow        = "grow"
)

// The directed operators of the head, the sections and the chunks (ADR-0028 §9.2's last column).
const (
	opMagic      = "magic"
	opShort      = "short"
	opVersion    = "version2"
	opAppend     = "append"
	opHeadPlus4  = "headPlus4"
	opHeadStale  = "headStale"
	opZeroWord   = "zeroWord"
	opSchemaZero = "schemaZero"
	opSchemaBig  = "schemaBig"
	opAtSign     = "atSign"
	opHexDigit   = "hexDigit"
	opKindSwap   = "kindSwap"
	opFlagBit1   = "flagBit1"
	opFlagBit0   = "flagBit0"
	opReserved   = "byte15"
	opRowCount   = "rowCountBad"
	opSchemaPad  = "schemaPad"
	opSectionPad = "sectionPad"
	opChunkPad   = "chunkPad"
	opFnsPad     = "fnsPad"
	opDirFit     = "dirFit"
	opFnsFit     = "fnsFit"
	opEndOdd     = "endOdd"
	opEndBack    = "endBack"
	opTrailing   = "zeros8"
	opKeyEndBack = "keyEndBack"
	opKeyByte    = "keyByte"
	opKeyBig     = "keyBig"
	opKeyFree    = "keyFree"
	opOrderR     = "orderR"
	opKeyDup     = "keyDup"
	opOrderSwap  = "orderSwap"
	opDropRow    = "dropRow"
	opRetired    = "retiredPastR"
	opHeadGrow   = "headGrow"
	opChunkStale = "chunkStale"
	opRowEndBack = "rowEndBack"
	opRowEndPast = "rowEndPast"
	opChunkGrow  = "chunkGrow"
	opRowGrow    = "rowGrow"
	opFnsGrow    = "fnsGrow"
	opDupRow     = "dupRow"
	opTSHead     = "headPastLength"
	opTSEnd      = "endPastLength"
	opKey60      = "key2p60"
)

// The directed operators of a chunk past the first (BINARY.md §6.2), and of a row of the first whose end is in the second.
const (
	opLateStale   = "lateStale"
	opLateShort   = "lateShort"
	opLateEndBack = "lateEndBack"
	opLateEndPast = "lateEndPast"
	opEndInNext   = "endInNext"
	opLateGrow    = "lateGrow"
	opLatePad     = "latePad"
	opLateRowGrow = "lateRowGrow"
	opLateOther   = "lateOther"
)

// The directed files' values: a magic byte's flip, `#` for the identifier's `@`, the digits of a fingerprint, flag bit
// 1, H's step, R on a value file, a byte UTF-8 never holds, keys past Int32, past a few members, past 2^53.
const (
	magicByte      = 1
	notMagic       = 0xff
	schemaSep      = '@'
	notAtSign      = '#'
	digitZero      = '0'
	digitOne       = '1'
	flagBit1       = 2
	headSizeStep   = 4
	valueRowsBad   = 2
	notUTF8        = 0xff
	keyPastInt32   = 1 << 31
	keyPastMembers = 0xffff
	keyUnsafe      = 1 << 60
)

// The item operators (BINARY.md §6.3): the first itemBytes bytes of an item set or flipped, the first itemsPerRow items of the first itemRows rows changed, a long string of longString bytes, a record nested deepLevels levels deeper, an integer past 2^53 as the uvarint a svarint of 2^60 is.
const (
	itemBytes      = 3
	itemRows       = 4
	itemsPerRow    = 48
	longString     = 64
	longChar       = "a"
	deepLevels     = 512
	maxVarint      = 10
	VarintMore     = 0x80 // the continuation bit; NeverFiles sets it to leave a varint without its last byte
	tsUnsafeZigzag = 1 << 61
	fnsLoc         = -1
)

// alphabet are the bytes an item's first bytes are set to: small ordinals and tags, a varint's last and continued
// forms, bytes no UTF-8 holds.
var alphabet = []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x7f, 0x80, 0xc0, 0xff}

// namedBytes are the bytes an item operator writes, under the name of the directed file they make (ADR-0028 §9.2).
type namedBytes struct {
	name string
	b    []byte
}

// varintForms are the varints an item's leading varint is rewritten as: 256 (past UInt8), 1 padded, ten bytes whose tenth is 02, the largest count, 8,193 (one cell past 8,192), 2^31 as a svarint (past Int32).
var varintForms = []namedBytes{
	{opV256, []byte{0x80, 0x02}},
	{opPadded, []byte{0x81, 0x00}},
	{opTenth, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}},
	{opCount16M, []byte{0xff, 0xff, 0xff, 0x07}},
	{opCells8193, []byte{0x81, 0x40}},
	{opInt32Past, []byte{0x80, 0x80, 0x80, 0x80, 0x10}},
}

// badFloats are NaN and negative zero, as binary64 and binary32 (BINARY.md §4.1).
var badFloats = []namedBytes{
	{opNaN, []byte{0, 0, 0, 0, 0, 0, 0xf8, 0x7f}},
	{opNegZero, []byte{0, 0, 0, 0, 0, 0, 0, 0x80}},
	{opNaN, []byte{0, 0, 0xc0, 0x7f}},
	{opNegZero, []byte{0, 0, 0, 0x80}},
}

// The item operators' names, one per directed file of ADR-0028 §9.2 an operator makes, so no file another one makes for the same variant is dropped.
const (
	opSet       = "set"
	opV256      = "v256"
	opPadded    = "padded"
	opTenth     = "tenth"
	opCount16M  = "count16M"
	opCells8193 = "cells8193"
	opInt32Past = "int32Past"
	opInt60     = "int2p60"
	opLiteral   = "literal"
	opLong      = "long"
	opNaN       = "nan"
	opNegZero   = "negZero"
	opFlipArea  = "flipArea"
	opFlipSet   = "flipSet"
	opCopyKey   = "copyKey"
	opCopyElem  = "copyElem"
	opSwap      = "swap"
	opDup       = "dup"
	opDeep      = "deep"
	opHeldKey   = "heldKey"
	opFnsRow    = "fns"
)

// The operators of the faults at the edge of a check (edges.go); rangeVariants are what binwire refuses an integer out of its bounds with, pastBits the largest step tried past a value, as a power of 2.
const (
	opSurrogate   = "surrogate"
	opPastUnicode = "pastUnicode"
	opPast        = "pastUpper"
	opChunkShort  = "chunkShort"
	durMark       = "ms"
	pastBits      = 40
)

// intRange is the variant of an integer outside its type, typeUint64 the type it names whose upper bound is past pastBits' steps.
const (
	intRange   = "intRange"
	typeUint64 = "UInt64"
)

var rangeVariants = []string{"value", intRange}

// badTexts are bytes no UTF-8 holds: the surrogate U+DFFF and the code point U+110000 as UTF-8 would write them.
var badTexts = []namedBytes{
	{opSurrogate, []byte{0xed, 0xbf, 0xbf}},
	{opPastUnicode, []byte{0xf4, 0x90, 0x80, 0x80}},
}

// binwire.Listing's lines: `<offset>  <bytes>  <path>: <what>`, the offset in hex; the item kinds the operators read.
const (
	lineEnd     = "\n"
	listSep     = "  "
	listParts   = 3
	hexBase     = 16
	decimalBase = 10
	intBits     = 64
	pathSep     = ": "
	whatKey     = "key"
	refMark     = "@"
	strMark     = "s"
	floatMark   = "f"
	countMark   = "count "
	bitArea     = "bit area"
	bitWord     = "bit"
	elemOpen    = "["
	elemClose   = "]"
	mapClose    = "}"
	dot         = "."
	pathSteps   = ".[{"
)

// Hostile's case names: `<variant>.<operator>`, `tie.<first>.<second>`; tieTries candidates of each variant tried.
const (
	tieName  = "tie"
	tieTries = 8
)

// unknownValue is the variant of a ref a held table lacks (BINARY.md §6.3), the only one Hostile keeps from a held reading. chunkChecksum is that of a chunk whose bytes are not those its checksum is of (§6.2 step 1).
const (
	unknownValue  = "unknownValue"
	chunkChecksum = "chunkChecksum"
)

// The ties (TestFirstErrorOrder's pairs, BINARY.md §6), each `<first> <second>`, and the variants only a TypeScript reader gives (§6.3, §6.4), as ERRORS.md names E8154's variants.
const (
	tieText    = "length notData, notData length, headChecksum flags, schema kind, rowCount padding, section chunkEnd, absentBit utf8, bitSet neverPresent, absentBit neverPresent, keyField truncated, value intRange, keyRepeat byteLength, cells truncated, chunkLength padding"
	tsOnlyText = "tsUnsafe headShort wholeFile notAttached"
	pairSep    = ","
	pairFields = 2
)

// A snapshot's cases (Snapshot.Cases): their names, and what the last byte of an item is changed for, an integer's 7 and a string's, neither of which a fixture's key ends with.
const (
	goodName     = "as built"
	mutantName   = "mutant %d %v"
	changedName  = " changed"
	twoHeadsName = "its head and the next one's"
	twoRowsName  = "its rows and the next one's"
	rowsHeadName = "its rows and the next one's head"
	changedInt   = 14
	changedByte  = '~'
	askedFile    = "%06d"
	askedPerm    = 0o644
	askedDiffer  = "%s: the driver says\n%s\nwant\n%s"
)

// The drivers' protocol: `<value> <path>` lines in, a value of a snapshot's with `<other>=<path>` for each other value after it (ADR-0031 §5.2), `== <path>` blocks out, each `OK` and the dump's lines or `ERR <text>` (ADR-0028 §9.6 Decision 1); in the alloc mode each block is its status line and `alloc <bytes>` (§9.5). notCarried are the bytes no word of a line holds.
const (
	reqSep     = " "
	withMark   = "="
	notCarried = reqSep + lineEnd + carriage
	blockMark  = "== "
	okMark     = "OK"
	errMark    = "ERR "
	allocMark  = "alloc "
)

// The text of a refusal as one `ERR` line: a backslash, a line feed and a carriage return written \\, \n and \r.
const (
	backslash = `\`
	carriage  = "\r"
	letterLF  = "n"
	letterCR  = "r"
)
