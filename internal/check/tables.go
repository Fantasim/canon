package check

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// goKeywords are Go's keywords, which a Go package name may not be (CODEGEN.md §2.1).
var goKeywords map[string]bool

// cppNamespaces are namespaces generated C++ names, closed to an emit's (log-2026-09-24, round 3).
var cppNamespaces map[string]bool

// cLibraryNames are the names every C++17 header for C library facilities (<cassert> to <cwctype>) puts in the global namespace through its .h form, and its macros: no first segment of a C++ namespace may be one (CODEGEN.md §2.1, DECISIONS 519, 576). The list is the document's, built by a script from the installed libstdc++ and libc++ headers; the macros of DECISIONS 388's headers are the names of internal/ir/text/cpp_macros.txt's [std] section (TestCNamesHoldTheStdMacros).
var cLibraryNames map[string]bool

// cppKeywords are C++20's keywords and alternative tokens, which a namespace may not use.
var cppKeywords map[string]bool

// windowsDevices are the Windows device names, upper case, which no portable file name's stem may be (CODEGEN.md §2.9, DECISIONS 297).
var windowsDevices map[string]bool

func init() {
	goKeywords = map[string]bool{
		"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
		"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
		"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
		"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true,
		"var": true,
	}
	cLibraryNames = wordSet(cLibraryUpper(), cLibraryLower())
	cppNamespaces = map[string]bool{canonWord: true, "std": true, "nlohmann": true}
	windowsDevices = map[string]bool{
		"CON": true, "PRN": true, "AUX": true, "NUL": true,
		"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
		"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	}
	cppKeywords = map[string]bool{
		"alignas": true, "alignof": true, "and": true, "and_eq": true, "asm": true, "auto": true,
		"bitand": true, "bitor": true, "bool": true, "break": true, "case": true, "catch": true,
		"char": true, "char8_t": true, "char16_t": true, "char32_t": true, "class": true, "compl": true,
		"concept": true, "const": true, "consteval": true, "constexpr": true, "constinit": true,
		"const_cast": true, "continue": true, "co_await": true, "co_return": true, "co_yield": true,
		"decltype": true, "default": true, "delete": true, "do": true, "double": true,
		"dynamic_cast": true, "else": true, "enum": true, "explicit": true, "export": true,
		"extern": true, "false": true, "float": true, "for": true, "friend": true, "goto": true,
		"if": true, "inline": true, "int": true, "long": true, "mutable": true, "namespace": true,
		"new": true, "noexcept": true, "not": true, "not_eq": true, "nullptr": true, "operator": true,
		"or": true, "or_eq": true, "private": true, "protected": true, "public": true, "register": true,
		"reinterpret_cast": true, "requires": true, "return": true, "short": true, "signed": true,
		"sizeof": true, "static": true, "static_assert": true, "static_cast": true, "struct": true,
		"switch": true, "template": true, "this": true, "thread_local": true, "throw": true,
		"true": true, "try": true, "typedef": true, "typeid": true, "typename": true, "union": true,
		"unsigned": true, "using": true, "virtual": true, "void": true, "volatile": true,
		"wchar_t": true, "while": true, "xor": true, "xor_eq": true,
	}
}

// wordSet is the set of the words of texts.
func wordSet(texts ...string) map[string]bool {
	set := map[string]bool{}
	for _, s := range texts {
		for w := range strings.FieldsSeq(s) {
			set[w] = true
		}
	}
	return set
}

// cLibraryUpper is the upper-case names of cLibraryNames, sorted: the macros and the types of the C headers.
func cLibraryUpper() string {
	return `
	BUFSIZ CHAR_BIT CHAR_MAX CHAR_MIN CLOCKS_PER_SEC DBL_DECIMAL_DIG DBL_DIG DBL_EPSILON DBL_HAS_SUBNORM
	DBL_MANT_DIG DBL_MAX DBL_MAX_10_EXP DBL_MAX_EXP DBL_MIN DBL_MIN_10_EXP DBL_MIN_EXP DBL_TRUE_MIN DECIMAL_DIG
	E2BIG EACCES EADDRINUSE EADDRNOTAVAIL EAFNOSUPPORT EAGAIN EALREADY EBADF EBADMSG EBUSY ECANCELED ECHILD
	ECONNABORTED ECONNREFUSED ECONNRESET EDEADLK EDESTADDRREQ EDOM EEXIST EFAULT EFBIG EHOSTUNREACH EIDRM EILSEQ
	EINPROGRESS EINTR EINVAL EIO EISCONN EISDIR ELOOP EMFILE EMLINK EMSGSIZE ENAMETOOLONG ENETDOWN ENETRESET
	ENETUNREACH ENFILE ENOBUFS ENODATA ENODEV ENOENT ENOEXEC ENOLCK ENOLINK ENOMEM ENOMSG ENOPROTOOPT ENOSPC ENOSR
	ENOSTR ENOSYS ENOTCONN ENOTDIR ENOTEMPTY ENOTRECOVERABLE ENOTSOCK ENOTSUP ENOTTY ENXIO EOF EOPNOTSUPP
	EOVERFLOW EOWNERDEAD EPERM EPIPE EPROTO EPROTONOSUPPORT EPROTOTYPE ERANGE EROFS ESPIPE ESRCH ETIME ETIMEDOUT
	ETXTBSY EWOULDBLOCK EXDEV EXIT_FAILURE EXIT_SUCCESS FE_ALL_EXCEPT FE_DFL_ENV FE_DIVBYZERO FE_DOWNWARD
	FE_INEXACT FE_INVALID FE_OVERFLOW FE_TONEAREST FE_TOWARDZERO FE_UNDERFLOW FE_UPWARD FILE FILENAME_MAX
	FLT_DECIMAL_DIG FLT_DIG FLT_EPSILON FLT_EVAL_METHOD FLT_HAS_SUBNORM FLT_MANT_DIG FLT_MAX FLT_MAX_10_EXP
	FLT_MAX_EXP FLT_MIN FLT_MIN_10_EXP FLT_MIN_EXP FLT_RADIX FLT_ROUNDS FLT_TRUE_MIN FOPEN_MAX FP_FAST_FMA
	FP_FAST_FMAF FP_FAST_FMAL FP_ILOGB0 FP_ILOGBNAN FP_INFINITE FP_NAN FP_NORMAL FP_SUBNORMAL FP_ZERO HUGE_VAL
	HUGE_VALF HUGE_VALL INFINITY INT16_C INT16_MAX INT16_MIN INT32_C INT32_MAX INT32_MIN INT64_C INT64_MAX
	INT64_MIN INT8_C INT8_MAX INT8_MIN INTMAX_C INTMAX_MAX INTMAX_MIN INTPTR_MAX INTPTR_MIN INT_FAST16_MAX
	INT_FAST16_MIN INT_FAST32_MAX INT_FAST32_MIN INT_FAST64_MAX INT_FAST64_MIN INT_FAST8_MAX INT_FAST8_MIN
	INT_LEAST16_MAX INT_LEAST16_MIN INT_LEAST32_MAX INT_LEAST32_MIN INT_LEAST64_MAX INT_LEAST64_MIN INT_LEAST8_MAX
	INT_LEAST8_MIN INT_MAX INT_MIN LC_ALL LC_COLLATE LC_CTYPE LC_MONETARY LC_NUMERIC LC_TIME LDBL_DECIMAL_DIG
	LDBL_DIG LDBL_EPSILON LDBL_HAS_SUBNORM LDBL_MANT_DIG LDBL_MAX LDBL_MAX_10_EXP LDBL_MAX_EXP LDBL_MIN
	LDBL_MIN_10_EXP LDBL_MIN_EXP LDBL_TRUE_MIN LLONG_MAX LLONG_MIN LONG_MAX LONG_MIN L_tmpnam MATH_ERREXCEPT
	MATH_ERRNO MB_CUR_MAX MB_LEN_MAX NAN NULL PRIX16 PRIX32 PRIX64 PRIX8 PRIXFAST16 PRIXFAST32 PRIXFAST64
	PRIXFAST8 PRIXLEAST16 PRIXLEAST32 PRIXLEAST64 PRIXLEAST8 PRIXMAX PRIXPTR PRId16 PRId32 PRId64 PRId8 PRIdFAST16
	PRIdFAST32 PRIdFAST64 PRIdFAST8 PRIdLEAST16 PRIdLEAST32 PRIdLEAST64 PRIdLEAST8 PRIdMAX PRIdPTR PRIi16 PRIi32
	PRIi64 PRIi8 PRIiFAST16 PRIiFAST32 PRIiFAST64 PRIiFAST8 PRIiLEAST16 PRIiLEAST32 PRIiLEAST64 PRIiLEAST8 PRIiMAX
	PRIiPTR PRIo16 PRIo32 PRIo64 PRIo8 PRIoFAST16 PRIoFAST32 PRIoFAST64 PRIoFAST8 PRIoLEAST16 PRIoLEAST32
	PRIoLEAST64 PRIoLEAST8 PRIoMAX PRIoPTR PRIu16 PRIu32 PRIu64 PRIu8 PRIuFAST16 PRIuFAST32 PRIuFAST64 PRIuFAST8
	PRIuLEAST16 PRIuLEAST32 PRIuLEAST64 PRIuLEAST8 PRIuMAX PRIuPTR PRIx16 PRIx32 PRIx64 PRIx8 PRIxFAST16
	PRIxFAST32 PRIxFAST64 PRIxFAST8 PRIxLEAST16 PRIxLEAST32 PRIxLEAST64 PRIxLEAST8 PRIxMAX PRIxPTR PTRDIFF_MAX
	PTRDIFF_MIN RAND_MAX SCHAR_MAX SCHAR_MIN SCNd16 SCNd32 SCNd64 SCNd8 SCNdFAST16 SCNdFAST32 SCNdFAST64 SCNdFAST8
	SCNdLEAST16 SCNdLEAST32 SCNdLEAST64 SCNdLEAST8 SCNdMAX SCNdPTR SCNi16 SCNi32 SCNi64 SCNi8 SCNiFAST16
	SCNiFAST32 SCNiFAST64 SCNiFAST8 SCNiLEAST16 SCNiLEAST32 SCNiLEAST64 SCNiLEAST8 SCNiMAX SCNiPTR SCNo16 SCNo32
	SCNo64 SCNo8 SCNoFAST16 SCNoFAST32 SCNoFAST64 SCNoFAST8 SCNoLEAST16 SCNoLEAST32 SCNoLEAST64 SCNoLEAST8 SCNoMAX
	SCNoPTR SCNu16 SCNu32 SCNu64 SCNu8 SCNuFAST16 SCNuFAST32 SCNuFAST64 SCNuFAST8 SCNuLEAST16 SCNuLEAST32
	SCNuLEAST64 SCNuLEAST8 SCNuMAX SCNuPTR SCNx16 SCNx32 SCNx64 SCNx8 SCNxFAST16 SCNxFAST32 SCNxFAST64 SCNxFAST8
	SCNxLEAST16 SCNxLEAST32 SCNxLEAST64 SCNxLEAST8 SCNxMAX SCNxPTR SEEK_CUR SEEK_END SEEK_SET SHRT_MAX SHRT_MIN
	SIGABRT SIGFPE SIGILL SIGINT SIGSEGV SIGTERM SIG_ATOMIC_MAX SIG_ATOMIC_MIN SIG_DFL SIG_ERR SIG_IGN SIZE_MAX
	TIME_UTC TMP_MAX UCHAR_MAX UINT16_C UINT16_MAX UINT32_C UINT32_MAX UINT64_C UINT64_MAX UINT8_C UINT8_MAX
	UINTMAX_C UINTMAX_MAX UINTPTR_MAX UINT_FAST16_MAX UINT_FAST32_MAX UINT_FAST64_MAX UINT_FAST8_MAX
	UINT_LEAST16_MAX UINT_LEAST32_MAX UINT_LEAST64_MAX UINT_LEAST8_MAX UINT_MAX ULLONG_MAX ULONG_MAX USHRT_MAX
	WCHAR_MAX WCHAR_MIN WEOF WINT_MAX WINT_MIN _Exit _IOFBF _IOLBF _IONBF
`
}

// cLibraryLower is the other names of cLibraryNames, sorted: functions, types and the lower-case macros.
func cLibraryLower() string {
	return `
	abort abs acos acosf acosh acoshf acoshl acosl aligned_alloc asctime asin asinf asinh asinhf asinhl asinl
	assert at_quick_exit atan atan2 atan2f atan2l atanf atanh atanhf atanhl atanl atexit atof atoi atol atoll
	bsearch btowc c16rtomb c32rtomb calloc cbrt cbrtf cbrtl ceil ceilf ceill clearerr clock clock_t copysign
	copysignf copysignl cos cosf cosh coshf coshl cosl ctime difftime div div_t double_t erf erfc erfcf erfcl erff
	erfl errno exit exp exp2 exp2f exp2l expf expl expm1 expm1f expm1l fabs fabsf fabsl fclose fdim fdimf fdiml
	feclearexcept fegetenv fegetexceptflag fegetround feholdexcept fenv_t feof feraiseexcept ferror fesetenv
	fesetexceptflag fesetround fetestexcept feupdateenv fexcept_t fflush fgetc fgetpos fgets fgetwc fgetws float_t
	floor floorf floorl fma fmaf fmal fmax fmaxf fmaxl fmin fminf fminl fmod fmodf fmodl fopen fpclassify fpos_t
	fprintf fputc fputs fputwc fputws fread free freopen frexp frexpf frexpl fscanf fseek fsetpos ftell fwide
	fwprintf fwrite fwscanf getc getchar getenv getwc getwchar gmtime hypot hypotf hypotl ilogb ilogbf ilogbl
	imaxabs imaxdiv imaxdiv_t int16_t int32_t int64_t int8_t int_fast16_t int_fast32_t int_fast64_t int_fast8_t
	int_least16_t int_least32_t int_least64_t int_least8_t intmax_t intptr_t isalnum isalpha isblank iscntrl
	isdigit isfinite isgraph isgreater isgreaterequal isinf isless islessequal islessgreater islower isnan
	isnormal isprint ispunct isspace isunordered isupper iswalnum iswalpha iswblank iswcntrl iswctype iswdigit
	iswgraph iswlower iswprint iswpunct iswspace iswupper iswxdigit isxdigit jmp_buf labs lconv ldexp ldexpf
	ldexpl ldiv ldiv_t lgamma lgammaf lgammal llabs lldiv lldiv_t llrint llrintf llrintl llround llroundf llroundl
	localeconv localtime log log10 log10f log10l log1p log1pf log1pl log2 log2f log2l logb logbf logbl logf logl
	longjmp lrint lrintf lrintl lround lroundf lroundl malloc math_errhandling max_align_t mblen mbrlen mbrtoc16
	mbrtoc32 mbrtowc mbsinit mbsrtowcs mbstate_t mbstowcs mbtowc memchr memcmp memcpy memmove memset mktime modf
	modff modfl nan nanf nanl nearbyint nearbyintf nearbyintl nextafter nextafterf nextafterl nexttoward
	nexttowardf nexttowardl nullptr_t offsetof perror pow powf powl printf ptrdiff_t putc putchar puts putwc
	putwchar qsort quick_exit raise rand realloc remainder remainderf remainderl remove remquo remquof remquol
	rename rewind rint rintf rintl round roundf roundl scalbln scalblnf scalblnl scalbn scalbnf scalbnl scanf
	setbuf setjmp setlocale setvbuf sig_atomic_t signal signbit sin sinf sinh sinhf sinhl sinl size_t snprintf
	sprintf sqrt sqrtf sqrtl srand sscanf stderr stdin stdout strcat strchr strcmp strcoll strcpy strcspn strerror
	strftime strlen strncat strncmp strncpy strpbrk strrchr strspn strstr strtod strtof strtoimax strtok strtol
	strtold strtoll strtoul strtoull strtoumax strxfrm swprintf swscanf system tan tanf tanh tanhf tanhl tanl
	tgamma tgammaf tgammal time time_t timespec timespec_get tm tmpfile tmpnam tolower toupper towctrans towlower
	towupper trunc truncf truncl uint16_t uint32_t uint64_t uint8_t uint_fast16_t uint_fast32_t uint_fast64_t
	uint_fast8_t uint_least16_t uint_least32_t uint_least64_t uint_least8_t uintmax_t uintptr_t ungetc ungetwc
	va_arg va_copy va_end va_list va_start vfprintf vfscanf vfwprintf vfwscanf vprintf vscanf vsnprintf vsprintf
	vsscanf vswprintf vswscanf vwprintf vwscanf wcrtomb wcscat wcschr wcscmp wcscoll wcscpy wcscspn wcsftime
	wcslen wcsncat wcsncmp wcsncpy wcspbrk wcsrchr wcsrtombs wcsspn wcsstr wcstod wcstof wcstoimax wcstok wcstol
	wcstold wcstoll wcstombs wcstoul wcstoull wcstoumax wcsxfrm wctob wctomb wctrans wctrans_t wctype wctype_t
	wint_t wmemchr wmemcmp wmemcpy wmemmove wmemset wprintf wscanf
`
}

var objNames = [...]string{
	ObjConst: "Const", ObjLet: "Let", ObjFn: nameFn, ObjMethod: nameMethod, ObjParam: "Param",
	ObjLocal: "Local", ObjField: nameField, ObjMember: "Member", ObjCase: "Case", ObjEntry: nameEntry,
	ObjBuiltin: nameBuiltin, ObjTypeName: "TypeName", ObjPackage: "Package", ObjLayer: nameLayer,
	ObjCheck: nameCheck, ObjTest: "Test", ObjWidget: "Widget",
}

var selNames = [...]string{
	SelField: nameField, SelEntry: nameEntry, SelBuiltinMember: "BuiltinMember", SelMethod: nameMethod,
}

var calleeNames = [...]string{
	CalleeFn: nameFn, CalleeMethod: nameMethod, CalleeBuiltin: nameBuiltin, CalleeConvert: "Convert",
	CalleeLambda: "Lambda",
}

var occNames = [...]string{
	OccDecl: "Decl", OccUse: "Use", OccQualified: "Qualified", OccImport: "Import", OccSelector: "Selector",
	OccLiteralField: "LiteralField", OccNamedArg: "NamedArg", OccPattern: "Pattern", OccKeyedBy: "KeyedBy",
	OccRef: "Ref", OccEntry: nameEntry, OccViewItem: "ViewItem", OccAmend: "Amend",
	OccTranslationKey: "TranslationKey", OccEmitValues: "EmitValues", OccFilesVar: "FilesVar",
}

var siteNames = [...]string{SiteCode: "Code", SiteView: "View", SiteCheck: nameCheck, SiteLayer: nameLayer}

// pairSlot is the position variable of a `@json(pairs:)` template (WIRE.md §5.14).
var pairSlot = openBrace + paramI + closeBrace

// unitSymbols are the wire units in types.Unit order.
var unitSymbols = [...]string{types.UnitMs: "ms", types.UnitS: letterS, types.UnitM: "m", types.UnitH: "h", types.UnitD: "d"}

var codeModes = []string{ModeBaked, ModeEmbedded, ModeData, ModeTypes}

// emitSpecs are the targets of CODEGEN.md §2.1 with their options and modes.
var emitSpecs = map[string]emitSpec{
	TargetGo:   {options: []string{OptOut, OptMode, OptPackage, OptValues, OptOpen}, modes: codeModes},
	TargetCpp:  {options: []string{OptOut, OptMode, OptNamespace, OptValues, OptOpen}, modes: append(slices.Clone(codeModes), ModeDefines)},
	TargetC:    {options: []string{OptOut, OptMode, OptValues, OptPrefix, OptCHeader}, modes: codeModes},
	TargetTS:   {options: []string{OptOut, OptMode, OptValues, OptOpen}, modes: codeModes},
	TargetJSON: {options: []string{OptOut, OptValues}},
	TargetBin:  {options: []string{OptOut, OptValues}},
	TargetBash: {options: []string{OptOut, OptValues, OptPrefix}},
	TargetEnv:  {options: []string{OptOut, OptValues, OptPrefix}},
	TargetView: {options: []string{OptOut}},
	TargetText: {options: []string{OptOut}},
}

// shellOuts are the forms of a bash and an env out's last segment once expanded, and the finding of one that has neither (SHELL.md SH-02).
var shellOuts = map[string]shellOut{
	TargetBash: {form: shOutName, refuse: diag.E8009.AtShOut},
	TargetEnv:  {form: envOutName, refuse: diag.E8009.AtEnvOut},
}

// cHeaders are the header forms of an emit c (CODEGEN.md §2.1, §8a.3 CS-05).
var cHeaders = []string{HeaderInline, HeaderStable}

// codeGroupRules are the E8002 rules judging several emits of one code target, in order (CODEGEN.md §2.1, DECISIONS 612).
var codeGroupRules = []emitGroupRule{(*checker).emitsShareRoot, (*checker).emitsSameOptions, (*checker).emitsShareNamespace, (*checker).emitsSharePrefix}
