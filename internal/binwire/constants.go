package binwire

// The format's fixed numbers, which the generated readers pin theirs to (BINARY.md §5.2, §5.4, §7, §9, §10).
const (
	Version        = 1
	ChunkRows      = 256
	MinHeadBytes   = 32
	MaxFileBytes   = 1 << 30
	MaxCount       = 1<<24 - 1
	MaxDepth       = 512
	MaxSchemaBytes = 486
	MarkerBytes    = 512
)

// FormatVersion is the format version `canon version` prints (BINARY.md §10).
const FormatVersion = "canon-bin/1"

// Magic is the first 8 bytes of every binary data file (BINARY.md §5.2).
var Magic = [8]byte{0x89, 'C', 'N', 'B', '\r', '\n', 0x1A, '\n'}

// The kinds of BINARY.md §5.1, the byte at offset 12.
const (
	KindValue = iota
	KindList
	KindKeyed
	KindTable
)

// FlagFns is flag bit 0: the file carries the package functions (BINARY.md §5.2, §5.7).
const FlagFns = 1

// The head's layout (BINARY.md §5.2, §5.3, §5.8, §9), a bit set's bytes (§3), a Bool domain's values (§4.12).
const (
	align       = 8
	headTail    = 8
	schemaAt    = 24
	headSizeAt  = 16
	markerFixed = 26
	bitsPerByte = 8
	boolMembers = 2
)

// The levels of a static site (BINARY.md §6.5).
const (
	LevelElem Level = iota
	LevelKey
	LevelValue
)

// levelTexts are the site step of each Level (BINARY.md §6.5).
var levelTexts = [...]string{LevelElem: "[]", LevelKey: "{key}", LevelValue: "{value}"}

// The separators of a static site (BINARY.md §6.5) and of a limit's path.
const (
	siteDot   = "."
	stepFn    = "$"
	stepOpen  = "["
	stepClose = "]"
)

// The forms of a key (BINARY.md §5.5).
const (
	keyString keyForm = iota
	keyInt
	keyEnum
)

// A path step's index when it names no element, and a slot's bit index when it has no such bit (Slot).
const (
	noIndex = -1
	noBit   = -1
)

// noLevel is the deepest level a node entered before it entered one: a row is level 1 (BINARY.md §7).
const noLevel = 0

// pageBytes is the size of each page an encoder writes in but the first, which grows to it: a file grows by pages, never copied to grow (pager).
const pageBytes = 1 << 20

// memoSteps is the fewest values a node's walk meets for Limits to keep its verdict: a shorter walk is cheaper to repeat than to keep.
const memoSteps = 256

// The E8154 variants Decode reports (ERRORS.md, BINARY.md §6), in the order of their message rows.
const (
	vNotData       = "notData"
	vVersion       = "version"
	vLength        = "length"
	vHeadSize      = "headSize"
	vHeadChecksum  = "headChecksum"
	vSchemaLength  = "schemaLength"
	vSchemaForm    = "schemaForm"
	vSchema        = "schema"
	vKind          = "kind"
	vFlags         = "flags"
	vReserved      = "reserved"
	vRowCount      = "rowCount"
	vPadding       = "padding"
	vSection       = "section"
	vChunkEnd      = "chunkEnd"
	vTrailing      = "trailing"
	vKeyEnd        = "keyEnd"
	vKeyText       = "keyText"
	vKeyRange      = "keyRange"
	vKeyCode       = "keyCode"
	vOrder         = "order"
	vKeyTwice      = "keyTwice"
	vKeySort       = "keySort"
	vNoRow         = "noRow"
	vBitSet        = "bitSet"
	vHeadEnd       = "headEnd"
	vChunkChecksum = "chunkChecksum"
	vRowEnd        = "rowEnd"
	vChunkLength   = "chunkLength"
	vTruncated     = "truncated"
	vVarintLong    = "varintLong"
	vVarintPadded  = "varintPadded"
	vIntRange      = "intRange"
	vBoolByte      = "boolByte"
	vFloat         = "float"
	vUTF8          = "utf8"
	vAbsentBit     = "absentBit"
	vNeverPresent  = "neverPresent"
	vMember        = "member"
	vCase          = "case"
	vSelector      = "selector"
	vArm           = "arm"
	vLiteral       = "literal"
	vBitsMask      = "bitsMask"
	vCount         = "count"
	vCells         = "cells"
	vKeyRepeat     = "keyRepeat"
	vDepth         = "depth"
	vRowLength     = "rowLength"
	vKeyField      = "keyField"
	vCodeField     = "codeField"
	vArmMismatch   = "armMismatch"
	vNoneArg       = "noneArg"
	vUnknownValue  = "unknownValue"
	vNoEntry       = "noEntry"
	vDomain        = "domain"
	vDomainOrder   = "domainOrder"
	vValue         = "value"
	vByteLength    = "byteLength"
	vElementCount  = "elementCount"
	vTsUnsafe      = "tsUnsafe"
	vNotAttached   = "notAttached"
	vHeadShort     = "headShort"
	vWholeFile     = "wholeFile"
)

