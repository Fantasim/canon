package cppruntime

// Where Scan, the C++ lexer of Identifiers and of gen/cpp's macrosIn, skips (comments, string and character literals).
const (
	lineComment = "//"
	blockOpen   = "/*"
	blockClose  = "*/"
	newline     = "\n"
	blank       = " "
	quoteMark   = '"'
	charMark    = '\''
	escapeMark  = '\\'
	underscore  = '_'
)

// C and C++ texts gen/cpp and gen/c both write (CODEGEN.md §2.3, §7.9, §8a.1 CS-01; DECISIONS 717, 733): a header's and the defines header's suffixes, a macro, the long long suffix.
const (
	HeaderSuffix   = ".gen.h"
	DefinesSuffix  = ".defines.gen.h"
	DefineFormat   = "#define %s %s"
	LongLongSuffix = "LL"
)

// The runtime stamp (CODEGEN.md §7.4, DECISIONS 436): the mark the texts hold in its place, and its length in hex digits.
const (
	stampMark = "@CANON_STAMP@"
	stampLen  = 12
)
