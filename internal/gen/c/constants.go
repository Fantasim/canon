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
const (
	intMinDefineFormat = "(%d - 1)"
)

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
	nestedDepth        = 2 // a case's lines in Read, an optional member's
	blocksPerType      = 2 // a type's kind or branch enum, then its view (CS-04 rule 2's declaration order)
	stringCells        = 2 // a string cell's values: its offset and its length (CL-16)
	rowParamEnd        = " row"
)

// An accessor's parameters and arguments (CS-10-CS-14): the container, a row, an out parameter, a handle and an index, a cursor, a key, an id, a canon_rec, a view.
const (
	containerParam = "const %s *v"
	rowParams      = "const %s *v, %s row"
	rowArgs        = "v, row"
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
	paramFormat    = ", %s %s"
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
	pointerMark        = "*"
	readIntoFormat     = "%s(v, %s, &%s);"
	hasSetFormat       = "%s[%d] |= (uint8_t)%du;"
	ifOutFormat        = "if (%s(%s, &%s)) {"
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

// What the driver prints (CONFORMANCE.md §9.2): a value's head and end, a record's braces, a leaf of each kind.
const (
	putLiteralFormat    = "    put(%s);\n"
	putListOpen         = "    put(\"[\");\n"
	putDomainIntFormat  = "    put(\"%d:%d;\");\n"
	runEndText          = "    put(\"\\n\");\n"
	putOpenBrace        = "    put(\"{\");\n"
	putCloseBrace       = "    put(\"}\");\n"
	putSpace            = "    put(\" \");\n"
	putBar              = "    put(\"|\");\n"
	putNone             = "    put(\"~\");\n"
	putEquals           = "    put(\"=\");\n"
	putHash             = "    put(\"#\");\n"
	putAt               = "    put(\"@\");\n"
	putCellsOpen        = "    put(\"F[\");\n"
	putListClose        = "    put(\"]\");\n"
	putDomainEnd        = "    put(\";\");\n"
	putUnionBase        = "    { put(\"U\");\n"
	putBoolFormat       = "    put((%s) ? \"T\" : \"F\");\n"
	putIntFormat        = "    put_i((long long)(%s));\n"
	putUnsignedFormat   = "    put_u((unsigned long long)(%s));\n"
	putMillisFormat     = "    put_i((long long)(%s)); put(\"ms\");\n"
	putStrFormat        = "    put_s(%s);\n"
	putF32Format        = "    put_f32(%s);\n"
	putF64Format        = "    put_f64(%s);\n"
	putPositionFormat   = "    put_i((long long)%s(%s));\n"
	putDomainSizeFormat = "    put(\"%d;\");\n"
	putDomainKeyFormat  = "    put_s(canon_str_of(%s)); put(\",\");\n"
	mapOpen             = "M"
	tableOpen           = "T"
	listOpen            = ""
)

// The driver's statements: blocks, acquisitions, calls, loops and the reads of each kind of position (CS-10-CS-22).
const (
	blockOpenLine      = "    {\n"
	blockCloseLine     = "    }\n"
	acquireFormat      = "    { const %s *v = %s();\n"
	classCallFormat    = "    %s(v); }\n"
	optCollRootFormat  = "    { const %[1]s *v = %[2]s();\n    if (v == NULL) { put(\"~\"); } else { put(\"?\");\n%[3]s    } }\n"
	optClassRootFormat = "    { const %[1]s *v = %[2]s();\n    if (v == NULL) { put(\"~\"); } else { put(\"?\"); %[3]s(v); } }\n"
	optRootFormat      = "    { %s x; if (%s(&x)) { put(\"?\");\n%s    } else put(\"~\"); }\n"
	staticProtoFormat  = "static void %s(%s);\n"
	staticFnFormat     = "static void %s(%s) {\n%s}\n"
	rowCallFormat      = "    %s(v, %s);\n"
	rowCallExpr        = "%s(v, %s)"
	voidCallFormat     = "(void)%s(%s);"
	castNumberFormat   = "(%s)%d"
	limitMacroFormat   = "%s_%s"
	kindSwitchFormat   = "    %[1]s %[2]s = %[3]s(%[4]s);\n    switch (%[2]s) {\n"
	kindCaseFormat     = "    case %s: put(\"<%d>\");"
	emptyCaseText      = " put(\"{}\"); break;\n"
	caseRowFormat      = " { %s r; if (!%s(%s, &r)) fail(\"!As\");\n"
	caseEndText        = "    } break;\n"
	kindDefaultText    = "    default: fail(\"?kind\"); }\n"
	optSlotFormat      = "    { %[1]s %[2]s; if (%[3]s(%[4]s, &%[2]s)) {\n%[5]s    } else put(\"~\"); }\n"
	optElemFormat      = "    { %[1]s %[2]s; if (%[3]s(%[4]s, &%[2]s)) { put(\"?\");\n%[5]s    } else put(\"~\"); }\n"
	handleDeclFormat   = "    { %s %s = %s; uint32_t %s;\n"
	indexDeclFormat    = "    { uint32_t %s;\n"
	loopFormat         = "    put(\"%[1]s[\"); for (%[2]s = 0u; %[2]s < %[3]s(%[4]s); %[2]s++) {\n"
	tableLoopFormat    = "    put(\"T[\"); for (%[1]s = 0u; %[1]s < %[2]s(v); %[1]s++) { %[3]s %[4]s = %[5]s(v, %[1]s);\n"
	retiredFormat      = "    if (%s(%s)) put(\"!\");\n    put(\":\");\n"
	elemEndText        = "    put(\" \"); }\n    put(\"]\");\n"
	armElemFormat      = "    { %[1]s %[2]s; if (%[3]s(%[4]s, &%[2]s)) { put(\"D%[5]d\");\n%[6]s    } }\n"
	branchFormat       = "    { %[1]s %[2]s = %[3]s(%[4]s); switch (%[2]s) {\n"
	optBranchFormat    = "    { %[1]s %[2]s; if (!%[3]s(%[4]s, &%[2]s)) put(\"~\"); else switch (%[2]s) {\n"
	armDumpFormat      = "    case %[1]d: { %[2]s %[3]s; if (!%[4]s(%[5]s, &%[3]s)) fail(\"?arm\");\n    put(\"D%[1]d\");\n%[6]s    } break;\n"
	branchDefaultText  = "    default: fail(\"?branch\"); } }\n"
	unionDeclFormat    = "    { canon_str %s = %s;\n"
	unionLitFormat     = "    if (canon_str_eq(%s, canon_str_of(%s))) put(\"L%d\"); else\n"
	unionEnumFormat    = "    { %[1]s %[2]s; if (!%[3]s(%[4]s, &%[2]s)) fail(\"!FromWire\"); put(\"#\");\n%[5]s    }\n"
	unionEndText       = "    } }\n"
	bitsFormat         = "    { canon_list %s = %s(%s); {\n"
	optBitsFormat      = "    { canon_list %[1]s; if (!%[2]s(%[3]s, &%[1]s)) put(\"~\"); else {\n"
	bitsCountFormat    = "    uint32_t %s = 0u; put(\"B\");\n"
	bitFindFormat      = "    { uint32_t %[1]s; for (%[1]s = 0u; %[1]s < %[2]s; %[1]s++) if (%[3]s(%[4]s, %[1]s) == %[5]s) { put(\"#%[6]d,\"); %[7]s++; break; } }\n"
	bitsCheckFormat    = "    if (%s != %s) fail(\"!B%s\");\n    } }\n"
	recViewFormat      = "    { %[1]s %[2]s; %[3]s(v, %[4]s, &%[2]s); %[5]s(v, &%[2]s); }\n"
	viewFnPrefix       = "dv_"
	viewCallFormat     = "    %s(v, &%s);\n"
	viewArmFormat      = "    case %[1]d: put(\"D%[1]d\");\n%[2]s    break;\n"
	viewProtoFormat    = "static void %s(const %s *v, const %s *w);\n"
	viewFnFormat       = "static void %s(const %s *v, const %s *w) {\n    (void)v;\n%s}\n"
)

// The driver's checks (CODEGEN.md §8a.11 CT-03, CT-13): a view against the getters, a lookup's row or index back, a cursor's steps, a miss.
const (
	readCheckFormat      = "    { %[1]s %[2]s; %[3]s(%[4]s, &%[2]s);\n%[5]s    }\n"
	readAtFormat         = "    { %[1]s %[2]s; %[3]s %[4]s = %[5]s; %[6]s(%[7]s, &%[2]s);\n%[8]s    }\n"
	rowChecksFormat      = "    { %[1]s %[2]s = %[3]s;\n%[4]s    }\n"
	kindCheckFormat      = "    if (%s.kind != %s(%s)) fail(\"!Rkind\");\n"
	caseCheckFormat      = "    { %[1]s %[2]s; if (%[3]s(%[4]s, &%[2]s)) {\n"
	caseCheckEnd         = "    } }\n"
	branchCheckFormat    = "    if (%s.branch != %s(%s)) fail(\"!R%s\");\n"
	cutCheckFormat       = "    if (%[1]s.at_ != %[2]s(%[3]s).%[4]s) fail(\"!R%[5]s\");\n"
	valueCheckFormat     = "    { %s x = %s(%s); if (!(%s)) fail(\"!R%s\"); }\n"
	optValueCheckFormat  = "    { %s x, y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && !(%s))) fail(\"!R%s\"); }\n"
	optBranchCheckFormat = "    { %[1]s %[2]s; %[3]s %[4]s; bool %[5]s = %[6]s(%[7]s, &%[2]s), %[8]s = %[9]s(&%[10]s, &%[4]s); if (%[5]s != %[8]s || (%[5]s && %[2]s != %[4]s.branch)) fail(\"!R%[11]s\");\n%[12]s    }\n"
	armHoldsFormat       = "(%s && %s.branch == %d)"
	armCheckFormat       = "    { %[1]s %[2]s; bool %[3]s = %[4]s(%[5]s, &%[2]s); if (%[3]s != %[6]s || (%[3]s && !(%[7]s))) fail(\"!R%[8]s\"); }\n"
	defineCheckFormat    = "    if (%s(%s) != %s) fail(\"!R%s\");\n"
	optDefineCheckFormat = "    { int64_t %[1]s; bool %[2]s = %[3]s(%[4]s, &%[1]s); if (%[2]s ? %[1]s != %[5]s : %[5]s != 0) fail(\"!R%[6]s\"); }\n"
	optCutCheckFormat    = "    { %s x; canon_rec y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && x.%s != y.at_)) fail(\"!R%s\"); }\n"
	nestedCheckFormat    = "    { %s %s = %s(%s);\n%s    }\n"
	optNestedCheckFormat = "    { %[1]s %[2]s; %[3]s %[4]s; bool %[5]s = %[6]s(%[7]s, &%[2]s), %[8]s = %[9]s(&%[10]s, &%[4]s); if (%[5]s != %[8]s) fail(\"!R%[11]s\"); if (%[5]s) {\n%[12]s    } }\n"
	handleEqFormat       = "%[1]s.at_ == (%[2]s).at_ && %[1]s.n_ == (%[2]s).n_"
	sameFloatFormat      = "same_%s(%s, %s)"
	rowFindFormat        = "    { %[1]s f; if (!%[2]s(v, %[3]s, &f) || f.i_ != (%[4]s).i_) fail(\"%[5]s\"); }\n"
	indexFindFormat      = "    { uint32_t f; if (!%[1]s(%[2]s, &f) || f != %[3]s) fail(\"!Find\"); }\n"
	getCheckFormat       = "    if (%[1]s(v, %[2]s(v, %[3]s)).i_ != %[3]s.i_) fail(\"!Get\");\n"
	listCursorFormat     = "    { canon_cursor %[1]s; %[2]s %[3]s; uint32_t %[4]s = 0u; %[5]s(v, %[6]s, &%[1]s); while (%[7]s(v, &%[1]s, &%[3]s)) {\n%[8]s    %[4]s++; } if (%[4]s != %[9]s(v, %[6]s)) fail(\"!Next\"); }\n"
	mapCursorFormat      = "    { canon_cursor %[1]s; %[2]s %[3]s; %[4]s %[5]s; uint32_t %[6]s = 0u; %[7]s(v, %[8]s, &%[1]s); while (%[9]s(v, &%[1]s, &%[5]s, &%[3]s)) {\n%[10]s    %[6]s++; } if (%[6]s != %[11]s(v, %[8]s)) fail(\"!Next\"); }\n"
	nextKeyFormat        = "    if (!(%s)) fail(\"!NextKey\");\n"
	nextValueFormat      = "    if (!(%s)) fail(\"!NextValue\");\n"
	rowMissFormat        = "    { %[1]s %[2]s; scribble(&%[2]s, sizeof %[2]s); if (%[3]s(%[4]s, &%[2]s) || %[2]s.i_ != 0u) fail(\"!Miss %[5]s\"); }\n"
	indexMissFormat      = "    { uint32_t %[1]s; scribble(&%[1]s, sizeof %[1]s); if (%[2]s(%[3]s, &%[1]s) || %[1]s != %[4]s(%[5]s)) fail(\"!Miss %[6]s\"); }\n"
	noAbsentFormat       = "    /* every %s value may be a key: no absent one to probe */\n"
	helperCheckFormat    = "    if (%[1]s(%[2]du) != %[3]s) fail(\"!%[1]s\");\n"
	helperMissFormat     = "    { %[1]s %[2]s; scribble(&%[2]s, sizeof %[2]s); if (%[3]s(%[4]s, &%[2]s) || %[2]s != (%[1]s)0) fail(\"!%[3]s\"); }\n"
)

// The driver's trap probes (CODEGEN.md §8a.11 CT-14): their kinds, a captured handle, a probe's name line and case, the reads that must trap.
const (
	probePast           = "past"
	probeGet            = "get"
	probeReadRec        = "readrec"
	probeMember         = "member"
	probeToWire         = "towire"
	probeParam          = "param"
	probeEval           = "eval"
	probeReadAt         = "readat"
	probeKey            = "key"
	probeGetID          = "getid"
	captureFormat       = "    if (!%[1]s_h) { %[1]s_h = 1; %[1]s_v = v; %[1]s_l = %[2]s; }\n"
	captureTrapFormat   = "(void)%[1]s(%[2]s_v, %[2]s_l, %[3]s(%[2]s_v, %[2]s_l));"
	probeNameLineFormat = "    %s,\n"
	probeAcquireFormat  = "const %s *v = %s(); %s"
	readAtTrapFormat    = "%[4]s w; %[1]s(%[2]s_v, %[2]s_l, %[3]s(%[2]s_v, %[2]s_l), &w);"
	nestedRowTrapFormat = "%[1]s r; r.i_ = %[2]du; (void)%[3]s(v, r);"
	readRecTrapFormat   = "canon_rec h; %[1]s y; h.p_ = NULL; h.at_ = %[3]du; %[2]s(v, h, &y);"
	optLookupFormat     = "{ %s o; (void)%s(%s); }"
)
