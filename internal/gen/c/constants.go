package cgen

import cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"

// The files of an emit c (CODEGEN.md §2.3, §8a.1 CS-01) and the separator of a package path.
const (
	runtimeFile       = "canon_c.h"
	includeLineFormat = "#include \"%s\"\n"
	sourceSuffix      = ".gen.c"
	qnameSep          = "."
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
	// optionalValueDoc closes the doc of an optional record, variant, list or map value (DECISIONS 764).
	optionalValueDoc = "Its acquisition returns NULL when the value is none; its getters take a non-NULL container."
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
const intMinDefineFormat = "(%d - 1)"

// escapes are the bytes a C or C++ string literal writes with a backslash; other control bytes are octal (CN-07).
var escapes = map[byte]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\t': `\t`}

// A type block (CODEGEN.md §8a.3 CS-04): its stamp object and arrays declared and defined, the sixteen zeros a stamp is hashed as, the starts of a comment line the hash leaves out.
const (
	externStampFormat  = "extern const unsigned char %s;"
	volatileReadFormat = "(void)*(const volatile unsigned char *)&%s;"
	externArrayFormat  = "extern const %s %s[];"
	stampDefFormat     = "const unsigned char %s = 0;"
	zeroStamp          = "0000000000000000"
	lineCommentMark    = "//"
	blockCommentMark   = "/*"
	blockCommentEnd    = "*/"
	byteType           = "unsigned char"
	staticConst        = "static const"
	plainConst         = "const"
	byteFormat         = "0x%02x"
	valuesPerLine      = 12
	space              = " "
	minusSign          = "-"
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
	missFormat       = "%s(%s) >= %du"
	noMemberFormat   = "%s(%s) == 0u"
	fromBaseFormat   = "%s - %s"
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

// A value block (CODEGEN.md §8a.3 CS-04, CS-06): the container, its acquisition, a row handle, a stamp object of a type or a container, and how an accessor is written, inline in the header or defined in .gen.c (CS-05).
const (
	containerFormat    = "typedef struct %[1]s { unsigned char " + cruntime.CMemberReserved + "; } %[1]s;"
	rowTypeFormat      = "typedef struct %[1]s { uint32_t " + cruntime.CMemberRow + "; } %[1]s;"
	externObjectFormat = "extern const %s %s;"
	objectDefFormat    = "const %s %s = {0};"
	inlineFnFormat     = "static inline %s %s(%s) {\n%s}\n"
	definedFnFormat    = "%s %s(%s) {\n%s}\n"
	typedefNameRE      = `\}\s*(\w+);|typedef [^;{}]*\s(\w+);`
	voidParams         = "void"
	wordRE             = `\w+`
	nameRE             = `(?:->|\.)?\b[A-Za-z_]\w*`
	backRE             = `(?m)^ *back(\d+):;$`
	nestedDepth        = 2 // a case's lines in Read, an optional member's, a check's in a presence test
	blocksPerType      = 2 // a type's kind or branch enum, then its view (CS-04 rule 2's declaration order)
	stringCells        = 2 // a string cell's values: its offset and its length (CL-16)
	rowParamEnd        = " row"
)

// An accessor's parameters and arguments (CS-10-CS-14): the container, a row, an out parameter, a handle and an index, a cursor, a key, an id, a canon_rec, a view.
const (
	containerParam = "const %s *v"
	rowParams      = "const %s *v, %s row"
	rowArgs        = "v, row"
	rowUsedText    = " (void)row;"
	caseArgs       = "v, r"
	outParam       = "%s, %s *out"
	handleParams   = "const %s *v, %s %s"
	indexParams    = "%s, uint32_t i"
	cursorParams   = "%s, canon_cursor *" + cruntime.CParamCursor
	nextParams     = "const %s *v, canon_cursor *" + cruntime.CParamCursor + ", %s *out"
	nextPairParams = "const %s *v, canon_cursor *" + cruntime.CParamCursor + ", %s *key, %s *value"
	findParams     = "const %s *v, %s key, %s *out"
	bareFindParams = "%s key, uint32_t *out"
	indexParam     = "uint32_t i"
	rootFindParams = "const %s *v, %s key, uint32_t *out"
	collFindParams = "%s, %s key, uint32_t *out"
	idParams       = "const %s *v, %s id"
	readRecParams  = "const %s *v, canon_rec " + cruntime.CParamRec + ", %s *out"
	cellsParams    = "const %s *v, canon_list %s"
	atCursorArgs   = "v, %s, cur->i_"
)

// Statements and expressions of an accessor's body (CS-10-CS-22).
const (
	zeroRow            = "0u"
	rowIndexText       = "row.i_"
	cursorIndex        = "cur->i_"
	voidFormat         = "(void)%s;"
	declFormat         = "%s %s;"
	assignFormat       = "%s = %s;"
	rowSetFormat       = "%s.i_ = (uint32_t)(%s);"
	rowZeroFormat      = "%s->i_ = 0u;"
	handleAtSetFormat  = "%s.at_ = (uint32_t)(%s);"
	handleNSetFormat   = "%s.n_ = (uint32_t)(%s);"
	handleZeroFormat   = "%[1]s->p_ = NULL; %[1]s->at_ = 0u; %[1]s->n_ = 0u;"
	zeroOutFormat      = "*%s = %s;"
	strFormat          = "canon_c_str(%s, (uint32_t)(%s), (uint32_t)(%s))"
	callFormat         = "%s(%s)"
	nonZeroFormat      = "(%s) != 0u"
	andFormat          = "(%s) && (%s)"
	subFormat          = "(%s) - (%s)"
	addRowFormat       = "%s + %s"
	handleAtFormat     = "%s.at_"
	handleCountFormat  = "%s.n_"
	elemRowFormat      = "%s.at_ + %s"
	maskCheckFormat    = "if (%[1]s >= %[2]s.n_ || %[2]s.at_ >= %[3]du) CANON_C_TRAP();"
	elemCheckFormat    = "if (%[1]s >= %[2]s.n_ || (uint64_t)%[2]s.at_ + %[1]s >= UINT64_C(%[3]d)) CANON_C_TRAP();"
	readCallFormat     = "%s(v, %s(v, %s, i), out);"
	readNextFormat     = "%[1]s(v, %[2]s, cur->i_, %[3]s);"
	atNextFormat       = "*%[3]s = %[1]s(v, %[2]s, cur->i_);"
	strCmpFormat       = "canon_str_cmp(%s, %s)"
	strEqFormat        = "canon_str_eq(%s, %s)"
	constPointerFormat = "const %s *"
	addressFormat      = "&%s"
	findNoCodeText     = "    (void)key;\n    out->i_ = 0u;\n    return false;\n"
	findEmptyFormat    = "    (void)%s;\n    *%s = 0u;\n    return false;\n"
	eqFormat           = "(%s) == (%s)"
	cmpFormat          = "(%[1]s < %[2]s ? -1 : %[1]s > %[2]s ? 1 : 0)"
	memberTestFormat   = "(%s == %s ? UINT64_C(%d) : %s)"
	armCaseFormat      = "    case %[1]d:\n        if (%[2]s) {\n            *out = (%[3]s)%[4]d;\n            return true;\n        }\n        break;\n"
	armReadFormat      = "    if (%[1]s->%[2]s == %[3]d) {\n        (void)%[4]s(%[5]s, &%[1]s->%[6]s.%[7]s);\n    }\n"
	armValueSetFormat  = "    if (%[1]s->%[2]s == %[3]d) {\n        %[1]s->%[4]s = %[5]s;\n    }\n"
	armValueFormat     = "    if (%[1]s->%[2]s == %[3]d) {\n        (void)%[4]s(%[5]s, &%[1]s->%[6]s);\n    }\n"
	branchSetFormat    = "%s.%s = %s(%s);"
	firstBranchFormat  = "(%s) == 0u ? (%s)0 : (%s)%s"
	cellRowFormat      = "(uint64_t)%s * %du + %s"
	cellsCheckFormat   = "if ((uint64_t)%s.at_ + %du > UINT64_C(%d)) CANON_C_TRAP();"
	paramCheckFormat   = "if (%s > UINT64_C(%d)) CANON_C_TRAP();"
	ordinalStepFormat  = "(%s) * %du + %s"
	boolOrdinalFormat  = "(uint64_t)(%s ? 1u : 0u)"
	intOrdinalFormat   = "((uint64_t)%s - (uint64_t)%s)"
	faultFormat        = "if (%s) { %s(%s); %s = %s; }"
	widthFault         = "canon_c_width_fault"
	rangeFault         = "canon_c_range_fault"
	belowFormat        = "%s < %s"
	aboveFormat        = "%s > %s"
	orText             = " || "
	evParam            = "canon_eval *" + cruntime.CParamEval
	readIntoFormat     = "%s(v, %s, &%s);"
	hasSetFormat       = "%s[%d] |= (uint8_t)%du;"
	nullFormat         = "%s.p_ = NULL;"
	recAtFormat        = "%s.at_ = (%s).i_;"
	cellsAtFormat      = "%s.at_ = (uint32_t)(%s) * %du;"
	cellsCountFormat   = "%s.n_ = %du;"
	caseTargetFormat   = "%s%s.%s."
	blockOpen          = "{"
	hasZeroFormat      = "%s[%d] = 0u;"
	zeroAtFormat       = "%s.at_ = 0u;"
	zeroCountFormat    = "%s.n_ = 0u;"
	blockClose         = "}"
	trapText           = "CANON_C_TRAP();"
	presentIfFormat    = "if ((%s) != 0) {"
	recZeroFormat      = "%[1]s->p_ = NULL; %[1]s->at_ = 0u;"
	notEntryFormat     = "if (%s >= %du) return false;"
	idCheckFormat      = "if (at >= UINT64_C(%d)) CANON_C_TRAP();"
	arrow              = "->"
	dot                = "."
	zeroText           = "0"
	countType          = "uint32_t"
	uint64Type         = "uint64_t"
	voidType           = "void"
	callMark           = "()"
)

// A read rendered from CL-14's step table beyond a full column's: a typed element, an index widened, a rank, a sentinel test, a dictionary entry, a list's begin, a ternary, a population count.
const (
	elemFormat       = "%s[%s]"
	widenFormat      = "(uint64_t)(%s)"
	rankFormat       = "(uint64_t)canon_c_rank%d(%s, %s, (uint32_t)(%s))"
	sentinelFormat   = "(%s) != UINT64_C(%d)"
	beforeFormat     = "(%s) - 1u"
	beginFormat      = "((%s) == 0u ? UINT64_C(0) : %s)"
	ternaryFormat    = "(%s ? %s : %s)"
	countFormat64    = "(uint64_t)canon_c_popcount64(%s)"
	hexWordFormat    = "UINT64_C(0x%016x)"
	widenFloatFormat = "canon_c_f32_to_f64(%s)"
)

// The driver's file, container and argument words, and the texts it builds names and checks from (CODEGEN.md §8a.11 CT-02).
const (
	driverSuffix    = "_driver.c"
	selfName        = "v"
	argSep          = listSep + space
	classFnPrefix   = "d_"
	freshFormat     = "%s%d"
	captureHeld     = "_h"
	handleAt        = "at_"
	viewPointerName = "w"
	viewPointer     = viewPointerName + arrow
	addressMark     = "&"
	caseMemberSep   = dot + cruntime.CMemberAs + dot
	optRootVar      = "x"
	optOut          = "&o"
	evArg           = "&ev"
	nullText        = "NULL"
	oneText         = "1"
	checkX          = "x"
	checkY          = "y"
	intTypeSuffix   = "_t"
	findMark        = "!Find"
	findByMark      = "!FindBy"
	absentByte      = "\x01"
	strOfFormat     = "canon_str_of(%s)"
	runHead         = "== "
	minSuffix       = "MIN"
	maxSuffix       = "MAX"
	evalDecl        = "canon_eval ev = {NULL, NULL, 0u}; "
)

// The stems of the driver's fresh locals and statics.
const (
	optVar       = "o"
	listVar      = "l"
	indexVar     = "i"
	rowVar       = "r"
	viewVar      = "w"
	keyVar       = "k"
	kindVar      = "kd"
	armVar       = "a"
	branchVar    = "b"
	caseVar      = "cs"
	nestedVar    = "n"
	countVar     = "cn"
	cursorVar    = "cur"
	elemVar      = "x"
	foundVar     = "f"
	roomVar      = "room"
	memberVar    = "m"
	heldVar      = "held"
	unionVar     = "u"
	outVar       = "got"
	captureVar   = "cap"
	presentVar   = "p"
	lengthVar    = "len"
	candidateVar = "cand"
)

// The words the driver's statements and checks are built from (CODEGEN.md §8a.11 CT-02, CT-03; CONFORMANCE.md §9.2); their own texts are text/driver/.
const (
	mapOpen          = "M"
	tableOpen        = "T"
	listOpen         = ""
	rowCallExpr      = "%s(v, %s)"
	voidCallFormat   = "(void)%s(%s);"
	castNumberFormat = "(%s)%d"
	limitMacroFormat = "%s_%s"
	kindCaseFormat   = "    case %s: put(\"<%d>\");"
	viewFnPrefix     = "dv_"
	armHoldsFormat   = "(%s && %s.branch == %d)"
	handleEqFormat   = "%[1]s.at_ == (%[2]s).at_ && %[1]s.n_ == (%[2]s).n_"
	sameFloatFormat  = "same_%s(%s, %s)"
)

// The driver's trap probes (CODEGEN.md §8a.11 CT-14): their kinds, a captured handle, a probe's name line and case, the reads that must trap.
const (
	probePast           = "past"
	probeGet            = "get"
	probeGetPast        = "getpast"
	probeReadRec        = "readrec"
	probeMember         = "member"
	probeToWire         = "towire"
	probeToWirePast     = "towirepast"
	probeParam          = "param"
	probeParamPast      = "parampast"
	probeEval           = "eval"
	probeReadAt         = "readat"
	probeKey            = "key"
	probeGetID          = "getid"
	captureTrapFormat   = "(void)%[1]s(%[2]s_v, %[2]s_l, %[3]s(%[2]s_v, %[2]s_l));"
	probeAcquireFormat  = "const %s *v = %s(); %s"
	readAtTrapFormat    = "%[4]s w; %[1]s(%[2]s_v, %[2]s_l, %[3]s(%[2]s_v, %[2]s_l), &w);"
	nestedRowTrapFormat = "%[1]s r; r.i_ = %[2]du; (void)%[3]s(v, r);"
	readRecTrapFormat   = "canon_rec h; %[1]s y; h.p_ = NULL; h.at_ = %[3]du; %[2]s(v, h, &y);"
	optLookupFormat     = "{ %s o; (void)%s(%s); }"
)

// A data emit's reader (CODEGEN.md §8a.12): the binary runtime's files (CBR-12), the stems of its static functions and objects, a name numbered.
const (
	binHeaderFile, binSourceFile                                                   = "canon_c_bin.h", "canon_c_bin.c"
	binStemText, binStemTexts, binStemRefusals                                     = "text", "texts", "refusals"
	binStemRefuse, binStemRefuseText, binStemRefuseNumber                          = "refuse", "refuse_text", "refuse_number"
	binStemRefuseArm, binStemRefuseRow                                             = "refuse_arm", "refuse_row"
	binStemOutside64, binStemOutside32                                             = "outside_f64", "outside_f32"
	binStemLiteral, binStemLiteralBytes, binStemLiteralEnds                        = "literal", "literal_bytes", "literal_ends"
	binStemIsLiteral, binStemDefine, binStemHeld                                   = "is_literal", "define", "held"
	binStemJudge, binStemFill, binStemSkip, binStemPeek, binStemZero, binStemPlain = "judge", "fill", "skip", "peek", "zero", "plain"
	binStemKeys, binStemMember, binStemCodes                                       = "keys", "member", "codes"
	binStemPresent, binStemSeen, binStemHold, binStemElement                       = "present", "seen", "hold", "element"
	binStemCompareStrs, binStemCompareVarints                                      = "compare_strs", "compare_varints"
	binStemStep, binStemPass, binStemAbove, binStemDown, binStemUp, binStemLevels  = "step", "pass", "above", "down", "up", "levels"
	numberedFormat, underscore                                                     = "%s_%d", "_"
	idVar, valueVar                                                                = "id", "v"
	bits16                                                                         = 16
)

// The variants of E8154 a generated reader refuses with (BINARY.md §6.6), whose texts diag holds, as canon_bin_code's enumerators name them, CANON_BIN_ aside (CBR-09), and what starts a site's place in one.
const (
	binVariantValue, binVariantByteLength, binVariantElementCount = "VALUE", "BYTE_LENGTH", "ELEMENT_COUNT"
	binVariantAbsentBit, binVariantNeverPresent                   = "ABSENT_BIT", "NEVER_PRESENT"
	binVariantNoneArg, binVariantArmMismatch                      = "NONE_ARG", "ARM_MISMATCH"
	binVariantNoEntry, binVariantUnknownValue                     = "NO_ENTRY", "UNKNOWN_VALUE"
	binVariantMember, binVariantSelector, binVariantArm           = "MEMBER", "SELECTOR", "ARM"
	binVariantLiteral, binVariantKeyField, binVariantCodeField    = "LITERAL", "KEY_FIELD", "CODE_FIELD"
	binSitePlace, binFnMark                                       = "{site", "$"
)

// The texts and refusals of a reader (CBR-13): a text's place, a refusal's row, the bytes past which their offsets take 32 bits, a define table's arguments.
const (
	binTextFormat, binTextMemberFormat, binTextValueFormat = "%s(%du)", "char t%d[%d];", "%s,"
	binRefusalFormat                                       = "{CANON_BIN_%s, %du, %du, %du},"
	binWideTexts                                           = 65535
	binDefineArgs                                          = "%[1]s.value, %[1]s.ends, %[1]s.text, %[2]du"
)

// The checks of a row (CBR-02): their parameters beside the cursor and what is passed for them, the locals, the bit area, the words a record's notes keep, the reads and the tests.
const (
	binScratchVar, binScratchDeclare                = "s", "canon_bin_scratch *s"
	binKeysVar, binKeysDeclare                      = "k", "const canon_bin_keys *k"
	binFirstVar, binFirstDeclare, binFirstSet       = "key", "const uint8_t **key", "*key = c->p;"
	binBitsVar, binBitsParam                        = "bits", "const uint8_t *bits"
	binWordsVar, binWordsParam, binWordsDeclFormat  = "n", "uint32_t *n", "uint32_t n[%d];"
	binWordFormat, binDifferWord                    = "n[%d]", 2 // a noted tag's third word: the offset of the first that differs
	binLocalStem, binAtStem                         = "x", "at"
	binOffsetCall, binAreaAt, binBackFormat         = "canon_bin_offset(c)", "(uint32_t)(bits - c->file)", "canon_bin_offset(c) - %du"
	binBitFormat, binUnlessFormat                   = "canon_bin_bit(bits, %du)", "if (!%s) return %s;"
	binPairFormat, binNot, binPairBits              = "!%s && %s", "!", 2 // a value's bit follows its presence bit in Plan.Pairs
	binSameFormat, binDiffersFormat, binFromFormat  = "%s == %s", "%s != %s", "%s >= %s"
	binItemBool, binItemF64, binItemF32, binItemStr = "byte01", "f64", "f32", "str"
	binOutsideFormat, binPlaceFormat                = "%[1]s(canon_bin_le%[2]d(c->p - %[3]d), %[4]s, %[5]s)", "UINT%d_C(0x%x)"
	binLengthFormat, binMaxFile                     = "(uint32_t)%s.len", 1 << 30 // BINARY.md §7's largest file
	binNotHeldFormat, binMissFormat                 = "!%s(%s)", "!%s(%s, &%s)"
	binIsLiteralFormat, binCaseLabelFormat          = "%s(%s, %du, %du)", "case %du: "
	binBoolNameFormat                               = "canon_str_of(%s != 0u ? \"true\" : \"false\")"
	binPeekNone                                     = "UINT32_MAX"
	binPlainBytes                                   = 128 // kept words past which clang zeroes them with a call (CBR-13)
	binPartLines                                    = 2   // a part's own lines: its return, or its place read and kept
)

// The most stack an open takes (CBR-07), a bound over every reference row at -O2 and -Os, frames and return addresses, each beside the most the data fixtures and the long packages take there.
const (
	binStackOpen   = 704 // the open and the runtime below it: 544 measured, and 720 with a row's checks compiled into it, a level more (gcc x86-64 -O2)
	binStackLevel  = 160 // one function checking a class or a part of it, its kept words aside: 128 measured, and 144 in a part of a hundred fields (gcc x86-64 -Os)
	binStackCopies = 2   // what a class keeps for its notes: once in its array, once where gcc and clang spill it
	binWordBytes   = 4   // a kept ordinal or offset
	binStackLoop   = 64  // what one loop inside another keeps
)

// The collections of a row (CBR-02, CBR-08, CBS-06): the members a set on the stack holds, a set's name and size, the steps over one, a mask's count, a read refused.
const (
	binSetMembers, binSetStem           = 512, "set"
	binSetBytesFormat, binSkipSetFormat = "(%s + 7u) / 8u", "p += (%s + 7u) / 8u;"
	binMaskCountFormat                  = "canon_c_popcount64(%s)"
	binNotReadFormat                    = "!%s(c%s)"
	outValue                            = "(*out)"
)

// The levels of a recursive type (CBR-07): the array an accessor steps in, a word of a level, the state it goes on from, its class, its part, which a mark stands for until the parts are cut, and the place in it; the most parts and places, a part's own lines.
const (
	binLevelsVar, binLevelsParam                = "words", "uint32_t *words"
	binStepWordFormat, binStepPart, binPartMark = "w[%d]", "%02x", "@@"
	binStateFormat, binArmFormat, binFirstPart  = "0x%x%s%03xu", "0x%x%su", "00"
	binStepParts, binStepBacks, binStepLines    = 1 << 8, 1<<12 - 1, 10
)

// The reads of checked bytes (CBR-04): each item's, the steps over one, a view's fill and its presence bytes.
const (
	binGetSigned, binGetUnsigned, binGetStr        = "canon_bin_get_svarint(&p)", "canon_bin_get_uvarint(&p)", "canon_bin_get_str(&p)"
	binOrdinalCall, binNextBool, binGetFloatFormat = "(uint32_t)canon_bin_get_uvarint(&p)", "*p++ != 0u", "canon_bin_get_f%d(&p, &%s);"
	binSkipVarint, binSkipBytesFormat              = "canon_bin_skip_varint(&p);", "p += %du;"
	binSkipStr, binSkipCallFormat                  = "(void)canon_bin_get_str(&p);", "%s(&p%s);"
	binFileVar, binFileDeclare, binUnusedFile      = "b", "const uint8_t *b", "    (void)b;\n"
	binFillCallFormat, binFillPartCallFormat       = "%s(b, &p, &%s%s);", "    %s(&p, out%s);\n"
	binZeroCallFormat, binZeroPartCallFormat       = "%s(b, &%s);", "    %s(b, out);\n"
	binHereFormat, binBitsHere                     = "const uint8_t *p = %s;", "    const uint8_t *bits = p;\n"
	binHasSetFormat, binBitOr                      = "out->%s[%d] = (uint8_t)%s;", " | "
	binEmptyFormat                                 = "canon_c_str(%s, 0u, 0u)"
	binDefineSetFormat, binLiteralAtFormat         = "(void)%s(%s, %s, &%s);", "%s(%du + s - 1u)"
)

// A data value's container and accessors (CBR-01, CBR-03, CBR-04): its members and the places of a checked head they hold, its open's words, its accessors' arguments and reads.
const (
	binMemberPrefix                                        = "v->"
	binHeadHead, binHeadRows, binHeadDir                   = "h->head", "h->k.rows", "h->dir"
	binHeadKeys, binHeadText, binHeadOrder, binHeadRetired = "h->k.keys", "h->k.text", "h->k.order", "h->retired"
	binOpenParams, binOpenArgs                             = "%s *v, const uint8_t *bytes, size_t len, canon_bin_error *err", "v, bytes, len, err"
	binOpenScratchParams, binOpenScratchArgs               = "%s *v, const uint8_t *bytes, size_t len, uint32_t *scratch, size_t scratch_bytes, canon_bin_error *err", "v, bytes, len, scratch, scratch_bytes, err"
	binExpectFormat, binIDArg, binReadsMark                = "{%s, %s, %du, (uint8_t)%s, (uint8_t)%s}", "&id", "@reads@"
	binJudgeRowFormat, binHeadKeysArg, binRowFirstArg      = "            if (!%s(&c%s)) return false;\n", "&h->k", "&key"
	binEnterRow                                            = "            if (!canon_bin_enter(&c)) return false;\n"
	binFindArgs, binGetArgs, binFindStr, binFindInt        = "v, key, out", "v, id", "canon_bin_find_str", "canon_bin_find_int"
	binKeysDecl, binKeysSetFormat, binOrdinalOfFormat      = "    canon_bin_keys k;\n", "%s(v, &k);", "(int64_t)%s(%s)"
	binRowKeyStr, binRowKeyInt                             = "canon_bin_key_str(&k, row.i_)", "canon_bin_key_int(&k, row.i_)"
	binRowRetired                                          = "canon_bin_bit(v->b_ + v->retired_, row.i_)"
)
