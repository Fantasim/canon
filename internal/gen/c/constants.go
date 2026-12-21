package cgen

// The files of an emit c (CODEGEN.md §2.3, §8a.1 CS-01) and the separator of a package path.
const (
	runtimeFile   = "canon_c.h"
	headerSuffix  = ".gen.h"
	sourceSuffix  = ".gen.c"
	definesSuffix = ".defines" + headerSuffix
	qnameSep      = "."
)

// One-line C formats: a macro, an enum's count, a typedef, an enumerator, an indent, the list separator.
const (
	defineFormat     = "#define %s %s"
	countFormat      = "enum { %s = %d };"
	typedefFormat    = "typedef %s %s;"
	enumeratorFormat = "%s = %s"
	indent           = "    "
	listSep          = ","
	newline          = "\n"
)

// Doc comments (CODEGEN.md §2.6, C as C++; CN-07): the line form, the block form, and what each escapes.
const (
	docLineFormat, docEmpty           = "/// %s", "///"
	docBlockOpen, docBlockClose       = "/**", " */"
	docBlockLineFormat, docBlockEmpty = " * %s", " *"
	lineSplice, spliceBlanks          = "\\", " \t"
	trigraphSlash, trigraphSlashSafe  = "??/", "?\\?/"
	slashByte, starByte               = '/', '*'
)

// The fixed texts of CODEGEN.md §2.5 a types-mode header writes: T15 and T15c (C) on an id, T19 on a bound constant.
const (
	positionIDDoc = "The key of an entry of %s. Store or send %s(id): the value is a position, not an id, and changes when entry files move."
	codedIDDoc    = "The key of an entry of %s. The value is the entry's code, which stays when entry files move; its position is %s(id)."
	boundDoc      = "%s of %s, from its refinement %s."
)

// Literals (CODEGEN.md §8a.4 CS-08, §3.4 CN-07, §7.9): integer macros, the smallest value's form, a C type of a width, booleans, a Float32 suffix, a string's quote, its escapes and the bytes it writes in octal.
const (
	intMacroFormat    = "%sINT%d_C(%d)"
	intMinFormat      = "(-INT%d_C(%d) - 1)"
	intTypeFormat     = "%sint%d_t"
	upperUnsigned     = "U"
	lowerUnsigned     = "u"
	float32Suffix     = "f"
	hexFloatFormat    = 'x'
	exponentMark      = "p"
	zeroDigit         = "0"
	quoteMark         = '"'
	questionByte      = '?'
	spaceByte         = ' '
	asciiDel          = 0x7f
	escapedQuestion   = "\\?"
	octalEscapeFormat = "\\%03o"
	bits32, bits64    = 32, 64
	decimalBase       = 10
)

// The defines header's values, as C++ writes them (CODEGEN.md §7.9, DECISIONS 717, 733): a decimal, LL at or below -2^31, the smallest Int as an expression; a Bool is 0 or 1.
const (
	longLongSuffix     = "LL"
	intMinDefineFormat = "(%d - 1)"
)

// escapes are the bytes a C or C++ string literal writes with a backslash; other control bytes are octal (CN-07).
var escapes = map[byte]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\t': `\t`}
