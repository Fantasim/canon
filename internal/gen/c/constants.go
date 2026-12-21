package cgen

import cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"

// The files of an emit c (CODEGEN.md §2.3, §8a.1 CS-01) and the separator of a package path.
const (
	runtimeFile  = "canon_c.h"
	sourceSuffix = ".gen.c"
	qnameSep     = "."
)

// One-line C formats: a macro, an enum's count, a typedef, an enumerator, an indent, the list separator.
const (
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
	positionBits      = 8 // the narrowest type C++ gives an enum of positions (§5.2), here one of no member
	decimalBase       = 10
)

// The defines header's values, as C++ writes them (CODEGEN.md §7.9, DECISIONS 717, 733): a decimal, LL at or below -2^31, the smallest Int as an expression; a Bool is 0 or 1.
const (
	intMinDefineFormat = "(%d - 1)"
)

// escapes are the bytes a C or C++ string literal writes with a backslash; other control bytes are octal (CN-07).
var escapes = map[byte]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\t': `\t`}

// A type block (CODEGEN.md §8a.3 CS-04): its stamp object and arrays declared and defined, the sixteen zeros a stamp is hashed as, the starts of a comment line the hash leaves out.
const (
	externStampFormat = "extern const unsigned char %s;"
	externArrayFormat = "extern const %s %s[];"
	stampDefFormat    = "const unsigned char %s = 0;"
	zeroStamp         = "0000000000000000"
	lineCommentMark   = "//"
	blockCommentMark  = "/*"
	blockCommentEnd   = "*/"
	byteType          = "unsigned char"
	staticConst       = "static const"
	plainConst        = "const"
	byteFormat        = "0x%02x"
	valuesPerLine     = 12
	space             = " "
	minusSign         = "-"
)

// A read rendered from CL-14's step table: a value of uint64_t, a base added, a bitmap's bit, a typed element, a packed code through the 4-byte or the 8-byte window (CL-11), the bit positions the 4-byte window's uint32_t holds.
const (
	uintMacroFormat   = "UINT64_C(%d)"
	zeroValue         = "UINT64_C(0)"
	addFormat         = "(UINT64_C(%d) + %s)"
	bitFormat         = "(uint64_t)canon_c_bit(%s, (uint32_t)(%s))"
	wordFormat        = "(uint64_t)%s[%s]"
	bits32Format      = "(uint64_t)canon_c_bits32(%s, (uint32_t)(%s) * %du, %du)"
	bits64Format      = "canon_c_bits64(%s, (uint64_t)(%s) * %du, %du)"
	window32Width     = 25
	window32Positions = 1 << 32
)

// The helpers of an enum, a kind and an id (CS-08, CS-09): traps, casts, types, a prototype and its wrapper (CS-04 rule 3), parameters, the names the templates' bodies use, a FromCode's miss.
const (
	trapPastFormat   = "if (%s >= %du) CANON_C_TRAP();"
	trapAlwaysFormat = "(void)%s; CANON_C_TRAP();"
	castFormat       = "(%s)%s"
	callCastFormat   = "%s((%s)%s)"
	doubleCastFormat = "(%s)(%s)%s"
	sizeType         = "size_t"
	strType          = "canon_str"
	boolType         = "bool"
	prototypeFormat  = "%s %s(%s);"
	wrapperFormat    = "static inline %s %s(%s) { return %s(%s); }"
	toPositionFormat = "static inline size_t %[1]s(%[2]s %[3]s) { return %[4]s((%[5]s)%[3]s); }"
	valueParamFormat = "%s %s"
	fromWireParams   = strType + space + cruntime.CParamWire + listSep + space + "%s *" + cruntime.CParamOut
	fromWireArgs     = cruntime.CParamWire + listSep + space + cruntime.CParamOut
	fromCodeParams   = "%s " + cruntime.CParamCode + listSep + space + "%s *" + cruntime.CParamOut
	fromCodeArgs     = cruntime.CParamCode + listSep + space + cruntime.CParamOut
	sizeParamIndex   = sizeType + space + cruntime.CParamIndex
	missFormat       = "%s(" + cruntime.CParamCode + ") >= %du"
	noMemberFormat   = "%s(" + cruntime.CParamCode + ") == 0u"
)

// A view (CS-17, CS-20, CS-21): its members' handles and types, the presence bits' type and size, a member line, its union, the alignments on LP64 that order members (a pointer's, a C enum's).
const (
	recType          = "canon_rec"
	listType         = "canon_list"
	mapType          = "canon_map"
	floatType        = "float"
	doubleType       = "double"
	durationType     = "int64_t"
	hasType          = "uint8_t"
	hasFormat        = "%s[%d]"
	memberFormat     = "%s %s;"
	unionOpen        = "union {"
	unionCloseFormat = "} %s;"
	alignPointer     = 8
	alignEnum        = 4
	unionDepth       = 2
	bitsPerByte      = 8
)
