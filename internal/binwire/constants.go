package binwire

import "regexp"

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

// schemaForm is WIRE.md §8.4's identifier pattern, which a marker's identifier matches (BINARY.md §9).
var schemaForm = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+@[0-9a-f]{8}$`)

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