// The modes of a reader's verdict (BINARY.md §6, §6.4): Go's, C++'s and `canon decode`'s, and TypeScript's.
const (
	Strict Mode = iota
	TypeScript
)

// maxSafe is the largest integer a TypeScript number holds exactly, 2^53 − 1 (BINARY.md §6.3).
const maxSafe = 1<<53 - 1

// The fixed header's fields (BINARY.md §5.2), the widths of fixed items, a directory entry, and an offset no text names.
const (
	versionAt  = 8
	kindAt     = 12
	flagsAt    = 13
	reservedAt = 14
	rowCountAt = 20
	u16Bytes   = 2
	u32Bytes   = 4
	u64Bytes   = 8
	dirEntry   = 8
	noOffset   = -1
)

// The forms of a varint (BINARY.md §3) and of a float (§4.1), a bits mask's largest value (§4.2).
const (
	maxVarintBytes = 10
	varintLast     = 0x01
	varintMore     = 0x80
	varintPayload  = 0x7f
	varintGroup    = 7
	float32Bits    = 32
	float64Bits    = 64
	maxMask        = 1<<63 - 1
	decimalBase    = 10
)

// The forms of a decoded Node (ADR-0028 §9.2 (CONFORMANCE §9.2)).
const (
	formNone nodeForm = iota
	formSome
	formBool
	formInt
	formDur
	formF32
	formF64
	formStr
	formEnum
	formRef
	formRecord
	formVariant
	formBits
	formList
	formTable
	formMap
	formUnion
	formDep
	formLookup
	formDomainCount
	formDomainInt
	formDomainRef
)

// How a node holds its elements: each, behind a presence bit set, as a Bool bit set; a ref holding its code.
const (
	elemEach elemForm = iota
	elemOpt
	elemBool
	elemCoded
)

// The verdict dump's marks (ADR-0028 §9.2 (CONFORMANCE §9.2)).
const (
	dmNone      = "~"
	dmSome      = "?"
	dmTrue      = "T"
	dmFalse     = "F"
	dmMillis    = "ms"
	dmFloat     = "f"
	dmString    = "s"
	dmEnum      = "#"
	dmRef       = "@"
	dmStored    = "|"
	dmOpen      = "{"
	dmClose     = "}"
	dmCaseOpen  = "<"
	dmCaseClose = ">"
	dmListOpen  = "["
	dmListClose = "]"
	dmBits      = "B"
	dmComma     = ","
	dmTable     = "T["
	dmMap       = "M["
	dmLookup    = "F["
	dmRetired   = "!"
	dmColon     = ":"
	dmEquals    = "="
	dmLiteral   = "L"
	dmBase      = "U"
	dmDep       = "D"
	dmSemicolon = ";"
	dmSpace     = " "
	dmLine      = "\n"
	dmKeys      = "K:"
	dmRows      = "R:"
	dmLive      = "0"
	dmGone      = "1"
	dmFns       = "$fns "
)

// A refusal's texts: a dependent type's static view, a literal union's separator, a refinement's parentheses, a lookup
// cell's site step.
const (
	depAll       = "(*)"
	unionSep     = " | "
	stepParen    = "("
	stepParenEnd = ")"
	stepCall     = "()"
)

// Listing's lines (the `.dump` companion): its header, each item's line, the bytes shown, and its labels.
const (
	fmtListHead    = "%s: %d chunks\n"
	fmtListLine    = "%08x  %s  %s: %s\n"
	listBytes      = 16
	listSep        = " "
	lsMagic        = "magic"
	lsVersion      = "format version"
	lsFixed        = "kind, flags, reserved"
	lsHeadSize     = "head size"
	lsRowCount     = "row count"
	lsSchemaLength = "schema length"
	lsSchema       = "schema identifier"
	lsPadding      = "padding"
	lsHeadCRC      = "head checksum"
	lsDirectory    = "chunk end, checksum"
	lsKeyEnd       = "key end"
	lsKey          = "key"
	lsOrder        = "order entry"
	lsRetired      = "retired bits"
	lsRowEnd       = "row end"
	lsPresence     = "presence"
	lsBitArea      = "bit area of"
	lsCase         = "case"
	lsCount        = "count"
	lsBits         = "bit set of"
	lsPresenceBits = "presence bits of"
	lsSelector     = "selector"
	lsTag          = "tag"
	lsDomainLo     = "first value"
)

// thirdArg is the index of a template's third argument after `file`.
const thirdArg = 2

// keyForms are the key form each key node holds (BINARY.md §5.5).
var keyForms = map[nodeForm]keyForm{formStr: keyString, formInt: keyInt, formEnum: keyEnum, formRef: keyInt}
