# Canon code generation

Version: **0.1 (draft)**, companion to [SPEC.md](../SPEC.md) §14–§15. Normative.

This document fixes, for the four code targets (Go, C++17, C99, TypeScript), the names, files and
exact public API of everything `canon build` generates, the runtime helper files in full, and
the legacy C++ struct mapping. It replaces the prose of SPEC §15.1–§15.5 wherever the two
differ (see [§11](#11-changes-needed-in-other-documents)). Conformance tests of translated
functions are specified in [CONFORMANCE.md](CONFORMANCE.md).

"Must", "must not" and "is an error" are requirements on the compiler. Error codes are listed
in [§12](#12-diagnostics).

---

## Contents

1. [Scope, dependencies and stability](#1-scope-dependencies-and-stability)
2. [What an emit produces](#2-what-an-emit-produces)
3. [Naming](#3-naming)
4. [Type mapping](#4-type-mapping)
5. [Constructs](#5-constructs)
6. [Go](#6-go)
7. [C++](#7-c)
8. [TypeScript](#8-typescript); [8a. C](#8a-c)
9. [Toolchain floors](#9-toolchain-floors)
10. [Goldens](#10-goldens)
11. [Changes needed in other documents](#11-changes-needed-in-other-documents)
12. [Diagnostics](#12-diagnostics)

---

## 1. Scope, dependencies and stability

### 1.1 What this document owns

- the public API of generated Go, C++, C ([§8a](#8a-c)) and TypeScript: type, function, method and constant names,
  signatures and return types;
- the files each emit writes, their names and headers;
- the runtime helper files (`rt/rt.go`, `canon_runtime.h`, `canon_runtime_json.h`, the TS helper
  block), given in full, and the C runtime header `canon_c.h` and, in `data` mode, `canon_c_bin.h` and `canon_c_bin.c`, whose
  contracts §8a.8 and §8a.12 fix and whose texts are the embedded files (DECISIONS 415, 727, 773);
- the mapping of records onto legacy C++ structs (`@cpp(struct:, access:)`) and `@cpp(defines:)`;
- the codes `E80xx`, `E81xx` (except `E8102` and `E8150`–`E8153`, which WIRE.md owns), `E82xx`,
  `E83xx` and `W80xx` ([§12](#12-diagnostics)).

### 1.2 What it relies on

| Document | Assumption made here |
|---|---|
| WIRE.md | The bytes of `emit json` files, the `$schema` / `rows` / `value` envelope, `$id` and `$retired` on table rows (WIR-06), `$<fn>` keys for precomputed export fns (WIR-09), `null` for `none` (WIR-02), durations as integers in their `@json(unit:)` (WIR-03, LOD-10), the slot keys of `@json(pairs:)` (§5.14), and the decode rules for loaded sources (LOD-02). Generated loaders read exactly what WIRE.md writes; `types`-mode decoders read what WIRE.md's decode rules accept. |
| FINGERPRINT.md | The value of `$schema` (`<package>.<Type>@<8 hex>`). Generated code compares it as an opaque string. |
| TYPES.md | Sized integers are `Int` plus a range (TYP-03); `UInt64` is limited to `0..=INT64_MAX`; a value outside a sized type is `E3201`, a non-finite or `Float32`-overflowing value `E3202`, a range-refinement violation `E3204`. Stored `Duration` values are limited to ±9 223 372 036 854 ms, the range of Go's `time.Duration` (TYPES.md §7.2), so every Go getter can return a `time.Duration`. |
| EVALUATION.md / STDLIB.md | The meaning of every operator and function of the portable subset, as restated in CONFORMANCE.md §3. |
| GRAMMAR.md | The annotation catalogue (§8) accepts the `@go`, `@cpp`, `@c` and `@ts` arguments of [§3.5](#35-overrides-and-collisions) and [§7.8](#78-legacy-structs); `project.canon` has `go_module` (§7.1, root name → module path). |

### 1.3 Stability

- The **public API** is everything a runtime may name: exported Go identifiers except those of
  generated `wire*`/`decode*`/`load*` helpers, C++ declarations outside namespaces named `detail`,
  TypeScript exports. It is normative.
- The **make hooks** ([§5.14](#514-make-hooks)) are exported because the generated code of other
  packages calls them, but they are not public API: like `T{}` (DECISIONS 4), they build a value
  without any check, and runtimes must not call them. Their names and parameters are reference
  layout (DECISIONS 323).
- Private members, `detail` namespaces, unexported Go identifiers and non-exported TS helpers are
  the **reference layout**. Runtimes must not use them. The goldens ([§10](#10-goldens)) fix the
  reference layout byte for byte; once GEN-01 freezes them, the compiler's output must match
  them exactly.
- Generated code never contains line numbers, timestamps, absolute paths or the compiler version,
  so an unrelated edit or a rebuild on another machine does not rewrite files.

---

## 2. What an emit produces

### 2.1 Targets, modes and options

| Target | `out` | Modes | Default mode | Other options |
|---|---|---|---|---|
| `go` | directory (one Go package) | `baked`, `embedded`, `data`, `types` | `baked` | `package` (default: last element of `out`, the same for every entry of a list); `open` (`types` mode, [§5.2](#52-enums), [§5.3](#53-table-ids)) |
| `cpp` | directory | `baked`, `embedded`, `data`, `types`, `defines` | `baked` | `namespace` (default: package path with `.` → `::`; refused in `defines` mode); `open` (`types` mode, [§5.2](#52-enums), [§5.3](#53-table-ids)) |
| `c` | directory | `baked`, `embedded`, `data`, `types` (`embedded` unbuilt, §2.2) | `baked` | `prefix` (default: package path with `.` → `_`, §3.3 CN-01); `header` (`inline`, the default, or `stable`, §8a.3 CS-05) |
| `ts` | file ending in `.ts` | `baked`, `embedded`, `data`, `types` | `baked` | `open` (`types` mode, [§5.2](#52-enums), [§5.3](#53-table-ids)) |
| `json` | WIRE.md | — | — | `values` |
| `bin` | directory (WIRE.md §8.6) | — | — | `values` |
| `bash` | file ending in `.sh` (SHELL.md SH-02) | — | — | `values`, `prefix` (SHELL.md SH-03) |
| `env` | a `.env` file: `.env`, `.env.<word>` or a name ending in `.env` (SHELL.md SH-02) | — | — | `values`, `prefix` (SHELL.md SH-03) |
| `view` | VIEWMODEL.md | — | — | — |
| `text` | directory | — | — | none ([§2.9](#29-text-files), DECISIONS 294) |

- A package has at most one `emit` of `json`, `bin`, `bash`, `env`, `view` or `text` (`E8002` `once`, `view`, at the target word of each emit after the first, the emits taken in file path order, then source order), and may have several of `go`, `cpp`, `c` or `ts` (**Several emits of one code target**, below). A target word not in this table, or an
  unknown option, is `E8003`. An invalid option value is `E8009`: an option given twice in one emit (`E8009` `optionTwice`, once at each occurrence after the first; keep one, as a `project.canon` key given twice is `E1005`, DECISIONS 565; the first occurrence is the one read, DECISIONS 660); a mode the target does not
  have, a `package` that is not a Go identifier or is a Go keyword, a `namespace` that is not
  `ident{::ident}` or uses a C++ keyword, a `namespace` with a segment `canon`, `std` or
  `nlohmann` (reserved: the runtime's and the libraries' namespaces), a `namespace` whose first
  segment is a global name of the C library (`E8009` `cName`: a name the C++17 headers for C
  library facilities, `<cassert>` to `<cwctype>`, put in the global namespace, macros included,
  whether or not generated code names the header; the list ends this item, compared with
  `internal/check/tables.go` by a test; a nested segment is free; DECISIONS 519, 576), a `ts`
  `out` not ending in
  `.ts`, a `values` item that is not a public top-level `let` of the package (for `bash` and `env`, a `let` or a `const`, SHELL.md SH-04) or is listed twice,
  an empty `values` list (`E8009` `valuesEmpty`).
  `prefix` (`bash`, `env`) is a constant string prefixed to every name the file writes (SHELL.md SH-03).
  `prefix` (`c`) begins every name the C emit writes: a `prefix` that is not CN-01's form (§3.3) is `E8009` `cPrefix`, a `header` that is not `inline` or `stable` `E8009` `cHeader`; `package`, `namespace` and `open` are no options of `c` (`E8003` `option`: C has no Go package, no namespace and no JSON decoder an open enum would serve; §8a.1 CS-02).
  A `bin` `out` entry whose last segment ends in `.cbin` is `E8009` `binFile`: `out` is the directory each value is written to (WIRE.md §8.6).
  A `defines` emit ([§2.2](#22-what-each-mode-contains)) takes `out` and `mode` alone: `namespace`
  or `values` in one is `E8009` `definesOption`, at the option, once per option word, and stands
  alone for it: the option's value is not judged (no `namespace`, `reservedNamespace`, `cName`,
  `values`, `valuesTwice`, `valuesEmpty` or `kind`), though `optionTwice` still judges a repeat; its
  default namespace, which nothing writes, is not judged; a `defines` emit of a package that would
  write no `#define` (no public enum, constant or `let` of the package has `@cpp(defines:)`, a `let`'s being a coded
  table's, else `E8012`; an enum counts with at least one member and a coded table with at least one entry, DECISIONS 619, 695) is `E8009` `definesEmpty`, at the target word, once
  per package (by `check`, and by `ir` when only coded tables with no entry carry the annotation); a `values` name in a `defines` emit is still recorded in the name index, unjudged
  (DECISIONS 275, 569).
  `out` is required for every target (`E8009` `missing` without it).
  Every segment of the project-relative path an `out` resolves to (its root's path included; for
  an unrooted `out`, the directory of the file that holds the emit) uses only the portable
  filename characters `A-Z a-z 0-9 . _ -` (`E8009` `outChars` otherwise, DECISIONS 424): the path
  is written into generated text (a C++ `#include`, a TS import specifier) that takes no escapes.
  An `out` that does not resolve is the resolver's finding alone (DECISIONS 215).

  The C library global names, sorted by byte:
  BUFSIZ CHAR_BIT CHAR_MAX CHAR_MIN CLOCKS_PER_SEC DBL_DECIMAL_DIG DBL_DIG DBL_EPSILON
  DBL_HAS_SUBNORM DBL_MANT_DIG DBL_MAX DBL_MAX_10_EXP DBL_MAX_EXP DBL_MIN DBL_MIN_10_EXP
  DBL_MIN_EXP DBL_TRUE_MIN DECIMAL_DIG E2BIG EACCES EADDRINUSE EADDRNOTAVAIL EAFNOSUPPORT EAGAIN
  EALREADY EBADF EBADMSG EBUSY ECANCELED ECHILD ECONNABORTED ECONNREFUSED ECONNRESET EDEADLK
  EDESTADDRREQ EDOM EEXIST EFAULT EFBIG EHOSTUNREACH EIDRM EILSEQ EINPROGRESS EINTR EINVAL EIO
  EISCONN EISDIR ELOOP EMFILE EMLINK EMSGSIZE ENAMETOOLONG ENETDOWN ENETRESET ENETUNREACH ENFILE
  ENOBUFS ENODATA ENODEV ENOENT ENOEXEC ENOLCK ENOLINK ENOMEM ENOMSG ENOPROTOOPT ENOSPC ENOSR
  ENOSTR ENOSYS ENOTCONN ENOTDIR ENOTEMPTY ENOTRECOVERABLE ENOTSOCK ENOTSUP ENOTTY ENXIO EOF
  EOPNOTSUPP EOVERFLOW EOWNERDEAD EPERM EPIPE EPROTO EPROTONOSUPPORT EPROTOTYPE ERANGE EROFS
  ESPIPE ESRCH ETIME ETIMEDOUT ETXTBSY EWOULDBLOCK EXDEV EXIT_FAILURE EXIT_SUCCESS FE_ALL_EXCEPT
  FE_DFL_ENV FE_DIVBYZERO FE_DOWNWARD FE_INEXACT FE_INVALID FE_OVERFLOW FE_TONEAREST FE_TOWARDZERO
  FE_UNDERFLOW FE_UPWARD FILE FILENAME_MAX FLT_DECIMAL_DIG FLT_DIG FLT_EPSILON FLT_EVAL_METHOD
  FLT_HAS_SUBNORM FLT_MANT_DIG FLT_MAX FLT_MAX_10_EXP FLT_MAX_EXP FLT_MIN FLT_MIN_10_EXP
  FLT_MIN_EXP FLT_RADIX FLT_ROUNDS FLT_TRUE_MIN FOPEN_MAX FP_FAST_FMA FP_FAST_FMAF FP_FAST_FMAL
  FP_ILOGB0 FP_ILOGBNAN FP_INFINITE FP_NAN FP_NORMAL FP_SUBNORMAL FP_ZERO HUGE_VAL HUGE_VALF
  HUGE_VALL INFINITY INT16_C INT16_MAX INT16_MIN INT32_C INT32_MAX INT32_MIN INT64_C INT64_MAX
  INT64_MIN INT8_C INT8_MAX INT8_MIN INTMAX_C INTMAX_MAX INTMAX_MIN INTPTR_MAX INTPTR_MIN
  INT_FAST16_MAX INT_FAST16_MIN INT_FAST32_MAX INT_FAST32_MIN INT_FAST64_MAX INT_FAST64_MIN
  INT_FAST8_MAX INT_FAST8_MIN INT_LEAST16_MAX INT_LEAST16_MIN INT_LEAST32_MAX INT_LEAST32_MIN
  INT_LEAST64_MAX INT_LEAST64_MIN INT_LEAST8_MAX INT_LEAST8_MIN INT_MAX INT_MIN LC_ALL LC_COLLATE
  LC_CTYPE LC_MONETARY LC_NUMERIC LC_TIME LDBL_DECIMAL_DIG LDBL_DIG LDBL_EPSILON LDBL_HAS_SUBNORM
  LDBL_MANT_DIG LDBL_MAX LDBL_MAX_10_EXP LDBL_MAX_EXP LDBL_MIN LDBL_MIN_10_EXP LDBL_MIN_EXP
  LDBL_TRUE_MIN LLONG_MAX LLONG_MIN LONG_MAX LONG_MIN L_tmpnam MATH_ERREXCEPT MATH_ERRNO
  MB_CUR_MAX MB_LEN_MAX NAN NULL PRIX16 PRIX32 PRIX64 PRIX8 PRIXFAST16 PRIXFAST32 PRIXFAST64
  PRIXFAST8 PRIXLEAST16 PRIXLEAST32 PRIXLEAST64 PRIXLEAST8 PRIXMAX PRIXPTR PRId16 PRId32 PRId64
  PRId8 PRIdFAST16 PRIdFAST32 PRIdFAST64 PRIdFAST8 PRIdLEAST16 PRIdLEAST32 PRIdLEAST64 PRIdLEAST8
  PRIdMAX PRIdPTR PRIi16 PRIi32 PRIi64 PRIi8 PRIiFAST16 PRIiFAST32 PRIiFAST64 PRIiFAST8
  PRIiLEAST16 PRIiLEAST32 PRIiLEAST64 PRIiLEAST8 PRIiMAX PRIiPTR PRIo16 PRIo32 PRIo64 PRIo8
  PRIoFAST16 PRIoFAST32 PRIoFAST64 PRIoFAST8 PRIoLEAST16 PRIoLEAST32 PRIoLEAST64 PRIoLEAST8
  PRIoMAX PRIoPTR PRIu16 PRIu32 PRIu64 PRIu8 PRIuFAST16 PRIuFAST32 PRIuFAST64 PRIuFAST8
  PRIuLEAST16 PRIuLEAST32 PRIuLEAST64 PRIuLEAST8 PRIuMAX PRIuPTR PRIx16 PRIx32 PRIx64 PRIx8
  PRIxFAST16 PRIxFAST32 PRIxFAST64 PRIxFAST8 PRIxLEAST16 PRIxLEAST32 PRIxLEAST64 PRIxLEAST8
  PRIxMAX PRIxPTR PTRDIFF_MAX PTRDIFF_MIN RAND_MAX SCHAR_MAX SCHAR_MIN SCNd16 SCNd32 SCNd64 SCNd8
  SCNdFAST16 SCNdFAST32 SCNdFAST64 SCNdFAST8 SCNdLEAST16 SCNdLEAST32 SCNdLEAST64 SCNdLEAST8
  SCNdMAX SCNdPTR SCNi16 SCNi32 SCNi64 SCNi8 SCNiFAST16 SCNiFAST32 SCNiFAST64 SCNiFAST8
  SCNiLEAST16 SCNiLEAST32 SCNiLEAST64 SCNiLEAST8 SCNiMAX SCNiPTR SCNo16 SCNo32 SCNo64 SCNo8
  SCNoFAST16 SCNoFAST32 SCNoFAST64 SCNoFAST8 SCNoLEAST16 SCNoLEAST32 SCNoLEAST64 SCNoLEAST8
  SCNoMAX SCNoPTR SCNu16 SCNu32 SCNu64 SCNu8 SCNuFAST16 SCNuFAST32 SCNuFAST64 SCNuFAST8
  SCNuLEAST16 SCNuLEAST32 SCNuLEAST64 SCNuLEAST8 SCNuMAX SCNuPTR SCNx16 SCNx32 SCNx64 SCNx8
  SCNxFAST16 SCNxFAST32 SCNxFAST64 SCNxFAST8 SCNxLEAST16 SCNxLEAST32 SCNxLEAST64 SCNxLEAST8
  SCNxMAX SCNxPTR SEEK_CUR SEEK_END SEEK_SET SHRT_MAX SHRT_MIN SIGABRT SIGFPE SIGILL SIGINT
  SIGSEGV SIGTERM SIG_ATOMIC_MAX SIG_ATOMIC_MIN SIG_DFL SIG_ERR SIG_IGN SIZE_MAX TIME_UTC TMP_MAX
  UCHAR_MAX UINT16_C UINT16_MAX UINT32_C UINT32_MAX UINT64_C UINT64_MAX UINT8_C UINT8_MAX
  UINTMAX_C UINTMAX_MAX UINTPTR_MAX UINT_FAST16_MAX UINT_FAST32_MAX UINT_FAST64_MAX UINT_FAST8_MAX
  UINT_LEAST16_MAX UINT_LEAST32_MAX UINT_LEAST64_MAX UINT_LEAST8_MAX UINT_MAX ULLONG_MAX ULONG_MAX
  USHRT_MAX WCHAR_MAX WCHAR_MIN WEOF WINT_MAX WINT_MIN _Exit _IOFBF _IOLBF _IONBF abort abs acos
  acosf acosh acoshf acoshl acosl aligned_alloc asctime asin asinf asinh asinhf asinhl asinl
  assert at_quick_exit atan atan2 atan2f atan2l atanf atanh atanhf atanhl atanl atexit atof atoi
  atol atoll bsearch btowc c16rtomb c32rtomb calloc cbrt cbrtf cbrtl ceil ceilf ceill clearerr
  clock clock_t copysign copysignf copysignl cos cosf cosh coshf coshl cosl ctime difftime div
  div_t double_t erf erfc erfcf erfcl erff erfl errno exit exp exp2 exp2f exp2l expf expl expm1
  expm1f expm1l fabs fabsf fabsl fclose fdim fdimf fdiml feclearexcept fegetenv fegetexceptflag
  fegetround feholdexcept fenv_t feof feraiseexcept ferror fesetenv fesetexceptflag fesetround
  fetestexcept feupdateenv fexcept_t fflush fgetc fgetpos fgets fgetwc fgetws float_t floor floorf
  floorl fma fmaf fmal fmax fmaxf fmaxl fmin fminf fminl fmod fmodf fmodl fopen fpclassify fpos_t
  fprintf fputc fputs fputwc fputws fread free freopen frexp frexpf frexpl fscanf fseek fsetpos
  ftell fwide fwprintf fwrite fwscanf getc getchar getenv getwc getwchar gmtime hypot hypotf
  hypotl ilogb ilogbf ilogbl imaxabs imaxdiv imaxdiv_t int16_t int32_t int64_t int8_t int_fast16_t
  int_fast32_t int_fast64_t int_fast8_t int_least16_t int_least32_t int_least64_t int_least8_t
  intmax_t intptr_t isalnum isalpha isblank iscntrl isdigit isfinite isgraph isgreater
  isgreaterequal isinf isless islessequal islessgreater islower isnan isnormal isprint ispunct
  isspace isunordered isupper iswalnum iswalpha iswblank iswcntrl iswctype iswdigit iswgraph
  iswlower iswprint iswpunct iswspace iswupper iswxdigit isxdigit jmp_buf labs lconv ldexp ldexpf
  ldexpl ldiv ldiv_t lgamma lgammaf lgammal llabs lldiv lldiv_t llrint llrintf llrintl llround
  llroundf llroundl localeconv localtime log log10 log10f log10l log1p log1pf log1pl log2 log2f
  log2l logb logbf logbl logf logl longjmp lrint lrintf lrintl lround lroundf lroundl malloc
  math_errhandling max_align_t mblen mbrlen mbrtoc16 mbrtoc32 mbrtowc mbsinit mbsrtowcs mbstate_t
  mbstowcs mbtowc memchr memcmp memcpy memmove memset mktime modf modff modfl nan nanf nanl
  nearbyint nearbyintf nearbyintl nextafter nextafterf nextafterl nexttoward nexttowardf
  nexttowardl nullptr_t offsetof perror pow powf powl printf ptrdiff_t putc putchar puts putwc
  putwchar qsort quick_exit raise rand realloc remainder remainderf remainderl remove remquo
  remquof remquol rename rewind rint rintf rintl round roundf roundl scalbln scalblnf scalblnl
  scalbn scalbnf scalbnl scanf setbuf setjmp setlocale setvbuf sig_atomic_t signal signbit sin
  sinf sinh sinhf sinhl sinl size_t snprintf sprintf sqrt sqrtf sqrtl srand sscanf stderr stdin
  stdout strcat strchr strcmp strcoll strcpy strcspn strerror strftime strlen strncat strncmp
  strncpy strpbrk strrchr strspn strstr strtod strtof strtoimax strtok strtol strtold strtoll
  strtoul strtoull strtoumax strxfrm swprintf swscanf system tan tanf tanh tanhf tanhl tanl tgamma
  tgammaf tgammal time time_t timespec timespec_get tm tmpfile tmpnam tolower toupper towctrans
  towlower towupper trunc truncf truncl uint16_t uint32_t uint64_t uint8_t uint_fast16_t
  uint_fast32_t uint_fast64_t uint_fast8_t uint_least16_t uint_least32_t uint_least64_t
  uint_least8_t uintmax_t uintptr_t ungetc ungetwc va_arg va_copy va_end va_list va_start vfprintf
  vfscanf vfwprintf vfwscanf vprintf vscanf vsnprintf vsprintf vsscanf vswprintf vswscanf vwprintf
  vwscanf wcrtomb wcscat wcschr wcscmp wcscoll wcscpy wcscspn wcsftime wcslen wcsncat wcsncmp
  wcsncpy wcspbrk wcsrchr wcsrtombs wcsspn wcsstr wcstod wcstof wcstoimax wcstok wcstol wcstold
  wcstoll wcstombs wcstoul wcstoull wcstoumax wcsxfrm wctob wctomb wctrans wctrans_t wctype
  wctype_t wint_t wmemchr wmemcmp wmemcpy wmemmove wmemset wprintf wscanf

  `byte`, declared in `std` only, is not in the C library list. Names a platform adds beyond ISO C (POSIX, glibc's `_GNU_SOURCE`, the predefined `linux` and `unix`) are outside it: such a namespace fails to compile loudly, and the emit's `namespace` is the way out. The list was extracted from libstdc++ 15's and libc++ 21's `using ::name` lines, the `.h` headers' global declarations in strict C11, and `gcc -dM` macros cut to ISO C (log-2026-11-15, CPP-CNAMES).

- **Templates** (DECISIONS 439). An `out` entry may be a root name instead of a path string: `emit go { out: [admin, wiki] }`. It stands for the template `project.canon`'s `out_templates` gives that root for this target (GRAMMAR.md §7.1), expanded for this package: `@<root>/` followed by the template, `{dir}` replaced by the package path with `.` → `/` (`items/vocab`, the directory §2.4's marker names) and `{dotted}` by the package path (`items.vocab`). The name is never resolved in scope. From then on the expansion is the entry: every rule of this document and of WIRE.md that judges an `out` entry judges it (`outChars`, `tsOut`, `outRoot`, `outPackage`, `outForm`, `outConsumer`, `E8004`, `E8007`, `E8008`, `E8022`, `E8025`, `E8152`, ownership, markers, and the default `package`, the last element of the expansion, DECISIONS 215), at the name. A name that is no root with a template for this target is `E8009` `outTemplate`. A string entry equal to the name of a root that has a template for this target is `E8009` `outQuoted`: write the name without quotes, or `"./<name>"` for the directory beside the file.
- **Copies** (DECISIONS 229). For `go`, `cpp`, `c`, `ts`, `json`, `bin` and `text`, `out` is a string or a root name, or a non-empty
  list of them; `view` takes one string or one root
  name. Each entry is a **copy** of the emit, written at that
  place as if it were the emit's only `out`. Every copy has the emit's mode and options; copies
  differ only in the import paths or includes of imported packages and, in Go, the import path of
  its own `rt` package (§2.8). An empty list is `E8009` `outEmpty`, and two entries sharing an
  owning root (§2.8) are `E8009` `outRoot`, reported at the later entry against the first one that
  root owns; each entry is checked as an `out` (a `ts` entry must end in `.ts`). Without `package`,
  every entry of a Go list must end in the same element once resolved, the default package name
  (`E8009` `outPackage` otherwise); the entries of a `json` list are all files or all directories
  (`E8009` `outForm` otherwise, WIRE.md §8.1); every entry of a `bin` list is a directory (`E8009` `binFile`, WIRE.md §8.6); a list given to `view` is `E8009` `kind` (DECISIONS
  269, 270).
- **Several emits of one code target** (612; amends DECISIONS 229). A package may declare several `go`, `cpp`, `c` or `ts` emits, so that a copy takes a mode or options of its own: `emit go { out: services, mode: baked }` beside `emit go { out: web, mode: data }`. Each is an emit with its own options, and each of its `out` entries is a copy (§2.3, §2.8). Across every emit of one code target of a package, judged in phase 2, emits in file path order, then source order, and copies in list order:
  - no two copies of two different emits share an owning root (§2.8): `E8002` `root`, at the later copy's `out` entry, naming the first copy under that root. An importing copy then finds at most one copy per root (§2.8). Two copies of one emit under one root are `E8009` `outRoot`'s alone;
  - two emits differ in an option other than `out`, each compared once defaulted: the mode (`baked` when absent), the values (the set `values` lists; every public value when it is absent), Go's `package` (written, or the last element of its `out`), C++'s `namespace` (written, or the default of the table above; none in `defines` mode), C's `prefix` (written, or its default) and `header`, the `open` names (as a set). Two that do not are `E8002` `options`, at the later emit's target word: write one emit whose `out` lists both places;
  - two `cpp` emits neither of which is in `defines` mode must have different namespaces (a namespace `E8009` refuses is not compared): `E8002` `namespace`, at the later emit's target word. A program linking both would hold two different definitions of one C++ class, which neither the compiler nor the linker reports. A `defines` emit declares no C++ name.
  - two `c` emits must have different prefixes (a prefix `E8009` `cPrefix` refuses, written or default, is not compared; DECISIONS 736): `E8002` `prefix`, at the later emit's target word. A program linking both would hold two definitions of one external symbol, which a C linker reports only when both are linked statically (§8a.1 CS-03).

  The rules are judged in this order, and an emit one of them refuses is compared with no other emit by the later ones. An emit `E8002` refuses is left out of stage E; its options are still checked (`E8003`, `E8009`). Every rule of this document that speaks of a package's emit of a target applies to each of its emits of that target, a finding two emits give alike being reported once; a rule that reads an imported package's emit reads the copy §2.8 resolves for the copy it judges. Coded table ids (§5.3) are the same in every mode, so copies of different modes agree on them.
- **Typing of the options.** The options of each target form a built-in schema, checked in
  phase 2 like `project.canon` (GRAMMAR.md §7): nothing in an `emit` is an expression, is
  evaluated, or is resolved in scope.
  - `package` and `namespace` are constant strings, and `out` a constant string or a root name or, except for
    `view`, a list of
    them (`E1132` for an interpolation, `E8009` for another kind of value; an
    element of an `out` list that is neither a string nor a root name is `E8009` `kind` with `OutPaths`, at the element,
    DECISIONS 270).
  - `prefix` is a constant string (`bash`, `env`, `c`); `header` (`c`) is a bare word, never looked up in scope, as `mode`: a
    value that is no bare word is `E8009` `kind` with `HeaderName`, a word other than `inline` or `stable` `E8009` `cHeader`.
  - `mode` is a bare word from the target's modes (`E8009` otherwise). It is never looked up in
    scope, so `mode: baked` is not an unknown name (`E2102`) and a `let baked` changes nothing.
  - `values` is a list of bare words, each the name of a public top-level `let` of the package;
    the names are matched against the package's declarations, not resolved as expressions.
- **When emit rules are checked.** Every code of this document's §12 except `E8001` is found in
  stage E (EVALUATION.md §1), which builds the IR of every emit and validates it without writing:
  `canon check` reports them exactly as `canon build` does (CLI.md §3.3). `E8001` needs the output
  file system and is reported in phase 8 (emit) only. WIRE.md's `E8152` is found by `check` too,
  from the placed emits after stage E (DECISIONS 355).
  BINARY.md's `E8155` is found by `check` too, from the placed emits after stage E (`binwire.Limits`), but for `fileSize`, which only the encoding of the file can tell: `canon build` reports it, `canon check` does not (WIRE.md §8.6).
- `open` (Go, C++ and TypeScript, each emit its own list; DECISIONS 339, 362, 619) is a non-empty list of bare words, each a public enum the package declares or the `let` of a public coded table of the package (§5.3), listed once; it needs `mode: types` (`E8009` `openMode`) and refuses an `ordered` enum (`E8009` `openOrdered`), a table whose ids carry no code (`E8009` `openTable`: `types` mode already holds those ids as strings), any other name (`E8009` `open`), a name listed twice (`E8009` `openTwice`) and an empty list (`E8009` `openEmpty`). A public `let` whose type is in error and could still be a coded table (one not declared `table T` without `stable`, or a stable table whose element's `@stable` field is in error) gets no `open` or `openTable`, which would depend on the missing type (TYPES.md §1); a repeat is still `openTwice`. Open enums: §5.2; open ids: §5.3.
- `values` (default: every public value, in declaration order) selects the values emitted. An
  explicit `values: []` is refused (`E8009` `valuesEmpty`): omit `values` to mean every value
  (DECISIONS 319). Every emit but a `defines` one always contains **every public type, enum,
  constant and export fn** of the package, used or not (EMT-07). Imported types are referenced,
  never re-emitted.
  `values` never selects table ids: every emit but `types` and `defines` also declares the id type of every public table of the package, selected or not (§5.3), because an export fn, a field or another package's emit may name it (DECISIONS 413).
- TypeScript `embedded` produces exactly the `baked` output (a bundle has no separate file).

### 2.2 What each mode contains

| | `baked` | `embedded` | `data` | `types` |
|---|---|---|---|---|
| types, enums, constants | yes | yes | yes | yes |
| table ids ([§5.3](#53-table-ids)) | enum | enum | string | string |
| value accessors `Get<V>()` | static data | read whole, on first use, from the embedded binary data file (WIRE.md §8.6) | — | — |
| `Load<V>` / `<V>::Load`, `Open<V>` / `<V>::Open` (C: `Open` only, §8a.12) | — | — | non-`@reload` values, from the binary data file (§5.9) | — |
| snapshot and store ([§5.11](#511-reloadable-values-snapshot-and-store)) (C: a snapshot, no store) | `E8202` | `E8202` | `@reload` values | `E8202` |
| public decoders ([§5.13](#513-types-mode-decoders)) | — | — | — | yes (C: none, §8a.1) |
| make hooks ([§5.14](#514-make-hooks)), Go and C++ | yes | yes | yes | yes |
| precomputed getters | yes | yes | yes (the record's stored results, BINARY.md §4.5) | `E8014` |
| package-level precomputed and lookup fns | yes | yes | `E8013` | `E8014` |
| methods that are lookups (SPEC §9.4) | yes | yes | enum and `Bool` parameters only (`E8013`) | `E8014` |
| translated functions (C: `E8019` `CTranslatedFn`, §8a.9) | yes | yes | yes, without key reads (`E8013`) | yes, without key reads (`E8014`) |
| `LoadInputs` ([§5.12](#512-runtime-inputs)) (C: `E8019` `CInputField`, §8a.9) | yes | yes | yes | — |
| C++ needs nlohmann/json | no | no | no | yes |

In `data` and `embedded` mode, an emitted value must be a table, a keyed list or a record
(`E8015`); wrap anything else in a record.
A `@text` fn's value moves to `data` mode by becoming a `let` the fn returns: a `@text` fn cannot be called (`E8021`), and the text file is unchanged.

`types` mode writes no `let` value, so a number code needs at compile time is a `const`, and a
table entry that also carries it reads the const (a const reads no `let`, SPEC §4.1; DECISIONS
349).

**`defines` mode** (C++ only; DECISIONS 569) writes the package's `<last>.defines.gen.h` (§7.9),
the same bytes every other mode writes, and nothing else: no type, value, table id, decoder, make
hook, function, runtime header or conformance file, whatever the package holds. Its emit is judged
by §7.9's define rules, the `out` rules and `@cpp(name:)`'s validity (`E8011` `override`, §3.5)
only; for every other rule of this document and of CONFORMANCE.md (plan names, generator refusals,
`E8202`, translation and conformance vectors), the package has no cpp emit. No package can read
it: a cpp emit that uses one of its types is `E8004` `definesOnly` (§2.8). Use it for a package
whose only C++ consumer is legacy code including its defines.

Two modes are not built in v0.1 (DECISIONS 320, 335): Go `embedded` and C++ `embedded`. C builds `baked`, `data` and `types`;
C `embedded` is not built either (DECISIONS 721, 769; §8a.1). An emit
in one is `E8019` `unbuilt` at stage E, naming `baked` as the mode to use instead. Every other construct a generator cannot write is
`E8019` with its kind and its way out (ERRORS.md §1.4, DECISIONS 305).

Every mode holds values of another package's records, variants, dependent types and tables, as
values and inside fields, whatever that package's mode, `defines` excepted (§2.8): the holding
package builds them itself, through the owner's make hooks ([§2.8](#28-cross-package-references),
DECISIONS 323). A package's public decoders are `types`-mode API only; no other package calls
them.

### 2.3 Files

The compiler writes, per emit:

| Target | Files (`<last>` = last segment of the Canon package; `<gopkg>` = Go package name) |
|---|---|
| Go | `<out>/<gopkg>.gen.go`; `<out>/<gopkg>_conformance_test.go` if the package has a translated function; `<out>/rt/rt.go`; `<out>/rt/bin.go` in `data` mode (§6.3); in `embedded` mode, the binary data file of each emitted value (`<out>/<value>.cbin`, WIRE.md §8.6) |
| C++ | In `defines` mode, only `<out>/<last>.defines.gen.h`; otherwise `<out>/<last>.gen.h`, `<out>/<last>.gen.cpp`; `<out>/<last>_conformance.gen.cpp` if the package has a translated function; `<out>/<last>.defines.gen.h` if an enum has `@cpp(defines:)`; `<out>/canon_runtime.h`; `<out>/canon_runtime_json.h` in `types` mode; `<out>/canon_runtime_bin.h` in `data` mode (§7.5a) |
| C | `<out>/<last>.gen.h`, `<out>/<last>.gen.c`; `<out>/canon_c.h`; `<out>/canon_c_bin.h` and `<out>/canon_c_bin.c` in `data` mode (§8a.12); `<out>/<last>.defines.gen.h` if a declaration has `@cpp(defines:)`, C++'s bytes (§8a.1 CS-01, DECISIONS 733). A C and a C++ emit writing into one directory collide on `<last>.gen.h` (`E8152`) |
| TS | `<out>` (for example `generated.ts`); `<dir of out>/<last>.conformance.test.ts` if the package has a translated function |
| `bash` | `<out>`, one file per copy (SHELL.md) |
| `env` | `<out>`, one file per copy (SHELL.md) |

- Two outputs with the same path, or with paths that differ only in letter case, are WIRE.md's
  `E8152` (WIRE.md §8.1), whatever their targets. The runtime files are the exception: identical
  content may be written by several emits. Two Go emits writing into the same directory, which is
  one Go package, are `E8008` even when their file names differ; `E8008` compares different emits
  only, and copies of one emit sharing a directory are `E8009` `outRoot` alone (DECISIONS 270).
- **Embedded data.** In `embedded` mode each emitted value's data is its binary data file (WIRE.md §8.6: the bytes `emit bin` would write for it), whether or not the package has an `emit bin`. Go writes it to `<out>/<value>.cbin` and embeds it with `//go:embed`; C++ writes no file and places the same bytes in `.gen.cpp` as a `static const unsigned char k<Value>Data[]` with its length; both read it whole, on first use, with the `data` reader's checks (§5.9). TypeScript `embedded` is `baked` (the values are object literals). A failure to read it is a build defect (`E8301`). The embedded copy is regenerated by every build, like any output, so it cannot go stale. Go and C++ `embedded` are not built yet (§2.2, `E8019` `unbuilt`).
- `.gen.cpp` and `.gen.c` are always written, even when they hold nothing but their header and includes.
- The runtime files are identical in every output directory for a given runtime version.
- **Copies.** Each copy of an emit (§2.1) writes this whole set at its own `out` and is an output
  like any other: its files are compared for `E8152` and `E8008`, carry their generated markers
  (§2.4, WIRE.md §8.4), and are written with the lock, or not at all (LOCK.md §5).

### 2.4 Header lines

The first line of every generated file is its **marker**:

| Files | Marker |
|---|---|
| `.go` | `// Code generated by canon from <dir>/. DO NOT EDIT.` |
| `.h`, `.c`, `.cpp`, `.ts` | `// GENERATED by canon from <dir>/. DO NOT EDIT.` |
| runtime files | `// Code generated by canon: Go runtime rt v1. DO NOT EDIT.`, `// Code generated by canon: Go runtime rt v1 (binary). DO NOT EDIT.`, `// GENERATED by canon: C++ runtime rt_v1. DO NOT EDIT.`, `// GENERATED by canon: C++ runtime rt_v1 (JSON). DO NOT EDIT.`, `// GENERATED by canon: C++ runtime rt_v1 (binary). DO NOT EDIT.`, `// GENERATED by canon: C runtime c_v1. DO NOT EDIT.` (`canon_c.h`), `// GENERATED by canon: C runtime c_v1 (binary). DO NOT EDIT.` (`canon_c_bin.h`, `canon_c_bin.c`) |
| `.json` | the top-level `"$schema"` (WIRE.md) |
| `.cbin` | the opening marker of a binary data file: its format's magic and version, then the value's schema identifier (BINARY.md §9) |
| `bash` and `env` files | `# GENERATED by canon from <dir>/. DO NOT EDIT.` (SHELL.md SH-05) |
| `text` emit files | none: the package's `canon.outputs` names them ([§2.9](#29-text-files)) |

`<dir>` is the package directory relative to the project root (`pipeline`, `resource/vocab`),
`/`-separated (CG-07). The Go marker matches Go's `^// Code generated .* DO NOT EDIT\.$`.

`canon build` overwrites a file only if its first line matches
`^// (Code generated|GENERATED) by canon\b.* DO NOT EDIT\.$`, or, for `.json`, if its top-level `$schema` matches WIRE.md's pattern, or, for `.cbin`, if it opens with BINARY.md §9's marker, or, for a file of a `bash` or `env` emit, if its first line matches `^# GENERATED by canon\b.* DO NOT EDIT\.$`, or, for a file of a `text` emit, if the `canon.outputs` of
its package names it (§2.9). Otherwise the build fails with `E8001` and writes nothing; the finding is located at the
`out` entry of the emit copy that would write the file, the second of two emits of one target at its own `out`
(ADR-0028 §4).
A new file is created with mode `0666 &^ umask` and a new directory `0777 &^ umask`; an
overwritten file keeps its mode (DECISIONS 329).

**Absent roots** (DECISIONS 332). An output under an optional root that is not present on this
machine (SPEC §3.1) is skipped. "Under" is judged by location, as §2.8 judges ownership: an output whose
path lies at or below the directory of an absent optional root is skipped and counted under that
root, whichever root its `out` names (roots nest). `canon build` writes the others and reports one `W8024` per such
root, counting its skipped files; `canon build --check` reports `E8023` per such root instead,
since it cannot compare them. A skipped output is still generated and validated like any other:
`check` and stage E judge every emit without the disk (paths, names, generator limits), so a
machine without the repository still catches a broken emit, and the files and `canon.outputs`
(§2.9) a build writes are the same bytes on every machine. `canon build --adopt` of a path under
such a root is refused like any path that is not an output of the build. `canon` creates the
directories an output needs inside the project and below a present root. It never creates a
root's own directory outside the project, nor a directory above it: if such a root vanishes
during a build, the write fails and is rolled back.

**Consumer roots** (DECISIONS 343). An output under a root of `consumer_roots` (SPEC §3.1), judged
by location as above, is generated and validated by `check` like any other, but `canon build`
neither writes nor counts it, `build --check` never compares it (no `E8023`, no `W8024`), and
`canon.outputs` (§2.9) never lists it; a `text` emit copy under a consumer root is `E8009`
`outConsumer`. `canon build --only-root <root>` writes exactly the outputs under that consumer
root, with this section's ownership rules, and nothing else: no other root, no `canon.lock`, no
`canon.outputs`, no cache. A build that would change a `canon.lock` or a `canon.outputs` is
`E8028` and writes nothing.

**No output through a link** (DECISIONS 342). Before anything is written, no component of an
output path below its owning root's directory (the project directory for an output inside the
project), the file itself included, may be a symbolic link; the root's own directory and what is
above it may. A violation is `E8027` naming the output and the link, and nothing is written;
`build --check` reports it too, and removing a stale owned file follows the same rule.

**Declared spelling** (DECISIONS 377, extends 357). Every directory an output path passes through
that `canon` may create (above), and the file itself, are written as `out` and the file name
declare. Where the disk holds one under another spelling, equal but for letter case, that is the
same one (its directory lists that spelling and not the declared one, and the declared path
resolves), the build gives it the declared spelling, a directory by one rename before any output
below it is written, inside the all-or-nothing write; each output below a renamed directory, and
a renamed file, is reported `written` even when its bytes are unchanged (`stale` under
`--check`). A file is renamed only when the build may overwrite it (its marker, or §2.9's
`canon.outputs`), else `E8001`. A spelling the listing does not show is left as the disk has it;
where the two spellings are two files or directories nothing is renamed. `build --only-root
<root>` renames only below its root's directory (`E8028` otherwise). A directory holding a
package's sources is never renamed: WIRE.md's `E8152` refuses its other spelling first.

**No output as an input** (DECISIONS 341). A file that a `load` of the project reads (`load`,
`load.text`, `load.defines`, a `load.dir` or glob match) and that an emit of the same build writes
(any target, any copy, a skipped output included), whether or not the file exists yet: a `load.dir` pattern is matched against the paths the build's emits write (the way out: narrow the pattern, or move the emit's `out` outside the load's base), is `E8026` at the load, naming the path and the
emit, compared by real path where the disk has it and lexically otherwise. `canon check` reports
it as `canon build` does.

The one way to take over a hand-written file is the `--adopt` flag: `canon convert --adopt` for a
JSON source that becomes the emitted data file (IMPLEMENTATION-PLAN.md §8.3), and
`canon build --adopt <path>` for a file of a `text` emit (§2.9) or the header of an `access: both` struct
([§7.8.3](#783-access-both)); the output is then reported `adopted` (API.md B2).

**Stray generated files** (DECISIONS 356). In each directory an emit of the selected packages
writes into (each copy's `out`, a file-mode `out`'s directory, Go's `<out>/rt`; not recursive), a
regular, non-hidden file that carries a marker of this section (a `.json`'s top-level `"$schema"`, a `.cbin`'s opening marker and, on a file named as SHELL.md SH-02 names a `bash` or `env` output, SH-05's `#` marker included; a hidden `.env` is never scanned, SH-02) and that no emit of the build writes (any target, whatever `--target`) is `E8029` under
`build --check` and `W8030` in a plain build, when its marker names a selected package or no
package of the project; a runtime file is judged like any other marked file, whether or not the
build writes into its directory (DECISIONS 569).
`canon` never deletes it: a marker proves nothing (a text file is removed only on `canon.outputs`'
hash, §2.9). Text files carry no marker and stay §2.9's. A dead run's staging files are removed
by a later build only beside outputs it writes or removes under its locks (DECISIONS 351, 352):
stages beside the old outputs of an emit that moved stay until that directory is written again.

### 2.5 File headers and fixed comments

A generated file's header holds one or two comment lines, in every language. Line 1 is the
marker (§2.4). At most one more comment line follows it:

- Go main file (`<gopkg>.gen.go`): the marker, a blank line, then
  `// Package <gopkg> is generated by canon from package <canon.pkg>.`, the Go package doc, directly
  above `package`.
- Go runtime `rt/rt.go` (§6.3): the marker, a blank line, then
  `// Package rt is the runtime of the Go code canon generates.`, directly above `package`.
- Go conformance file: the marker, a blank line, T7, then a blank line before `package`, so T7 is
  not a package doc.
- C++ and TS conformance files: the marker, then T7 on the next line.
- Every other file (`.gen.h`, `.gen.cpp`, `.gen.c`, `.defines.gen.h`, the main `.ts` file, the C++ runtime
  headers, `canon_c.h`, `canon_c_bin.h`, `canon_c_bin.c`): the marker alone.
The Canon package doc (GRM-08: the `///` lines before `package`) is not copied into generated
files. Generated code follows the conventions of the code beside it: Go those of sovcommon, C++
those of Source's recent code, never its legacy style (no `m_` members, no `C` class prefix).

The explanatory comments in generated code are fixed templates, listed below; no other prose is
generated. Each template is written with exactly the line breaks shown (`/` separates lines):
substituted names never re-wrap it. Placeholders: `<pkg>` the Canon package, `<P>` its
UpperCamel last segment (`Pipeline`), `<gopkg>` the Go package name, `<last>` the output file
stem, `<dir>/<file>` the Canon source of a function, `<Type>.<fn>` its Canon name, `<goFn>` the Go
name of the pure function, `<Const>` the Go schema constant, `<file>` a data file name, `<files>`
the data files of a snapshot joined by `, `, `<key>` the key field's Canon name, `<Name>` the Go
name the comment documents, `<Held>` a row's record as Go writes it (`board.Status`), `pfx` a C emit's prefix and `<Id>` a C id type's name (§8a). They are
normative: a golden that holds other prose is wrong.

| Id | Target | Where | Text |
|---|---|---|---|
| T2 | C++ | schema constant | `/// Fingerprint of the schema of <file> (types, wire names, units), not of` / `/// its values. The loader refuses a file built from another schema.` |
| T2 | Go | schema constant | `// <Const> is the fingerprint of the schema of <file> (types, wire names,` / `// units), not of its values. The loader refuses a file built from another schema.` |
| T3 | C++ | pure translated function (in `detail`) | `// Translated from <dir>/<file> (<Type>.<fn>). The method and the` / `// conformance test both call it, so the test checks the code that runs.` |
| T3 | Go | pure translated function | `// <goFn> is translated from <dir>/<file> (<Type>.<fn>). The method` / `// and the conformance test both call it, so the test checks the code that runs.` |
| T4 | C++ | snapshot class | `/// Every @reload value of package <pkg>, loaded together and never modified.` / `/// A reload builds a new snapshot; readers keep the one they hold.` |
| T4 | Go | snapshot type | `// <P>Snapshot holds every @reload value of package <pkg>, loaded together and` / `// never modified. A reload builds a new snapshot; readers keep the one they hold.` |
| T5 | C++ | store class | `/// The current snapshot of package <pkg>.` / `///   auto snap = <P>Store::Current();   // hold it for one tick or request` / `///   <P>Store::Reload(dir, error);      // the old snapshot lives while someone holds it` / `/// Current() is nullptr until the first successful Reload.` |
| T5 | Go | store type | `// <P>Store holds the current snapshot of package <pkg>.` / `//` / `//	snap := <gopkg>.Store.Current()   // keep it for one tick or request` / `//	err := <gopkg>.Store.Reload(dir)  // the old snapshot lives while someone holds it` (a tab after `//` on the two code lines) |
| T6 | C++ | snapshot `Load` | `` /// Reads <files> from `dir`. Returns nullptr and sets `error` if a file is `` / `/// missing, is not JSON, was built from another schema, or holds a value outside` / `` /// its range or length refinement; `canon build` made every other check. `` |
| T6 | Go | `Load<P>Snapshot` | `// Load<P>Snapshot reads <files> from dir. It fails if a file is missing, is not` / `// JSON, was built from another schema, or holds a value outside its range or` / `` // length refinement; `canon build` made every other check. `` |
| T7 | C++, TS | conformance file, right after the marker | `// Conformance vectors of package <pkg>, computed by the Canon evaluator.` |
| T7 | Go | conformance file, after the marker and a blank line, followed by a blank line | `// Conformance vectors of package <pkg>, computed by the Canon evaluator.` |
| T8 | C++ | container `Find` | `/// Binary search by <key>. Never allocates; nullptr when absent.` |
| T8 | C | container `Find` | `/// Binary search by <key>. Never allocates; false when absent.` |
| T8 | Go | container methods | `// Len returns the number of entries.`; `// At returns entry i, in source order.`; `// All yields every entry in source order.`; `// Find returns the entry whose <key> is key.` |
| T9 | C++ | store `Reload` | `` /// Loads a new snapshot from `dir` and swaps it in. On failure the current `` / `` /// snapshot stays, `error` is set and the result is false. `` |
| T9 | Go | store methods | `// Current returns the current snapshot, or nil before the first successful Reload.`; `// Reload loads a new snapshot from dir and swaps it in. On failure the current` / `// snapshot stays and the error is returned.`; on the store variable, `// Store is the store of package <pkg>.` |
| T10 | C++ | conformance entry point, in the header | `/// Defined in <last>_conformance.gen.cpp: runs every conformance vector of the` / `/// package and returns the number of failures (0 when the translation agrees).` |
| T11 | C++ | conformance file | on the captured code, `// first evaluation error of the current call, empty if none`; on a vector's code member, `` // expected error code; empty when `want` is expected `` |
| T11 | Go | conformance file | on `canonCatch`, `// canonCatch runs f and returns its result, or the code of the *rt.EvalError it` / `// panicked with. Any other panic is re-raised.`; on a vector's code field, `// expected error code; empty when want is expected` |
| T12 | Go | make hook, entry hook, row hook ([§5.14](#514-make-hooks)) | `// <Name> is for generated code.` |
| T13 | Go | row type ([§5.9](#59-values-containers-and-accessors)) | `// <Name> is a row holding a <Held>.` |
| T14 | Go | row methods | on `ID`, `// ID is the row's key.`; on `Retired`, `// Retired reports whether the row is retired.`; on `Record`, `// Record is the row's <Held>.`; a forwarding getter carries the doc of the getter it forwards (§2.6) |
| T15 | Go | `baked` id type, and a coded id type in every mode (`Get` is the container's, which a `types`-mode package has none of) | `// <Name> is the key of an entry of <value>: compare it, switch on it, look it up with Get.` / `// To store or send it, write its key (String, or MarshalText through encoding/json):` / `// its position is not an id, and changes when entry files move.` |
| T15 | C++ | `baked` id enum | `/// The key of an entry of <value>. Store or send ToWire(id): the underlying value is` / `/// a position, not an id, and changes when entry files move.` |
| T15 | C | `baked` id enum | `/// The key of an entry of <value>. Store or send pfx_<Id>_ToWire(id): the value is a position, not an id, and changes when entry files move.` |
| T15c | C++ | closed coded id enum (§5.3), every mode; an opened id's class has none, having no position | `/// The key of an entry of <value>. The underlying value is the entry's code, which stays` / `/// when entry files move; its position is detail::<Id>Ordinal(id).` |
| T15c | C | coded id enum (§8a.4 CS-09), every mode | `/// The key of an entry of <value>. The value is the entry's code, which stays when entry files move; its position is pfx_<Id>_ToPosition(id).` |
| T16 | Go | id `Position` | `// Position is the entry's place in <value> in this build, for array indexes in memory.` / `// It is not an id: it changes when entry files move.` |
| T17 | C++ | deleted `to_json`/`from_json`, in `types` and `baked` headers (a `data` header writes the pair without it) | `/// nlohmann/json would write the position: write ToWire(id), read <Id>FromWire(s).` |
| T17c | C++ | a coded id's deleted `to_json`/`from_json` | `/// nlohmann/json would write the code: write ToWire(id), read <Id>FromWire(s).` |
| T18 | Go | `MarshalText`, `UnmarshalText` (ids; enums without `@codes`, kind and branch enums) | on an id, `// MarshalText writes the key, never the position.` and `// UnmarshalText reads a key; an unknown one is an error.`; on an enum, `// MarshalText writes the wire value, never the position.` and `// UnmarshalText reads a wire value; an unknown one is an error.`; on a branch enum, `// MarshalText writes the branch name, never the position.` and `// UnmarshalText reads a branch name; an unknown one is an error.` |
| T19 | C++, C, Go, TS | bound constant (§5.15) | C++ and C `/// <Side> of <subject>, from its refinement <R>.`; Go `// <Name> is the <side> of <subject>, from its refinement <R>.`; TS `/** The <side> of <subject>, from its refinement <R>. */` — `<Side>`/`<side>` `Lower bound`, `Upper bound`, `Exclusive upper bound`; `<subject>` the field's Canon name, `each element of `/`each key of `/`each value of ` per step, the deepest step first (`each key of each element of f`), prefixed `the byte length of ` or `the element count of ` for a length; `<R>` the refinement's Canon text (§5.15), the sentence's `.` following an open end too (`from its refinement 1...`) |
| T20 | Go | `Position` of an enum, kind or branch enum | `// Position is the member's place in declaration order, for array indexes in memory;` / `// an ordered enum's members compare by it. It is not an id: it changes when members move.` |
| T21 | C++ | deleted `to_json`/`from_json` of an enum, kind or branch enum, in `types` and `baked` headers (a `data` header writes the pair without it) | `/// nlohmann/json would write the position: write ToWire(v), read <E>FromWire(s).`; on a branch enum `/// nlohmann/json would write the position: store the discriminant.` |
| T22 | TS | before each call or `new` that builds a module-level value, and wherever the formats that write those calls are used (a reader's default), harmlessly (§8.1) | `/*#__PURE__*/ `, immediately before the call or `new`, one space after: a bundler directive, not prose |

T17 and T21 have no C counterpart.

The runtime helper files (`rt/rt.go`, `rt/bin.go`, `canon_runtime.h`, `canon_runtime_json.h`,
`canon_runtime_bin.h`, `canon_c.h`, `canon_c_bin.h`, `canon_c_bin.c`, the TypeScript helper block) are fixed texts: §7.4 and §8.2 reproduce theirs, and §6.3, §7.5 and §7.5a fix the contract of
the embedded files, which are the text of record (DECISIONS 415), as §8a.8 fixes `canon_c.h`'s and §8a.12 `canon_c_bin.h`'s and `canon_c_bin.c`'s; their comments are part of those
texts.

### 2.6 Doc comments

Doc text is the normalized text of LEX-07 (`///` and one space stripped, lines joined with `\n`,
trailing blank lines trimmed). It is copied **verbatim** (CG-06), but for the escapes the table names:

| Target | Form |
|---|---|
| Go | `// ` + line; an empty line is `//`. The first line is prefixed with `<GoName>: ` unless it already starts with `<GoName>` followed by a space. The file is then passed through `go/format` (which turns indented doc lines into `//\t` code blocks). |
| C++ | `/// ` + line; an empty line is `///`. A doc with a line ending in `\` (spaces and tabs after it included) is written `/**`, ` * ` + line (` *` for an empty line), ` */`, with a `\` between any adjacent `/` and `*` (`*\/`, `/\*`). In both forms `??/` is written `?\?/` (DECISIONS 423). |
| C | as C++ (CN-07): `/// ` + line, or the `/** */` form when a line ends in `\`, `??/` written `?\?/`. |
| TS | one line: `/** text */`; several: `/**`, ` * ` + line (` *` for an empty line), ` */`. `*/` inside the text is written `*\/`. |

In a C++ or C string or character literal, a `?` that follows a `?` is written `\?`, so no trigraph is formed (DECISIONS 423; C: CN-07).

The doc of a field goes on its getter (and on its key getter only when there is no resolved
getter); a record's or enum's doc on the type; a member's on the constant or enumerator; a
value's on its accessor, container class and snapshot getter; an export fn's on its method or
function; a variant case's on its case type, or, for a case without fields (which has no type),
on its kind-enum member (§5.5). Undocumented items get no comment (the build warns with `W1002`).

### 2.7 Order and determinism

- **Declaration order** means: files of the package in byte order of their path, then source
  order. Everything is emitted in declaration order, except C++ classes, which are topologically
  sorted so that a class comes before the first class holding it by value (depth-first, stable
  with respect to declaration order). A stored result held by value orders classes like a field;
  it never closes a cycle (a result type reaching its receiver is E8019, DECISIONS 284).
- Within a file, the order of sections is fixed: constants, enums (declaration order, then kind
  enums of variants, branch enums of dependent types, id enums of tables), records and variants,
  rows of other packages' records ([§5.9](#59-values-containers-and-accessors)), make hooks
  ([§5.14](#514-make-hooks)), containers, value accessors, export fns, snapshot and store,
  inputs, decoders (those of classes in declaration order, then those of dependent types a
  decoded class holds, then the readers of other packages' classes, [§2.8](#28-cross-package-references),
  in the order the IR's foreign uses list them, then in the order first needed).
- **C++ declares before use**, so a header refines that order: (1) constants, then the schema
  constants (T2); (2) enums, as above, each closed `@codes` enum followed by its `namespace detail {
  … <E>Ordinal }` block (§5.2: first the strategy tables §5.2's "From a code to a position"
  chooses, `k<E>CodeSlots` for direct, `k<E>Codes` and `k<E>CodeOrdinals` for search, none for offset, then
  `<E>OrdinalOfCode` and `<E>Ordinal`), and each closed coded id's enum and block (§5.3) after the dependent types'
  branch enums; (3) a forward declaration `class <T>;` of every class of
  the header, in declaration order; (4) `namespace detail {`: `struct <P>Access;`, `struct
  <P>Make;`, the decoder declarations (one per class of the package decoded from JSON,
  declaration order), the key-read helpers' declarations (§5.10, first met order), then the pure translated functions (T3): the translated methods' in
  declaration order, then those of the package-level fns split from their public function
  (a structured parameter, or a sized-integer or `Duration` result, [§5.10](#510-exported-functions);
  each split pure a translated body calls is first declared at the head of these), each defined here, but one whose result is a record or an
  optional record, which is only declared (`inline R f(…);`), `}  // namespace detail`; (5) the
  classes: records, variants and rows of other packages' records (topologically sorted, above; a
  translated method whose signature names a record, a variant or a ref is only declared in its
  class, `R f(…) const;`), then `namespace detail {` with the definition of `<P>Make`
  ([§5.14](#514-make-hooks)) `}  // namespace detail`, containers, value accessors, the free
  `Load<V>` of values of other packages' records ([§5.9](#59-values-containers-and-accessors)),
  the inline definitions of the hooks that fill resolved refs (declared in `<P>Make`, defined
  here since they read the value accessors), then, in `namespace detail {` … `}  // namespace
  detail`, the definitions of the pure functions (4) declares, in its order, then the definitions
  of the translated methods declared in their class (`inline R C::f(…) const { … }`, declaration
  order), package-level export fns (one split as in (4) as its public function, its
  pure one being (4)'s), snapshot and store, inputs; (6) `namespace conformance {` with the entry point declaration
  (T10), when the package has translated functions or a lookup with vectors (CONFORMANCE.md §6). The `.gen.cpp` holds, inside `namespace
  detail`, the decoder definitions, an unnamed namespace of the `kBulk<N>` arrays `Build` reads
  (numbered in emission order, DECISIONS 392), then the `<P>Access` definition; (a decoder cut into parts, §2.11, is
  defined after the `<P>Access` definition that declares them) then, in the package namespace,
  the enum helper definitions (§5.2; enums in the order of (2), each enum's tables, an opened enum's one
  sorted wire table included, in an unnamed namespace of `detail` before its helpers), each table's
  id-enum tables, `ToWire` and `<Rec>IdFromWire` (§5.3), then the out-of-line member definitions in class order (DECISIONS 383). The readers of other packages' classes (§2.8) are in the `.gen.cpp`
  only, in an unnamed namespace inside `namespace detail` (internal linkage): declared before the
  decoder definitions, which call them, and defined between the decoder definitions and the
  `<P>Access` definition. The key-read helpers (§5.10) are defined last, in `namespace detail`, after the
  out-of-line definitions of the stored package functions.
- **C++ includes**, in three groups separated by one blank line, each sorted bytewise:
  - a `.gen.cpp` or `_conformance.gen.cpp` first includes its own header `"<last>.gen.h"`, alone
    in its group;
  - the standard headers of every standard-library name the file's own text uses (its code and literals; comment text never counts, DECISIONS 423), whether or not
    an included header already provides it, from this table: `std::chrono` `<chrono>`, `size_t`
    `<cstddef>`, `int64_t` and the other fixed-width integers `<cstdint>`, `std::fprintf`
    `<cstdio>`, `std::shared_ptr`/`std::make_shared` `<memory>`, `std::optional` `<optional>`,
    `std::string`/`std::to_string` `<string>`, `std::string_view` `<string_view>`, `std::move`/`std::pair`/`std::index_sequence`/`std::make_index_sequence`
    `<utility>`, `std::begin`/`std::end` `<iterator>`, `std::copy` `<algorithm>`, `std::vector` `<vector>`, `std::array` `<array>`, `errno`/`ERANGE` `<cerrno>`,
    `DBL_MIN` `<cfloat>`, `std::fabs`/`std::isfinite` `<cmath>`, `std::getenv`/`std::strtoll`
    `<cstdlib>`, `std::locale` `<locale>`, `std::istringstream`
    `<sstream>`;
  - then, in a `.gen.h`, `<nlohmann/json_fwd.hpp>` (in its own group) when the header declares a
    decoder, and `"canon_runtime.h"` followed by the headers of imported packages (§2.8) in byte
    order; in a `.gen.cpp`, `"canon_runtime_json.h"` when the mode decodes JSON, then the header
    of each imported package whose names the file writes and its own `.gen.h` does not include, in
    byte order (in a baked file, among the runtime group's imports; DECISIONS 457).
- **C** (§8a). A header declares, in order: constants, enums (as above), ids, view types, each value's block with its row
  types, functions. It includes `"canon_c.h"`, then the headers of imported packages (§2.8) in byte order, by relative
  path.
- The generator never iterates a Go map or any unordered collection when producing output
  (NFR-05). CI builds every example twice, with `GOMAXPROCS=1` and `GOMAXPROCS=8`, and diffs the
  outputs.
- Go output is passed through `go/format.Source`; a formatting failure is an internal compiler
  error (exit 3).

### 2.8 Cross-package references

A generated type may use a type of an imported package (EMT-06). The imported package must have
an emit for the same target, else `E8004`. For C++ that emit must write code: a cpp emit in
`defines` mode writes no type, so a cpp emit that uses a type of its package, directly or through
other packages' types, is `E8004` `definesOnly`, which stands alone for that import (no `noCopy`,
`consumerCopy`, `E8014`, `E8022`, `E8025` or `E8019` on it); a `@text` result reaching it has no decoder
(DECISIONS 340, 569). A `defines` emit itself names no other package. An imported type is
referenced, never re-emitted.
Every package an emit's types reach (fields, cases, export fns, dependent branches, followed
through other packages) is an import of that emit, not only its direct imports, since its readers
and literals may build a value of any of them (DECISIONS 279 for `ts`, 323 for `go` and `cpp`):
such a package needs an emit for the same target (`E8004`), enters `ir.Package.Imports` with its
emits for that target (IMPLEMENTATION-PLAN.md §4.5), and has its import reserved by the stage-E
name plan. A Go or TypeScript file imports, and a C++ header includes, only those it names (Go
and `noUnusedLocals` refuse an unused import). A ref through a `let` path reaches no package by its
target: its key names nothing of the let's package (§5.8). A go emit alone reaches, for one into a table field, the
package declaring that field's record (read through an alias, an applied record or a type function's expansion,
TYPES.md §10.2, §11.4), whose `<id type>` the key has.

- **Owning root and copies** (DECISIONS 229). An output's owning root is the declared root
  (GRAMMAR.md §7.1 `roots`) whose directory is the output's directory (a file's directory, for a
  `ts`, `json`, `bash`, `env` or `view` file) or its closest ancestor, judged lexically on project-relative paths as
  `GoImport` and `E8007` are, so a root reached through `..` never owns an output inside the project
  (of two roots with the same directory, the one declared first in `roots`); an output under no
  declared root is owned by the project itself, written `project <name>` in findings
  (`project acme { … }` gives `project acme`; DECISIONS 269, 270). Two entries of one emit's `out` may not share an
  owning root (`E8009`). A copy of package P owned by R (a root, or the project) uses, for each
  imported package Q, Q's copy owned by R, or Q's only copy when Q has one and that copy is under
  no consumer root other than R (each consumer root builds alone, DECISIONS 343); otherwise
  `E8004` (`noCopy`, `consumerCopy`; DECISIONS 347). The rules below then apply between the two
  copies.
  A package with several emits of one code target (§2.1) offers all their copies: a copy of the importing package uses, among them, the copy under its own owning root, or the imported package's only copy (`E8004` `noCopy` or `consumerCopy` otherwise); §2.1's `E8002` `root` makes the choice unique. Every rule below that reads an imported package's emit, its mode included, reads that copy. Two copies of one emit that use copies of one imported package differing in any option §2.1's `E8002` `options` compares (mode, values, Go `package`, C++ `namespace`, `open`) are `E8004` `copyOptions`, once per emit (its first such import, in import order), at its target word: a copy's code follows its imports' options, so the copies would differ in more than their import paths (§2.1); a copy that uses no copy of that package, or is placed nowhere, is not compared; an emit it refuses is judged by no other rule that reads its first copy, as one `E8002` refuses; one emit of the importing package per root is the way out (DECISIONS 680). A C copy is also judged on the copies of each package R its output reaches, through its own types and through each import's copy, transitively: when they are not one copy, it is `E8004` `copyMix` (DECISIONS 756 (2), 758), once per such R and copy, at the copy's `out` entry, naming this copy's root and the roots of the first two copies of R reached (its own first, then import by import in import order); it is judged beside `copyOptions`, each a cause of its own; one copy of R reachable from this root, or one C emit of R, is the way out.

`project.canon`'s `go_module` key (GRAMMAR.md §7.1) maps a root name to the Go import path of
the root's directory. From `examples/project.canon`:

```
roots {
  services: "../.."
  sovcommon: "../../sovcommon"
  pipeline_go: "pipeline/out/go"
  features: "features"
}
go_module {
  services: "gitlab.com/sovereign15"
  sovcommon: "gitlab.com/sovereign15/sovcommon"
  pipeline_go: "example.com/potions"
  features: "example.com/features"
}
```

- **Go.** A Go output directory `D` (resolved to a directory, however the `out` path was written)
  belongs to the mapped root whose directory is `D` or its closest ancestor; its import path is
  that root's module path joined with `D`'s path relative to the root directory:
  `@services/resourcestudio/internal/config` → `gitlab.com/sovereign15/resourcestudio/internal/config`;
  `@sovcommon/teamboard` → `gitlab.com/sovereign15/sovcommon/teamboard` (the `sovcommon` root is a
  closer ancestor than `services`); the pipeline's `out/go/` → `example.com/potions`;
  `features/embedded/out/go/` → `example.com/features/embedded/out/go`. A Go emit under no mapped
  root is `E8007`. The `rt` package of `D` is imported as `<import path of D>/rt`. A file that
  passes another package's `rt` types to that package's make hooks ([§5.14](#514-make-hooks)), or
  whose rows forward getters returning them ([§5.9](#59-values-containers-and-accessors)), also
  imports that package's `rt`, under the name `<gopkg>rt` (`potionsrt`), `<gopkg>` that
  package's Go package name; the name plan reserves it, as every name the file imports (§3.4, §3.5;
  DECISIONS 323). Imports are grouped as Go does: standard library, blank line, others; each
  group sorted.
- **C++.** A header of another package is included by its path relative to the including file's
  directory (`#include "../vocab/vocab.gen.h"`). Every output directory includes its own
  `canon_runtime.h` as `#include "canon_runtime.h"`. A name of an imported package is written
  fully qualified from the global namespace (`::sov::vocab::Element`), so no class or namespace
  of the including package can hijack it (log-2026-09-25).
- **C.** As C++: a header of another package is included by its path relative to the including file's directory, and
  every output directory includes its own `canon_c.h` as `#include "canon_c.h"` (§8a.1 CS-01). Every name of another
  package carries that package's prefix (CN-01).
- **TS.** Imports are relative paths from the importing file to the imported file, with `.ts`
  replaced by `.js`, always starting with `./` or `../`. Each imported package is imported once,
  as a namespace: `import type * as game_core from "../core/core.js"`, or `import * as` when the
  file uses a value of it (a `CanonMap`, an enum's `<E>Members`, a table's `<Id>Members`); the alias is the package path's
  segments joined by `_`, escaped like other TS names when it is a reserved word (`new` → `new_`,
  §3.4). Every name of another package is written qualified through it
  (`game_core.LevelRange`, `sovcommon_roles.RoleMembers`), like Go and C++, so imported names never
  enter the file's own scope; the alias is reserved by the name plan (§3.5, DECISIONS 323).
- **Relative paths between roots** (DECISIONS 332). A C++ or C include and a TypeScript import of
  another package are computed from `Dir`s placed through `project.canon`'s roots (DECISIONS 108),
  so they are correct on a machine only where both outputs sit as `project.canon` places them.
  Each output is placed through the root its `out` names, or the project for an unrooted `out`.
  - **Above the project** (`E8025`). Once their common leading segments are removed, a relative
    path from directory A to directory B climbs out of what remains of A. When that remainder
    holds a `..` segment, A lies above the project directory further than B does, and the path
    would have to come back down through directories above the project, whose names depend on
    the checkout (DOCTRINE §5). Such a copy is `E8025` at its `out`, in stage E, on every machine:
    a copy under `@source` (`../../../Source/Generated/x`) cannot include a project copy
    (`out/cpp`). Emit the imported package a copy under the same root (the copy rule above).
  - **This machine** (`E8022`). For every `cpp`, `c` or `ts` emit copy a build writes, and every
    package it reaches (above) whose copy for that target lies under another root or the project,
    the build compares, lexically:
    - the second root's directory relative to the first on this machine (after
      `project.local.canon` and `--root`);
    - the same relative path through `project.canon`.

    When they differ, or no relative path exists (another volume), the build reports `E8022` at
    the copy's `out` and writes nothing; `--check` reports it too. `check` does not report it: it
    is a fact of this machine, not of the program.

  Go imports are module paths (`go_module`), and same-directory references (`canon_runtime.h`, `canon_c.h`, a
  file's own header, conformance files, `//go:embed`) never cross roots: neither rule concerns
  them.
- **Values of other packages** (DECISIONS 323). A value of a record, variant, dependent type or
  table of package P that package Q holds (a value of Q, inside a field of Q's types, or inside
  such a value of P) is built by Q's own generated code, whatever P's mode:
  - **Readers.** Where a Go or C++ emit of Q reads such a value (a `types` decoder of Q from JSON, or a `data` reader of Q from a binary data file), Q writes its own reader for each class of P it reads: Go `decode_<gopkg>_<T>` in `types` mode and `bin_<gopkg>_<T>` in `data` mode
    (unexported, `<gopkg>` P's Go package name); C++ `Read_<Seg1>_<Seg2>…_<T>`, named from P's whole Canon
    package path in UpperCamel segments (`game.core` gives `Read_Game_Core_LevelRange`), in an
    unnamed namespace inside Q's `detail` namespace, in the `.gen.cpp` only (§2.7): internal
    linkage, so two packages sharing a namespace never meet at link time; TypeScript `read_<alias>_<T>` (`read_game_core_LevelRange`), `<alias>` P's namespace-import alias, a private helper like the `dec…` ones, Q's own readers keeping `read<T>`
    (§8.1). The name plan reserves these names (§3.5). The reader reads P's wire with Q's rules
    and texts, exactly as Q's loaders and decoders read Q's own classes, then builds the value
    with P's make hook ([§5.14](#514-make-hooks)). In JSON, a record of P that is a table element (of a `table` field of P, or of a table of Q) accepts `$id` and `$retired` wherever it is read,
    exactly as Q's own decoders accept them for Q's table records: one rule for own and foreign
    records. A position-exact rule, for both alike, is owed after v0.1 (WIRE.md §5.7). A TypeScript `data` or `types` emit of Q reads it the same way and builds
    an object literal. A C `data` emit's `Open` checks such a value with Q's own validators, and `Read` fills P's view (§8a.5 CS-16, §8a.12); `ForeignResolvedRef` never applies to C, which has no resolved getter (CS-15).
  - **Literals.** A Go or C++ `baked` emit of Q writes such a value as a call of P's make hook
    (for the pipeline's `Potion`: `potions.Make_Potion(…)`, `::sov::gen::detail::PipelineMake::Potion(…)`); a TypeScript
    `baked` or `embedded` emit writes an object literal. A translated function body (§5.10) of Q
    that writes a record literal of P builds it the same way, through P's hook.
  - **Refs.** A ref inside such a value reaches P's hook as its key. When P's emit for the target
    is `baked` or `embedded`, the hook fills every resolved getter (§5.8) from P's own data, and a
    reader of Q first refuses any ref inside a class of P (a ref through a `let` path excepted, §5.8) whose key names no entry of its target table (P's, or a third package's whose ids it knows), in every
    position (a field, a lookup method's cell, a map key or value, a nested list, a pairs
    element), with the text `no entry <key>` at its pointer in a `types` decoder; a binary `data` reader refuses it as it reads the ref, with `E8154` `unknownValue` (BINARY.md §6.3), or `noEntry` for a key into another package's keyed list a Go or C++ reader resolves (§5.9). A ref keyed by a ref is read at its chain's leaf key
    (DECISIONS 456), and only the outer ref is checked, once, where the C++ reader checks it: as it is read for a map
    key, after the object for a field. The inner hops are P's data, checked when P loads. Go and C++ readers thus give
    the same first error (§5.13; `TestTwoFaultsRun`, where a map key, checked as it is read, comes before a field). When P's emit is `data` or `types`, the hook takes keys only: a
    record of P whose resolved getter P's data loader fills inside its own values (§5.8's first
    row) cannot be built by Q, and a Go or C++ emit of Q that reads or writes one is `E8019`
    `ForeignResolvedRef`, whose message names the way out: emit P in `baked` mode for that
    target, or keep the record inside P's value. TypeScript refs are keys in every mode;
    a TypeScript reader checks a key against the target's id set when the generator knows it (a
    `baked` or `embedded` owner's id union, through a private index this file builds from the owner's `<Id>Members` with `canonIndex` (§8.2)) and fails with `no entry <key>`,
    as Go and C++ readers do.
  - **Tables.** A table of P's record held by Q has rows of Q's own row type and Q's own id type
    ([§5.9](#59-values-containers-and-accessors)).

  Q never calls P's public decoders (§5.13), which are `types`-mode API only. `sovcommon.time`
  (only constants and types) can therefore be emitted in any mode.

### 2.9 Text files

`emit text { out: "<dir>" }` writes plain-text files computed at build time (DECISIONS 294). `out`
is a directory, or a list of copies (§2.1); the target has no mode and no other option.

```canon
const CONTRACT_VERSION = 3

@text("_version.sql")
export fn versionSql() -> String { return "SELECT {CONTRACT_VERSION} AS contract;\n" }

emit text { out: "@source/Tools/telemetry" }
```

- Each public package-level export fn with no parameter and `@text("<file>")` is written to
  `<out>/<file>`. Its result may be any type with a wire form (WIRE.md §5; DECISIONS 308):
  - a result whose base type is `String` is the value's UTF-8 bytes, verbatim. Nothing is added:
    no marker, no final newline, no line-ending change;
  - any other result is written as JSON, in the one form of WIRE.md §8.5 (no indentation option),
    so `load` of the file at the result type gives the value back.
- The value is encoded in `build` at no step cost; a `@text` fn is never translated. The file is
  a text output, owned through `canon.outputs` below, not a data file: no marker, no fingerprint, no
  generated loader. GEN-06 (no bare data file, WIRE.md §8.1) does not concern it.
- A result type holding `Range`, a function type, `Pair`, a variant kind, or the `Define` record
  or a define table is `E8151`. A part of the value with no wire form is `E8102`, and two map keys
  with the same text are `E3317`, found by stage E's walk of precomputed export fn results
  (DECISIONS 283), which covers `@text` results.
- **An optional result is a maybe-file** (DECISIONS 336). When the result type is optional
  (`String?` included) and the fn returns `none`, no file is written and `canon.outputs` does not
  list it; a value is written as the inner type's would be (`String?` verbatim, any other `T?` as
  JSON of `T`). The file an earlier build wrote is then removed, like any stale text file (below).
- `@text` on anything else (a `let`, a local or non-exported fn, a fn with a parameter), a file name that is not portable (empty, `.`, `..`, holding `/`, `\`, a control
  character or one of `<>:"|?*`, ending in a dot or a space, or a Windows device name such as
  `CON` or `nul.txt`, matched ignoring case), a file name whose extension is `.canon` (the scan would read the file as a source, API.md O2; DECISIONS 418), and two `@text` fns of one package whose file names
  are equal ignoring letter case, are `E8021`, found in phase 2. On a `record`, `enum` or `variant`,
  which take no prefix annotation, `@text` is GRAMMAR.md's `E1118` instead (DECISIONS 297).
  An `emit text` in a package with no `@text` fn is `E8009` `textEmpty`. A `@text` fn of a
  package with no `emit text` is written nowhere.
- A `@text` fn is a file, not API: the package's go, cpp, c, ts and json emits leave it out
  (DECISIONS 300), and no other declaration may call it or take it as a value (it is a leaf:
  `E8021` `called`), except a `test` block, which may call it to test the file's text. A fn whose
  `@text` is misplaced (`E8021` `position`) is not a `@text` fn for this rule: its uses report nothing
  more.
- **Ownership** (DECISIONS 326). A text file has no marker line, so a package with an `emit
  text` also writes `<pkg>/canon.outputs`, beside its `canon.lock`: its first line is
  `# GENERATED by canon from <dir>/. DO NOT EDIT.` (§2.4), then one line per text file the
  package's copies write, including those skipped under an absent root (§2.4): the SHA-256 of
  its bytes in lowercase hex, two spaces, and its display path (`@root/path`, or project-relative
  when `out` names no root), so `canon.outputs` does not depend on the machine that built it.
  Lines are sorted by display path in byte order, each ending in `\n`. Ownership is by that declared path, so it
  follows a root wherever `project.local.canon` or `--root` puts it. Nothing
  else is written into an output directory, so two packages may write different files into one
  directory. A text file is overwritten only if it is absent or its package's `canon.outputs`
  names it; otherwise the build fails with `E8001`, and `canon build --adopt <path>` takes it over
  (§2.4). `canon.outputs` is committed like `canon.lock`, and is itself overwritten only if its
  first line is that marker; it is not a file `--adopt` takes over. A build with layers writes it
  like any other (its hashes are those of the layered bytes, so, like its text files, it is not
  committed from a layer build). A file the package's previous `canon.outputs` lists and
  this build does not write (a `none` result, a renamed or removed `@text` fn, a removed `emit
  text`) is removed and drops out of the new `canon.outputs` (DECISIONS 336): ownership proves
  `canon` wrote it. Removal needs the previous list's first line to be the marker naming this
  package's own directory, and a path a text file could be: never an input of the run (a source,
  `project.canon`, `project.local.canon`, a `canon.lock` or `canon.outputs`, a loaded file), a base
  name that passes the `@text` file-name check, no output of any emit of the build (whatever
  `--target` and the selection), not listed by another package's marked `canon.outputs`, and no
  first-line marker of §2.4 (any target's) or, for a `.json`, a top-level `"$schema"` in its first bytes, a regular file, and current bytes that still
  hash to its line's value (a line without a hash, from 0.1.2, never removes). Any other path only
  drops out of the list. A case-only rename removes the old name only where it is another file than the one written (a
  case-sensitive file system); where it is the same file, under another spelling of its name or of a
  directory on its path (§2.4), the old line grants ownership of the new spelling and the file is
  given the declared spelling, even when its bytes are unchanged (DECISIONS 357, 377). A copy under an absent root stays listed (§2.4) and is kept; a file that is
  not listed is never touched. The removal is reported like the migration's below. A package
  with no `emit text` whose `canon.outputs` carries the marker has it removed, so a stale list
  never grants ownership later. An output whose path is a `canon.lock` or a
  `canon.outputs` is `E8152`.
- **Migration.** A `<out>/.canon-text` (the manifest of language version 0.1 before DECISIONS
  326) whose first line is the marker naming this package's directory counts as ownership of
  the names it lists for that package and that build only, and the build deletes it: it is a tool
  file, not an output. The deletion (and the removal of a stale `canon.outputs`) is reported as a
  `written` text output with empty content, `stale` under `--check`, and is part of the build's
  all-or-nothing write: a failed write leaves the file in place.
- `canon build --check` compares the text files and `canon.outputs` like every other output; two
  outputs with one path are `E8152` (WIRE.md §8.1).

### 2.10 Entry positions in outputs

Stage E walks every value it precomputes for a package with an emit other than `view` or a cpp
`defines` emit (no data emit, §2.2): the
emitted values, the stored results of `export fn`s (lookup cells, method instances, and the `$`
keys and `$fns` they feed), `@text` results and a TypeScript `data` emit's constant field defaults,
each record once, in stage E's order: fns, then values, then defaults, stored method results
breadth-first within each, none under a `@text` result (DECISIONS 308). A value
carrying an entry position's mark (EVALUATION.md §13.1) is `W8031`, at the marked value's site,
or at the output's declaration when the provenance names no site, with the output's declaration
as a related `source` note; once per site and package. `{output}` is the qualified name
(`pkg.name`) of the emitted `let`, the `export fn` or the `@text` fn, and `pkg.Owner.method` for a
stored method result. The view model, findings and
messages, conformance vectors and the lock are not outputs here. `W8031` stays a warning; only a
later decision may make it an error (DECISIONS 379).

### 2.11 Function size

A generator never writes a function whose body grows past a line budget because of the data's size. The budget is **1,000 lines of body** (the lines between the opening and the closing brace), the same in every target (DECISIONS 435). A TypeScript arrow function whose body is an expression, not a block, has no braces and so no body here: like a list constant's literal, it is one statement (`canonList(($r) => [$r(e1), …])`).

- **Cut.** A body of more than 1,000 lines is cut between whole statements into parts of at most 1,000 lines, which the function calls in order. A statement is never cut: one longer than 1,000 lines is a part of its own, and a function of a single statement (a list constant's literal) is as long as that statement.
- **C++.** `<P>Access::Build` is cut into `Build<N>` parts (§7.3); a class's `types`-mode `detail::Decode` into `Decode<N>` parts, and a class's `data`-mode reader `Read<T>` into `Read<T><N>` parts, static members of `<P>Access` that the whole calls in order, each holding whole fields (§7.6); a `data` emit writes no `Decode`, no `Decode<Alias>` and no branch table, and its readers' own names (the access struct's `heads_` and `heads_guard_`, the unnamed namespace's `KeyAt`, `HasKey`, `KeysDistinct` and `DefineAt`, the read state's `area`, `ba` and `deps`, and the readers' locals) are names of the plan (§3.5), judged as any other (§7.9); a `Read<T>` part takes the cursor, the class's `detail::<T>ReadState` (its bit area and its dependent tags) and the value. The header is the same with or without the cut.
- **C.** A `data` emit's three functions over a class, its check, its `Read` fill and its zeroing (one zeroing function per class, written where a value of the class may be absent), are cut into `pfx_d_judge_<class>_<N>`, `pfx_d_fill_<class>_<N>` and `pfx_d_zero_<class>_<N>` parts of the `.gen.c` that the whole calls in order, each holding whole members and taking what its own lines read (the cursor, the bit area, the words and places the class keeps for its notes).
- **Go.** `build<Last>` is cut into `build<Last>_<N>` parts that take the baked data (§5.9); a `types`-mode class's `decode<T>` into `decode<T>_<N>` parts that take the object and the value, each holding whole fields; a part holding an `@json(inline)` variant's field also takes the whole document (`raw`), which that case decoder reads; a `data`-mode class's binary reader `bin<T>` into `bin<T>_<N>` parts that take the reader, the value, the container (when the class resolves refs, §5.8), the name of the value whose file is read (`hold`, when the class checks a ref by its holder) and the record's bit area, each holding whole fields. A decoder that binds no object (a `types`-mode decoder whose only read fields are `@json(inline)` variants, §5.13) still checks that the document is an object before its first part, and its parts take the document and the value, not the object.
- **TypeScript.** Nothing is cut: a record's reader is a line or two per field, and a table of rows is one array literal.
- **Not cut.** The reader of another package's class (§2.8; Go `decode_<pkg>_<T>` in `types` mode, `bin_<pkg>_<T>` in `data` mode) holds each member in a local and builds the value through its owner's hook, so it is as long as the class's decoder; a class read across packages exceeds the budget from about 80 members in Go and about 170 in C++ (12.6 and 5.8 lines per member, measured). A make hook (a line per member), a variant's or a dependent type's tag switch (a case per case) and a TypeScript reader (about 2.0 lines per field, measured) also follow a type's width, not the data's: they reach the budget only for a wide type, a TypeScript reader at about 500 members and a make hook or a tag switch at about 1,000, beyond any measured one. Enum helpers (§5.2) and lookups over an enum read the enum's tables, a constant number of lines whatever the members. The function that calls the parts holds one call per part, so it reaches the budget only past about a million lines of parts; no measured data comes near. Translated bodies are not cut (they follow the source).
- **Same behaviour.** A cut function reads, fails and reports exactly as the whole did; the first failure is the same.
- **Names.** `Decode<N>`, `Read<T><N>` and `Build<N>` (C++), `build<Last>_<N>`, `decode<T>_<N>`, `bin<T>`, `bin<T>_<N>` and `bin_<pkg>_<T>` (Go), and C's `pfx_d_judge_…`, `pfx_d_fill_…` and `pfx_d_zero_…`, are generated names (§3.5).
- **Test.** Generator tests measure every function for a record of 300 members and for a table of 10,000 rows in every target and mode, and for an enum of 5,000 members; none exceeds 1,000 lines unless it is one statement.

---

## 3. Naming

### 3.1 Word split

A Canon identifier is split into **words**:

1. Split on `_`; drop empty pieces.
2. Inside each piece, a word boundary falls between two characters when: a lowercase letter is
   followed by an uppercase letter (`minRole` → `min|Role`); a letter is followed by a digit or a
   digit by a letter (`series1` → `series|1`); an uppercase letter is followed by an uppercase
   letter that is itself followed by a lowercase letter (`HTTPServer` → `HTTP|Server`).

Examples: `II_WEA_AXE_ANGEL` → `II WEA AXE ANGEL`; `gm_junior` → `gm junior`; `Stage_1` →
`Stage 1`; `none_` → `none`; `stage1Rate` → `stage 1 Rate`.

### 3.2 Casing functions

- **Cap(w)** (C++ and TS): the first character uppercased, the rest lowercased (ASCII only).
  Digit words are unchanged.
- **GoCap(w)**: `upper(w)` if `lower(w)` is in the initialism list, else `Cap(w)`. The list is
  closed and versioned with the language: `ID URL API HTTP JSON UI DB IP HP MP TS SQL` (`SQL`:
  DECISIONS 301).
- **UpperCamel(x)** = concatenation of Cap (or GoCap) of every word.
- **lowerCamel(x)** = the first word lowercased, then UpperCamel of the remaining words.

| Canon | C++/TS UpperCamel | Go UpperCamel | lowerCamel (Go) |
|---|---|---|---|
| `id` | `Id` | `ID` | `id` |
| `minRole` | `MinRole` | `MinRole` | `minRole` |
| `apiKey` | `ApiKey` | `APIKey` | `apiKey` |
| `series_1` | `Series1` | `Series1` | `series1` |
| `II_WEA_AXE_ANGEL` | `IiWeaAxeAngel` | `IIWeaAxeAngel` | `iiWeaAxeAngel` |
| `none_` | `None` | `None` | `none` |

### 3.3 Names of generated items

`T` is a Canon type name, `f` a field, `v` a value, `m` an enum member, `c` a variant case, `fn` an
export fn, `P` = UpperCamel(last segment of the package) in each target's casing.

| Item | Go | C++ | C | TS |
|---|---|---|---|---|
| record, enum, variant, dependent type | `T` (first letter uppercased) | `T` | enum `pfx_E`; a record, variant or dependent type has no C type of its name: its view `pfx_<T>View` (§8a.6) | `T` |
| enum member | `T` + UpperCamel(m) (`ToneSeries1`) | `m` verbatim (`Tone::series_1`) | `pfx_E_m`, `m` verbatim (`pfx_Tone_series_1`) | the wire string (`"series-1"`) |
| variant kind enum | `TKind` (`EventKindKind`) | `TKind` | `pfx_<X>Kind` | `TKind` (union of case wires) |
| variant case type | `T` + UpperCamel(c) (`EventKindSpawnMonster`) | same | its view `pfx_<X><Case>View`; its rows `pfx_<P>_<Case>Row` | same |
| dependent-type branch enum | `TBranch` (`ParamBranch`) | `TBranch` | `pfx_<D>Branch` | `TBranch` |
| table id type | `<Element>ID` (`StatusID`) | `<Element>Id` | `pfx_<Rec>Id` | `<Element>Id` |
| id member | `<Element>ID` + UpperCamel(key) (`StatusIDOpen`) | key verbatim (`StatusId::open`) | `pfx_<Rec>Id_<key>`, key verbatim | the key string |
| code of a coded id (§5.3) | `Code()`; `<Element>IDFromCode`; `<Element>IDCount`; `<Element>IDMembers`, `<Element>IDLiveMembers` | `<Element>IdFromCode`; `k<Element>IdMembers`, `k<Element>IdLiveMembers`; `ToPosition`; `detail::<Element>IdOrdinalOfCode` | `pfx_<Rec>Id_FromCode`, `pfx_<Rec>Id_ToPosition`; `pfx_d_<Rec>IdOrdinalOfCode` (§8a.4) | `<Element>IdCodes`; lowerCamel(`<Element>Id`) + `FromCode`; `<Element>IdMembers`, `<Element>IdLiveMembers` |
| field getter | UpperCamel(f) (`MinRole()`) | `Get` + UpperCamel(f) (`GetMinRole()`) | `pfx_<P>_Get<F>`, per position (CN-04, CN-05) | property `f` |
| ref key getter | UpperCamel(f) + `ID` (`GroupID()`); list: `+ IDs` | `Get` + UpperCamel(f) + `Key` (`GetGroupKey()`); list: `+ Keys` | `pfx_<P>_Get<F>`, which returns the key or id (§8a.5 CS-15) | (the property is the key) |
| define value getter | UpperCamel(f) + `Value` | `Get` + UpperCamel(f) + `Value` | `pfx_<P>_Get<F>Value` | — |
| table entry `.id`, `.retired` | `ID()`, `Retired()` | `GetId()`, `GetRetired()` | `pfx_<V>_GetId`, `pfx_<V>_Retired`; `pfx_<V>_Key` | `id`, `retired` |
| precomputed or finite-parameter method | UpperCamel(fn) (`IsStrong()`) | UpperCamel(fn) (`IsStrong()`) | `pfx_<P>_<Fn>`, UpperCamel(fn) | property `fn` |
| package-level export fn | UpperCamel(fn) | UpperCamel(fn) | `pfx_` + UpperCamel(fn) | lowerCamel(fn) |
| translated method, public | method UpperCamel(fn) | method UpperCamel(fn) | — (refused, §8a.7 CS-27) | `lowerCamel(T) + UpperCamel(fn)`, value first (`potionHealFor(p, hp)`) |
| translated method, pure | `lowerCamel(T) + UpperCamel(fn)` (`potionHealFor`) | `detail::T_fn` (`detail::Potion_healFor`) | — | `$` + the public name (`$potionHealFor`) |
| constant | UpperCamel(name) (`FarmMaxModels`) | name verbatim (`FARM_MAX_MODELS`) | `pfx_<NAME>`, name verbatim (a macro) | name verbatim |
| container of value `v` | UpperCamel(v) (`Potions`) | UpperCamel(v) | `pfx_<V>`, `V` UpperCamel(v) | — (a `CanonTable`) |
| value accessor (`baked`, `embedded`) | `Get` + UpperCamel(v) (`GetStatuses()`) | `Get` + UpperCamel(v) | `pfx_Get<V>` (`baked`) | `const v` |
| value loader (`data`) | `Open` + UpperCamel(v) (`OpenPotions`; v the Canon name) and `Load` + UpperCamel(v) (`LoadPotions`), or the `@go(name:)` override whole, in place of the whole name ([§3.5](#35-overrides-and-collisions)) | static `<Container>::Open` and `<Container>::Load`; for a record of another package, or an own record class two or more of the emit's non-`@reload` values share, the free `Open` + UpperCamel(v) and `Load` + UpperCamel(v) ([§5.9](#59-values-containers-and-accessors)) | `pfx_<V>_Open`, and `pfx_<V>_ScratchSize` where the value takes a scratch (§8a.12 CBR-01, CBR-08); no `Load` | `open` + UpperCamel(v), v the effective name (`openPotions`, [§8.3](#83-binary-data-reader), [§3.5](#35-overrides-and-collisions)) |
| row of another package's record ([§5.9](#59-values-containers-and-accessors)) | `<Element>Row` (`StatusRow`), the record in an unexported field `record`, its getters forwarded, plus `ID()`, `Retired()`, `Record()` | `<Element>Row` | its rows `pfx_<P>Row` per position (§8a.5 CS-16) | — (`CanonRow<T, K>`, [§8.2](#82-helper-block)) |
| make hook of a record, case, branch ([§5.14](#514-make-hooks)) | `Make_` + T (`Make_Status`); `Make_` + T + `_` + Case (`Make_EventKind_SpawnMonster`); case type: `MakeCase_` + T + `_` + Case (`MakeCase_EventKind_SpawnMonster`); `Make_` + T + `_` + Branch (`Make_Param_Monster`); row type: `Make_` + `<Element>Row` (`Make_StatusRow`); table entry: `MakeEntry_` + T (`MakeEntry_Status`) | members of `detail::PMake`: T; T + `_` + Case; `Case_` + T + `_` + Case; T + `_` + Branch; `<Element>Row`; `Entry_` + T | — (none) | — |
| reader of another package's class ([§2.8](#28-cross-package-references)) | `decode_` + gopkg + `_` + T (`decode_board_Status`) in `types` mode; `bin_` + gopkg + `_` + T (`bin_board_Status`) in `data` mode | `detail::Read_` + each segment of the owner's package path, UpperCamel, joined by `_` + `_` + T (`Read_Game_Core_LevelRange`), `.gen.cpp` only | — | `read_` + alias + `_` + T (`read_game_core_LevelRange`), private; Q's own classes: `read` + T |
| schema constant | UpperCamel(v) + `Schema` | `k` + UpperCamel(v) + `Schema` | — | v + `Schema` |
| allocation bound of a `data` value ([§5.9](#59-values-containers-and-accessors), BINARY.md §7) | UpperCamel(v) + `AllocPerByte` (`PotionsAllocPerByte`) | `detail::k` + UpperCamel(v) + `AllocPerByte`, declared in the header | — | v + `AllocPerByte`, v the effective name (`potionsAllocPerByte`) |
| snapshot, store | `PSnapshot`, `PStore`, `var Store` | `PSnapshot`, `PStore` | `pfx_Snapshot`, `pfx_SnapshotBytes`, `pfx_Snapshot_Open`, `pfx_Snapshot_ScratchSize`, `pfx_Snapshot_<V>` (`data` mode, §5.11); no store | — |
| conformance entry point | `Test` + T + UpperCamel(fn) + `Conformance` | `conformance::Run` + P + `Conformance` | — | `test("<T>.<fn> conformance")` |
| internal access struct | — | `detail::PAccess` | — | — |
| make-hook struct | — | `detail::PMake` | — | — |
| import of another package | its Go package name; `<gopkg>rt` for its `rt` (§2.8) | — (qualified `::ns::` names) | — (names carry its prefix, CN-01) | namespace alias: package path segments joined by `_` (`sovcommon_roles`), escaped (§3.4) |
| bound constant of a field (§5.15) | `T_` + the field getter's name, override included + suffix | `k` + the field getter's name after `Get`, override included + suffix, static member of `T` | `pfx_<T>_k<F>Min`, `…Max`, `…End` (§8a.4 CS-08) | `T_` + UpperCamel(property), override included + suffix |

Parameters and locals keep their Canon names in every target (escaped, [§3.4](#34-escaping)), but for a clashing local of an arm a `match` writes with no test (§5.10).

**C** (DECISIONS 722). C has one namespace per program, so every generated name begins with the emit's prefix and every name of the project's C emits is judged in one scope (§3.5). The names are the C++ plan's, flattened after `<prefix>_`, extended to per-value accessors and positions (§8a.5) and to the view (§8a.6).

- **CN-01 The prefix.** `prefix` (a string; default the package path with `.` → `_`: `game.core` → `game_core`) matches `^[A-Za-z][A-Za-z0-9]*(_[A-Za-z0-9]+)*$`, is neither `canon` nor begins with `canon_`, and does not begin with a shape C reserves for its library: `E` followed by a digit or an upper-case letter, or `is`, `to`, `str`, `mem` or `wcs` followed by a lower-case letter (C17 §7.31) (`E8009` `cPrefix`). CN-01 judges the prefix the emit uses, the default included: a default that breaks it (a package `strings`, `memo` or `canon`) is `E8009` `cPrefix` at the emit's target word, its value the derived prefix, and the way out is a `prefix` option (DECISIONS 734). Packages may share a prefix, as C++ namespaces are shared; their names then meet in CN-08's scope.
- **CN-02 Types and helpers.** Enum `pfx_E`, member `pfx_E_m` (the member verbatim, escaped as §3.4 escapes C++'s), count `pfx_kECount`, helpers `pfx_E_<Fn>` (`ToName`, `ToWire`, `FromWire`, `IsRetired`, `Member`, `LiveMember`, `FromCode`, `ToPosition`); kind enum `pfx_<X>Kind` (`X` a variant), branch enum `pfx_<D>Branch`; id `pfx_<Rec>Id`, member `pfx_<Rec>Id_<key>`; constant `pfx_<NAME>`; bound constants `pfx_<T>_k<F>Min`; view `pfx_<T>View`, its optional reader `pfx_<T>View_Get<F>`; case views `pfx_<X><Case>View`; reference layout `pfx_d_…` (§1.3's `detail`). Types declare no row type: rows are per position (CN-04).
- **CN-03 Values.** Container `pfx_<V>` (`V` = UpperCamel of the value, as C++'s container class); acquisition `pfx_Get<V>`; stamp object `pfx_d_<V>_L<h>`; arrays `pfx_d_<V>_<n>_L<h>` (`n` the array's place in its block's emission order, before any merging: CL-21); the pool `pfx_d_<package path with . → _>_pool` (no stamp, CL-15; unique per package, so packages may share a prefix, DECISIONS 747 (2)); in `data` mode a define table's `pfx_d_<package path with . → _>_<Table>Defines` (§5.8, DECISIONS 779); a scalar value's accessor `pfx_Get<V>`; a structured function result `pfx_<Fn>Result`. The view of a record named like a value (`let deck: Deck`) is `pfx_DeckView` and its container `pfx_Deck`: the `View` suffix is what keeps the two apart, since every value has its own container (CS-04) where C++ uses the record type itself.
- **CN-04 Positions.** An accessor's name is its position's path, then its word, and a position's row type is `pfx_<P>Row`: the root position is `<V>`; a nested record, variant, list, keyed list, `table` field or map field `f` at `P` is `<P>_<F>` (`F` = UpperCamel of `f`, or its `@c(name:)`), and so are its record elements; the elements of a list whose elements are themselves lists or maps are `<P>_<F>_Elem`; a case's fields `<P>_<Case>`; a finite-parameter method's cells `<P>_<Fn>Cell`. An occurrence of a recursive class `C` takes no position of its own: it reads rows of `C`'s segment, whose position is `<V>` when the value's rows are instances of `C`, else `<V>_<C>` (`C` UpperCamel; a variant's name for a variant) (CL-02, CS-17), so position paths are finite; `<V>_<C>` meeting a field position `<V>_<F>` of the same spelling is `E8005` `both`, with `@c(name:)` as the way out.
- **CN-05 Words.** Container and collection words: `Len`, `At`, `ReadAt`, `Get`, `GetId`, `Find`, `FindBy<F>`, `Key`, `Retired`, `Read`, `ReadRec`, `Begin`, `Next`, `KeyAt`, `ValueAt`, `ReadValueAt`, `At<Branch>`, `AtValue`, and in `data` mode `Open`, `ScratchSize` and `Read<Fn>Cell` (CS-20); record words: `Get<F>`, `Get<F>Value`, `Get<F>Branch`, `Get<F>As<Branch>`, `GetKind`, `As<Case>`, and `<Fn>` (UpperCamel) for a stored result or finite method. A field or function whose name meets a word at its position (a field `kind` on a variant position, a stored `len`) is `E8005` `both`, with `@c(name:)` as the way out. `FindBy<F>` and a container's `V` are built from the Canon names, as C++'s: `@c(name:)` on a field or value renames its getters, not its lookup or container (DECISIONS 744).
- **CN-09 Length.** No length finding: C99 compilers read at least 63 significant characters of an internal and 31 of an external name; GCC and Clang read all of them.
- **CN-11 Exported plan names** (IMPLEMENTATION-PLAN.md §4.5, §4's review rule): `ir` computes the C plan in stage E, as it computes C++'s (`cppplan*`), and exports a `CNamePlan` holding every name above for `gen/c` to write; the words of CN-05 and the plan's name parts are exported constants of `gen/c/runtime` (`cruntime.CLen`, `cruntime.CAt`, `cruntime.CReadAt`, …), which `ir` and `gen/c` both consume, so `gen/c` declares no name of its own (DECISIONS 678, 745).

### 3.4 Escaping

A generated name that is reserved in its position gets a `_` suffix (a TypeScript parameter or
local a `$` suffix, below). A name the TypeScript generator declares of its own at module level begins
with `$$` (`$$read0`, `$$bits0`, `$$union1`), so that it never meets a pure function's `$` + name (§3.3):

- **Go** lowercase positions (unexported fields, parameters, locals): Go keywords, predeclared
  identifiers (`any append bool byte cap clear close comparable complex complex64 complex128
  copy delete error false float32 float64 imag int int8 int16 int32 int64 iota len make max min
  new nil panic print println real recover rune string true uint uint8 uint16 uint32 uint64
  uintptr`), the package names the generated file imports, and `self`. The imports are the Go
  packages of imported Canon packages and, of `rt json fmt iter os filepath atomic sync time
  errors strconv strings slices math regexp embed utf8`, those the generated code uses (`utf8` in a `types`-mode decoder) (`math` only where a
  `-0.0` literal is written), so a Canon name equal to a standard package name is escaped only
  where that package is imported. A struct field `default` is `default_`; its getter is
  `Default()`. An escaped name that is itself an import (`q` and `q_` both imported) is `E8005`.
  An imported Canon package whose Go name is a Go predeclared identifier (`len`, `max`,
  `string`, …) is imported under the alias `<name>pkg` (`maxpkg`), which counts as an import for this rule,
  so no builtin is hidden and a field `max` stays `max_`.
- **C++** verbatim positions (enumerators, id members, constants, parameters): C++20 keywords,
  the alternative tokens (`and and_eq bitand bitor compl not not_eq or or_eq xor xor_eq`), and
  `detail`, `conformance`, `canon`, `std`, `nlohmann`. Private members are `f_` and never collide.
  A local of a translated function (a `let`, a `var`, a loop variable) keeps its Canon name unless
  its initializer reads that name, or the name is one that function's body writes unqualified, or
  a name of §3.3's plan a body can write (a type, a table's id enum, an enum or kind enum, an enumerator, a helper such as
  `ToName`, a function, a constant, a `<cstdint>` type): it is then a fresh `t<N>`, as the
  generator's own temporaries are (§5.10); it is also a fresh `t<N>` when its spelling equals an
  escaped parameter's. A parameter or read of a translated function or lookup whose C++ spelling
  is an identifier generated code writes bare (`int8_t` … `uint64_t`, `size_t`, `double`, `float`,
  `bool`, `ToName`, `ToWire`, `IsRetired`, `IsKnown`, `ToCode`) gets a `_` suffix, as does one named
  like any package function's C++ name or any translated method's pure name, called or not (the
  signature stays the body's to change); a constant named like a written identifier is escaped the
  same way. Two
  parameters, or a parameter and a read, whose spellings meet after these escapes (`size_t` and
  `size_t_`, `Helper` beside a fn `helper` and `Helper_`) are `E8005` `derived`, in every lookup
  and translated function, methods included, in every mode: rename one in Canon. A
  `@cpp(name:)` equal to such a written identifier is `E8011` `written`: refused, never escaped.
  A `String` local or `var` is initialised `= std::string(…)`, never `std::string x(…)`, which C++
  can parse as a function declaration.
  A name starting with `_` followed by an uppercase letter, or containing `__`, is `E8011` (a
  reserved name, not a collision). A C++ name equal to a macro of the C++17 headers generated code
  includes is `E8011` too, in every position, overrides included: those headers are always included
  (§7.1, §7.4, §7.5), so the name can never compile; rename it with `@cpp(name:)` (DECISIONS 388).
  The names are the macros of the C++17 synopses of `<atomic>`, `<cerrno>`, `<cfloat>`, `<clocale>`,
  `<cmath>`, `<cstddef>`, `<cstdint>`, `<cstdio>`, `<cstdlib>` and `<cstring>`, in byte order:

  ATOMIC_BOOL_LOCK_FREE ATOMIC_CHAR16_T_LOCK_FREE ATOMIC_CHAR32_T_LOCK_FREE
  ATOMIC_CHAR_LOCK_FREE ATOMIC_FLAG_INIT ATOMIC_INT_LOCK_FREE ATOMIC_LLONG_LOCK_FREE
  ATOMIC_LONG_LOCK_FREE ATOMIC_POINTER_LOCK_FREE ATOMIC_SHORT_LOCK_FREE ATOMIC_VAR_INIT
  ATOMIC_WCHAR_T_LOCK_FREE BUFSIZ DBL_DECIMAL_DIG DBL_DIG DBL_EPSILON DBL_HAS_SUBNORM
  DBL_MANT_DIG DBL_MAX DBL_MAX_10_EXP DBL_MAX_EXP DBL_MIN DBL_MIN_10_EXP DBL_MIN_EXP
  DBL_TRUE_MIN DECIMAL_DIG E2BIG EACCES EADDRINUSE EADDRNOTAVAIL EAFNOSUPPORT EAGAIN EALREADY
  EBADF EBADMSG EBUSY ECANCELED ECHILD ECONNABORTED ECONNREFUSED ECONNRESET EDEADLK EDESTADDRREQ
  EDOM EEXIST EFAULT EFBIG EHOSTUNREACH EIDRM EILSEQ EINPROGRESS EINTR EINVAL EIO EISCONN EISDIR
  ELOOP EMFILE EMLINK EMSGSIZE ENAMETOOLONG ENETDOWN ENETRESET ENETUNREACH ENFILE ENOBUFS
  ENODATA ENODEV ENOENT ENOEXEC ENOLCK ENOLINK ENOMEM ENOMSG ENOPROTOOPT ENOSPC ENOSR ENOSTR
  ENOSYS ENOTCONN ENOTDIR ENOTEMPTY ENOTRECOVERABLE ENOTSOCK ENOTSUP ENOTTY ENXIO EOF EOPNOTSUPP
  EOVERFLOW EOWNERDEAD EPERM EPIPE EPROTO EPROTONOSUPPORT EPROTOTYPE ERANGE EROFS ESPIPE ESRCH
  ETIME ETIMEDOUT ETXTBSY EWOULDBLOCK EXDEV EXIT_FAILURE EXIT_SUCCESS FILENAME_MAX
  FLT_DECIMAL_DIG FLT_DIG FLT_EPSILON FLT_EVAL_METHOD FLT_HAS_SUBNORM FLT_MANT_DIG FLT_MAX
  FLT_MAX_10_EXP FLT_MAX_EXP FLT_MIN FLT_MIN_10_EXP FLT_MIN_EXP FLT_RADIX FLT_ROUNDS
  FLT_TRUE_MIN FOPEN_MAX FP_FAST_FMA FP_FAST_FMAF FP_FAST_FMAL FP_ILOGB0 FP_ILOGBNAN FP_INFINITE
  FP_NAN FP_NORMAL FP_SUBNORMAL FP_ZERO HUGE_VAL HUGE_VALF HUGE_VALL INFINITY INT16_C INT16_MAX
  INT16_MIN INT32_C INT32_MAX INT32_MIN INT64_C INT64_MAX INT64_MIN INT8_C INT8_MAX INT8_MIN
  INTMAX_C INTMAX_MAX INTMAX_MIN INTPTR_MAX INTPTR_MIN INT_FAST16_MAX INT_FAST16_MIN
  INT_FAST32_MAX INT_FAST32_MIN INT_FAST64_MAX INT_FAST64_MIN INT_FAST8_MAX INT_FAST8_MIN
  INT_LEAST16_MAX INT_LEAST16_MIN INT_LEAST32_MAX INT_LEAST32_MIN INT_LEAST64_MAX
  INT_LEAST64_MIN INT_LEAST8_MAX INT_LEAST8_MIN LC_ALL LC_COLLATE LC_CTYPE LC_MONETARY
  LC_NUMERIC LC_TIME LDBL_DECIMAL_DIG LDBL_DIG LDBL_EPSILON LDBL_HAS_SUBNORM LDBL_MANT_DIG
  LDBL_MAX LDBL_MAX_10_EXP LDBL_MAX_EXP LDBL_MIN LDBL_MIN_10_EXP LDBL_MIN_EXP LDBL_TRUE_MIN
  L_tmpnam MATH_ERREXCEPT MATH_ERRNO MB_CUR_MAX NAN NULL PTRDIFF_MAX PTRDIFF_MIN RAND_MAX
  SEEK_CUR SEEK_END SEEK_SET SIG_ATOMIC_MAX SIG_ATOMIC_MIN SIZE_MAX TMP_MAX UINT16_C UINT16_MAX
  UINT32_C UINT32_MAX UINT64_C UINT64_MAX UINT8_C UINT8_MAX UINTMAX_C UINTMAX_MAX UINTPTR_MAX
  UINT_FAST16_MAX UINT_FAST32_MAX UINT_FAST64_MAX UINT_FAST8_MAX UINT_LEAST16_MAX
  UINT_LEAST32_MAX UINT_LEAST64_MAX UINT_LEAST8_MAX WCHAR_MAX WCHAR_MIN WINT_MAX WINT_MIN _IOFBF
  _IOLBF _IONBF errno math_errhandling offsetof stderr stdin stdout

- **TS** top-level bindings and parameters: the ES2020 reserved words (`await break case catch
  class const continue debugger default delete do else enum export extends false finally for
  function if import in instanceof new null return super switch this throw true try typeof var
  void while with yield`, and the strict-mode `implements interface let package private
  protected public static`), `undefined`, `NaN`, `Infinity`, `arguments`, `eval`; parameters and
  locals also escape a namespace import alias the file reserves (every package it reaches, §2.8), as Go's do an import.
  A top-level binding is escaped with `_` (`new_`); a parameter or local with a `$` suffix
  (`default$`, `p$`), a form no Canon name takes, so an escaped parameter never meets another
  (with `_`, a parameter `p` escaped beside a parameter `p_` repeated `p_`). Properties are never escaped. Names the generator makes in a function scope (decoder lambda and
  reader parameters: `$p`, `$raw`, `$path`) carry a `$` prefix, a form no Canon name, and so no
  import alias, takes. A `@ts(name:)` override that is one of these words is `E8011` (§3.5). A TS type
  name also may not be a predefined type name (`string number boolean symbol bigint object any
  unknown never void`): such an override is `E8011`.
  A TypeScript conformance file binds `got`, `gotCode`, `want`, `want<N>`, `code`, `vectors`, `test`, `assert` and `canonCatch`; a function named like one is imported `name as name$`.
- **CN-06 Escaping.** Every generated name begins with `pfx_`, so none is a keyword. Parameters of generated prototypes keep their Canon names, with `_` appended when the name is a C23 keyword, a C++20 keyword (headers are compiled as C++, and `int64_t f(int64_t new)` fails in g++), a name of §2.1's C library list (macros such as `EOF` or `errno`), begins with `canon`, or has the `_X` or `__` shape. Shadowing a C library function draws no `-Wshadow` from gcc or clang. A required view member is escaped the same way; an optional one ends in `_` already, which is its escape (CS-21, DECISIONS 767).
- **CN-07 Literals and comments.** String literals write a byte ≥ 0x80 as an octal escape (hex escapes are greedy: `"\xe2\x82\xacabc"` is out of range) and a `?` after a `?` as `\?` (trigraphs exist in ISO C99-C17 modes); doc comments follow §2.6's C++ row (`///`, or `/** */` when a line ends in `\`, and `??/` written `?\?/`).

### 3.5 Overrides and collisions

`@go(name: "…")`, `@cpp(name: "…")` and `@ts(name: "…")` replace the whole generated name of a
field getter, type, enum member, case, value accessor, constant or export fn in that target
(`@cpp(name: "GetID")`). On a declaration no generator writes, an override is `E1118`
(GRAMMAR.md §8.3). A `@cpp(name:)` override on a type carries into the names C++ derives
from it as `@go(name:)` does below (the branch enum `<T>Branch`, `Decode<Alias>`, the kind enum
`<T>Kind`). The argument must be an identifier that is not reserved (`E8011`); a
`@go(name:)` override names public API (§1.3), so it must also be exported (`E8011`).

A `@go(name:)` override renames exactly what the Go name plan derives from it:

- a type's (record, enum, variant, dependent type): every name §3.3 builds on `T`, the variant
  kind enum `TKind` and its members, the enum member constants, the table id type
  `<Element>ID` and its members, `Parse<E>`, `<E>Members`, `<E>FromCode` and the branch enum
  `TBranch`;
- a case's: its case type is the override, and the override replaces UpperCamel(c) in its
  `As<Case>` accessor, in its kind-enum member and in its make hook (`@go(name: "Spawn")` gives
  `Spawn`, `AsSpawn`, `EventKindKindSpawn`, `Make_EventKind_Spawn`);
- a field's: its key getter (`@go(name: "Group")` gives `GroupID()`) and its `FindBy<F>`;
- a method's or value's: the key getter of a ref result;
- storage names, each lowerCamel of the effective name (the override when there is one), escaped
  (§3.4), interior-`_` suffixes kept (§6.1): a field's and a precomputed or finite method's
  storage, a value's data storage, the `FindBy<F>` index variable and a package fn's
  `<fn>Table`.

A value's container name (§5.9) is UpperCamel of its Canon name, whatever its override.
In `data` mode Go's `Open<V>` and `<V>AllocPerByte` and C++'s `Open<V>` are built on that Canon name too, while a Go override replaces the whole name of Go's `Load<V>` (`@go(name: "Goods")` gives `Goods`, §3.5); TypeScript's `open<V>` and `<v>AllocPerByte` are built on the value's effective TypeScript name, the override when there is one (§3.3).

A name derived without an override that is not a valid identifier in its target (a field `_1`,
whose Go getter would be `1`; a field `__`, whose name would be empty) is `E8011` at the
declaration, as a bad override is, so `canon check` refuses what `canon build` would. A
declaration gets one `E8011`: for its override when that is invalid, else for its first invalid
derived name. A name built on a type whose override is refused (its members, id type, case types,
and its methods' generated helpers: Go pure functions and conformance tests, C++ `<Class>_<fn>`
and conformance vectors) is that type's `E8011` when the same name built on the type's default
name is valid; otherwise it is the item's own (DECISIONS 213).

`E8005` is reported when two generated names of one scope are equal after conversion and
escaping. Scopes: a Go package; a C++ namespace (all packages emitted into it that the build
loads); for C, the whole program (CN-08, below); a TS module; the members of one class, struct or enum; a Go struct's storage and its
methods together (one selector namespace). Two items that collide in several derived names (a
getter and its storage) give one `E8005`, at the getter. The `E8005` variant is `derived` when no single
`@<target>(name:)`, on either origin or on an owner they share, changes one of the two names without
the other (a value's container, its schema constant and its lookup tables; a C++ `FindBy<F>`; the
per-arm names of one dependent type; such names met by two packages sharing one C++ namespace): the
way out is a Canon rename. Names whose owners differ stay `both`. A pair of items that meets in
several names, one of them `derived`, is reported once, at that one (after `reached`, `finder` and
`idType`; DECISIONS 458). Examples: `series_1` and `series1`
in one enum; fields `fooBar` and `foo_bar`; a field `strong` (`GetStrong`) next to an export fn
`getStrong` (`GetStrong`); a value `potion: [Potion] keyed by id` whose container `Potion`
collides with the record; a Go method colliding with a generated one (`ID`, `Retired`, `Kind`,
`Branch`, `As<Case>`, `Len`, `At`, `All`, `Find`, `Get`, `String`, `Wire`).

Every name a generator writes is in these scopes, fixed names included: the names of dependent types
(class or struct, branch enum and its members, `As<Branch>`, `As<Branch>Value`,
`GetBranch`/`Branch`, Go's `branch`/`value` storage and `decode<T>`, C++'s `Decode<Alias>`),
`LoadInputs`, the per-package input namespace, input slots and flags (§5.12, §7.7), the make hooks
and `detail::<P>Make` (§5.14), the rows of other packages' records (§5.9), the readers of other
packages' classes (§2.8) and the §7.7 input helpers a package uses (`EnvText`, `IsDecDigit`, `AllDigits`, `DurationDigits`,
`Parse<Kind>Literal`, `MatchPattern`), Go's private enum tables `enum<Role>_<Type>` (§5.2), C++'s enum
tables `detail::k<E>Names`, `k<E>Wires`, `k<E>ByWire`, `k<E>WireNames`, `k<E>WireCodes`, `k<E>Retired`,
`k<E>Codes`, `k<E>CodeOrdinals` and `k<E>CodeAt` (§5.2), C++'s lookup tables `detail::k<C>FindKeys`, `k<C>FindRows`,
`k<C>FindBy<F>Keys` and `k<C>FindBy<F>Rows` (§5.9), Go's lookup tables `lookupKeys_<E>` and `lookupAt_<E>` (`lookupKeys_<pkg>_<E>` for another package's enum, §5.10) and
C++'s `kBulk<N>` arrays, `detail::k<NAME>Elems` and `<P>Access::Build<N>` parts (§5.1, §7.3), `<P>Access::Decode<N>` parts (§2.11), Go's `build<Last>_<N>` and
`decode<T>_<N>` parts (§2.11). C++ adds the scopes name lookup crosses (C++17 [basic.scope.class],
[basic.scope.declarative]): a class member equal to a namespace-scope type that the class body names
(`Tone Tone() const;` changes the meaning of `Tone`), overrides included; a parameter, or a member
of a conformance vector struct, equal to a type the same signature names (`Echo(Tone Tone, Tone
other)`); and likewise a member of a container or of the snapshot against that scope's own name and
the types its body names, and a member of the `detail::<P>Access` struct against its own name and the
types its body names in a `baked` emit, and in a `data` or `types` emit against its own name and every
name the plan declares in the namespace and in `detail` (types, enum helpers and tables, constants,
containers, readers, functions: a cut decoder's `Decode<N>` parts name them unqualified, so the whole
declared set keeps the verdict the same for every data), except the member's own free forwarder (the
same loader), a name the generator fixes that no decoder body uses (`LoadInputs`) and a name already
reported; a nested namespace segment equal to any
name its enclosing namespace declares (a class `gen`, from `@cpp(name: "gen")`, emitted into `sov`,
and a package emitted into `sov::gen`); and a name one package's namespace declares that another
package emitted into the same namespace also declares (two packages with runtime inputs in one
namespace both declare `LoadInputs`; their §7.7 helpers, local to each `.gen.cpp`, never meet each
other but meet every other name of the namespace). Each is `E8005`: at the user's declaration when
it meets a fixed name, at the later package's `emit` when two packages meet. Two make hooks of two
user declarations that are equal are `E8005` at the later declaration in source order (§5.14).
A TypeScript import alias (§2.8), escaped as a top-level binding (§3.4), equal to a name the file
declares is `E8005` at the user's declaration. Two packages a TypeScript emit reaches whose aliases
are equal (`a.b_c` and `a_b.c`) are `E8005` at the emit. Two packages a Go emit reaches (§2.8) that give it the same reader name (`decode_<gopkg>_<T>`)
or `<gopkg>rt` alias are `E8005` at this package's import of the later one; the way out is a
distinct `package` option on one of their emits (DECISIONS 323). C++ readers are named from the
whole package path and have internal linkage (§2.7), and `<P>Make` is always written qualified,
so they never meet. A generated C++ name that a package this one does not read writes as a `#define` is `E8005` (§7.9).

Under an emit mode `check` refused (`E8009`), every name check of that target (its own plan, the names a shared namespace holds, `#define` duplicates, `foreignDefine` and its variants) judges what the plans of every valid mode of that target have in common (Go: `baked`, `data`, `types`; TypeScript: those and `embedded`; C++: `baked`, `data`, `types`; C: `baked`, `data`, `types`; `defines` has no plan): a collision is reported when the same pair of origins collides in every mode, once, at the first
valid mode's name, and skipped otherwise; the pair's `derived` meeting (DECISIONS 458) is kept only
when every mode has it, and stands in for a first collision that only some modes have. `W8006`, a warning about one plan, is skipped; an unbuilt mode (`E8019`) has no plan. A finding about a translated function or a lookup's cells (`E9001` to `E9010`) follows the same principle over every valid mode, `defines` included (DECISIONS 700): `defines` translates nothing and writes no lookup, so a refused `cpp` mode judges no fn, as a `defines` emit does; `go` and `ts` translate in every mode, so their refused modes still judge, and an unbuilt mode judges as `baked` does. Every operand of an `E8005` names a declaration by its qualified Canon name, never a generated name (DECISIONS 429).

With several emits of one code target (§2.1), each emit is judged by its own plan (by the plans of every valid mode when its mode is refused, DECISIONS 429), and a finding two plans give alike is reported once. The names a C++ namespace holds are judged across every cpp emit, of any package, that declares that namespace, whatever its root. For `foreignDefine` and `foreignDefinesOnly`, a package writes defines when any of its cpp emits is `baked`, `data`, `types` or `defines`.

**C** (DECISIONS 722).

- **CN-08 One scope.** Every name the project's C emits declare (types, enumerators, functions, macros, include guards, the defines headers' `#define`s, stamp and array objects), every name of `canon_c.h` and, where a package the run reads has a C `data` emit, every name of `canon_c_bin.h`, the parameter names of a `data` emit's opens and scratch sizes and the member names of its containers, form one scope, the static names of a `.gen.c` not among them (the generator picks one that no name it can meet holds: DECISIONS 781 (6)) (a project with no C `data` emit gives up no name to it: DECISIONS 713, 779, 781 (2)); two equal ones are `E8005`: `both`, `derived`, `idType` and `finder` with target `c`, and, between two packages, the variant `prefix` (one scope for the project rather than one per prefix, because prefix `a` with an enum `B` holding a member `C`, and prefix `a_B` with an enum `C`, both declare `a_B_C`: a collision across prefixes that per-prefix scopes miss); two packages that share a prefix and each hold `@reload` values in a `data` emit both declare `pfx_Snapshot`, so they are `E8005` `prefix` too. A name equal to an entry of §2.1's C library list is `E8011` `cLibrary`; a derived name that is a C or C++ keyword, or reserved (beginning with `_` and an upper-case letter, holding `__` anywhere, which C++ reserves, or beginning with one of CN-01's library shapes), is `E8011` `cReserved`. The include guard is `CANON_C_GEN_<package path with . → _>_H` (`CANON_C_GEN_shop_H`) when the emit's prefix is the default, else `CANON_C_GEN_<package path with . → _>_<prefix>_H`, so two emits c of one package, which may share a program (CS-03), never skip each other's header (DECISIONS 743); it is in the same scope. Two emits c of one package write the same `#define`s (CS-01, 733), which are not judged against each other. The define header's names are judged as for C++ (DECISIONS 389, 566), with the C-only keywords (`restrict`, `_Bool`, `_Alignas`, `_Atomic`, `_Complex`, `_Generic`, `_Imaginary`, `_Noreturn`, `_Static_assert`, `_Thread_local`) and `canon_c.h`'s names, with `canon_c_bin.h`'s and the opens' parameter names where this scope holds them, added to `E8011`'s define check for a package with a C emit. Two emits c of one package whose prefixes meet are `E8005` `reached`; two include guards equal across packages are `E8005` `derived`; two defines headers' `#define`s are `E8005` `define` (DECISIONS 742). The define check's C-only keywords are every C23 keyword C++20 lacks. A package the run did not select is judged from its written entries; keys a `load` gives join the scope only when their package is in the run (DECISIONS 744).
- **CN-10 `@c(name: "N")`** (GRAMMAR.md §8.3, beside `@cpp`, `@go`, `@ts`): on the positions `@cpp(name:)` takes, it renames the word the C name flattens (a field's `F`, a member's `m`, a type, a value's `V`, a function); `N` must be a C identifier (`E8011` `override` with target `c`) and not a name the plan writes bare (`E8011` `written`). On a declaration no generator writes it is `E1118`, as `@cpp`. A view member is the field's C word escaped as CN-06 escapes a parameter; a word still reserved after escaping is `E8011` `cReserved` (DECISIONS 742).

`W8006` warns when a generated C++ identifier is a macro name that common platform headers define:
`min max near far IN OUT OPTIONAL ERROR DELETE TRUE FALSE VOID CONST interface small TEXT
ABSOLUTE RELATIVE TRANSPARENT OPAQUE CALLBACK WINAPI PASCAL CDECL EXPORT DOMAIN OVERFLOW UNDERFLOW
NO_ERROR IGNORE INFINITE BOOL BYTE WORD DWORD INT UINT LONG major minor unix linux i386`, and the
Win32 A/W names `GetObject GetMessage GetClassName GetCommandLine GetCurrentTime GetUserName
GetFileAttributes GetProp SetProp CreateWindow CreateFile DeleteFile CopyFile MoveFile LoadImage
LoadString DrawText SendMessage PostMessage RegisterClass`; `<climits>`'s `CHAR_BIT SCHAR_MIN
SCHAR_MAX UCHAR_MAX CHAR_MIN CHAR_MAX MB_LEN_MAX SHRT_MIN SHRT_MAX USHRT_MAX INT_MIN INT_MAX
UINT_MAX LONG_MIN LONG_MAX ULONG_MAX LLONG_MIN LLONG_MAX ULLONG_MAX`, POSIX `NAME_MAX PATH_MAX`, and
glibc's `M_E M_LOG2E M_LOG10E M_LN2 M_LN10 M_PI M_PI_2 M_PI_4 M_1_PI M_2_PI M_2_SQRTPI M_SQRT2
M_SQRT1_2`. Generated code itself writes
`(std::min)(a, b)` and `(std::max)(a, b)`, so function-like macros cannot break it.

---

## 4. Type mapping

### 4.1 Scalars

| Canon | Go | C++ getter returns | C getter returns | TS |
|---|---|---|---|---|
| `Bool` | `bool` | `bool` | `bool` | `boolean` |
| `Int`, any `Int(…)` | `int64` | `int64_t` | `int64_t` | `number` |
| `Int8` `Int16` `Int32` | `int8` `int16` `int32` | `int8_t` `int16_t` `int32_t` | `int8_t` `int16_t` `int32_t` | `number` |
| `UInt8` `UInt16` `UInt32` | `uint8` `uint16` `uint32` | `uint8_t` `uint16_t` `uint32_t` | `uint8_t` `uint16_t` `uint32_t` | `number` |
| `UInt64` | `uint64` | `uint64_t` | `uint64_t` | `number`, or `bigint` with `@ts(bigint)` |
| `Float`, `Float32` | `float64`, `float32` | `double`, `float` | `double`, `float` | `number` |
| `String`, `String(…)`, asset | `string` | `const std::string&` | `canon_str` | `string` |
| `Duration` | `time.Duration` | `std::chrono::milliseconds` | `int64_t` (ms) | `number` (ms) |
| enum | the enum type | the enum type | the enum type | union of wire strings |
| `A \| "lit"` | `string` (the wire text) | `const std::string&` | `canon_str` | `A \| "lit"` when `A` is an enum or String, else `string` |

A refinement never changes the generated type (GEN-02): `Int(1..=100_000)` is `int64`. Only the
sized types narrow. In TypeScript an `Int` value outside `Number.MAX_SAFE_INTEGER` in an emitted
value is `E8101`, unless the field has `@ts(bigint)`. A `types`-mode emit holds no values, so it
has no `E8101`.
`@ts(bigint)` makes every integer position of its field `bigint` except a ref, which takes its
target key's form ([§5.8](#58-references)); the type, the literal and every decoder, map keys
included, follow that one decision. `E8101` covers every integer the file writes: values, consts,
ref keys, precomputed export fn results, finite-parameter lookup tables and the integer literals of a translated body (541); the results and literals of a fn with `@ts(bigint)` are `bigint`s and have none, and a finding of one without it names the fn and that way out; a fn or value the mode already refuses (E8013,
E8014) has no `E8101` (DECISIONS 279).

`@ts(bigint)` on an `export fn` makes every integer and `Duration` position of its parameters and result a TypeScript `bigint` (a `Duration` in milliseconds), whatever kind the build gives it: a precomputed result and a lookup's cells are `bigint` literals, a lookup's integer parameters `bigint`, and a translated body computes every integer and `Duration` as a `bigint` (CONFORMANCE.md §4). Go and C++ are unchanged. On a fn that is not an `export fn`, or a package-level one whose parameters and result hold no integer or `Duration` position, it is `E1118`. A position counts whether it is the parameter's or result's own or is reached through the fields of a record, an applied record, a variant or a case, at any depth and through lists, maps, optionals and the branches of a dependent field (`F(args)`, `F(*)`); a `ref` is none (DECISIONS 279(a), 581). The annotation changes the fn's own parameter and result positions and its body's arithmetic; a field of a record it reaches is a `bigint` only by its own `@ts(bigint)`. On any other top-level declaration it is `E1118` (`TopLevelDeclaration`).

### 4.2 Composite types

`K` is the key type of a map ([§5.8](#58-references) for ref keys), `E` the element's getter type.

| Canon | Go getter returns | C++ getter returns | C getter returns (`baked`) | TS property |
|---|---|---|---|---|
| record `R` | `*R` | `const R&` | its row `pfx_<P>_<F>Row` (its view by `Read`) | `R` |
| variant `V` | `*V` | `const V&` | its row `pfx_<P>_<F>Row` (`GetKind`, `As<Case>`) | `V` |
| dependent type `D(…)` | `*D` | `const D&` | `pfx_<D>Branch` by `Get<F>Branch`, the value by `Get<F>As<Branch>` | `D` |
| `[T]` (scalar or enum) | `rt.List[T]` | `const std::vector<T>&` | `canon_list` (`Len`, `At`) | `ReadonlyArray<T>` |
| `[R]` (record or variant) | `rt.List[*R]` | `const std::vector<R>&` | `canon_list` (`ReadAt`; `At` gives the row) | `ReadonlyArray<R>` |
| `[T?]` | `rt.List[*T]` | `const std::vector<std::optional<T>>&` | `canon_list` (`bool At(…, T *out)`) | `ReadonlyArray<T \| null>` |
| `{K: V?}` | `rt.Map[K, *V]` | `const canon::FlatMap<K, std::optional<V>>&` | `canon_map` (`bool ValueAt(…, V *out)`) | `ReadonlyMap<K, V \| null>` |
| `[T] keyed by f` | `rt.KeyedList[K, R]` | `const canon::KeyedList<K, R>&` | `canon_list` (`Find` by key) | `ReadonlyArray<R>` |
| `table T` (as a field) | `rt.KeyedList[<id type>, T]` | `const canon::KeyedList<<id type>, T>&` | `canon_list` (`Key`, `Retired`, `Find`) | `ReadonlyArray<CanonRow<T, <id type>>>` |
| `{K: V}` | `rt.Map[K, E]` | `const canon::FlatMap<K, V>&` | `canon_map` (`KeyAt`, `ValueAt`, `Find`) | `ReadonlyMap<K, V>` |
| `{e in t: R(e)}` | `rt.Map[<key of t>, *R]` | `const canon::FlatMap<<key of t>, R>&` | `canon_map` (`ReadValueAt`) | `ReadonlyMap<<key of t>, R>` |
| `{D(e): V}` (dependent key) | `rt.Map[string, E]` | `const canon::FlatMap<std::string, V>&` | `canon_map`, its key a `canon_str` | `ReadonlyMap<string, V>` |
| `ref T` | [§5.8](#58-references) | [§5.8](#58-references) | §8a.5 (CS-15) | the key |

A dependent map (`{e in t: R(e)}`) or a dependent key is written in `baked` emits only: in `data`
and `types` emits such a field, element or value is `E8019` `DependentOutsideField` in every target
(§5.6).

For a `table T` field whose `T` belongs to another package, `T` in the row above is this package's
row type `<Element>Row`, which holds the record and forwards its getters
([§5.9](#59-values-containers-and-accessors)), and `<id type>` this package's (DECISIONS 323).

Lists of lists nest: `[[Reward]]` is `rt.List[rt.List[*Reward]]`, `const
std::vector<std::vector<Reward>>&`, `ReadonlyArray<ReadonlyArray<Reward>>`.

A `@json(pairs:)` field (WIRE.md §5.14, DECISIONS 21) is an ordinary list of records in every
target: `stats: [StatBonus](..=6) @json(pairs: …)` is `Stats() rt.List[*StatBonus]`,
`const std::vector<StatBonus>& GetStats() const`, `readonly stats: ReadonlyArray<StatBonus>`.
Only loaders and decoders know the slot keys: they read slot 0 to `N − 1` and stop at the first
empty one (WIRE.md's rules, which `canon build` already enforced). A `pairs` field cannot map onto
a legacy struct in this version (`E8109`, [§7.8](#78-legacy-structs)). A pairs element record has no stored
export fns (`E3316`, WIRE.md §4.1), so another package's pairs record needs no refusal of its own.

An optional list element or map value is, in every mode, `*T` in Go (`nil` is `none`; a record
element keeps `[R]`'s `*R`; `baked` writes a scalar through `rt.Ptr`), `std::optional<T>` in
C++ whatever `T` (a record or variant by value, as `[R]`'s elements), and `T | null` in
TypeScript; JSON `null` inside a list or map is `none` (WIRE.md; DECISIONS 385).

### 4.3 Optional values

| Canon `T?` | Go | C++ | C | TS |
|---|---|---|---|---|
| scalar, enum, `Duration` | `(T, bool)` | `std::optional<T>` | `bool Get<F>(v, row, T *out)` | `T \| null` |
| `String` | `(string, bool)` | `const std::string*` | `bool Get<F>(v, row, canon_str *out)` | `string \| null` |
| record, variant, dependent type | `*T` (nil) | `const T*` (nullptr) | `bool` + its row handle `*out` | `T \| null` |
| list | `(rt.List[E], bool)` | `const std::vector<T>*` | `bool` + `canon_list *out` | `ReadonlyArray<T> \| null` |
| map | `(rt.Map[K, E], bool)` | `const canon::FlatMap<K, V>*` | `bool` + `canon_map *out` | `ReadonlyMap<K, V> \| null` |
| keyed list | `(rt.KeyedList[K, R], bool)` | `const canon::KeyedList<K, R>*` | `bool` + `canon_list *out` | `ReadonlyArray<R> \| null` |
| `ref T` | [§5.8](#58-references) | [§5.8](#58-references) | `bool` + its key `*out` (§8a.5 CS-15) | key `\| null` |

In C++ these are the getters' types only. A class stores every optional field and optional precomputed result, except one held through `std::unique_ptr` (§7.2), in its private `opt_t` (§7.2), as a value and a presence bit.

### 4.4 Types that are not emitted

`Range`, `Pair` (TYPES §12.5), function types, `_` and a non-optional `Never` have no
representation. An emitted type or value that contains one is `E8012`. An optional `Never?` field is not emitted at all. The
`Define` record of `load.defines`, and so a define table (`table Define`), has no `canon-fp` form
(FINGERPRINT.md §8), so a `data` or `embedded` emit, whose loader checks the fingerprint, cannot
carry one, and neither can a `baked` or `types` Go or C++ emit or any TypeScript emit, whose generators have no define form (DECISIONS 180, 655, 684): a type or value of such an emit that contains one is `E8012` (for `emit json`, WIRE.md's
`E8151`). A `ref` into a define table is a key and is emitted.
A parameterized record `R(p)` is emitted once, erased (`HourlyTarget`); its dependent field types
follow [§5.6](#56-dependent-types). A plain alias (`type Layout = String(/…/)`) has no name in
generated code: every use is emitted as its definition (SPEC §4).

---

## 5. Constructs

The samples are excerpts; complete generated files are in [§10](#10-goldens).

### 5.1 Constants

C: §8a.4 (CS-08).

| Canon | Go | C++ | TS |
|---|---|---|---|
| `const FARM_MAX_MODELS = 100` | `const FarmMaxModels int64 = 100` | `inline constexpr int64_t FARM_MAX_MODELS = 100;` | `export const FARM_MAX_MODELS = 100;` |
| `String` | `const X = "…"` | `inline constexpr std::string_view X = "…";` | `export const X = "…";` |
| `Duration` | `const X = 90000 * time.Millisecond` | `inline constexpr std::chrono::milliseconds X{90000};` | `export const X = 90000;` |
| enum member | `const X = ToneInfo` | `inline constexpr Tone X = Tone::info;` | `export const X: Tone = "info";` |
| list or map (TYP-14) | `func X() rt.List[int64]` | `inline const std::vector<int64_t> X = {…};`; 8 or more elements: `inline const std::vector<T> X = std::vector<T>(std::begin(detail::kXElems), std::end(detail::kXElems));` over an `inline constexpr` array, a map `canon::FlatMap<K, V>::FromEntries(std::vector<…::Entry>(std::begin(detail::kXElems), std::end(detail::kXElems)))` over a `std::pair` array, a nested list or map a `[]` lambda over `detail::kXElems` and the numbered arrays `kXElems1`, `kXElems2`, … from 1, one per inner container (leaves, bounds, keys; §7.9) (DECISIONS 392) | frozen `export const` |
| variant kind (`Shape.dot.kind`) | `var X = ShapeKindDot` | `inline constexpr ShapeKind X = ShapeKind::dot;` | `export const X: ShapeKind = "dot";` |

A list or map of kinds follows the list or map row (DECISIONS 438).

A constant of an optional or a ref type is `E8019` (`OptionalConstant`, `RefConstant`) in a go or cpp emit, TypeScript writing it as `T | null` or its key; a constant whose type holds a dependent type (in a list, a map or an optional too) is `E8019` (`DependentConstant`) in every code emit, one finding per constant: `DependentConstant`, then `RecordConstant`, then `OptionalConstant` or `RefConstant` (DECISIONS 453).

### 5.2 Enums

C: §8a.4 (CS-08).

```
enum Tone { warning, info, series_1 = "series-1" }
enum Element @codes(UInt8) { FIRE = 1, WATER = 2 }
```

**Go**

```go
type Tone struct{ position uint8 }

var (
	ToneWarning = Tone{0}
	ToneInfo    = Tone{1}
	ToneSeries1 = Tone{2}
)

func (self Tone) String() string        // Canon name: "series_1"
func (self Tone) Wire() string          // wire value: "series-1"
func ParseTone(wire string) (Tone, bool) // Tone{} and false for an unknown wire
func ToneMembers() iter.Seq[Tone]       // declaration order, retired members included
func ToneLiveMembers() iter.Seq[Tone]   // the members not retired, in ToneMembers order (DECISIONS 395)
func (self Tone) Retired() bool         // declared retired; false for a value that is no member
func (self Tone) MarshalText() ([]byte, error)      // the wire value, for encoding/json and others
func (self *Tone) UnmarshalText(text []byte) error  // a wire value; an unknown one is an error
func (self Tone) Position() int         // the declaration position, for array indexes in memory

type Element uint8                      // values are the codes: ElementFire Element = 1
func (self Element) Code() uint8
func ElementFromCode(code uint8) (Element, bool)
```

An enum without `@codes`, a variant's kind enum (§5.5) and a dependent type's branch enum (§5.6) are opaque like a `baked` id (§5.3): no integer converts to or from one, and `<`, arithmetic and `const` do not compile on it. Members are `var`s (Go has no struct constant) and a Canon `const` of such a type is a `var`; `==`, `switch` and map keys work, and the zero value is the first member. Generated code indexes with `Position()`, and an `ordered` enum's members compare by it. Text encoders write the wire value; `database/sql` and `gob` refuse the type. An enum with `@codes` keeps its integer, the declared and locked code, and has no text methods (DECISIONS 379, 402).

These methods read private package-level tables `enum<Role>_<Type>`, by index or by binary search, so no generated method grows with the member count (DECISIONS 393, 430). A closed enum's tables are its names (declaration order; code order with `@codes`), its wires only when one differs from its name (`Wire` reads the names otherwise), its members, its codes sorted by value unless they are dense, and `enumByWire_<Type>`, the indexes of the names' order sorted by wire bytes (by key for an id and a branch enum), which `Parse<E>` searches. `String`, `Wire`, `Retired` and `<E>FromCode` find the member's index in those tables from its code as "From a code to a position" below says, taking the codes in code order. An opened enum's one member table is `enumKeys_<Type>`, its members sorted by wire, with its codes and, only when a name differs from its wire, its names in that order (`String` returns the wire otherwise); `enumMembers_<Type>` and, with codes that are not dense, `enumByCode_<Type>` beside the sorted codes hold indexes into it. Keys and wires are unique (WIRE.md §4.2, TYPES.md §9.3), so each search finds one member.

**C++**

```cpp
enum class Tone : uint8_t { warning, info, series_1 };
inline constexpr std::array<Tone, 3> kToneMembers = {Tone::warning, Tone::info, Tone::series_1};
std::string_view ToName(Tone v);                       // "series_1"
std::string_view ToWire(Tone v);                       // "series-1"
std::optional<Tone> ToneFromWire(std::string_view wire);
inline constexpr std::array<Tone, 3> kToneLiveMembers = {Tone::warning, Tone::info, Tone::series_1};  // not retired (DECISIONS 395)
bool IsRetired(Tone v);                                // false for a value that is no member
template <typename J> void to_json(J&, Tone) = delete;
template <typename J> void from_json(const J&, Tone&) = delete;

enum class Element : uint8_t { FIRE = 1, WATER = 2 };  // the underlying value is the code
std::optional<Element> ElementFromCode(uint8_t code);  // static_cast<uint8_t>(e) is the code
```

`ToName`, `ToWire`, `IsRetired`, `<E>FromWire` and `<E>FromCode` are declared in the header and defined in the
`.gen.cpp`, so a header costs the same whatever the size of its enums (DECISIONS 383); a program
using them links the enum package's `.gen.cpp` (§2.3: always written). `ToName`/`ToWire` are
overloads in the package namespace; `FromWire` carries the enum name because C++ cannot overload
on the return type (this replaces SPEC §15.3's `FromWire`). Each definition reads tables, never a chain or a switch over the members, and writes each string once (DECISIONS 430). Before an enum's helpers the `.gen.cpp` holds, in `namespace detail { namespace {`, `k<E>Names` (the Canon names in declaration order), `k<E>Wires` (the wires in declaration order, only when one differs from its name) and `k<E>ByWire` (the ordinals sorted by wire bytes, the first declared of equal wires first, in the smallest of `uint8_t`, `uint16_t`, `uint32_t` holding every ordinal); strings take DECISIONS 392's form. `ToName` and `ToWire` index `k<E>Names` and `k<E>Wires` (`k<E>Names` when the wires are the names) by the member's ordinal, `IsRetired` indexes `k<E>Retired`, the retired flags in declaration order (entry order for an id enum); `<E>FromWire` binary-searches `k<E>ByWire`, comparing the wires it indexes, as `<Rec>IdFromWire` does (§5.3); `<E>FromCode` goes through the ordinal. A value that is no member gives `""`, `false` or `std::nullopt`. A member's ordinal is its declaration position: `static_cast<std::size_t>(v)` without `@codes`; with them, `detail::<E>Ordinal(v)`, an `inline constexpr` function of the header returning the member count for a value that is no member. `detail::<E>Ordinal(v)` is `detail::<E>OrdinalOfCode(static_cast<T>(v))`, `T` the code type, an `inline constexpr` function of the header that finds the position from a raw code as "From a code to a position" below says; a reader holding a code it read calls `detail::<E>OrdinalOfCode` directly. `ToPosition(E v)`, `inline constexpr` in the header, returns `detail::<E>Ordinal(v)`. The generator computes every order; none is sorted in constant evaluation. A variant's kind enum (§5.5) follows the same rules.

The deleted pair follows every `enum class` whose values are declaration positions (an enum without `@codes`, a kind enum, a branch enum), as it follows an id enum (§5.3); enumerators, their `static_cast`s, `ToName`, `ToWire` and `<E>FromWire` are unchanged, and an `@codes` enum still converts through nlohmann as its code (DECISIONS 402).

**From a code to a position** (DECISIONS 620). A closed `@codes` enum and a closed coded id (§5.3) find a member's position from its code in one of three ways, chosen by the generator from the codes alone, by one rule in Go and C++. The codes are taken in the order of the member tables: declaration order for an enum in C++, entry order for an id, code order for Go's tables of an `@codes` enum. **Offset**, when every code is the first plus its position: the position is code − first. Else **direct**, when the span (largest code − smallest code + 1, retired members included) is at most 8 × the member count and at most 1,048,576: a table of span positions indexed by code − smallest, holding the member count at a code no member has (Go `enumCodeSlots_<Type>`, C++ `detail::k<E>CodeSlots`, in the smallest of `uint8`, `uint16`, `uint32` holding the member count). Else **search**: the codes ascending, binary-searched, beside their positions (Go `enumCodes_<Type>`, beside `enumByCode_<Type>` for an id; C++ `detail::k<E>Codes` beside `detail::k<E>CodeOrdinals`). Every subtraction is computed in `uint64` (Go) or `uint64_t` (C++), so negative codes and the whole range of `Int` are exact, and a code below the smallest or past the span finds no member. The tables are private package tables in Go (`enum<Role>_<Type>`, DECISIONS 393) and `inline constexpr` arrays of `detail` in the C++ header, read by `detail::<E>OrdinalOfCode`; the generator computes them, none is built at run time. A position is an array index for one build, the member count for a value that is no member. An opened enum or id keeps the open tables below.

**TS**

```ts
export type Tone = "warning" | "info" | "series-1";
export const ToneMembers: ReadonlyArray<Tone> = /*#__PURE__*/ Object.freeze(["warning", "info", "series-1"]);
export const ToneLiveMembers: ReadonlyArray<Tone> = /*#__PURE__*/ Object.freeze(["warning", "info", "series-1"]);  // not retired (DECISIONS 395)
export const ToneNames: Readonly<Record<Tone, string>> = /*#__PURE__*/ Object.freeze({ warning: "warning", info: "info", "series-1": "series_1" });
export const ElementCodes: Readonly<Record<Element, number>> = /*#__PURE__*/ Object.freeze({ FIRE: 1, WATER: 2 });  // @codes only
export const elementFromCode: (code: number) => Element | null = /*#__PURE__*/ canonFromCode(ElementCodes);  // @codes only
```

No enum exports `<E>Index`, `@codes` and open ones included: a declaration position is not an id, and an `@codes` member's stable number is `<E>Codes`. A file whose lookups (§5.10) or translated comparisons (CONFORMANCE.md §3) need positions declares `const ToneIndex = /*#__PURE__*/ canonIndex(ToneMembers);` once, after the enum, or `const <alias>_<E>Index = /*#__PURE__*/ canonIndex(<alias>.<E>Members);` for another package's enum, beside the private id indexes (§5.3, §8.2). A program that needs the order reads `ToneMembers.indexOf(v)` (DECISIONS 402).
Every `@codes` enum, opened ones included, and every coded id (§5.3) get lowerCamel(`<E>`) + `FromCode`: the member holding a code, retired ones included, `null` for any other number; it reads a `Map` built once from `<E>Codes` (`canonFromCode`, §8.2), and a code typed `bigint` (`@ts(bigint)`) is looked up as a `bigint` (DECISIONS 620).

Rules (GO-05, CPP-04, WIR-04):

- The underlying type is the `@codes` type, else the smallest of `uint8`, `uint16`, `uint32` that
  holds every index. Without `@codes`, the value is the declaration index (`.index`): C++'s underlying value, Go's `Position()`, a TypeScript file's private `<E>Index`.
- With `@codes`, `<E>FromCode` exists and the value of each constant is its code.
- `ordered` enums compare with the native operators, except Go without `@codes`, which compares `Position()`s. `ordered` with `@codes` whose codes do not
  increase in declaration order is `E8010`, because generated `<` compares codes.
- Retired members stay in every target (SPEC §12), with the doc line `Retired.` added. The kind
  member of a retired variant case gets the same line (§5.5).
- Retiredness is readable (DECISIONS 395): Go `Retired()`, C++ `IsRetired`, and the live list
  `<E>LiveMembers` / `k<E>LiveMembers` in every target, beside the members list. A value that is
  no member, or an open enum's unknown wire, is not retired. The names are in the name plan
  (`E8005`).

**Open enums** (`types` mode, DECISIONS 339 for Go, 362 for C++ and TypeScript). An enum listed in
the emit's `open` keeps its wire value, so a decoder accepts a member this build does not know:

```go
type Dst string                          // the wire value
const DstHp Dst = "DST_HP"               // one per member, retired ones included
func (self Dst) Wire() string
func (self Dst) String() string          // the Canon name of a known member, else the wire
func (self Dst) Known() bool
func ParseDst(wire string) (Dst, bool)   // the member and true, or Dst(wire) and false
func DstMembers() iter.Seq[Dst]
func DstLiveMembers() iter.Seq[Dst]      // DECISIONS 395
func (self Dst) Retired() bool           // false for an unknown wire
// with @codes: func (self Dst) Code() (uint16, bool); func DstFromCode(code uint16) (Dst, bool)
```

```cpp
class Dst {                                       // in the package namespace
public:
    Dst() = default;                              // the empty wire: unknown
    explicit Dst(std::string wire);
    static const Dst hp;                          // one per member, retired ones included, spelled as E::m
    friend bool operator==(const Dst&, const Dst&) noexcept;   // and !=, by wire bytes
    friend bool operator<(const Dst&, const Dst&) noexcept;    // wire byte order: for lookups, not declaration order
};
inline const std::array<Dst, N> kDstMembers;      // const, not constexpr
inline const std::array<Dst, L> kDstLiveMembers;  // not retired (DECISIONS 395)
bool IsRetired(const Dst& v);                     // false for an unknown wire
std::string_view ToWire(const Dst& v);
std::string_view ToName(const Dst& v);            // the Canon name of a known member, else the wire
bool IsKnown(const Dst& v);
std::optional<Dst> DstFromWire(std::string_view wire);   // the known member, else nullopt
// with @codes: std::optional<uint16_t> ToCode(const Dst& v); std::optional<Dst> DstFromCode(uint16_t code)
// after the namespace: template <> struct std::hash<ns::Dst> (the wire's hash)
```

`ToWire` and the `std::hash` specialisation are inline in the header; `IsKnown`, `IsRetired`, `<E>FromWire` and `ToCode` are defined in the `.gen.cpp` as binary searches over `detail::k<E>Wires`, the member wires sorted by bytes, with the parallel `k<E>WireCodes`, `k<E>Retired` (the retired flags, in `k<E>Wires` order) and `k<E>WireNames`, the latter only when a name differs from its wire; `ToName` searches it, or returns `ToWire(v)` when every name is its wire. `<E>FromCode` searches `detail::k<E>Codes`, the codes ascending, beside `detail::k<E>CodeAt`, each code's position in `k<E>Wires` (DECISIONS 383, 430).

```ts
export type DstKnown = "DST_HP" | "DST_MP";       // the closed union
export type Dst = DstKnown | (string & {});       // any wire; editors still complete the known ones
// DstMembers, DstLiveMembers, DstNames, DstCodes are keyed by DstKnown
export function isDstKnown(v: Dst): v is DstKnown;
export function dstName(v: Dst): string;          // the Canon name of a known member, else the wire
```

A decoder reads a field, element, map key or keyed-list key of an open enum from any JSON string
(a wrong JSON kind still fails); a numeric wire (`@json(codes)`, a bits mask) and a literal union
over its members stay closed, and an unknown member that decides a dependent type fails, since no
branch is known. Another package's emit of the same target that references an enum this target's
emit opens must be in `types` mode too (`E8019` `OpenEnum`). In C++ the free functions avoid
member names that could collide with enumerators; an enumerator named like its enum or `wire_`
is `E8005`. The runtime's `LookupKey<K>` is `const K&` for an opened enum key only (§7.4); every
other key keeps its form. An opened enum is returned by value by its getter, as every enum is.

A translated function (CONFORMANCE.md §2) of a package whose emit opens an enum never takes a
parameter of that enum, nor reads a value of it from `self` (directly or inside a list, map or
record it reads): the evaluator holds no value for a member the source lacks, so no vector could
prove the function's answer, and an unknown member would silently take the last branch of an
if-chain. Such a function is `E8019` `OpenEnumFn` at stage E, in every target that opens the enum
(DECISIONS 365).

### 5.3 Table ids

C: §8a.4 (CS-09).

The keys of a public `table` value (EMT-04). A **coded table** (LOCK.md §1) has a coded id, the same in every mode (below); every other table's id is:

| Mode | Go | C++ | TS |
|---|---|---|---|
| `baked`, `embedded` | `type StatusID struct{ position uint8 }` (opaque: no integer converts to or from it) + `var`s `StatusIDOpen…` in entry order, `String()` and `MarshalText()` (the key), `(*StatusID).UnmarshalText` (a key; an unknown one is an error), `ParseStatusID(key) (StatusID, bool)`, `Retired() bool` (the entry is retired, DECISIONS 395), `Position() int` (an array index for one build, §2.10) | `enum class StatusId : uint8_t { open, taken, … }`, `ToWire(StatusId)` (`detail::kStatusIdWires` by position, in `.gen.cpp`, DECISIONS 383), `StatusIdFromWire(std::string_view)` (a binary search of `detail::kStatusIdByWire`, the positions sorted by key, in `.gen.cpp`, DECISIONS 430), `bool IsRetired(StatusId)` (an array by position, in `.gen.cpp`, DECISIONS 395), and deleted `to_json`/`from_json` templates for it (DECISIONS 379) | `export type StatusId = "open" \| "taken" \| …` and `StatusIdMembers: ReadonlyArray<StatusId>` in entry order and `StatusIdLiveMembers` (the entries not retired, DECISIONS 395); no exported index: a file that needs one builds it privately with `canonIndex` (§8.2) |
| `data`, `types` | `type StatusID string` | `std::string` (getter `const std::string&`, lookups take `std::string_view`) | `export type StatusId = string` |

A table that `values` leaves out still has its id type, and in `baked` and `embedded` mode its members, in every target; a coded table's id has its members in every mode.

The `data`/`types` row is for the package's own tables that are not coded; a ref into another package's `baked` or `embedded` table, or into any coded table, uses that table's id (§5.8).

A `baked` id is opaque so that its position, which changes when entry files move, never leaves as
an id: `encoding/json`, `xml` and `yaml` write the key; `database/sql` and `gob` refuse it (SPEC
§4.3, DECISIONS 379).

In `data` and `types` mode the id type of a table that is not coded is declared once per name: tables of one package whose id types are named alike (two tables of one record, or of two records named alike) share that one string type, never `E8005`. In `baked` and `embedded` mode each id type enumerates its own table's keys, and a coded id does in every mode, so two such tables, or a coded table and another table or `table` field of its record, are `E8005` `idType` (§3.5; DECISIONS 348, 619).

**Coded ids** (DECISIONS 619). The id of a coded table carries each entry's code, its `@stable` integer field, in `baked`, `embedded`, `data` and `types` mode alike: the program's ids are its build's, a data file's ids are covered by its fingerprint (FINGERPRINT.md §3), a code no member holds is refused where a binary file is read (BINARY.md §8), and a key the id lacks is refused where JSON is read (`unknown value <key>`), as an enum member is. For `let styles: stable table Style` with `code: UInt8 @stable`:

```go
type StyleID struct{ position uint8 }            // opaque: no integer converts to or from it; the zero value is the first entry
var StyleIDPatron = StyleID{0}                   // one per entry, entry order, retired ones included
const StyleIDCount = 7                           // the entries, retired ones included
func (self StyleID) Code() uint8                 // the entry's code: the @stable field's Go type
func StyleIDFromCode(code uint8) (StyleID, bool) // the entry holding code, retired ones included; false when none does
func StyleIDMembers() iter.Seq[StyleID]          // entry order, retired ones included
func StyleIDLiveMembers() iter.Seq[StyleID]      // the entries not retired (DECISIONS 395)
// and the baked id's: String, MarshalText, UnmarshalText (the key), ParseStyleID, Retired, Position
```

```cpp
enum class StyleId : uint8_t { patron = 1, dungeonTop1 = 2, /* … */ staff = 7 };  // entry order; the underlying value is the code
inline constexpr std::array<StyleId, 7> kStyleIdMembers = {/* entry order */};
inline constexpr std::array<StyleId, 7> kStyleIdLiveMembers = {/* not retired */};
namespace detail {
inline constexpr std::size_t StyleIdOrdinalOfCode(uint8_t code);  // the entry position of a code (§5.2); 7 for no entry
inline constexpr std::size_t StyleIdOrdinal(StyleId v);           // StyleIdOrdinalOfCode(static_cast<uint8_t>(v))
}
inline constexpr std::size_t ToPosition(StyleId v);      // the entry position, an array index for one build; 7 for no entry
std::string_view ToWire(StyleId v);                       // the key
bool IsRetired(StyleId v);
std::optional<StyleId> StyleIdFromWire(std::string_view key);
std::optional<StyleId> StyleIdFromCode(uint8_t code);     // static_cast<uint8_t>(id) is the code
template <typename J> void to_json(J&, StyleId) = delete;
template <typename J> void from_json(const J&, StyleId&) = delete;
```

```ts
export type StyleId = "patron" | "dungeonTop1" | /* … */ "staff";
export const StyleIdCodes: Readonly<Record<StyleId, number>> = /*#__PURE__*/ Object.freeze({ patron: 1, dungeonTop1: 2, /* … */ staff: 7 });  // entry order
export const StyleIdMembers: ReadonlyArray<StyleId> = /*#__PURE__*/ Object.freeze(/*#__PURE__*/ Object.keys(StyleIdCodes) as StyleId[]);
export const StyleIdLiveMembers: ReadonlyArray<StyleId> = /*#__PURE__*/ canonLive(StyleIdMembers, [/* retired keys */]);
export const styleIdFromCode: (code: number) => StyleId | null = /*#__PURE__*/ canonFromCode(StyleIdCodes);
```

- The code's type is the `@stable` field's: its Go and C++ types (§4.1), TypeScript `number`, or `bigint` under `@ts(bigint)` on the field. A code TypeScript cannot hold without it is `E8101` `field`, for every TypeScript emit that declares the id.
- A code finds its entry as §5.2's "From a code to a position" says; a code no entry holds finds none, and C++ `Get` with a value that is no member calls `std::abort()` (DECISIONS 296). `ToWire`, `IsRetired` and `<Id>FromWire` go through the position, never a `static_cast` of the value.
- Every top-level construction carries one `/*#__PURE__*/` per call, the inner `Object.keys` included, so an unused id costs a bundle nothing (DECISIONS 433).
- `types` mode with the table's `let` in `open` (§2.1): the id is §5.2's open enum with `@codes`, named as the id (`type StyleID string`, Go `Known()`, `Code() (uint8, bool)`, `StyleIDFromCode`; the C++ class with `IsKnown`, `ToCode`, `StyleIdFromCode`; TypeScript `StyleIdKnown`, `isStyleIdKnown`, `StyleIdCodes` keyed by it, `styleIdFromCode`); every rule §5.2 gives an opened enum holds for it.
- A `data` reader turns a code it reads from a binary file (BINARY.md §4.9, §5.5) into the id with `<Id>FromCode` (Go, TypeScript) or `detail::<Id>OrdinalOfCode` (C++), and a `types` decoder reads a key with `Parse<Id>` / `<Id>FromWire` / the union.
- Positions are entry positions of the build that generated the code; they are array indexes for that build (Go `Position()`, C++ `ToPosition`), never ids: the code is what a program stores.
- A `local` coded table has no id, as any `local` table: a ref to it holds its key as a string (§5.8).
- An empty coded table (`= {}`) has an id with no member: its strategy is offset with first code 0, `<Id>FromCode` finds nothing, the Go zero value is no member, and `<Id>Count` is 0.

Keyed lists have no id type: their key is the key field, with the field's own type. Retired
entries keep their id (LCK-05) and are flagged by the **retired getter** of their record: Go
`Retired() bool`, C++ `bool GetRetired() const`, TS `retired` (LOCK.md §7; optional on the
interface, present on every row, [§5.4](#54-records)). A table of another package's record carries
the id and retired getters on this package's row type ([§5.9](#59-values-containers-and-accessors)).
Keyed lists have no retirement, so their elements have no retired getter.

### 5.4 Records

C: §8a.5 (CS-10-CS-12) and the view, §8a.6.

```go
// Status: One point of the post lifecycle.
type Status struct { /* unexported fields, reference layout */ }

func (self *Status) ID() StatusID            // table entries only
func (self *Status) Retired() bool           // table entries only
func (self *Status) Label() string
func (self *Status) Next() rt.List[*Status]  // resolved refs (§5.8)
func (self *Status) NextIDs() rt.List[StatusID]
func (self *Status) By() (Actor, bool)       // optional enum
```

```cpp
class Status {
public:
    StatusId GetId() const;                                // table entries only
    bool GetRetired() const;                               // table entries only
    const std::string& GetLabel() const;
    const std::vector<const Status*>& GetNext() const;     // resolved refs (§5.8)
    const std::vector<StatusId>& GetNextKeys() const;
    std::optional<Actor> GetBy() const;
private:
    friend struct detail::TeamboardAccess;
    // members: <field>_ , reference layout
};
```

```ts
export interface Status {
  readonly id?: StatusId;         // present on table rows (CanonRow, §8.2)
  readonly retired?: boolean;     // present on table rows
  readonly label: string;
  readonly next: ReadonlyArray<StatusId>;
  readonly by: Actor | null;
}
```

In TypeScript, a record that is a row of a table of its package declares `id` and `retired`
optional (`readonly id?: StatusId`, `readonly retired?: boolean`), whether or not it is also a plain
value elsewhere (a field, a list element, a `let`); they are present on table entries and absent
elsewhere, and a decoder reads `$id` only in table position (DECISIONS 278). A table container
types its rows `CanonRow<T, K>` ([§8.2](#82-helper-block)), on which both are present and `id` has
the table's own id type, so a table of another package's record is typed the same way (DECISIONS
323).

- Every field has exactly one getter (two for refs, [§5.8](#58-references)); there are no
  setters and no public members (DECISIONS 4).
- C++ getters are defined inline in the class; they return scalars and enums by value and
  everything else by `const&` or `const T*` (DECISIONS 14). Records are held by value.
- **C++ default constructors are public** (implicitly declared). A default-constructed value holds
  zeros in every non-optional field, a field with a default included (`float ratio_ = 0.0f` for `ratio: Float32 = 0.5`), and in an optional field its default, present, when it has one (`m: Int? = 3` holds 3), else none: the readers and builders set every field, so a default is never read from it. It can never be modified, so it cannot forge configuration; making them
  private would forbid holding generated classes by value in other generated classes. Every class
  befriends `detail::<P>Access`, the struct (defined only in `<last>.gen.cpp`) that builds values;
  every class with a hook also befriends `detail::<P>Make` ([§5.14](#514-make-hooks)); and, in
  JSON modes, its
  `detail::Decode` overload ([§7.2](#72-classes)). Go has the same
  limitation (GO-03): `potions.Potion{}` compiles and is empty.
- Precomputed export fns (no parameter besides `self`) are getters named after the fn, in field
  order after the fields: Go `IsStrong() bool`, C++ `bool IsStrong() const`, TS `readonly
  isStrong: boolean`.

### 5.5 Variants

C: §8a.5 (CS-13).

```
variant EventKind @json(tag: "type") {
  spawn_monster { monsterId: ref monsters, spawnRegion: Rect, … }
  spawn_item { … }
  monster_drop_inject { … }
}
```

| | Go | C++ | TS |
|---|---|---|---|
| kind enum | `type EventKindKind struct{ position uint8 }` (opaque, §5.2) with `var`s `EventKindKindSpawnMonster…`, `String()`, `Wire()`, `MarshalText()`/`(*EventKindKind).UnmarshalText` (the wire name, DECISIONS 379), `ParseEventKindKind`, `Retired()`, `Position()` | `enum class EventKindKind : uint8_t { spawn_monster, … }`, `ToName`, `ToWire`, `EventKindKindFromWire`, deleted `to_json`/`from_json` (§5.2) | `type EventKindKind = "spawn_monster" \| …` |
| case with fields | `type EventKindSpawnMonster struct`, with getters | `class EventKindSpawnMonster`, with getters | `interface EventKindSpawnMonster { readonly kind: "spawn_monster"; … }` |
| variant | `type EventKind struct`; `Kind() EventKindKind`; `AsSpawnMonster() (*EventKindSpawnMonster, bool)` per case with fields | `class EventKind`; `EventKindKind GetKind() const`; `const EventKindSpawnMonster* AsSpawnMonster() const` per case with fields | `type EventKind = EventKindSpawnMonster \| …`; a case without fields is `{ readonly kind: "nothing" }` |

- `As<Case>` returns the case (nil or nullptr unless `Kind()` is that case). A case without fields
  has no `As` method; test `Kind()`.
- A default-constructed C++ variant is the first case with default fields.
- A case's doc goes on its case type. A case without fields has no type, so its doc goes on its
  kind-enum member, followed by `Retired.` when the case is retired; the kind member of any other
  case carries only `Retired.`, when retired.
- `@json(inline)` changes only the wire, never the generated API.
- TS uses the **wire** name of the case as the `kind` discriminant.

### 5.6 Dependent types

C: §8a.5 (CS-13).

`type Param(e: EventType) = match e.param { monster => ref monsters, item => ref items, element
=> Element, game_mode => String, none_, stat => Never }` (DEP-03):

- The union is emitted once, named after the alias (`Param`), with a **branch enum** `ParamBranch`
  whose members are the first pattern of each non-`Never` arm, in arm order; a wildcard `_ =>` arm
  is named after the first member it covers, in the discriminant enum's declaration order. (The
  name is `<Alias>Branch`, not `<Alias>Kind` as DEP-03 proposed: `ParamKind` is the natural name
  of the discriminating enum and already exists in `resource.vocab`.)
- Each branch has an accessor. A `ref` branch exposes the key. A branch that is a ref into a
  `load.defines` table also has a **value accessor**, as a `ref D?` field has a value getter
  ([§5.8](#58-references)): Go `As<Branch>Value() (int64, bool)`, C++
  `std::optional<int64_t> As<Branch>Value() const`; TypeScript holds the key only. Its define
  table joins the emit's define tables of §5.8, loaders resolve the value when they read the key
  (same load error), and baked emits write the value (DECISIONS 298; `monster` below stands for a
  ref into an ordinary collection). A branch whose type is not a scalar, `String`, enum or `ref`
  is `E8017`.

```go
type ParamBranch struct{ position uint8 } // vars ParamBranchMonster, ParamBranchItem, ParamBranchElement, ParamBranchGameMode
func (self ParamBranch) String() string   // the branch name, as TypeScript writes it: "monster"
func ParseParamBranch(name string) (ParamBranch, bool)
func (self ParamBranch) MarshalText() ([]byte, error)      // the branch name
func (self *ParamBranch) UnmarshalText(text []byte) error  // a branch name; an unknown one is an error
func (self ParamBranch) Position() int
type Param struct{ /* … */ }
func (self *Param) Branch() ParamBranch
func (self *Param) AsMonster() (string, bool)       // ref monsters: the key
func (self *Param) AsItem() (string, bool)
func (self *Param) AsElement() (Element, bool)
func (self *Param) AsGameMode() (string, bool)
```

```cpp
enum class ParamBranch : uint8_t { monster, item, element, game_mode };  // and deleted to_json/from_json (§5.2): store the discriminant
class Param {
public:
    ParamBranch GetBranch() const;
    const std::string* AsMonster() const;           // nullptr unless GetBranch() == monster
    const std::string* AsItem() const;
    std::optional<Element> AsElement() const;
    const std::string* AsGameMode() const;
};
```

```ts
export type ParamBranch = "monster" | "item" | "element" | "game_mode";
export type Param =
  | { readonly branch: "monster"; readonly value: string }
  | { readonly branch: "item"; readonly value: string }
  | { readonly branch: "element"; readonly value: Element }
  | { readonly branch: "game_mode"; readonly value: string };
```

The wire is untagged; loaders pick the branch from the discriminant through a static table
generated from the `match` (the discriminant is read first). Dependent maps and keys follow
§4.2 (DEP-04). A loader reads the discriminant down the argument's then the match's path from what
it has already decoded: earlier required fields of the class, then fields of records held by
value, none optional; a `Bool` discriminant's cases are `false` and `true`. A path that crosses a
`ref` is decided at build time: the ref's targets are known, so the generator writes a private
table from the ref's key to the branch, computed from the build's values (the rest of the path and
the `match`; a `none` met on the path selects the `Never` branch), named Go `branches<T><F>`
(unexported), C++ `detail::k<T><F>Branches`, TS `branches<T><F>` (not exported), `T` the record
and `F` the field in UpperCamel; a loader reads the key and looks the branch up, and a key the
table lacks refuses the value with `no branch for this value` (DECISIONS 350);
a binary data reader takes the arm from the value's tag (BINARY.md §4.11) and holds no such table;
it refuses a tag that differs from a discriminant read inside the same record (`E8154`
`armMismatch`); in C++ a table
whose key is an opened enum (§5.2) is keyed by the wire (`std::string_view`) in wire byte order,
so it stays `constexpr` and needs no static initialisation. A table is keyed by the ref's chain's leaf
key (DECISIONS 456): a ref held as the package's own id enum, at any depth, by that id enum in its
order; a ref held as another package's id enum by its wire (`std::string_view`, byte order, searched with `ToWire`), since the owner's entry positions are not in the IR; a ref held as a coded id (§5.3), the package's own or another's, is keyed by its code instead. Every C++ branch table is a
compile-time constant, usable from another file's static initialisation (an opened enum's
branch value is held by the address of its `static const` member). A list of
dependent values shares its field's discriminant. A discriminant member no branch covers (a `Never` arm, WIRE.md §5.9) refuses
the value with the loader text `no branch for this value` at its pointer, in every loader. Baked Go writes a dependent value (a field's, or
its list's elements) as `&T{branch, value}` in the branch the record's own fields select, the value
typed as `As<Branch>` returns it. What a generator does not write is E8019 at stage E:
`DependentType` for a discriminant read through a record parameter, through a ref into a
`@reload` value (a reload may add keys) or into a table field of an enclosing record (per-instance
targets), or an optional discriminant (TYPES.md §11.1, DECISIONS 307, 350; `emit bin` refuses only a ref into an
enclosing record's table field, `DependentEnclosingTable`, BINARY.md §4.11, DECISIONS 686);
`DependentOutsideField` for a dependent value in a map or in a literal union a loader reads, or
outside a record field; `NeverDependent` for a dependent type every arm of which is `Never`; and,
in a `types` decoder (C++, Go and TS), `DependentDefault` for a default holding a dependent value. Another package's dependent type is read or
written through its make hooks, as any value of another package ([§2.8](#28-cross-package-references), DECISIONS 323).

- The Go struct stores `branch` and `value` (unexported); the Go branch enum has no `String`,
  `Wire` or `Parse<…>` (it is never on the wire). A Go `types`-mode decoder writes `decode<T>` only for the dependent types a decoded class holds (through lists and optionals); a Go `data` reader writes no function for a dependent type: it reads the value in place, since a refusal names its static site; C++
  writes `Decode<Alias>`. The C++ branch enum likewise has no `k<E>Members`, `<E>FromWire` or
  `ToName`/`ToWire` overload. Every name here comes from the name plan and collides under §3.5.

### 5.7 Parameterized records

C: §8a.5.

`record HourlyTarget(e: EventType) { … }` is emitted as one class `HourlyTarget`, without the
parameter. Fields whose type depends on the parameter use §5.6 and §4.2.

### 5.8 References

C: §8a.5 (CS-15).

A `ref` has a **key** (the key of the target entry) and, sometimes, a **resolved** getter that
returns the entry itself (CG-03, RES-03). A field `f: ref T` gets:

| The target is | Resolved getter | Key getter |
|---|---|---|
| in the same value, or another `@reload` value of the same snapshot | yes | yes |
| in `baked` or `embedded` mode, any public value of the same package and emit | yes | yes |
| any other value, a value of another package, a `local` collection | no | yes |
| a collection-typed field of an enclosing record (RES-03 case 1) | no | yes |
| a collection a `let` path reaches (`ref v.f.g`, TYPES.md §10.2), in any mode | no | yes |
| a `load.defines` table | no | yes, plus the define value getter |

A ref through a `let` path is a key only wherever it is held: no loader resolves it or checks it against its
target (it has no id enum; its key has the key type below, a string for a table field, which Go types as the `<id type>` of the package declaring the field's record, so a go emit holding one reads that package and needs its go emit, `E8004`, while C++ and TypeScript hold a plain string), in a class of its package or a reader of another package's
class alike, and the evaluator alone judges its key (`E3501`).

Resolved getters return what a record getter returns (Go `*T`, C++ `const T&`); for `ref T?`,
Go `*T` (nil), C++ `const T*`; for `[ref T]`, Go `rt.List[*T]`, C++ `const std::vector<const T*>&`.
Refs inside maps (keys or values) and inside nested lists are keys only. A `[ref T?]` element and a
literal union over a ref (`ref T | "x"`) are keys only too, but a `data` loader checks each present
one where it checks a plain ref, and a reader of another package's class checks every nested ref (a ref through a `let` path
excepted) in any mode, since the owner's make hook resolves it, except a literal union, which a `types` reader
reads unchecked (§2.8, §5.13; DECISIONS 385, 387); in a class's own loader, every ref into the
file's own value or into another `@reload` value of its snapshot, a union's or a present optional's included, is looked up when it is read, wherever
it stands, a map's key or value and an element at any list level too (BINARY.md §6.3, §5.11; DECISIONS 788); a union over a `load.defines` ref is not looked
up at load (no define table is emitted for it, as for a define ref in a map).
A ref into a coded table (§5.3), of this package or another, in any mode, and a ref of a `data` or `types` emit into another package's table whose emit for the same target is `baked` or `embedded`, is held as that table's id (Go `lib.ItemID`, C++ `::lib::ItemId`, §5.3): storage,
getters, make hooks, map keys, lists, optionals, dependent branches and defaults alike. Its key is
therefore parsed wherever it is held, a map value and a second list level included (an enum
cannot hold an unknown key), in every mode: `unknown value <key>` in the package's own classes,
`no entry <key>` in a reader of another package's class. A literal union over such a ref stays a
string and is checked through the id enum's `FromWire`, with the own-class text, where a union is
checked (DECISIONS 312, 387).
A ref into a coded table its owner's `types` emit opens is held as the open id, and another package's emit of the same target that holds one is in `types` mode (`E8019` `OpenEnum`, as for an opened enum). A literal union over a ref into a coded table (`ref badges | "NONE"`) stays its string, the key, in every mode and target, as every literal union over a ref does (§5.13), checked through the id's `FromWire` where a union is checked, and is judged as the ref is: over a ref into a coded table its owner's `types` emit opens, it is `E8019` `OpenEnum` in another package's emit of the same target that is not in `types` mode (a baked cpp emit included); a binary reader, which reads a code in its place (BINARY.md §4.9), turns that code into the key through the id (`<Id>FromCode`, then the key: Go `String()`, C++ `ToWire`, TypeScript the union member).

The **key type** is the target collection's id type in the target package's emit for the same target ([§5.3](#53-table-ids)), for a coded table its coded id in every mode, which needs that package's emit for the same target (`E8004` `noEmit`), the key field's type for a keyed list, the field's `<id type>` for a
table field ([§4.2](#42-composite-types), DECISIONS 288), and `String` for `local` and define tables. A ref into a keyed
list whose key field is itself a ref is read at its chain's leaf key (DECISIONS 456): the `<key>` of a load error is the
leaf's wire, as is a TypeScript baked literal of it; a C++ branch table (§5.6), baked lookup (§5.9) and baked literal
hold the leaf's value (an enumerator for an enum leaf; by its wire for another package's table id, §5.6, §5.9). Key getters return: Go `K`, `(K, bool)` for `ref T?`, `rt.List[K]` for
`[ref T]`; C++ `K` by value when it is an enum, `const std::string&` / `const std::string*` /
`const std::vector<K>&` otherwise. TypeScript properties hold the key only; resolution is `container.find(key)`.
A C `data` reader resolves no ref: a ref holds what its key getter returns (the key, or the id a coded table or another package's `baked` table gives it, the latter found through the id's name lookup on every read), in the view and in collections alike, and the caller resolves it with the target's `Find` or `Get` (§8a), which cannot miss for a ref into the same value or into another value of the same snapshot, both checked at open.

The **define value getter** (`XxxValue()`, `GetXxxValue()`) returns the integer value of the
define as `int64`/`int64_t`. A dependent type's arm that has one is a direct `ref D` branch, not a list's or a map's element, nor an optional's value, of one. Define values are compile-time facts of the runtime (the header is
compiled into it), so every Go and C++ emit and every C `data` emit carries a baked, sorted `(name, value)` table holding
every define of each define table a field of the emit's own classes, a field or dependent branch of
another package's class the emit reads or writes ([§2.8](#28-cross-package-references), DECISIONS 323), or a branch of
its own dependent types ([§5.6](#56-dependent-types), DECISIONS 298), refs (whether or not a value uses it; a C emit those alone that a ref reached from a value it selects names, DECISIONS 781 (3)), and loaders resolve the value right after reading the key. A key missing from
that table (data built with a newer header than the binary) is a load error.

- **The table.** One per define table the emit's refs use, named from the table's `let`
  (`UpperCamel(let)`, [§3.3](#33-names-of-generated-items)): Go an unexported package variable
  `defines<Table>` of `[]struct{ name string; value int64 }`; C++ `detail::k<Table>Defines`, a
  `constexpr std::array<std::pair<std::string_view, int64_t>, N>`; C
  `pfx_d_<package path with . → _>_<Table>Defines` (the emit's package, as the pool's name has it, so packages may
  share a prefix: §3.3 CN-03), a `static const` object of the `.gen.c` holding the names' text, their ends and the values and no
  pointer (§8a.12 CBR-13), written by a `data` emit alone. Entries are sorted by the
  define name's bytes and looked up by binary search. The names join the package's generated
  names ([§3.5](#35-overrides-and-collisions)): a colliding user name is `E8005`. A baked Go or
  C++ emit writes the table too and reads no key from it at run time. `<Table>` in the load error below is
  C++'s UpperCamel of the `let` in both loaders ([§3.2](#32-casing-functions)); Go's variable name
  `defines<Table>` uses Go's UpperCamel.
- **Getters.** For `f: ref D` (D a define table): the key getter as above (`String`), plus the
  value getter — Go `FValue() int64`, C++ `int64_t GetFValue() const`. For `ref D?`: Go
  `FValue() (int64, bool)`, C++ `std::optional<int64_t> GetFValue() const`. For `[ref D]`: Go
  `FValues() rt.List[int64]`, C++ `const std::vector<int64_t>& GetFValues() const`, in the list's
  order; for `[ref D]?`, Go `FValues() (rt.List[int64], bool)`, C++ `const std::vector<int64_t>*
  GetFValues() const` ([§4.3](#43-optional-values)). Value getters exist only for fields (a pairs
  record's fields included); a value, constant or `export fn` result that is a ref into a define
  table exposes its key only. Refs to defines inside maps and nested lists are keys only (as every ref there).
- **Loading** (data, embedded and types modes). The loader looks the key up when it reads it and
  stores the value; a key missing from the table is the load error
  `<pointer>: define <name> is not in this program's <Table> table` (its text is part of this
  document, like every loader text). Go and C++ read the same keys, accept and refuse the same
  data, and report the same texts.

### 5.9 Values: containers and accessors

C: §8a.3 (CS-04-CS-06) and §8a.5 (CS-10).

For each emitted value `v` of type `X`, the **container** is:

- a table or keyed list: a generated class `UpperCamel(v)` (`Potions`, `Statuses`);
- a record or variant: the type itself (CG-04), whether it belongs to this package or to another
  one ([§2.8](#28-cross-package-references), DECISIONS 323);
- anything else (`baked` only, [§2.2](#22-what-each-mode-contains)): no container; the accessor
  returns what a field getter of type `X` returns.

**Table and keyed-list containers**

```go
func (self *Statuses) Len() int
func (self *Statuses) At(i int) *Status                 // source order
func (self *Statuses) All() iter.Seq[*Status]           // source order, retired entries included
func (self *Statuses) Find(key string) (*Status, bool)  // key type for a keyed list
func (self *Statuses) Get(id StatusID) *Status          // baked/embedded tables, and coded tables in every mode
func (self *Statuses) FindByCode(code uint16) (*Status, bool) // per @stable field `code`, its Go type
```

```cpp
size_t Len() const;
const Status& At(size_t i) const;
const std::vector<Status>& All() const;
const Status* Find(std::string_view key) const;          // binary search, never allocates
const Status& Get(StatusId id) const;                    // baked/embedded tables, and coded tables in every mode
const Status* FindByCode(uint16_t code) const;           // per @stable field, its C++ type
```

```ts
export interface CanonTable<K, T> { readonly length: number; readonly all: ReadonlyArray<T>; at(i: number): T; find(key: K): T | null; }
export type CanonRow<T, K> = Omit<T, "id" | "retired"> & { readonly id: K; readonly retired: boolean };
```

Every TypeScript table holds `CanonRow<T, K>`, `K` its id type: a container is
`CanonTable<K, CanonRow<T, K>>`, a `table` field `ReadonlyArray<CanonRow<T, K>>` (§4.2), own or
foreign record alike; a keyed list's container is `CanonTable<K, T>` ([§8.2](#82-helper-block)).

A `@stable` field `f` gets `FindBy` + UpperCamel(f) in Go and C++, and in TypeScript a method
`findBy` + UpperCamel(f) of the container (`(value: <f's TS type>) => Row | null`, an index built
once by `canonTable`'s `by` argument, §8.2; DECISIONS 369); two lookups of one name are `E8005`.
`Find` on a keyed list takes the key field's
type (`string`/`std::string_view`, `int64`/`int64_t`). In Go, `FindBy<F>` reads a
`map[<type>]int` index from the value to the entry's position, built once, never a scan.
C++ `Get(id)` with an id outside the id enum calls `std::abort()`, as every lookup does
(DECISIONS 296). Go `Get(id)` indexes the rows by the id's position, so an id no row holds, the zero id of a table with no entry included, panics with Go's index error, as C++ aborts.
For a coded table (§5.3), `FindBy<F>` of its code field is `Get` of `<Id>FromCode(code)`, with no index of its own (no row for a code no entry holds); TypeScript's `findBy<F>(code)` is `null` when `<id>FromCode(code)` is `null`, else `find` of that id. It is added to the frozen table by an immediately called arrow, `/*#__PURE__*/ (($t) => /*#__PURE__*/ Object.freeze({ ...$t, findBy<F>: … }))(/*#__PURE__*/ canonTable(…))`, so the table carries no index for the code field. A coded table's `data` container keeps its rows in file order; in Go, C++ and TypeScript it builds, once at open, an index from each id's position to its row, which `Get` reads, and in C it builds none: `Get` binary-searches the head's order by the id's code (§8a.12); its reader refuses a key-column code outside the code type (`E8154` `keyRange`) before it asks whether an entry holds it (`keyCode`), then a repeated code (`keyTwice`), an entry with no row (`noRow`) and a row whose code field differs from its key-column code (`codeField`) (BINARY.md §5.5, §8), and a coded ref whose code is outside the code type (`intRange`) before it asks whether an entry holds it (`unknownValue`), with the same texts in every target. The values of a `@stable` field are unique among a table's entries, retired ones included (LOCK.md §1, `E3102`), in every file `canon build` writes, so `FindBy<F>` finds at most one row; a reader checks repeats only for a coded table's codes (BINARY.md §8), and for any other `@stable` field, in a file `canon build` did not write, `FindBy<F>` gives the first row in file order in every target.

**By mode**

| Mode | Go | C++ | TS |
|---|---|---|---|
| `baked` | `func GetStatuses() *Statuses`, `func GetDeck() *Deck`, `func GetAssigneeMinRole() roles.Role` | `const Statuses& GetStatuses();` `const Deck& GetDeck();` `sovcommon::roles::Role GetAssigneeMinRole();` | `export const statuses: CanonTable<StatusId, CanonRow<Status, StatusId>>`, `export const deck: Deck`, `export const assigneeMinRole: sovcommon_roles.Role` |
| `embedded` | same accessors; the data is `//go:embed <v>.cbin`, read whole on first use | same accessors; the data file is a `static const unsigned char[]` in `.gen.cpp`, read whole on first use | as `baked` |
| `data` | `func OpenPotions(b []byte) (*Potions, error)`, `func LoadPotions(path string) (*Potions, error)` | `static std::shared_ptr<const Potions> Potions::Load(const std::string& path, std::string& error);` `static std::shared_ptr<const Potions> Potions::Open(const void* data, std::size_t size, std::string& error);` | `export function openPotions(bytes: ArrayBuffer \| Uint8Array): CanonData<PotionId, CanonRow<Potion, PotionId>>` (§8.3): no I/O |

**Addresses** (DECISIONS 401). A generated value is built once and never modified, so every row, element, entry and nested record keeps its address while its owner lives: the program for `baked` data, the `shared_ptr` or snapshot a loader returns, the value a `types` decoder returns. Every lookup of one row (`At`, `All`, `Find`, `Get`, `FindBy<F>`, a resolved getter) gives the same address. C++ containers, `canon::KeyedList` and `canon::FlatMap` keep their rows' addresses when moved (table containers are move-only); a copy of a record or decoded value has its own rows, and the original's stay valid while the original lives. A `@reload` builds a new snapshot; an old row stays valid while its snapshot is held, and code keeps ids across reloads (§5.11, DECISIONS 16). In Go a pointer into a value keeps it alive and never moves; in TypeScript `find(k) === at(i)` for one row. In C `data` mode nothing is built: a row is named by its row handle, the same for every lookup of one row while the container and its bytes live, and `Read` writes a copy of its values (DECISIONS 401 as amended).

**Values and rows of another package's record** (DECISIONS 323). A value whose record or variant
belongs to another package P has P's type as its container; its accessors and loaders are this
package's, as for any value (`func LoadDeck(path string) (*cards.Deck, error)`). In C++, where a
static member cannot be added to P's class, its `data` readers are the free functions `std::shared_ptr<const ::sov::cards::Deck> LoadDeck(const std::string& path, std::string& error);` and `std::shared_ptr<const ::sov::cards::Deck> OpenDeck(const void* data, std::size_t size, std::string& error);` of this package's namespace. An own record class that two or more of the emit's non-`@reload` values share is read the same way, each value by its own free `Load<V>` and `Open<V>`, so that a refusal names that value's file; the class then has no static pair (DECISIONS 692). A table whose row record `<Element>` belongs to P, as a value or as a `table` field, holds
rows of this package's own **row type** `<Element>Row`, keyed by this package's id type (§5.3,
§3.3):

```go
type StatusRow struct {
	record  board.Status // the record of package board, unexported
	id      StatusID
	retired bool
}
func (self *StatusRow) ID() StatusID
func (self *StatusRow) Retired() bool
func (self *StatusRow) Record() *board.Status // the held record, read-only like every record
func (self *StatusRow) Label() string { return self.record.Label() } // one forwarding getter per method of board.Status
```

```cpp
class StatusRow : public ::sov::board::Status {
public:
    StatusId GetId() const { return id_; }
    bool GetRetired() const { return retired_; }
private:
    friend struct detail::TrackerAccess;   // the holding package, tracker
    StatusId id_{};
    bool retired_ = false;
};
```

The container's `At`, `All`, `Find`, `Get` and `FindBy<F>` return the row type, through which every
getter of the record is reached. A Go row holds the record in an unexported field, never embedded
(an embedded field would be exported and assignable through the `*<Element>Row` a container
returns, against DECISIONS 4), and forwards each method of the record's type: one generated method
of the same name and signature per getter, key getter, value getter, precomputed or lookup method
and translated method, calling the record's; `Record()` returns the held record itself, for code
that takes `*<pkg>.<T>` (a record exposes only getters, so this keeps DECISIONS 4). A C++ row derives publicly from the record's class,
whose storage is private and whose getters are `const`, so it stays read-only. The row's
`ID`/`Retired` (`GetId`/`GetRetired`) replace the record's own when it has them (a row record of P,
§5.4), which then hold the zero id and `false`. A forwarded Go method named `ID`, `Retired` or
`Record` that is not the row's own is `E8005` (§3.5); in C++, a public getter the row inherits that
is named `GetId` or `GetRetired` and is not the record's own id and retired pair (a field `id` of
a record that is no row of P) is `E8005` too, since the row's getter would hide it. In TypeScript,
a record held as a row (`CanonRow`) with a property `id` or `retired` (a field or a stored export
fn's property) that is not its row pair is `E8005`, as `CanonRow` would replace it. In TypeScript a row is `CanonRow<T, K>` with this
package's `K`. Keyed lists have no row type: their elements are P's type itself.

- `baked` data (CPP-08, GO-04): C++ builds every value of the package once, inside one
  function-local `static const` object of `detail::<P>Access` in `.gen.cpp` (thread-safe, no
  static-initialization-order problem); accessors return references into it. A baked table or keyed-list container keeps its rows in a `std::vector` that `Build` sizes once and fills; its `Find` and each `FindBy<F>` are declared in the header and defined in `.gen.cpp`, where they binary-search `constexpr std::array` tables of the keys, sorted by the generator, `detail::k<C>FindKeys` (`k<C>FindBy<F>Keys`) beside the rows' positions `k<C>FindRows` (`k<C>FindBy<F>Rows`), in the `.gen.cpp`'s `namespace detail { namespace {`, the shape of `<E>FromWire` (§5.2): strings by bytes, integers and `Duration`s by value, an enum by its C++ underlying value (its code under `@codes`, else its position), a coded id (§5.3) or a ref held as one by its code, any other table id or a ref held as one by entry position (by its wire when it is another package's table id whose entry order the build does not know), any other ref by its key's order, a ref keyed by a ref by its chain's leaf key (DECISIONS 456). A table's `Find` is its id enum's `<Rec>IdFromWire`, then the row at that id. No key is copied and nothing is sorted at run time (DECISIONS 432). Go builds them in one
  unexported function, which calls parts of at most 1,000 lines (§2.11), run once through `sync.OnceValue`; accessors return pointers into it. There is
  no `init()` side effect except input reading ([§5.12](#512-runtime-inputs)). A value of type
  `ref T` gets a resolved accessor when §5.8 allows it (`GetInitialStatus()`) and always a key
  accessor (`GetInitialStatusID()` in Go, `GetInitialStatusKey()` in C++).
- `embedded`: a decode failure is a build defect. It is signalled with `E8301` (C++
  `canon::OnEvalError`, Go panic with `*rt.EvalError`).
- `data` (618): a reader reads the value's binary data file (WIRE.md §8.6, BINARY.md) and nothing else, by these rules; §6's, §7's and §8's paragraphs give each target's signatures and shapes.
  - **R1 Bytes first.** Each target has a from-bytes entry that does no I/O: Go `Open<V>(b []byte)`, C++ `<C>::Open(const void* data, std::size_t size, std::string& error)` or the free `Open<V>` for another package's record or a shared own record class (§5.9), C `<prefix>_<V>_Open(v, bytes, len, err)` (§8a.12), TypeScript `open<V>(bytes)`. Go and C++ also have `Load<V>(path)`, which learns the file's length first and refuses one past 2^30 bytes (`length`) before reading further, then reads the whole file (C++ through `std::fopen`, `fopen_s` where `_MSC_VER` is defined (DECISIONS 716), and `std::fread`, never a mapping) and reads its bytes as `Open` does. C has no `Load`: generated C does no I/O, and the caller reads, maps or links the file. TypeScript never reads a file (TS-01): its caller gives `open<V>` the file's first bytes, the head at least, and supplies the bytes of each range the reader asks for (§8.3).
  - **R2 Checked at open.** Before it returns a container, a reader checks the head in BINARY.md §6.1's order: the file's length, the format version against the one it reads, the schema identifier against the one compiled in (`$schema`, SPEC §14.4), byte for byte, then the kind, the flags and every section of the head. A chunk is checked against its directory entry.
  - **R3 Whole in Go, C++ and C, lazy in TypeScript.** Go and C++ `Open` checks every chunk in ascending order, every row with every rule of BINARY.md §6 and every range and length refinement of §5.15, builds every row, resolves the refs inside the value, and returns an immutable container: a getter never fails and reads no byte of the file. C `Open` checks every chunk and every row the same way and builds nothing: its container holds offsets into the bytes, and a read decodes checked bytes into the caller's view and never fails. TypeScript checks the head at `open<V>`; a chunk is checked whole and its rows built in one pass, at `attach` or at the first read that needs it, and kept; no row of a chunk is returned before the whole chunk is checked. In every target a row keeps its address (**Addresses**), in C its row handle.
  - **R4 Errors as values**: Go a nil container and an `error`, C++ `nullptr` with `error` set, C `false` with the caller's `canon_bin_error` set and the container left empty (its text rendered on demand by `canon_bin_render` into the caller's buffer, §8a.12), TypeScript a thrown `Error`. A refusal is the first failure of BINARY.md §6's order, the text of its `E8154` template with `file` the path given to `Load`, `<value>.cbin` for `Open` from bytes, the display path in `canon decode` (BINARY.md §6.5). Each reader's verdict equals `binwire.Verdict` in its mode (TypeScript's per BINARY.md §6.4) with its held set (BINARY.md §6.3): for the same mode and the same held set, every target and `canon decode` accept and refuse the same bytes with the same first failure and the same text (DECISIONS 312). A file that cannot be opened or read is `cannot open <path>` or `cannot read <path>`. A refusal never leaves a partial container.
  - **R5 Lifetime.** A Go or C++ container keeps no byte of its input: the caller may free or change the bytes once `Open` returns. A C or TypeScript container keeps the bytes it was given for its own lifetime; the caller does not free or modify them (in C, where reads do not check, a change is undefined behaviour).
  - **R6 Partial tables** exist in TypeScript only: a read that needs a chunk not held throws an `Error` naming that chunk and its bytes, and never returns another row. Go, C++ and C containers are whole.
  - **R7 Snapshots.** In Go, C++ and C, `@reload` values have no public per-value reader: they load through their snapshot (§5.11), under R1-R6. TypeScript reads them with `open<V>`.

  A dependent value's arm is its tag; a tag whose discriminant lies in the same record is compared with it at the record's end, and no reader holds a key-to-branch table (§5.6, BINARY.md §6.3). A class of another package is read by this package's own reader and built through its owner's make hook (§2.8). A `data` emit keeps the refusals of §2.2 and §5.10 (`E8013`, `E8015`, `E8017`, `E8019`). Map fields are read with their keys in file order, a ref key checked where a ref value is (§5.8). A dependent key or value in a map is `E8019` `DependentOutsideField` (§5.6); `types`-mode decoders read them too, in every target (§5.13, DECISIONS 384).
- **Go `data` readers.** `Open<V>(b)` reads a binary data file held in a byte slice and `Load<V>(path)` reads the file at `path`, refusing one longer than 2^30 bytes before reading it, and opens its bytes; both read it as BINARY.md §6 orders a whole read: the head, then each chunk in ascending order, every row of a chunk read and checked before the next chunk. A Go container is whole, built once and never modified: any number of goroutines read it without synchronisation, and no getter fails: a ref a getter resolves into another package's keyed list is looked up there as it is read, and a key that list lacks is refused (`noEntry`, DECISIONS 688). Every refusal is the `error` `Open<V>` or `Load<V>` returns, with `E8154`'s text (BINARY.md §6.5), labelled with `path` for `Load<V>` and `<value>.cbin` for `Open<V>`; a file that cannot be opened or read is `cannot open <path>` or `cannot read <path>`. A container keeps no byte of what it was opened over (every row, string, key and the key order are copies), so a caller may reuse the slice once `Open<V>` returns. Rows are held in one slice in file order, allocated at once only when the bytes after the head can hold them; `At`, `All`, `Find`, `Get`, `FindBy<F>` and resolved getters return addresses into it (**Addresses**). `Find` binary-searches the file's key order over the rows' keys, except on a coded table (§5.3), whose `Find(key)` parses the key to its id with `Parse<Rec>ID` and then reads `Get`; `FindBy<F>` reads a map from the value to the row, built once, which keeps the first row in file order for a value repeated in a file `canon build` did not write. A ref into the value itself, or into another `@reload` value of the same snapshot, is checked and resolved while its row is read, through the target's key column; a coded ref (§5.3) becomes the target's id through `<Rec>IDFromCode`, and a ref held as another package's id through `Parse<X>ID`. A coded table's container also holds, from each id's position to its row, the index `Get` reads. A dependent value's arm is its tag; a tag whose discriminant lies in the same record is compared with it at the record's end, and no key-to-branch table is held (§5.6). An enum of another package is built from its ordinal through that package's `<E>Members()`, collected once into a private table. Repeated keys of a map, a nested table or a keyed list are found by sorting, never by a hash, and reading a file of `n` bytes allocates at most `n × <V>AllocPerByte` bytes, a constant written per value (BINARY.md §7). Go generated code never imports `unsafe`, and reads every multi-byte value through `encoding/binary`'s `LittleEndian` in `rt/bin.go` alone (BINARY.md §6.6).

- **C++ `data` readers** (DECISIONS D-CPPBINREAD). `Open` reads the bytes it is given and does no I/O; `Load` reads the whole file at `path` with `std::fopen` (`fopen_s` where `_MSC_VER` is defined, DECISIONS 716) and `std::fread`, never a mapping, counting the bytes past 2^30 without keeping them, and reads it as `Open` does; for both, a file longer than 2^30 bytes is `length` before any other check (BINARY.md §6.1 step 1); an unreadable file is `cannot open <path>` or `cannot read <path>`. `Open` follows BINARY.md §6's order: the head (a coded table's key codes and member count included, then the row count against the value's count refinement), then each chunk in ascending order and each of its rows, read whole into its record (every type rule, §5.15's refinements, a dependent field's tag against a discriminant inside its record, a keyed list's key field and a coded table's code field against the head); it then sets the refs inside the value to their rows and returns the container. The container is never written again and holds nothing of the bytes: the caller may free or change them once `Open` returns. It is whole and immutable, so any number of threads read it without synchronisation, and no getter fails. A table or keyed-list container keeps its rows in one `std::vector`, never moved once `Open` returns, and the head's order, checked there, in a `std::vector<uint32_t>` that `Find` binary-searches (a coded table's `Find` instead parses the key to its id with `<Rec>IdFromWire` and reads `Get`); nothing is sorted for `Find`. A coded table (§5.3) also keeps, per id position, its row's index, which `Get` reads. A failure is a null `shared_ptr` with `error` set to the text of the `E8154` variant BINARY.md §6 names for the first failure, with `file` the path for `Load` and `<value>.cbin` for `Open` (BINARY.md §6.5): the reader's verdict equals `binwire.Verdict` in its mode with its held set (BINARY.md §6.3), so for the same mode and the same held set every reader, `canon decode` included, gives the same bytes. A reader sizes nothing by a count before BINARY.md §6 has proved the count's bytes present, allocates at most `n × S` for a file of `n` bytes, `S` the constant `detail::k<V>AllocPerByte` the generator computes for the value's type and declares in the header (BINARY.md §7), and finds repeated keys by sorting positions by key, stably, never by hashing a key from the file; a repeat among the keys read before a key or element that fails is reported first (BINARY.md §6.3). While `Load` and the snapshot's `Load` read rows, `detail::<P>Access` holds the heads of the values they read in a `thread_local` it sets and clears around the read, so that a ref read in a row is looked up in its target's head; nothing of it outlives the call. A reader that resolves a ref into another package's keyed list refuses at `Open` and `Load` a key that list lacks (`noEntry`, as a snapshot refuses one across its values), so no resolved getter meets a missing row; the heads it holds are cleared by a guard on every exit, an exception included.
### 5.10 Exported functions

C: §8a.7 (CS-24-CS-27).

**Precomputed** (no parameter): a getter (§5.4) or, at package level, a function with no
parameters returning the value (Go `func Foo() T`, C++ `T Foo()`, TS `export function foo(): T`).
In `data` mode, precomputed methods read their `$<fn>` key (WIR-09).

**Lookup** (SPEC §9.4: every parameter finite, with a `ref` into a table among them or at most 8 192 combinations) (CG-08). A `ref` into a keyed
list is not finite (a keyed list has no id enum to index by), nor is a `ref` into a `local let`
table (§5.3 gives id enums to public tables only; DECISIONS 296) or into a table a `let` path reaches
(its key is a string in every mode, §5.8: no id enum to index by): a function taking one is translated,
and a translated function takes no `ref`, so it is `E9006` (CONFORMANCE.md §2.1). A `ref` into a
table of another package is indexed by that package's id enum, which exists only when its emit for
the same target is `baked` or `embedded` (§5.3); otherwise the lookup is `E8019`
`ForeignTableLookupParam`, whose message names the way out: emit that package in `baked` mode for
the target, or take an enum parameter (DECISIONS 323):

```go
func CanTransition(from StatusID, to StatusID) bool
func ColumnOf(s StatusID) *Column
func AreasVisibleTo(role roles.Role) rt.List[*Area]
```

```cpp
bool CanTransition(StatusId from, StatusId to);
const Column* ColumnOf(StatusId s);                     // ref Column?: nullptr for none (§5.8)
const std::vector<const Area*>& AreasVisibleTo(sovcommon::roles::Role role);
```

```ts
export function canTransition(from: StatusId, to: StatusId): boolean;
export function areasVisibleTo(role: sovcommon_roles.Role): ReadonlyArray<AreaId>;
```

- **Domain order.** Each parameter's domain is enumerated in a fixed order: enum members in
  declaration order, retired members included; table entries in entry order, retired entries
  included; an integer parameter's values ascending, from its lower bound; `Bool` as `false` then `true`. The result table is dense, indexed by these ordinals,
  row-major in parameter order (the first parameter varies slowest). A Go lookup finds a `@codes`
  enum argument's declaration index by its code minus the first when the codes are dense in
  declaration order and the emit does not open the enum (§5.2's ordinal), else by a binary search of
  the package's private tables `lookupKeys_<E>` (the members sorted by code, by wire when opened) and
  `lookupAt_<E>` (each one's declaration index; `<pkg>_<E>`, the package path's dots as `_`, for
  another package's enum), so no lookup grows with the members (DECISIONS 435).
  EVALUATION.md §2.3 (stage E)
  computes the cells in exactly this order, and WIRE.md §5.11 writes `$` keys and `$fns` in it.
  A parameter with no instances (a table without entries) has an empty domain: the result table
  has no cell, and a hook takes its cells as an empty array (§5.14); a TypeScript reader writes a
  domain as a literal array of its keys, so an empty one is `[]` and type-checks. A function taking a `ref` with more than 8 192 cells is `E9002`, since a translation takes no `ref`; any other function over 8 192 combinations is translated (SPEC §9.4).
- **Integer parameters** (package-level lookups only, SPEC §9.4; 530). The function takes `int64` / `int64_t` / `number`, as a translated function does, and checks the argument on entry as CONFORMANCE.md §2.3 checks a declared parameter, in parameter order: in TypeScript a safe integer (`E8303`), then its sized type (`E3201`), then its range (`E3204`); it reads its cells at `x − lo` (`x` when `lo` is 0). Go uses `rt.CheckIntWidth` and `rt.CheckIntRange`, TypeScript `canonInt`, `canonCheckWidth` and `canonCheckRange`; C++ writes the comparison in the function, `if (x < lo || x > hi) { canon::RangeFault(); x = lo; }` (`canon::WidthFault()` first for the sized type), so a `constexpr` lookup stays one: a call on the error path keeps `constexpr`, a constant evaluation outside the domain does not compile, and at run time a handler that returns reads the lower bound's cell. An integer parameter lists its values only when its own count is at most 8,192 and the product of every parameter's count is at most the cap (`types.MaxLookupCells`); otherwise its `Domains` entry is nil, which happens only beside an empty enum or table, so the lookup has no cell: its table is written empty and never indexed (Go writes each non-zero dimension `[1]`, `[0][1]T{}`), and its entry check takes its bounds from the type (593).
- Results are returned like field getters of the return type; list results are read-only views.
- A method with finite parameters stores one small table per entry. In `data` mode it is read
  from `"$<fn>": {<wire of arg>: result}` (WIR-09); only enum and `Bool` parameters are
  supported there (`E8013`). In TypeScript it is a property named after the fn holding that same
  nested object, frozen: `area.canPost["maintainer"]` (`Readonly<Record<sovcommon_roles.Role, boolean>>`; a `Bool`
  argument is keyed `"true"`/`"false"`).
- Package-level export fns (precomputed or lookup) need `baked` mode (TypeScript: `baked` or
  `embedded`, which is `baked`): `E8013` in `data`, its message naming, once per package, a mode that builds
  in every target the package emits (DECISIONS 320), `E8014` in `types`.
- **C++ `constexpr` lookups** (DECISIONS 293). In a C++ `baked` emit, a package-level precomputed
  or lookup fn whose result is a constexpr scalar (an integer type, `Float`, `Bool`, `String`,
  `Duration`, an enum, or a non-optional `ref` into a table, i.e. its id) is defined in the header
  as an `inline constexpr` function. Its cells are `detail::k<Fn>Cells`, an `inline constexpr
  std::array` in the domain order above, indexed by the parameters' ordinals (an enum's ordinal is
  its declaration position, never its code: `static_cast<std::size_t>(e)` without `@codes`,
  `detail::<E>Ordinal(e)` with them, §5.2); `String` results are
  `std::string_view`, `Duration` results `std::chrono::milliseconds`. Every other export fn, any
  optional, list or record result, and every `embedded` emit keep §7.1's split. A string literal
  union result counts as `String`; a `ref` result into a table that has no id enum in this emit
  (an import without a `baked` or `embedded` C++ emit, whose key is a `String`, §5.8) keeps the
  split (DECISIONS 296). Over an empty domain (above) the function keeps a form every compiler of
  §9 accepts as `constexpr`.

  ```cpp
  namespace detail {
  inline constexpr std::array<std::int64_t, 3> kVersionOfCells = {1, 2, 2};
  }
  inline constexpr std::int64_t VersionOf(EventType e) { return detail::kVersionOfCells[static_cast<std::size_t>(e)]; }
  ```

**Translated** (a function that is not a lookup: a parameter that is not finite, or finite parameters over more than 8 192 combinations with no `ref` into a table among them; SPEC §9.4, DECISIONS 529): the body is emitted once as a **pure function**
whose parameters are the paths of `self` the body reads (named as in CONFORMANCE.md §2.3:
`heal`, `startUtc_hour`) followed by the declared parameters. The
public method calls it; the conformance test calls it too (SPEC §9.4). A translated fn with `@ts(bigint)` takes and returns its integers and `Duration`s as TypeScript `bigint`s (§4.1).
A key read (CONFORMANCE.md §2.2) is one private helper per distinct value, path and form, named by the generator's plan: in a `baked` emit it reads the value through its accessor (Go `Get<V>().Find(k)` or a map's `Get(k)`, C++ `Get<V>().Find(k)` over §5.9's sorted constant keys, TypeScript `<v>.find(k)` or a map's `get(k)`) and signals `E4002` for a missing key. A `data` emit cannot hold it (`E8013` `tableRead`), nor a `types` emit (`E8014`); a baked emit whose `values` leaves the value out is `E8019` `UnselectedTableRead`.
Key-read helper names are plan names, reserved against parameters and locals; one spelled like a helper its body calls is `E8005` `derived` in C++ and TypeScript, escaped in Go.

```go
func (self *Potion) HealFor(missingHp int64) int64 { return potionHealFor(self.heal, missingHp) }
func potionHealFor(heal int64, missingHp int64) int64 { return min(heal, max(missingHp, 0)) }
```

A package-level translated fn without a structured parameter, whose result is no sized integer, `Duration` or optional of either, is public and pure at once (`func Foo(...)`, `Foo(...)`, `export function foo(...)`). Its `Float32` parameters and result are `float32` / `float` / `number` (CONFORMANCE.md §2.3). Parameter and return types, the checks made on entry and exit, and the checked helpers used for every operation are in CONFORMANCE.md §2–§3: every integer is `int64` / `int64_t` / `number`, a `Duration` its milliseconds, a `ref` result its key. Every package-level export fn returns its result as a getter of its type does (sized integers, Go `time.Duration`, C++ `std::chrono::milliseconds`), whatever its class (644): a translated one whose result is a sized integer, a `Duration` or an optional of either has a public function apart from its pure one, which takes the pure parameters unchanged and converts the result back after its exit check (Go `T(…)` and `rt.DurationFromMs`, C++ `static_cast<T>` and `std::chrono::milliseconds(…)`). A package-level fn's class so changes its API in three ways only: C++ loses `constexpr`; a C++ `String` result is a `std::string_view` from a lookup and a `std::string` from a translation; a Go `ref` result is the row from a baked lookup and the key from a translation. The public function of a method or of a function with a structured parameter also takes its parameters at their getter types and converts them: Go `time.Duration` arguments with `rt.DurationToMs`, sized integers widened, and converts its result back as a getter of its type returns it: Go results with `rt.DurationFromMs`.

**Statements** (CONFORMANCE.md §2.2, §2.5). A `let` is a local (Go `x := v`, C++ `const T x = v;`,
TypeScript `const x = v;`), a `var` a mutable one (Go `x := v`, C++ `T x = v;`, TypeScript `let x: T =
v;`, since an enum member alone would be typed `string`); a Go numeric literal initializer is typed (`var x int64 = 0`) and a C++ `String` local owns
its bytes. A written type and every assignment wrap the value in the type's checks, as a result's
exit does (CONFORMANCE.md §2.3). A written optional checked local (`Duration?`, a sized integer) checks its value where it is declared. A local nothing reads is marked read after its declaration: Go `_ =
x`, C++ `static_cast<void>(x);`, TypeScript `void x;`. A local whose target name is already taken gets a fresh name instead. TypeScript: `$<N><name>`
when the name is an input's, an enclosing local's, one the module has declared or writes inline
(`Math`, `String`), or one it declares later that a body may read (a package fn, an enum index; an
import alias is escaped as §3.4 says), since a declaration hides the outer name in its whole block, its own
initializer included. C++: `t<N>` when the initializer reads the name, or the name is one this
function's body writes unqualified or a plan name a body can write (§3.4). In Go an initializer reads the outer name by the
language's scope rule, and the name plan escapes a local that meets a package-level name.
TypeScript widens what its compiler would narrow: an operand of `===` or `!==` is written `(x as
T)` and a `switch` subject `x as T`, T being the value's declared TypeScript type, unless
TypeScript already types it as T (a call of a package fn, of a checked helper or of a built-in
other than `Float`, a `match` expression, a variant test). A literal operand stays bare unless the
other operand is a literal too, the left one then being widened; a literal `switch` subject is
always widened, and so is the subject of a variant test. So no comparison Canon accepts is `TS2367`
or `TS2678`. A `for` over
`a..b` evaluates `a` once, into a local unless it is a literal (a target may read a name in the
loop's initializer instead), then `b` once, into a local unless it is a literal of `..` (`a..=b`:
`rt.AddInt(b, 1)`, `canon::AddInt(b, 1)`, TypeScript `b + 1`, exact because a TypeScript `Int` is a
safe integer and a bound literal past that range is `E8101` (DECISIONS 541); a `@ts(bigint)`
function signals `E4101` as Go and C++ do), and loops `for i := lo; i < hi; i++`, `for (int64_t i = lo; i < hi; ++i)` (inside `if (canon::EvalSignals() == t<N>) { … }`, `t<N>` read
before the function's entry checks, so that a call that has signalled starts no loop, DECISIONS 586), `for (let
i = lo; i < hi; i++)`. A `for` over a list is Go `for x := range xs.All()`, C++ `for (const auto& x
: xs)`, TypeScript `for (const x of xs)`, a sized element widened as a read is. `continue` and
`break` are the target's, except a `break` with a `switch` between it and its loop: Go and
TypeScript `break loop<N>` with the label on the loop, C++ `goto loop<N>;` to `loop<N>:;` right
after it; only a loop such a jump targets is labelled, `<N>` counting from 1 in the function. A
`match` is a `switch` on the enum value, or on the case kind a variant read is passed as: one `case`
label per member or case an arm names (Go `case A, B:`), each C++ and TypeScript case body in braces
and closed by `break;` when it can complete normally (judged on the code written: in C++ a nested
`match` without `_` inside a loop completes after its `E8304`), the `_` arm as `default`. Without `_`, the
`default` signals `E8304` with ERRORS.md's message: Go `panic(&rt.EvalError{Code: "E8304", Message:
"…"})`; C++ `canon::OnEvalError("E8304", "…");`, then `return {};` when the `switch` is outside
every loop and each arm ends the function, else `break;`; TypeScript `canonFail("E8304", "…");`. A
`match` expression is the same `switch`: Go assigns a fresh local in each arm, C++ returns each arm
from `[&]() -> T { switch … }()`, TypeScript from `(($<N>m: X): T => { switch ($<N>m) { … } })(x)`.
A `match` on a `Bool` is an `if`. A `match` on an optional first tests presence (Go `if !xOk`, C++
`if (!x.has_value())`, TypeScript `if (x === null)`), runs the arm covering `none` or `_` when absent, and
otherwise switches on the value (C++ `*x`; TypeScript the subject written `x as T`, unless
TypeScript already types it T).
Each arm is written once (DECISIONS 653). A `match` on a `Bool` whose one arm covers both values is that arm, with no test. On an optional `Bool`, an arm that covers `none` and one value is the branch of a single `if` whose condition joins the presence test to the value: `_` (or `none`) with `false` is the `else` of Go `if xOk && x`, C++ `if (x && *x)`, TypeScript `if (x !== null && x)`; `_` (or `none`) with `true` is the `then` of Go `if !xOk || x`, C++ `if (!x || *x)`, TypeScript `if (x === null || x)`; the value is read only when present. An arm that covers `true` and `false` but not `none` is the branch the presence test alone leaves, and one arm covering all three values is written with no test. Three distinct arms keep the presence test first. A scrutinee that is no plain name is evaluated once, before any arm. An arm written with no test keeps the names of the locals its own block declares (a block nested in it stays a scope), except a name a parameter holds or the function declares more than once, which takes a fresh name `opt<N>` in every target. Generated text grows linearly with the nesting of `match`es.
TypeScript writes a `Let` in expression position (IMPLEMENTATION-PLAN
§4.5) as an arrow function called with the value, `((opt1: T): R => body)(value)`, and the checks of
a stored optional value that is not an identifier through one too, `(($0v: T | null): T | null =>
$0v === null ? null : <checks of $0v>)(value)`, so the value is evaluated once and checked only when
present. TypeScript temporaries are `$<N><role>` (`$1m`, `$1lo`,
`$1hi`): a `$` followed by a digit, which neither a Canon name nor a pure function's `$<name>`
holds.

**Self-evident conditions** (GEN-TAUTOLOGY). Canon accepts a condition its operands decide alone,
but the tools of §9 refuse it in the code written (`go vet`'s `bools` and `assign`, the C++ compilers'
`-Wtautological-compare`, `-Wtautological-overlap-compare`, `-Wtautological-negation-compare` and
`-Wself-assign`), so every target writes what it decides instead. A *plain read* is a parameter, a
local, a loop variable, an optional narrowed to its value, or a field of one of these, read without an
optional step or a call; a precomputed method read of `self` or of a structured parameter is one too, since
the pure function receives its stored value as a parameter (CONFORMANCE.md §2.3); a *fault-free* expression is a plain read, a literal, an enum member, or a
comparison, `not`, `and`, `or` or `if` expression of fault-free expressions, a presence test or a
variant test (`is`) of a plain read or of a read of `self` or a structured parameter (`o == none`,
`v is dot`), or an exact widening of a fault-free one (`Float(f32)`): nothing in it can signal, so dropping it
changes no result and no error, which stay the evaluator's. Two expressions are *the same* when they
are equal up to these folds, a comparison also up to its mirrored form (`x != 1` and `1 != x`). In
the body as written:

- A comparison (`== != < <= > >=`) of a fault-free expression with the same one, typed neither
  `Float` nor `Float32`, is `true` for `==`, `<=` and `>=` and `false` otherwise.
- A chain of one operator (`a or b or c`, read flat) drops an operand the same as an earlier one when
  every operand between them is fault-free; `e or not e` (either order) is `true` and `e and not e`
  is `false`, `e` fault-free.
- Two comparisons of one plain read `x` against literals or members, in one chain with only
  fault-free operands between them, decide it when their sets of values of `x` cover every value
  (an `or`, which is `true`) or share none (an `and`, which is `false`): with `==` and `!=` for any
  type (an `is` test reading as `==` on the case kind), and with every operator for an integer type, `Duration`, `Float`, `Float32` (whose values are
  never NaN: an operation that would give one is `E4104`, CONFORMANCE.md §3; `0.0` equals `-0.0`) or an
  enum compared by its order.
  The first of the two is written as that value, and every operand after it is dropped: the chain
  never evaluates them.
- A literal operand: `true or e` is `true`, `false and e` is `false`, `false or e` and `true and e`
  are `e`; with the literal on the right, `e or true` is `true` and `e and false` is `false` when `e` is
  fault-free, and `e or false` and `e and true` are always `e`.
- An assignment whose value is the same plain read as its target, or its target itself when that is
  an optional local (narrowed or not), is not written when it applies no check: the target has a
  written type its value was checked against when stored, or its type carries none (an assignment
  that checks, such as a `Duration` local without a written type, is written as its check, which no
  tool refuses, and may signal).

- A pair no fold decides but Clang's `-Wtautological-overlap-compare` misjudges (DECISIONS 701) is written so that it compiles: when the two operands of one `&&` (`||`) compare one parameter, read or local `x` of a float type with a negative literal `L` above the type's lowest value, one `x != L` (`x == L`) and the other true exactly for `x <= L` (`x > L`), C++ writes the second comparison's literal as `float{L}` or `double{L}`.

Folds apply innermost first and again over their own result, so one can make its parent fold; a
folded condition of an `if` or a `match` on a `Bool` keeps its branches, each written as before.

| Canon | Go | C++ | TS |
|---|---|---|---|
| record parameter `R` | `p *R` | `const R& p` | `p: R` |
| `R?` parameter | `p *R` (nil) | `const R* p` | `p: R \| null` |
| variant parameter `V` | `v *V` | `const V& v` | `v: V` |
| `T?` parameter (scalar) | `x T, xOk bool` | `std::optional<T>` | `T \| null` |
| `[T]` parameter | `rt.List[T]` | `const std::vector<T>&` | `ReadonlyArray<T>` |
| `T?` result | `(T, bool)` | `std::optional<T>` | `T \| null` |
| record result `R` | `*R` | `R` | `R`, frozen, its keys in the record's field order |
| `R?` result | `*R` | `std::optional<R>` | `R \| null` |

A method, a function with a structured parameter, or a package-level one whose result is a sized integer, a `Duration` or an optional of either, has a public function apart from its pure one
(Go pure `goLowerFirst(name)`, escaped with `_` like a local and also when it equals a name the Go conformance test binds around its call: `v`, `vectors`, `got`, `code`, `t`, `testing`; C++ `detail::<fn>`, TS `$<name>`).

### 5.11 Reloadable values: snapshot and store

C: `E8202` in `baked` and `types` (§8a.9); `data` mode has a snapshot and no store (the last item below, §8a.12).

All `@reload` values of a package's Go, C++ or C emit form **one snapshot** (RLD-01, SPEC §15.5):

```cpp
class PipelineSnapshot {
public:
    static std::shared_ptr<const PipelineSnapshot> Load(const std::string& dir, std::string& error);
    const Potions& GetPotions() const;          // one getter per @reload value
};
class PipelineStore {
public:
    static std::shared_ptr<const PipelineSnapshot> Current();  // atomic load; nullptr before the first Reload
    static bool Reload(const std::string& dir, std::string& error);
};
```

```go
type PipelineSnapshot struct{ /* … */ }
func (self *PipelineSnapshot) Potions() *Potions
func LoadPipelineSnapshot(dir string) (*PipelineSnapshot, error)
type PipelineStore struct{ /* atomic.Pointer[PipelineSnapshot] */ }
func (self *PipelineStore) Current() *PipelineSnapshot  // nil before the first Reload
func (self *PipelineStore) Reload(dir string) error
var Store PipelineStore
```

- `Load(dir)` reads, for each `@reload` value, `<dir>/<value>.cbin` (WIRE.md §8.6) under §5.9's R1-R6, the file's path naming it in messages, in one order in Go and C++: it reads and head-checks each file in turn, in the declaration order of the values, stopping at the first failure (an I/O failure or a head refusal); then it reads each file's rows in that order, checking each ref against its target's key column at the moment the ref is read (`noEntry` in decode order). A `@reload` value the package's `emit bin` does not write is WIRE.md's `E8153`.
- `Reload` builds the new snapshot beside the old one, then swaps it atomically
  (`canon::AtomicSharedPtr`, which uses `std::atomic<std::shared_ptr>` where available and the
  C++17 `std::atomic_load`/`std::atomic_store` otherwise; Go `atomic.Pointer`). On failure the
  current snapshot stays and the error is returned. The first load is also a `Reload`.
- References between values of one snapshot are resolved inside it; references to values outside
  it are keys (§5.8).
- `@reload` on a value emitted by a Go, C++ or C emit in `baked`, `embedded` or `types` mode is
  `E8202` (RLD-02). `@reload` on data whose type maps onto a legacy C++ struct in `fields` or
  `both` mode is `E8201`. TypeScript has no store in v0: `open<V>` is all it offers.
- **C** (DECISIONS 772). `pfx_Snapshot` holds one container per `@reload` value, and `pfx_SnapshotBytes` one `const uint8_t *<v>` and `size_t <v>_len` per value, both in declaration order (`<v>` the value's Canon name; `<v>`, and `<v>_len` as a whole, each escaped as CN-06 escapes a view member, so `new` gives `new_` and `new_len`; two equal member names are `E8005` `derived`). `bool pfx_Snapshot_Open(pfx_Snapshot *s, const pfx_SnapshotBytes *in, canon_bin_error *err)`, with `uint32_t *scratch, size_t scratch_bytes` before `err` where a value takes a scratch (§8a.12 CBR-08), opens the `@reload` values of a package's C `data` emit from the bytes its caller gives, in the order above (every head, then every file's rows, a ref into another value of the snapshot checked against its key column when read, `noEntry`); `err` names the value whose file failed; one scratch, sized by `bool pfx_Snapshot_ScratchSize(const pfx_SnapshotBytes *in, size_t *need, canon_bin_error *err)`, the largest of the values' needs, serves them in turn. `const pfx_<V> *pfx_Snapshot_<V>(const pfx_Snapshot *s)` gives a value's container. There is no store: the caller opens a new snapshot over new bytes and swaps its own pointer, keeping the old snapshot and its bytes while readers use them.

### 5.12 Runtime inputs

C: none (`E8019` `CInputField`, §8a.9).

Inputs are allowed only in records reachable from a single non-collection public value (LAY-04,
`E1903`, EVALUATION.md §11.1). Each input field has one runtime slot in the package.

```go
func LoadInputs() error                    // reads every input of the package; errors.Join of all failures
func (self *Gen) APIKey() (string, bool)   // input getter; panics with *rt.EvalError E8302 before LoadInputs
```

```cpp
bool LoadInputs(std::string& error);        // false: `error` lists every failure, one per line
const std::string* GetApiKey() const;       // before LoadInputs: canon::OnEvalError("E8302", …), then none
```

- `LoadInputs` must be called once at startup, before any getter of an input and before other
  threads read configuration. Calling it again re-reads the environment.
- An unset **or empty** variable is unset: an optional input becomes `none`; a required one is an
  error naming the variable.
- The text is read exactly as EVALUATION.md §11.3 says: integers as decimal digits with an
  optional leading `-` (no separator, no `0x`); `Float` as
  `-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?`, finite; `Bool` as `true`/`false`; `Duration` as a Canon
  duration literal (`1h30m`), optionally prefixed by `-`; `String` byte for byte, valid UTF-8; an
  enum by a member's wire value, exactly, retired members refused. `rt.ParseIntLiteral` and its
  siblings ([§6.3](#63-the-rt-package)) and the C++ template of [§7.7](#77-runtime-inputs)
  implement it.
- The field's own refinement is checked (EVALUATION.md §11.3): the implicit range of a sized type
  (a `Duration` beyond ±`DurationLimit` is not a valid literal), ranges, length in bytes, then every distinct pattern of its alias chain (TYPES.md §7.4; a repeated
  pattern is kept once), innermost first (alias-chain order), with search semantics (Go `regexp.MatchString`, C++ `MatchPattern`, §7.7; patterns are limited to the portable subset by
  `E1904`). The C++ loader never uses `std::regex`: ir compiles the pattern to its Thompson
  automaton over code points (the states of Go's own compiled program, `regexp/syntax`
  `Simplify` then `Compile`, reachable from its start, captures and no-ops dropped), which the
  `.gen.cpp` holds as a constant table `kPattern` (`kPattern2`, … for further patterns) in the
  variable's block; `MatchPattern` searches
  it with one set of states per position, iteratively, in memory proportional to the table and
  time linear in the text, decoding UTF-8 as Go does, so it accepts exactly the texts
  `regexp.MatchString` accepts, at any length. Go's `regexp` size limits, which `check` applies
  when it compiles the pattern, bound the table. `where` is never checked at runtime. A failed check is
  an error naming the variable.
- A TS emit whose package declares an input field is `E8104`: TypeScript has no environment to read an input from (SPEC §19.2). The way out is to keep the input fields in a package of their own that has no TS emit (DECISIONS 305, 414).

### 5.13 `types`-mode decoders

C: none (§8a.1).

`types` mode (EMT-05) emits the read-only types plus a public decoder per public record and
variant, for runtimes that keep reading their legacy file:

```go
func DecodeEventConfig(raw []byte) (*EventConfig, error)
```

```cpp
static std::optional<EventConfig> EventConfig::Decode(const nlohmann::json& v, std::string& error);
static std::optional<EventConfig> EventConfig::Decode(const nlohmann::ordered_json& v, std::string& error);
static std::optional<EventConfig> EventConfig::Parse(std::string_view text, std::string& error);
```

```ts
export function decodeEventConfig(json: unknown): EventConfig;
```

- The C++ `Decode` takes an already-parsed value. Handed an `nlohmann::json`, whose objects are ordered by key, a nested table or a map it decodes holds its entries in key byte order, not file order (the `data`-mode loader, which reads the text, keeps file order; DECISIONS 290). Handed an `nlohmann::ordered_json`, it holds them in the order that value holds, the file's for a value parsed from text, as `Parse` does (DECISIONS 437). `Parse` reads the text itself
  (`canon::json::ParseTextFile`, §7.5): file order, exact number tokens and the byte rules below
  (DECISIONS 361).
- A decoder reads the JSON that the `load` reads at that position (after `at:`), with WIRE.md's
  decode rules for sources: absent means the default, `null` or the `@json(none:)` value means
  `none`, units, `path`, `pairs`, tags and `inline` are applied. Unknown keys are ignored (the file
  may be read with `partial: true`). There is no `$schema`.
- **Invalid input.** A decoder fails on anything it cannot represent: invalid JSON, a wrong JSON
  kind, a missing required key, an unknown enum member or case tag, a number that does not fit the
  generated type (a sized integer's range, the `Duration` range, a duration that is not a whole
  number of milliseconds, a fraction for an integer), an incomplete or non-contiguous `pairs`
  slot, a value outside its range or length refinement (§5.15). It then returns **no value** and an error naming the JSON path of the first failure: Go
  `nil` and an `error`; C++ `std::nullopt` with `error` set; TS throws an `Error`. It never returns
  a partly filled value. A decoder that reads text (Go's, C++ `Parse`, TS `parse<T>`) also
  applies WIRE.md §3.1/§3.2's byte rules (UTF-8 and BOM, a repeated key, an unpaired surrogate,
  depth 512), a repeated key failing with `duplicate key` at its path in every target; C++
  `Decode` and TS `decode<T>`, handed a parsed value, cannot see a repeated key (the parser kept
  the last): `Parse` and `parse<T>` are the exact forms (DECISIONS 361). Every failure of a
  `types`-mode decoder, a byte rule's included, names a `$`-rooted path (`$.events[1].levelMax`,
  `$[0]`, `$` for the top level); a syntax error, which has no path, names its 0-based byte offset
  (`<T>: invalid JSON at byte 17`): the first byte that cannot continue a JSON document (a BOM
  counted), or the input's length when it ends too early (`{"d": ` is byte 6), the same in every
  target. The failure reported is the first in document order, whichever its kind (a syntax
  error, a repeated key, nesting past 512, invalid UTF-8, an unpaired surrogate): a repeated key
  before a later syntax error is the repeated key; nesting past 512 is the depth rule at the
  513th level, whatever depth the runtime's own parser allows. A failure's place is the byte at
  which it becomes certain (an invalid UTF-8 byte at itself, an unpaired surrogate where no pair
  can follow), even inside a string a later syntax error leaves unclosed; a repeated key is
  placed at its closing quote, since an unclosed key may still differ (`{"a": "\xff` is
  `$.a: not UTF-8`; `{"a":1,"a` is a syntax error); a `\u` escape counts once its four hex digits
  are read, so one cut short is a syntax error at the input's length (`{"a": "\udc` is byte 11).
  Within one string, invalid UTF-8 and an unpaired surrogate are ordered by the byte where each
  becomes certain too (`{"a": "\udc00\xff"}` is `$.a: unpaired surrogate`); when both become
  certain at one byte (`\ud800\xff`), the unpaired surrogate is reported, having started first.
  A number token valid by JSON is never a syntax error, whatever its size (`1e400`): under a field
  it is read or refused at its path as that field's type decides (a value out of a `Float64`'s
  range is `number out of range`), and under a key the decoder ignores it is accepted unread. Invalid UTF-8 inside a string names its
  path (`not UTF-8`; for a TypeScript decoder handed a string, a lone surrogate code unit is that
  case), outside a string it is a syntax error at its byte; a failure inside a key names the
  object's path; a repeated key names the object's path and the key's decoded text
  (`$.a.b`), written as is. `data`-mode readers read binary data files and refuse them with `E8154`'s texts (BINARY.md §6.5), not these. Only a public record or
  variant has a public decoder, and a public `@text` fn whose result (its non-optional type, for a
  maybe-file) is a map, a list or a keyed list: Go `func Decode<Fn>File(raw []byte) (<T>,
  error)`; C++ `std::optional<T> Decode<Fn>File(std::string_view text, std::string& error)` in
  the package namespace, which parses the text with `ParseTextFile` (file order, byte rules); TS
  `decode<Fn>File(json: unknown): T` and `parse<Fn>File(text: string): T`; `<T>` the target's type
  of the result, `<Fn>` the UpperCamel of the fn's name in the target without a final `File` (TS `items` and `itemsFile` both give `decodeItemsFile`: two such fns in one package are `E8005`, the way out `@go(name:)`, `@cpp(name:)` or `@ts(name:)` on one of them; DECISIONS 340, 363, 407). A decoder's errors name `<Fn>File`. A runtime reads a `@text` file through its result type
  only when
  that is a record or variant. It refuses a value outside its range or length refinement (§5.15) and checks no pattern, `where`, ref, key, check or presence of a dependent type's argument (`E3802`, which the binary readers refuse as `noneArg`; DECISIONS 696): the file is the one `canon check` validated (WIRE.md §5.13).
- **Failure texts.** Every decoder §5.15 lists but the binary `data` readers,
  writes a failure's text after its path in the same bytes in every target. The label before
  the path is the decoded type's name (or `<Fn>File`) in a `types`-mode decoder. One exception holds, the width of an
  integer:
  Go and C++ write `expected an integer from <lo> to <hi>`, or `expected an integer` where the
  range is `Int`'s; TypeScript writes `integer out of range`, `expected an integer`, `expected a
  non-negative integer` or, past a JavaScript number's exact range, `integer outside the
  TypeScript safe range`. A source-wire `Duration` is
  judged as a number first, then against the `Duration` range, then as a whole number of milliseconds
  (DECISIONS 699). The shared texts include:
  - `missing`: a key that must be present (a required field, a case tag, a `$<fn>` result, a
    lookup cell, a `@json(path:)` member, a data file's `rows` and a row's `$id`) is absent, at
    its path (`$.shape.kind: missing`);
  - `null`: a `null` where `none` is not accepted (WIRE.md §5.4, `E3315`): a field that is not
    optional, defaulted or not, a list element, a map value, a lookup cell, a `@json(path:)`
    intermediate, the top level (`$.tags[1]: null`);
  - `unknown value <wire>`: an enum string or a `@json(codes)` integer that no member has
    (`$.byRank.3: unknown value 3`); `unknown case <tag>`: a case tag that no case has
    (`$.shape.kind: unknown case square`);
  - `unknown bits 0x<hex>`: the bits of a `@json(bits)` integer that no member's code holds, in
    lowercase hex (`unknown bits 0x8`); an integer past 2^63 − 1 fails at its width (WIRE.md
    §5.3);
  - `expected a number that fits Float32`: a number past `Float32`'s range;
  - `expected a canonical decimal integer key`: an integer or `@json(codes)` map key not in
    WIRE.md §5.8's form (`01`, `-0`, `gold`, the empty key);
  - `expected true`: a `$retired` that is not `true` (WIRE.md §5.7);
  - `incomplete pairs slot`, `null in a pairs slot`, `pairs slot after an empty one`: at the
    slot's first key present (WIRE.md §5.14).

  A `@json(codes)` value reads its integer first: a non-integer, or one outside the code type's
  width, fails at the width before any code is looked up. A `@json(codes)` map key is first held
  to WIRE.md §5.8's canonical form (`$.byRank.gold: expected a canonical decimal integer key`, the
  empty key too), then to the width, then looked up. An integer map key is held to WIRE.md §5.8's canonical form first, then to its width (TypeScript: `integer outside the TypeScript safe range`), at the key's path.
- **Paths and order.** A member under key `k` is `<parent>.<k>`, the key written as is, the empty
  key included: `$.m.` for the key or a scalar value, `$.m..v` for a field of a record value,
  `$.m.[0]` for an element of a list value; `$.m` is the map itself. A map is decoded entry by
  entry, each key then its value (WIRE.md §5.8). For C++ `Decode` and TS `decode<T>`, handed a
  parsed value, "the first failure in document order" is the first in the order that value holds:
  key byte order for an `nlohmann::json` and the value's own order for an `nlohmann::ordered_json` in C++, JavaScript's own order in TS (integer-like keys first, [§8.1](#81-file)). A ref into another package's collection that the owner resolves (§2.8), whatever chain of ref keys it reads at its leaf, counts as a failure only for its outer ref, checked once where the C++ reader checks it: as it is read for a map key, after the object for a field. Go and C++ report the same first error (`TestTwoFaultsRun`).
- Defaults must be constant; a computed default (one that reads other fields, or the instance through
  its type's arguments, DECISIONS 282) in a type emitted in `types` mode is `E8014`, as
  are precomputed export fns and finite-parameter methods (there is no precomputed data to read).
  A `types` emit that reads a record of another package with a precomputed export fn is `E8014`
  too, as for its own: its reader has no data for the hook's stored result (§2.8, §5.14). In C++, a
  default holding a record, a variant, a non-empty table, or a list or map of them is built once, on
  first use, into a function-local `static const` by the statements a `baked` emit fills its data
  with (another package's record through its make hook, §5.14), and copied into each decoded value
  whose key is absent (DECISIONS 386).
- Refs are keys; table ids are strings, except a coded table's id (§5.3), the same in every mode, and a ref into another package's table that has an id enum, which is that enum, so a key naming no id is `unknown value <key>` even here (§5.8). A literal union over a ref (`ref items | "PENYA"`) is its
  string in every mode and target (§4.1): read unchecked, like every ref here; a `data` loader
  accepts one of the literals or checks the key as a plain ref (§5.8) (DECISIONS 387). In C++, a
  literal union over an enum of 8 or more members checks membership as `x != "<lit>" && … &&
  !<E>FromWire(x)` when the header already includes the enum's package, else one comparison per
  wire (DECISIONS 392).
  A `types`-mode decoder holds facts of the build that compiled it: its defaults, and its
  key-to-branch tables (§5.6), whose entries are data the fingerprint leaves out (FINGERPRINT.md §3).
  It is regenerated with the sources it reads; it has no `$schema` to refuse a file built from
  other data.
- Public decoders are API for runtimes only: another package's generated code never calls them,
  it reads this package's classes with its own readers ([§2.8](#28-cross-package-references)).

### 5.14 Make hooks

C: none; another package's records are stored in the holding package's own columns (§8a.5 CS-16).

Every `go` and `cpp` emit, in every mode but cpp `defines`, writes a **make hook** for each public
record, variant case and dependent-type branch of its package, used or not (DECISIONS 323). A hook
builds a value from its parts, without JSON and without any check; it is how the generated code of
another package builds this package's values ([§2.8](#28-cross-package-references)). Hooks are for
generated code, not public API ([§1.3](#13-stability)), like a default-constructed value
(DECISIONS 4). TypeScript writes no hook: an object literal is the value.

| Builds | Go | C++: static member of `detail::<P>Make` |
|---|---|---|
| record `T` | `func Make_<T>(…) <T>` | `static T T(…)` |
| variant `V`, case `c` | `func Make_<V>_<Case>(…) <V>` | `static V V_<Case>(…)` |
| case type of a case `c` with fields | `func MakeCase_<V>_<Case>(…) <V><Case>` | `static <V><Case> Case_<V>_<Case>(…)` |
| dependent type `D`, branch `b` | `func Make_<D>_<Branch>(v) <D>` | `static D D_<Branch>(v)` |
| entry of one of the package's tables, record `T` (a table value's or a `table` field's element) | `func MakeEntry_<T>(record <T>, id <T>ID, retired bool) <T>` | `static T Entry_<T>(T record, <T>Id id, bool retired)` |
| row type `<Element>Row` the package declares ([§5.9](#59-values-containers-and-accessors)) | `func Make_<Element>Row(record <pkg>.<T>, id <Element>ID, retired bool) <Element>Row` | `static <Element>Row <Element>Row(<T> record, <Element>Id id, bool retired)` |

- **Names.** `<T>`, `<V>` and `<D>` are the type's generated name in the target, its override
  included (§3.5); `<Case>` is the name its `As<Case>` uses (§5.5), `<Branch>` the name its
  `As<Branch>` uses (§5.6). Every case has a hook; every case with fields also has a **case-type hook**, which builds the case type alone (§5.5),
  so that a field typed as another package's case is built, not refused; `Make_<V>_<Case>` may
  call it. Every branch that is not `Never` has a hook. Every record that is the element of one
  of the package's tables (a table value or a `table` field) also has an **entry hook**, and every
  row type the package declares a hook, so that another package can build a record of this
  package that holds a table of either (Rows, below). The interior `_` keeps hook names apart
  from the UpperCamel names of §3.3; the name plan reserves them, written or not (Refs, below). A
  hook name equal to another generated name or override (`@go(name: "Make_Status")`) is `E8005`
  at the user's declaration whose name or override meets the hook's; two hooks of two user
  declarations that are equal (a type `A_B` beside a case `B` of a variant `A`) are `E8005` at the
  later declaration in source order (§3.5). `detail::<P>Make` is written, and its name reserved, even when it has no member.
- **Go parameters** are the getters' types, in getter order (§4, §5.4), never the id and retired
  flag of a row (Rows, below): each field gives its getter's
  type, two parameters, the value then its presence, for a getter that returns `(X, bool)`; a ref
  gives its key getter's type, and a ref into a define table also its value getter's (§5.8); a
  resolved getter gives no parameter (below); an input field, which is not stored (§5.12), gives
  none. Then each stored export fn gives its result: a precomputed fn its getter's type, a method
  with finite parameters its cells, in §5.10's domain order, as its storage holds them, a cell
  holding a resolved ref passed as its key and resolved by the hook (Refs, below); an optional
  result's cells as a values array `[N]X` and a presence array `[N]bool`, as an optional field
  passes value then presence, never the unexported pair struct its storage may use. A variant
  case and its case-type hook take parameters as a record does, fields then stored results; a
  case without fields and without stored results takes none (Go stores no result of a case
  without fields: `E8019` `FieldlessCaseExportFn`). A branch takes the value its
  `As<Branch>` returns, and a branch into a define table also its `As<Branch>Value`'s. A list, map
  or keyed list is of the owner's `rt` types ([§6.3](#63-the-rt-package)), which a caller in
  another package imports as `<gopkg>rt` ([§2.8](#28-cross-package-references)). Parameters are named
  as the storage they fill ([§6.1](#61-files-and-package)). A hook returns the value, not a
  pointer.
- **C++ parameters** are the class's fields then its stored results, in declaration order, each as the type it is stored as, an optional (§4.3) as `std::optional<T>`, except one held through `std::unique_ptr<T>` (§7.2), which stays `std::unique_ptr<T>`, passed by value and moved into place (an optional in `opt_t` through its setter, unconditionally, so `std::nullopt` stores `none`, §7.2); a resolved ref's pointer, which the hook fills, and a row's `id_` and `retired_` are not parameters.
  `detail::<P>Make` is a struct of static inline member functions, defined in the header after the
  records and variants (§2.7) and befriended by every class that has a hook (§7.2). Right after it come the
  constructors `<Class>::opt_t::opt_t()` of every class with an optional whose non-`none` default holds a record or
  a variant (or a list or map of them): each stores that default through its setter, built by these hooks, so the
  optional starts present (§5.4, §7.2). An optional whose default builds a record that has no hook in its mode (in
  `data` mode, a record whose loader resolves a ref, a ref into a table loaded at run time among the reasons) starts
  absent in a default-constructed value (§5.4's zeros: nothing could build it there), while every writer still sets
  it. Only the class's
  default constructor runs them: the hooks, `Build` and its
  rows, and the decoders construct through a private constructor taking `detail::<P>NoDefaults` (a tag per package, whose
  name is reserved whenever an optional's default holds a record, written or not, as `<P>Make`'s is),
  which skips them, since they set every optional themselves. A class of the package that holds
  such a class by value (a non-optional field, a non-optional precomputed result, a lookup's cells), and a variant
  whose first case is one, has that constructor too, and it builds those members through theirs; so a default that
  holds its own type, or a ref into the table being built, never re-enters itself, however deep it is held. Its members are
  named after the types they build, so every type it names is written fully qualified from the
  global namespace (`::sov::gen::Potion`), and §3.5's rule on a class member equal to a type the
  class body names does not apply to it.
- **Refs.** In a `baked` or `embedded` emit, a hook fills each resolved getter of the value it
  builds (§5.8) from the package's own data, looking the key up as `Get` or `Find` does. In a
  `data` or `types` emit, a record with a ref its `data` loader resolves inside its own values has
  no hook written (its name stays reserved); another package's use of it, directly or through a
  record that reaches it, is `E8019` `ForeignResolvedRef`, whose message names the way out (§2.8).
  Its entry hook is still written: only a use stage E refuses could call it. Whether the owner
  writes a hook is read from the owner's own plan, carried in its IR emit (`NoHook`, stage E), so
  an importer's decoded `@text` result (§5.13) is denied a decoder exactly when the hook is not
  written (DECISIONS 363).
- **Rows.** Only entry and row hooks take `id` and `retired`; a record's never does: a package fills its own rows' id and retired flag
  itself (`detail::<P>Access`, its loaders), and another package holds this package's records in
  its own row type ([§5.9](#59-values-containers-and-accessors)), so it never builds this
  package's rows. A record built by `Make_<T>` keeps the zero id and `false` in the id and retired
  getters it has as a row record of this package; the holder's row carries the row's. Where
  another package builds a record of this package holding one of this package's tables (a `table`
  field of its own records), it builds each entry with `Make_<T>`, then sets its id and retired
  flag with `MakeEntry_<T>` (C++ `Entry_<T>`), so no entry keeps a zero id.

### 5.15 Refinements at run time (DECISIONS 399, 400)

C: the bound constants of §8a.4 (CS-08).

**Checks.** Every decoder this document defines (`data` readers of binary data files and their snapshots, §5.9, §5.11, in BINARY.md §6.3's order; `types`-mode decoders, `Parse`, `parse<T>`, `Decode<Fn>File`, §5.13; TypeScript `open<V>`, §8.3; readers of other packages' classes, §2.8) refuses a value outside the range or length refinement of its type at its position (TYPES.md §7.4, an alias chain's ranges intersected): a record or case field, a list or keyed-list element, a map key or value, a dependent branch, a literal union's base (its literals pass), a stored `$` result or lookup cell, a `@json(pairs:)` or `@json(bits)` list, the rows of a data file's top-level list or keyed list, a `@text` result. It measures an integer of any width; a `Float`; a `Float32` as the binary32 value stored, compared in binary64 with its bound, itself a binary32 value (TYPES.md §7.4); a `Duration` in milliseconds after its unit; a `String` in UTF-8 bytes; a list, keyed list or map by element count. `none` and a default taken for an absent key are not checked; patterns, `where`, assets, refs and checks never run here. A refinement is judged after the value's own type rules (a width included) and, for a collection, after its elements, keys and duplicates; the first failure in decode order is reported (§5.13): `expected a value in <R>`, `expected a byte length in <R>` or `expected an element count in <R>`, `<R>` the refinement in Canon's text (`1..=120`, `0..1`, `..=8`, `1s..=1h`), the same bytes in every target (`Probe: $.tags[2]: expected a value in 0..=5`; `ItemsFile: $: expected an element count in ..=500`); a `@json(pairs:)` list, which has no key of its own, is named by its Canon field name (`Probe: $.slots: expected an element count in 1..=2`). An integer, `Duration` or length side the stored type already guarantees writes no comparison. Make hooks check nothing; `LoadInputs` keeps §5.12's checks.
A binary data reader (BINARY.md §6) checks the same refinements at the same positions, in
BINARY.md §6.3's order, and reports them as `E8154` `value`, `byteLength` or `elementCount`: the
file label, `byte` and the value's offset, its site (BINARY.md §6.5) and `<R>`
(`items.cbin: byte 5217: Item.level: expected a value in 1..=120; rebuild the data`). The width
exception of TypeScript in §5.13 does not apply: TypeScript checks a binary integer's range exactly
and then refuses one outside ±(2^53 − 1) at a position that is not `bigint` (`tsUnsafe`). The rows of
a data file's top-level list or keyed list are counted against its count refinement when the file
is opened, right after its head (BINARY.md §6.1), in every reader, the TypeScript one included
(`elementCount`, the site the value's name).

**Bound constants.** For every field of a record or variant case an emit writes, and every level of the field's type reached through list and keyed-list elements, map keys and map values (an optional and a literal union's base add no level; a named type or a dependent type's application, `HourlyTarget(e)`, ends the walk, while a dependent map is a map: it has its own count bounds and its value is walked), each finite side of the level's refinement is a constant: `Min` (lower bound), `Max` (upper, `..=`), `End` (upper, `..`); a length's are `LenMin`, `LenMax`, `LenEnd`; a level below the field prefixes `Elem`, `Key` or `Value` per step, outermost first. The value is the folded bound, never shifted or clamped.

| | Go | C++ | TS |
|---|---|---|---|
| name | `T_` + `<F>` + suffix (`Probe_LevelMin`) | `static constexpr` member `k` + `<F>` + suffix of class `T` (`Probe::kTagsLenMax`) | `export const T_` + `<F>` + suffix |
| Int bound, length | untyped constant | `int64_t` | `number`; at a `@ts(bigint)` position a `bigint`; an Int bound of a `number` position outside ±(2^53 − 1) is not written |
| Float bound (also of `Float32`) | `float64`; a `-0` bound is written `0` (a Go constant has no negative zero; `>=` and `<` agree under IEEE) | `double` | `number` |
| Duration bound | `N * time.Millisecond` | `std::chrono::milliseconds{N}` | `number` (ms) |

A `Float32` bound is the binary32 value of its constant (TYPES.md §7.4), written with the shortest binary64 digits that read back exactly (`0.05000000074505806`); `<R>` and the doc comments write it with the shortest binary32 digits (`0..=0.05`).

`T` is the record's or case type's name, `<F>` the field's getter name (C++: after `Get`; TS: UpperCamel of the property), overrides included: a C++ override that starts with `Get` loses it (`@cpp(name: "Getaway")` gives `kawayMin`), and a C++ ref field's is its resolved getter's (a field `items: [ref items](..=3)` gives `kItemsLenMax`, not `kItemsKeysLenMax`). Go writes them in one `const ( … )` block after the type's declaration, C++ at the start of the public members after `Decode`/`Parse`, TS after the interface; in field order, then level order, `Min` first; each with T19. Compare a `Float32` value with its bounds in binary64. The name plan reserves every name, written or not (`E8005`). Aliases (§4.4), values, constants, functions and dependent branches have none.

---

## 6. Go

### 6.1 Files and package

- `<gopkg>.gen.go` holds everything except the conformance test. Its package doc is the one line
  of §2.5.
- Receivers are named `self` (Canon reserves `self`, so it never collides with a parameter).
  Getters use pointer receivers; enums use value receivers.
- Field storage: unexported, lowerCamel of the field's effective name (its `@go(name:)` override
  when it has one, else its Canon name), escaped (§3.4). Storage the generator adds beside a field (a ref's keys) or for the record (`present_bits`) carries an interior `_` (`next_ids`), which
  lowerCamel never produces, so it cannot collide with a field. Records are held by value inside
  containers and by pointer where a getter returns `*T`.
- Storage: an optional field or optional precomputed result whose getter returns `(T, bool)` holds its value and one bit of the record's `present_bits [N]uint8` (N = ⌈such slots/8⌉; slot k's bit is `present_bits[k>>3]&(1<<(k&7))`, k counting such fields, then such results, each in declaration order); an optional record, variant, dependent value or resolved ref is a nil pointer when none. Members are written in four groups, by the alignment of their Go type (8, 4, 2, then 1 byte), each group in declaration order, so no member pads the record (another package's baked id of a table with no code, whose width the emit cannot see, is placed as 4 bytes, as in C++). The layout follows the same rule in every mode; a mode whose plan holds a different member for a slot (a ref held as a pointer in baked mode, as a key and a bit in data and types) numbers its bits over its own slots. Only make hooks and readers write it.
- `types`-mode decoders use `encoding/json` with generated wire structs whose fields are pointers, so a missing key is reported (`rt.Missing`) instead of silently read as zero. `data`-mode readers use `rt/bin.go` (§6.3) and nothing else.

### 6.2 Sample: `baked` table with lookups (teamboard, abridged)

```go
type StatusID struct{ position uint8 }

var (
	StatusIDOpen  = StatusID{0}
	StatusIDTaken = StatusID{1}
)

func (self StatusID) String() string
func (self StatusID) Position() int
func (self StatusID) MarshalText() ([]byte, error)
func (self *StatusID) UnmarshalText(text []byte) error
func ParseStatusID(key string) (StatusID, bool)

type Statuses struct{ rows []Status }

func (self *Statuses) Get(id StatusID) *Status { return &self.rows[id.Position()] }

type teamboardData struct {
	statuses      Statuses
	initialStatus *Status
}

var teamboardValues = sync.OnceValue(buildTeamboard) // builds rows, then links refs

func GetStatuses() *Statuses       { return &teamboardValues().statuses }
func GetInitialStatus() *Status    { return teamboardValues().initialStatus }
func GetInitialStatusID() StatusID { return teamboardValues().initialStatus.id }

var canTransitionTable = [6][6]bool{ /* row = from, column = to (DECISIONS 122) */ }

// CanTransition: sovcommon's CanTransition.
func CanTransition(from StatusID, to StatusID) bool {
	return canTransitionTable[from.Position()][to.Position()]
}
```

### 6.3 The `rt` package

Written to `<out>/rt/rt.go` for every Go emit (CG-09), whether or not the package uses it. It is
the only place generated Go code gets helpers from.

Its text is the embedded file `internal/gen/go/runtime/rt.go.txt`, written byte for byte; this section fixes its contract, not a listing (DECISIONS 415). Every `rt.<Name>` this specification names is exported by it. The areas: the version `Version`; read-only collections (`List`, `Map`, `KeyedList` and their `Make…`, `Ptr`; `Index`, a list's `xs[i]`, CONFORMANCE.md §3); bit functions, square root and integer power (`BitAnd` … `ShiftRight`, `SqrtFloat`, `PowFloat`, CONFORMANCE.md §3); the text of a template part (`FloatText`, `Float32Text`, `FixedText`, `IntText`, `HexText`, `FormatSpec`, `DurationText`: STDLIB.md §9.2, §9.3, §9.5; CONFORMANCE.md §3); evaluation errors (`EvalError`, `Fail`: translated code panics with `*EvalError`, DECISIONS 19; each Go output directory has its own `rt` package, so its `EvalError` is a type of its own; its method `CanonEvalCode() string` returns the code, so `interface{ CanonEvalCode() string }` recognises the `EvalError` of any directory (647)); the checked arithmetic, conversions and range and width checks of CONFORMANCE.md §3, each product rounded by an explicit `float64` conversion (CONFORMANCE.md §5); and, in a file of its own, `<out>/rt/bin.go`, written byte for byte from the embedded `internal/gen/go/runtime/bin.go.txt` by `data` emits only: the binary data reader (`ReadBinFile`, `OpenBin`, `BinFile`, `BinReader`), which checks BINARY.md §6 and §8 in their order, composes every multi-byte value with `binary.LittleEndian`, finds repeated keys by sorting, and refuses with `E8154`'s texts (ERRORS.md §1.6); runtime inputs (`Env`, the `Parse…Literal` readers, `InputError`, §5.12). `rt.Index` and `rt.MakeList` are public API, not only generated code's: a public Go signature takes a list as `rt.List[T]` (§5.10), which a caller builds with `rt.MakeList`.

---

## 7. C++

### 7.1 Files, namespaces, includes

- `<last>.gen.h` starts with `#pragma once`, as `<last>.defines.gen.h` does (§7.9; recent Source code's form, log-2026-09-24), then standard headers (sorted), then, in `types` mode, `<nlohmann/json_fwd.hpp>` (its own group) when the header declares a
decoder, then `"canon_runtime.h"` followed by the imported packages' headers (sorted), as §2.7 says. Runtime headers use version guards (`CANON_RUNTIME_RT_V1`), never `#pragma once`, so that identical copies from two output directories can meet in one translation unit; a copy of another text stops the compile there (§7.4).
- Everything is in the emit's `namespace` (C++17 nested form `namespace sov::gen {`). Internals are
  in `<namespace>::detail`; conformance entry points in `<namespace>::conformance`.
- The header declares; `.gen.cpp` defines loaders, accessors, lookup tables, baked data, enum and
  id-enum lookups (`ToName`, `ToWire`, `FromWire`, `FromCode` and an open enum's `IsKnown` and
  `ToCode`) with the tables they read (§5.2) and `detail::<P>Access`. Getters, `k<E>Members`,
  `detail::<E>Ordinal` (with its two arrays when the codes are not dense), an open enum's `ToWire`, pure translated functions and `baked` lookups with a constexpr
  scalar result (§5.10, DECISIONS 293) are inline in the header. A `data` emit's `.gen.cpp` includes `"canon_runtime_bin.h"`, a `types` emit's `"canon_runtime_json.h"`.
- Generated C++ never throws and never catches. It builds with exceptions disabled.

### 7.2 Classes

- Members are `f_`, private, initialized (`int64_t heal_ = 0;`). Storage is reference layout. Every optional field and optional precomputed result of a class (§4.3), except one held through `std::unique_ptr<T>` because `T` contains the enclosing class, is stored in the class's private nested class `opt_t`, member `opt`: per such value a member `<f>_` and one bit of `unsigned char presence[⌈n/8⌉]`, in declaration order; its only public members are `get_<f>() const`, which returns the class getter's type (§4.3) and which the getter returns, and `void set_<f>(std::optional<T> v)`, which stores `*v` and sets the bit when `v` holds a value, and stores `T{}` and clears the bit when it does not. Nothing else writes `opt_t`: the friends of a class (`detail::<P>Access`, `detail::<P>Make`, its decoders and readers) have no access to it but through its setters, which every writer calls for every optional it writes, absent ones included, so no generated code can store a value without its presence (DECISIONS 623). An optional whose default is not `none` starts present, and a writer given `none` for it stores `none`. The members of a class and of its `opt_t` are ordered by alignment (8, 4, 2, then 1 byte), declaration order within one alignment, `opt` first among the members of its own alignment. The names `opt` and `opt_t` are reserved in a class with such a member (`E8005`). Variants use `std::variant` of the case classes; keyed lists `canon::KeyedList`. An optional with a non-`none` literal default starts present through `presence`'s initialiser; one whose default holds a record or a variant starts present through a public constructor `opt_t()`, declared in `opt_t` and defined after `detail::<P>Make` (§5.14), which only the class's default constructor runs; every writer constructs through the private `detail::<P>NoDefaults` constructor, which skips it, as does every class that holds one by value (§5.14).
- Every class declares `friend struct detail::<P>Access;`. Every class that has a hook (§5.14:
  records, cases, variants, dependent types, rows) also declares `friend struct detail::<P>Make;`;
  containers, the snapshot and the store do not. In `types` mode, each public record and
  variant also has
  `bool detail::Decode(const nlohmann::json& v, canon::json::Decoder& dec, T& out);`, declared in
  the header and befriended by `T`; another package never calls it: it reads `T` with its own
  reader and builds it through `<P>Make` (§2.8, DECISIONS 323).
  A `types`-mode decoder that builds a record or variant default (§5.13, DECISIONS 386) is also
  befriended by every class of the package whose members that default writes, as a `pairs`
  parent's decoder is by its slot record.
- In `data` mode `detail::<P>Access` holds the readers: `static bool Read<T>(canon::bin::Cursor& c, T& out)` per class this package reads, another package's through its reader that builds the value with `detail::<Owner>Make` (§2.8).
- A row of another package's record (§5.9) is a class of the holding package, derived publicly
  from that record's class, with its own `id_` and `retired_`.
- In `types` mode, the public `static std::optional<T> T::Decode(const nlohmann::json&,
  std::string& error)` wraps it.

### 7.3 Sample: `baked` table (resource.vocab, abridged)

```cpp
/// The key of an entry of eventTypes.
enum class EventTypeId : uint8_t { COMBAT_KILL_MONSTER, ECONOMY_DROP_ITEM /* … */ };
std::string_view ToWire(EventTypeId v);
std::optional<EventTypeId> EventTypeIdFromWire(std::string_view key);

class EventType {
public:
    EventTypeId GetId() const { return id_; }
    bool GetRetired() const { return retired_; }
    /// Stored in the database: never renumbered, never reused (`@stable`).
    uint16_t GetCode() const { return code_; }
    const std::string& GetDisplay() const { return display_; }
    ParamKind GetParam() const { return param_; }
    /// Compile flag the event only exists under.
    const std::string* GetFlag() const { return opt.get_flag(); }
private:
    friend struct detail::VocabAccess;
    class opt_t {
    public:
        const std::string* get_flag() const { return (presence[0] & 0x01u) != 0 ? &flag_ : nullptr; }
        void set_flag(std::optional<std::string> v) { if (v) { flag_ = std::move(*v); presence[0] |= 0x01u; } else { flag_ = std::string(); presence[0] &= static_cast<unsigned char>(~0x01u); } }
    private:
        std::string flag_;
        unsigned char presence[1] = {};
    };
    opt_t opt;
    std::string display_;
    uint16_t code_ = 0;
    EventTypeId id_{};
    bool retired_ = false;
    ParamKind param_{};
};

class EventTypes {
public:
    size_t Len() const;
    const EventType& At(size_t i) const;
    const std::vector<EventType>& All() const;
    const EventType& Get(EventTypeId id) const;
    const EventType* Find(std::string_view id) const;
    const EventType* FindByCode(uint16_t code) const;
private:
    friend struct detail::VocabAccess;
    std::vector<EventType> rows_;
};

const EventTypes& GetEventTypes();

// vocab.gen.cpp
namespace detail {
struct VocabAccess {
    struct Data { EventTypes eventTypes; };
    static Data Build();                      // fills rows_
    static const Data& Get() { static const Data data = Build(); return data; }
};
}  // namespace detail
const EventTypes& GetEventTypes() { return detail::VocabAccess::Get().eventTypes; }
```

`Build` compiles in bounded memory whatever the data size (DECISIONS 392): a list or map of 8 or
more elements is copied from a `kBulk<N>` constant array (strings as sized `std::string_view`), a
container of 8 or more of the package's own rows fills by column (one loop over per-member arrays;
members no array holds keep per-row statements), and a body longer than 1,000 lines is cut between top-level statements into `static void Build<N>(Data& d)` parts of at most 1,000 lines that `Build` calls in order (§2.11). A container's `Find` and `FindBy<F>` read their keys from sorted constant arrays of `.gen.cpp` (§5.9), so `Build` copies no key.

### 7.4 `canon_runtime.h`

Written to every C++ output directory. Its names are in the inline namespace `rt_v1_<stamp>` of namespace `canon`, so code uses `canon::FlatMap`. It holds the evaluation-error handler of DECISIONS 19, the checked arithmetic of CONFORMANCE.md §3, the float-exactness guards and environment check of CONFORMANCE.md §5, the template text of STDLIB.md §9, the read-only containers and the atomic snapshot pointer.

**Stamp** (DECISIONS 436). The listing below, like the embedded texts of `canon_runtime_json.h` (§7.5) and `canon_runtime_bin.h` (§7.5a), writes `@CANON_STAMP@` where the stamp goes; `canon` writes each with every `@CANON_STAMP@` replaced by the stamp: the first 12 lowercase hexadecimal digits of the SHA-256 of the three texts as embedded, `canon_runtime.h`'s bytes, then `canon_runtime_json.h`'s, then `canon_runtime_bin.h`'s. Every copy one compiler writes holds the same stamp; any change to any of the texts, additive or not, gives another.
- Identical copies from two output directories meet in one translation unit: the guard keeps the first.
- A copy included after a copy of another stamp stops the compile with its `#error`, whichever names the translation unit uses. The way out is to regenerate every C++ output directory with the same canon.
- Copies of two stamps linked into one program, in translation units that never include both, share no symbol, so they cannot break the one-definition rule. Each keeps its own evaluation-error handler: `SetEvalErrorHandler` sets the handler of the copy its translation unit includes.
- The guard names and the check before each guard are fixed for `rt_v1`; changing them is `rt_v2`.

```cpp
// GENERATED by canon: C++ runtime rt_v1. DO NOT EDIT.
#if defined(CANON_RUNTIME_RT_V1) && !defined(CANON_RUNTIME_RT_V1_@CANON_STAMP@)
#error "canon: a different canon_runtime.h is already included in this translation unit; regenerate every C++ output with the same canon"
#endif
#ifndef CANON_RUNTIME_RT_V1
#define CANON_RUNTIME_RT_V1
#define CANON_RUNTIME_RT_V1_@CANON_STAMP@

#include <algorithm>
#include <atomic>
#include <cfloat>
#include <charconv>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <limits>
#include <memory>
#include <string>
#include <string_view>
#include <type_traits>
#include <utility>
#include <vector>

// Float exactness (CONFORMANCE.md §5): a build option that relaxes IEEE arithmetic changes results.
#if defined(__FAST_MATH__) || (defined(__FINITE_MATH_ONLY__) && __FINITE_MATH_ONLY__) || \
    defined(__ASSOCIATIVE_MATH__) || defined(__RECIPROCAL_MATH__) || defined(__NO_SIGNED_ZEROS__) || \
    defined(_M_FP_FAST)
#error "canon: generated code needs IEEE floating point (CONFORMANCE.md, Float exactness): build it without -ffast-math, -Ofast, -funsafe-math-optimizations, -ffinite-math-only, -fassociative-math, -freciprocal-math, -fno-signed-zeros or /fp:fast"
#endif
#if (defined(FLT_EVAL_METHOD) && (FLT_EVAL_METHOD < 0 || FLT_EVAL_METHOD > 1)) || (defined(_M_IX86_FP) && _M_IX86_FP < 2)
#error "canon: generated code needs double arithmetic without excess precision (CONFORMANCE.md, Float exactness): on 32-bit x86, build with -msse2 -mfpmath=sse or /arch:SSE2"
#endif

namespace canon {
inline namespace rt_v1_@CANON_STAMP@ {
#if defined(__clang__)
#pragma float_control(precise, on, push)  // CONFORMANCE.md §5: no unannounced relaxation reaches these helpers
#endif

namespace json {
class Decoder;  // canon_runtime_json.h
}  // namespace json

// ---------------------------------------------------------------------------
// Evaluation errors (DECISIONS 19). Generated code never throws.
// ---------------------------------------------------------------------------

/// Called when translated code hits an error the Canon evaluator would report
/// (overflow, division by zero, ...). `code` is the Canon diagnostic code ("E4101");
/// both views point to string literals.
using EvalErrorHandler = void (*)(std::string_view code, std::string_view message);

namespace detail {
inline void DefaultEvalErrorHandler(std::string_view code, std::string_view message) {
    std::fprintf(stderr, "canon: evaluation error %.*s: %.*s\n", static_cast<int>(code.size()),
                 code.data(), static_cast<int>(message.size()), message.data());
    std::fflush(stderr);
    std::abort();
}
inline std::atomic<EvalErrorHandler> g_evalErrorHandler{&DefaultEvalErrorHandler};
/// Errors reported on this thread so far (DECISIONS 586).
inline thread_local std::uint64_t g_evalSignals = 0;
}  // namespace detail

/// The number of errors reported on this thread so far. A translated function with a loop reads it
/// on entry and again before each loop: once an error was reported and its handler returned, the
/// call starts no loop (CONFORMANCE.md §2.5).
inline std::uint64_t EvalSignals() noexcept { return detail::g_evalSignals; }

/// Replaces the handler and returns the previous one. nullptr restores the default,
/// which prints the error to stderr and calls std::abort().
inline EvalErrorHandler SetEvalErrorHandler(EvalErrorHandler handler) noexcept {
    return detail::g_evalErrorHandler.exchange(handler != nullptr ? handler
                                                                  : &detail::DefaultEvalErrorHandler);
}

/// Reports an evaluation error. If the handler returns, the helper that called it
/// returns 0 (or 0.0) and the translated function carries on with that value.
inline void OnEvalError(std::string_view code, std::string_view message) {
    ++detail::g_evalSignals;
    detail::g_evalErrorHandler.load()(code, message);
}

// ---------------------------------------------------------------------------
// Checked arithmetic (CONFORMANCE.md §3). Int is int64_t, Float is double,
// Duration is int64_t milliseconds.
// ---------------------------------------------------------------------------

inline constexpr int64_t kIntMin = (std::numeric_limits<int64_t>::min)();
inline constexpr int64_t kIntMax = (std::numeric_limits<int64_t>::max)();

inline int64_t AddInt(int64_t a, int64_t b) {
    if ((b > 0 && a > kIntMax - b) || (b < 0 && a < kIntMin - b)) {
        OnEvalError("E4101", "integer overflow in +");
        return 0;
    }
    return a + b;
}

inline int64_t SubInt(int64_t a, int64_t b) {
    if ((b < 0 && a > kIntMax + b) || (b > 0 && a < kIntMin + b)) {
        OnEvalError("E4101", "integer overflow in -");
        return 0;
    }
    return a - b;
}

inline int64_t MulInt(int64_t a, int64_t b) {
    bool overflow;
    if (a > 0) {
        overflow = b > 0 ? a > kIntMax / b : b < kIntMin / a;
    } else {
        overflow = b > 0 ? a < kIntMin / b : (a != 0 && b < kIntMax / a);
    }
    if (overflow) {
        OnEvalError("E4101", "integer overflow in *");
        return 0;
    }
    return a * b;
}

inline int64_t DivInt(int64_t a, int64_t b) {
    if (b == 0) {
        OnEvalError("E4102", "integer division by zero");
        return 0;
    }
    if (a == kIntMin && b == -1) {
        OnEvalError("E4101", "integer overflow in /");
        return 0;
    }
    return a / b;
}

inline int64_t ModInt(int64_t a, int64_t b) {
    if (b == 0) {
        OnEvalError("E4102", "integer division by zero in %");
        return 0;
    }
    if (b == -1) return 0;
    return a % b;
}

inline int64_t NegInt(int64_t a) {
    if (a == kIntMin) {
        OnEvalError("E4101", "integer overflow in unary -");
        return 0;
    }
    return -a;
}

inline int64_t AbsInt(int64_t a) {
    if (a == kIntMin) {
        OnEvalError("E4101", "integer overflow in abs");
        return 0;
    }
    return a < 0 ? -a : a;
}

inline int64_t MinInt(int64_t a, int64_t b) { return (std::min)(a, b); }
inline int64_t MaxInt(int64_t a, int64_t b) { return (std::max)(a, b); }

inline int64_t ClampInt(int64_t x, int64_t lo, int64_t hi) {
    if (lo > hi) {
        OnEvalError("E4108", "clamp with lo > hi");
        return 0;
    }
    return x < lo ? lo : (x > hi ? hi : x);
}

/// Any Float operation whose result is NaN or infinite is E4104.
inline double CheckFloat(double x) {
    if (!std::isfinite(x)) {
        OnEvalError("E4104", "float result is not finite");
        return 0.0;
    }
    return x;
}

inline double AddFloat(double a, double b) { return CheckFloat(a + b); }
inline double SubFloat(double a, double b) { return CheckFloat(a - b); }
/// The product is stored before any other use, so no compiler or flag can fuse it into a sum (CONFORMANCE.md §5).
inline double MulFloat(double a, double b) {
    volatile double product = a * b;
    return CheckFloat(product);
}
/// A zero divisor is E4104 before the division, which C++ leaves undefined.
inline double DivFloat(double a, double b) {
    if (b == 0.0) {
        OnEvalError("E4104", "float result is not finite");
        return 0.0;
    }
    return CheckFloat(a / b);
}
inline double ModFloat(double a, double b) { return CheckFloat(std::fmod(a, b)); }
inline double NegFloat(double a) { return -a; }
inline double AbsFloat(double a) { return std::fabs(a); }

/// min and max order -0.0 before +0.0 (IEEE 754-2019 minimum and maximum).
inline double MinFloat(double a, double b) {
    if (a < b) return a;
    if (b < a) return b;
    return std::signbit(a) ? a : b;
}

inline double MaxFloat(double a, double b) {
    if (a > b) return a;
    if (b > a) return b;
    return std::signbit(a) ? b : a;
}

inline double ClampFloat(double x, double lo, double hi) {
    if (lo > hi) {
        OnEvalError("E4108", "clamp with lo > hi");
        return 0.0;
    }
    return MinFloat(MaxFloat(x, lo), hi);
}

inline double IntToFloat(int64_t i) { return static_cast<double>(i); }

/// Int(f): truncates toward zero; E4103 when the result does not fit.
inline int64_t FloatToInt(double f) {
    if (!(f >= -9223372036854775808.0 && f < 9223372036854775808.0)) {
        OnEvalError("E4103", "float out of the Int range");
        return 0;
    }
    return static_cast<int64_t>(f);
}

inline int64_t FloorFloat(double f) { return FloatToInt(std::floor(f)); }
inline int64_t CeilFloat(double f) { return FloatToInt(std::ceil(f)); }
/// Rounds half away from zero.
inline int64_t RoundFloat(double f) { return FloatToInt(std::round(f)); }

/// The square root, correctly rounded; a negative argument is E4104.
inline double SqrtFloat(double x) { return CheckFloat(std::sqrt(x)); }

/// pow(x, n) with an Int exponent (STDLIB.md §2.2): over the bits of |n| from the lowest,
/// r *= b on a set bit and b *= b while bits remain, then 1 / r when n < 0; E4104 when the
/// result is not finite.
inline double PowFloat(double x, int64_t n) {
    uint64_t m = n < 0 ? 0 - static_cast<uint64_t>(n) : static_cast<uint64_t>(n);
    volatile double r = 1.0;
    volatile double b = x;
    while (m != 0) {
        if ((m & 1) != 0) r = r * b;
        m >>= 1;
        if (m != 0) b = b * b;
    }
    if (n < 0) {
        if (r == 0.0) {
            OnEvalError("E4104", "float result is not finite");
            return 0.0;
        }
        r = 1.0 / r;
    }
    return CheckFloat(r);
}

namespace detail {
/// The int64_t whose two's complement pattern is u: defined for every u in C++17, which a cast is not.
inline int64_t FromBits(uint64_t u) {
    return u <= static_cast<uint64_t>(kIntMax) ? static_cast<int64_t>(u) : -static_cast<int64_t>(~u) - 1;
}
/// A shift count outside 0..63 is E4109.
inline bool ShiftCount(int64_t n) {
    if (n < 0 || n > 63) {
        OnEvalError("E4109", "shift count outside 0..63");
        return false;
    }
    return true;
}
}  // namespace detail

/// Bit operations on the 64-bit two's complement pattern (STDLIB.md §2.5), through uint64_t:
/// no undefined or implementation-defined behaviour in C++17.
inline int64_t BitAnd(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) & static_cast<uint64_t>(b)); }
inline int64_t BitOr(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) | static_cast<uint64_t>(b)); }
inline int64_t BitXor(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) ^ static_cast<uint64_t>(b)); }
inline int64_t BitNot(int64_t a) { return detail::FromBits(~static_cast<uint64_t>(a)); }
/// Drops the bits moved past bit 63.
inline int64_t ShiftLeft(int64_t a, int64_t n) {
    if (!detail::ShiftCount(n)) return 0;
    return detail::FromBits(static_cast<uint64_t>(a) << n);
}
/// Arithmetic: copies of bit 63 enter at the top.
inline int64_t ShiftRight(int64_t a, int64_t n) {
    if (!detail::ShiftCount(n)) return 0;
    const uint64_t u = static_cast<uint64_t>(a);
    return a < 0 ? detail::FromBits(~(~u >> n)) : static_cast<int64_t>(u >> n);
}

/// Duration / Duration is a Float; a zero divisor is E4102.
inline double DivDuration(int64_t a, int64_t b) {
    if (b == 0) {
        OnEvalError("E4102", "duration division by zero");
        return 0.0;
    }
    return CheckFloat(static_cast<double>(a) / static_cast<double>(b));
}

/// Range refinement of a parameter or a return value (lo and hi inclusive): E3204.
inline int64_t CheckIntRange(int64_t v, int64_t lo, int64_t hi) {
    if (v < lo || v > hi) {
        OnEvalError("E3204", "value outside its refinement range");
        return 0;
    }
    return v;
}

inline double CheckFloatRange(double v, double lo, double hi) {
    if (v < lo || v > hi) {
        OnEvalError("E3204", "value outside its refinement range");
        return 0.0;
    }
    return v;
}

/// Range of a sized integer type (Int8 ... UInt64) of a parameter or a return value: E3201.
inline int64_t CheckIntWidth(int64_t v, int64_t lo, int64_t hi) {
    if (v < lo || v > hi) {
        OnEvalError("E3201", "value does not fit its sized integer type");
        return 0;
    }
    return v;
}

inline void KeyNotFound() { OnEvalError("E4002", "no element at that index or key"); }
inline void RangeFault() { OnEvalError("E3204", "value outside its refinement range"); }
inline void WidthFault() { OnEvalError("E3201", "value does not fit its sized integer type"); }

/// xs[i] (STDLIB.md §4.1): element i, counted from the end when i < 0; E4002 unless -len <= i < len,
/// and then, if the handler returns, a value-initialised element. A `const T&`, or a `bool` for a
/// std::vector<bool>, whose elements are bits.
template <class T>
std::conditional_t<std::is_same_v<T, bool>, bool, const T&> At(const std::vector<T>& xs, int64_t i) {
    const int64_t n = static_cast<int64_t>(xs.size());
    if (i < -n || i >= n) {
        KeyNotFound();
        static const T zero{};
        return zero;
    }
    return xs[static_cast<size_t>(i < 0 ? i + n : i)];
}

/// Stores a Float into a Float32, rounding to nearest-even; overflow is E3202.
inline float ToFloat32(double v) {
    if (std::fabs(v) >= 3.4028235677973366e+38) {
        OnEvalError("E3202", "value overflows Float32");
        return 0.0f;
    }
    return static_cast<float>(v);
}

inline float Float32Of(double x) {
    if (!(std::fabs(x) < 3.4028235677973366e+38)) {
        OnEvalError("E4104", "float result is not finite");
        return 0.0f;
    }
    return static_cast<float>(x);
}
inline float AddF32(float a, float b) { return Float32Of(static_cast<double>(a) + static_cast<double>(b)); }
inline float SubF32(float a, float b) { return Float32Of(static_cast<double>(a) - static_cast<double>(b)); }
/// The product is stored before any other use, so no compiler or flag can fuse it into a sum (CONFORMANCE.md §5).
inline float MulF32(float a, float b) {
    volatile double product = static_cast<double>(a) * static_cast<double>(b);
    return Float32Of(product);
}
inline float DivF32(float a, float b) {
    if (b == 0.0f) {
        OnEvalError("E4104", "float result is not finite");
        return 0.0f;
    }
    return Float32Of(static_cast<double>(a) / static_cast<double>(b));
}
inline float CheckF32Arg(float v) {
    if (!std::isfinite(v)) {
        OnEvalError("E4104", "float result is not finite");
        return 0.0f;
    }
    return v;
}

/// A Float argument that is NaN or infinite is E4104 on entry.
inline double CheckFloatArg(double v) { return CheckFloat(v); }

/// The first way the floating-point environment of this program breaks Canon's exactness (CONFORMANCE.md §5), or
/// nullptr. Every C++ conformance run calls it first.
inline const char* FloatEnvironmentFault() {
    volatile double one = 1.0, halfUlp = 0x1p-53, threeQuarterUlp = 0x1.8p-53, smallest = 0x1p-1074, x = 0.4;
    if (one + halfUlp != 1.0 || one + threeQuarterUlp != 0x1.0000000000001p0) return "rounding is not to nearest, ties to even";
    if (smallest * 2.0 == 0.0) return "subnormal numbers are flushed to zero";
    // A parameter's entry checks, then a product into a sum: the shape a compiler most readily fuses.
    if (AddFloat(MulFloat(CheckFloatRange(CheckFloatArg(x), 0.0, 100.0), 1.1), 0.3) != 0.74) return "a product is fused into a sum";
    return nullptr;
}

// ---------------------------------------------------------------------------
// Template text (STDLIB.md §9). The function templates are instantiated only where a translated template
// writes a Float: they need floating-point std::to_chars.
// ---------------------------------------------------------------------------

namespace detail {
/// Places the digits d of a value d × 10^(n − |d|) as ECMAScript Number::toString does (STDLIB.md §9.2).
inline std::string FloatLayout(std::string_view d, int n) {
    const int k = static_cast<int>(d.size());
    std::string out;
    if (k <= n && n <= 21) return out.append(d).append(static_cast<size_t>(n - k), '0');
    if (0 < n && n <= 21) return out.append(d.substr(0, static_cast<size_t>(n))).append(1, '.').append(d.substr(static_cast<size_t>(n)));
    if (-6 < n && n <= 0) return out.append("0.").append(static_cast<size_t>(-n), '0').append(d);
    out.append(d.substr(0, 1));
    if (k > 1) out.append(1, '.').append(d.substr(1));
    const int e = n - 1;
    return out.append(e < 0 ? "e-" : "e+").append(std::to_string(e < 0 ? -e : e));
}
/// a > 0 is an odd multiple of 2^-(n+1): its n-decimal rounding is an exact tie.
inline bool FixedTie(double a, int n) {
    int e = 0;
    uint64_t m = static_cast<uint64_t>(std::ldexp(std::frexp(a, &e), 53));
    e -= 53;
    while (m % 2 == 0) { m /= 2; ++e; }
    return e == -(n + 1);
}
/// Adds one unit in the last place of the decimal magnitude s.
inline void RoundUp(std::string& s) {
    for (size_t i = s.size(); i-- > 0;) {
        if (s[i] == '.') continue;
        if (s[i] != '9') { ++s[i]; return; }
        s[i] = '0';
    }
    s.insert(0, 1, '1');
}
inline bool AllZero(std::string_view s) { return s.find_first_not_of("0.,") == std::string_view::npos; }
}  // namespace detail

#if defined(__cpp_lib_to_chars) || (defined(_LIBCPP_VERSION) && _LIBCPP_VERSION >= 14000) || (defined(_MSC_VER) && _MSC_VER >= 1924)
inline constexpr bool kFloatToChars = true;
/// The canonical text of a Float (F double) or a Float32 (F float): shortest digits, ECMAScript layout (§9.1, §9.2).
template <class F>
std::string FloatText(F x) {
    if (x == 0) return "0";
    char buf[64];
    const auto r = std::to_chars(buf, buf + sizeof buf, x < 0 ? -x : x, std::chars_format::scientific);
    const std::string_view s(buf, static_cast<size_t>(r.ptr - buf));
    const size_t ep = s.find('e');
    std::string digits(s.substr(0, 1));
    if (ep > 1) digits.append(s.substr(2, ep - 2));
    int e = 0;
    std::from_chars(s.data() + ep + (s[ep + 1] == '+' ? 2 : 1), s.data() + s.size(), e);
    return (x < 0 ? "-" : "") + detail::FloatLayout(digits, e + 1);
}

/// x with exactly n decimals, rounded from its exact binary value, ties away from zero (§9.5).
template <class F>
std::string FixedText(F x, int n) {
    const F a = std::fabs(x);          // fabs: to_chars prints -0's sign
    char buf[400];                      // MaxFloat64 with 21 decimals is 331 chars
    std::string s;
    if (a != 0 && detail::FixedTie(static_cast<double>(a), n)) {
        const auto r = std::to_chars(buf, buf + sizeof buf, a, std::chars_format::fixed, n + 1);
        s.assign(buf, static_cast<size_t>(r.ptr - buf) - (n == 0 ? 2 : 1));
        detail::RoundUp(s);
    } else {
        const auto r = std::to_chars(buf, buf + sizeof buf, a, std::chars_format::fixed, n);
        s.assign(buf, static_cast<size_t>(r.ptr - buf));
    }
    return x < 0 && !detail::AllZero(s) ? "-" + s : s;
}
#else
inline constexpr bool kFloatToChars = false;
template <class F> std::string FloatText(F) {
    static_assert(sizeof(F) == 0, "canon: a Float in a translated template needs floating-point std::to_chars (libstdc++ 11, libc++ 14, MSVC 19.24): use a newer standard library, or keep Floats out of translated templates");
    return {};
}
template <class F> std::string FixedText(F, int) {
    static_assert(sizeof(F) == 0, "canon: a Float in a translated template needs floating-point std::to_chars (libstdc++ 11, libc++ 14, MSVC 19.24): use a newer standard library, or keep Floats out of translated templates");
    return {};
}
#endif

/// An Int with n decimals (STDLIB.md §9.5): its decimal digits, then `.` and n zeros when n > 0.
inline std::string IntText(int64_t v, int n) {
    std::string s = std::to_string(v);
    if (n > 0) s.append(1, '.').append(static_cast<size_t>(n), '0');
    return s;
}
/// The sign and the hexadecimal magnitude of an Int, never a two's complement (STDLIB.md §9.5).
inline std::string HexText(int64_t v, bool upper) {
    char buf[24];
    const auto r = std::to_chars(buf, buf + sizeof buf, v, 16);
    std::string s(buf, static_cast<size_t>(r.ptr - buf));
    for (size_t i = 0; upper ? i < s.size() : false; ++i)
        if (s[i] >= 'a' ? s[i] <= 'f' : false) s[i] = static_cast<char>(s[i] - 'a' + 'A');
    return s;
}
/// Steps 2-4 of STDLIB.md §9.5 on a digits text: `,`, the sign (`+` when plus), then padding to width.
inline std::string FormatSpec(std::string text, bool plus, bool comma, bool zero, int width) {
    const bool neg = !text.empty() ? text[0] == '-' : false;
    std::string digits = neg ? text.substr(1) : text;
    if (comma ? digits.find('e') == std::string::npos : false) {
        const size_t dot = (std::min)(digits.find('.'), digits.size());
        for (size_t i = dot; i > 3; i -= 3) digits.insert(i - 3, 1, ',');
    }
    const std::string sign = (neg ? !detail::AllZero(digits) : false) ? "-" : (plus ? "+" : "");
    const size_t len = sign.size() + digits.size();
    const size_t pad = static_cast<size_t>(width) > len ? static_cast<size_t>(width) - len : 0;
    return zero ? sign + std::string(pad, '0') + digits : std::string(pad, ' ') + sign + digits;
}
/// The canonical text of a Duration of ms milliseconds (STDLIB.md §9.3): 1m30s, -250ms, 0s.
inline std::string DurationText(int64_t ms) {
    if (ms == 0) return "0s";
    static constexpr int64_t kUnitMs[] = {86400000, 3600000, 60000, 1000, 1};
    static constexpr const char* kUnitNames[] = {"d", "h", "m", "s", "ms"};
    std::string out = ms < 0 ? "-" : "";
    for (int i = 0; i < 5; ++i) {
        const int64_t q = ms / kUnitMs[i];
        ms -= q * kUnitMs[i];
        if (q != 0) out.append(std::to_string(q < 0 ? -q : q)).append(kUnitNames[i]);
    }
    return out;
}

// ---------------------------------------------------------------------------
// Read-only containers
// ---------------------------------------------------------------------------

namespace detail {
/// An opened enum (CODEGEN.md §5.2): a class whose generated `ToWire(const K&)`, found through its
/// namespace, gives the wire it holds. A Duration or any other class key is not one.
template <class K, class = void>
struct IsOpenEnum : std::false_type {};
template <class K>
struct IsOpenEnum<K, std::enable_if_t<std::is_class_v<K> &&
                                      std::is_convertible_v<decltype(ToWire(std::declval<const K&>())), std::string_view>>>
    : std::true_type {};
}  // namespace detail

/// The type a lookup takes: std::string_view for std::string keys, `const K&` for an opened enum
/// key, the key itself otherwise. Lookups never allocate.
template <class K>
using LookupKey = std::conditional_t<std::is_same_v<K, std::string>, std::string_view,
                                     std::conditional_t<detail::IsOpenEnum<K>::value, const K&, K>>;

namespace detail {
template <class K>
LookupKey<K> AsLookup(const K& k) {
    return LookupKey<K>(k);
}

/// Positions of `keys`, sorted by key, equal keys in position order (CODEGEN.md §5.9).
template <class K>
std::vector<uint32_t> SortedIndex(const std::vector<K>& keys) {
    std::vector<uint32_t> index(keys.size());
    for (uint32_t i = 0; i < index.size(); ++i) index[i] = i;
    std::stable_sort(index.begin(), index.end(), [&keys](uint32_t a, uint32_t b) {
        return AsLookup(keys[a]) < AsLookup(keys[b]);
    });
    return index;
}

/// Binary search of `key` among `keys` through `index`; returns the position or -1.
template <class K>
std::ptrdiff_t FindSorted(const std::vector<K>& keys, const std::vector<uint32_t>& index,
                          LookupKey<K> key) {
    auto it = std::lower_bound(index.begin(), index.end(), key,
                               [&keys](uint32_t i, LookupKey<K> k) { return AsLookup(keys[i]) < k; });
    if (it == index.end() || !(AsLookup(keys[*it]) == key)) return -1;
    return static_cast<std::ptrdiff_t>(*it);
}
}  // namespace detail

/// A read-only map: iteration in source order, Find by binary search.
template <class K, class V>
class FlatMap {
public:
    using Entry = std::pair<K, V>;

    FlatMap() = default;

    /// For generated code: `entries` in source order, keys unique.
    static FlatMap FromEntries(std::vector<Entry> entries) {
        FlatMap m;
        m.entries_ = std::move(entries);
        m.keys_.reserve(m.entries_.size());
        for (const Entry& e : m.entries_) m.keys_.push_back(e.first);
        m.index_ = detail::SortedIndex(m.keys_);
        return m;
    }

    size_t Len() const noexcept { return entries_.size(); }
    const Entry& At(size_t i) const { return entries_[i]; }
    const std::vector<Entry>& All() const noexcept { return entries_; }
    typename std::vector<Entry>::const_iterator begin() const noexcept { return entries_.begin(); }
    typename std::vector<Entry>::const_iterator end() const noexcept { return entries_.end(); }

    /// nullptr when the key is absent.
    const V* Find(LookupKey<K> key) const {
        std::ptrdiff_t i = detail::FindSorted(keys_, index_, key);
        return i < 0 ? nullptr : &entries_[static_cast<size_t>(i)].second;
    }

private:
    std::vector<Entry> entries_;
    std::vector<K> keys_;
    std::vector<uint32_t> index_;
};

/// A read-only list whose elements are unique by a key: `[T] keyed by f` fields.
template <class K, class T>
class KeyedList {
public:
    KeyedList() = default;

    /// For generated code: `rows` in source order and their keys, keys unique.
    static KeyedList FromRows(std::vector<T> rows, std::vector<K> keys) {
        KeyedList l;
        l.rows_ = std::move(rows);
        l.keys_ = std::move(keys);
        l.index_ = detail::SortedIndex(l.keys_);
        return l;
    }

    size_t Len() const noexcept { return rows_.size(); }
    const T& At(size_t i) const { return rows_[i]; }
    const std::vector<T>& All() const noexcept { return rows_; }
    typename std::vector<T>::const_iterator begin() const noexcept { return rows_.begin(); }
    typename std::vector<T>::const_iterator end() const noexcept { return rows_.end(); }

    /// nullptr when the key is absent.
    const T* Find(LookupKey<K> key) const {
        std::ptrdiff_t i = detail::FindSorted(keys_, index_, key);
        return i < 0 ? nullptr : &rows_[static_cast<size_t>(i)];
    }

private:
    std::vector<T> rows_;
    std::vector<K> keys_;
    std::vector<uint32_t> index_;
};

// ---------------------------------------------------------------------------
// Snapshots (SPEC §15.5)
// ---------------------------------------------------------------------------

/// An atomically replaceable std::shared_ptr. Readers keep the snapshot they loaded;
/// the old one is freed when its last reader lets go.
template <class T>
class AtomicSharedPtr {
public:
    constexpr AtomicSharedPtr() noexcept = default;
    AtomicSharedPtr(const AtomicSharedPtr&) = delete;
    AtomicSharedPtr& operator=(const AtomicSharedPtr&) = delete;

#if defined(__cpp_lib_atomic_shared_ptr) && __cpp_lib_atomic_shared_ptr >= 201711L
    std::shared_ptr<T> Load() const noexcept { return p_.load(std::memory_order_acquire); }
    void Store(std::shared_ptr<T> p) noexcept { p_.store(std::move(p), std::memory_order_release); }

private:
    std::atomic<std::shared_ptr<T>> p_;
#else
    std::shared_ptr<T> Load() const noexcept {
        return std::atomic_load_explicit(&p_, std::memory_order_acquire);
    }
    void Store(std::shared_ptr<T> p) noexcept {
        std::atomic_store_explicit(&p_, std::move(p), std::memory_order_release);
    }

private:
    std::shared_ptr<T> p_;
#endif
};

#if defined(__clang__)
#pragma float_control(pop)
#endif
}  // namespace rt_v1_@CANON_STAMP@
}  // namespace canon

#endif  // CANON_RUNTIME_RT_V1
```

### 7.5 `canon_runtime_json.h`

Written next to `canon_runtime.h` when the emit is in `types` mode. Requires
nlohmann/json ≥ 3.9 on the include path as `<nlohmann/json.hpp>`. Nothing in it throws: a file is read through nlohmann's `sax_parse`, whose failures come back to the handler, any other parse uses `allow_exceptions=false`, and every typed read checks the JSON type first, so it also builds with exceptions disabled. `ParseTextFile(name, text,
doc, error, tokens, orders)` reads a text holding any top-level value under the byte rules; `types`-mode `Parse` and `Decode<Fn>File` read through it
(§5.13, DECISIONS 361, 363). Both read a file in one pass that checks the byte rules as it builds the document; a text that pass refuses is read again by the scans that name its first failure, so a verdict and its message never depend on the pass (DECISIONS 431). The pass records the key order of an object whose keys are not in byte order by the node that object becomes: a member's node at once, an array element's when its array ends (an array's elements move while it grows), the document's after it is moved into the caller's document; the `StrictCheck` constructor given a `KeyOrders` records them so, and its other constructors as RFC 6901 pointers (`TakeOrders`), as before (DECISIONS 548). A NUL byte, which nlohmann reads as the end of its input, is a byte like any other: outside a string it is a syntax error, after the document included (WIRE.md §3.1). `Decoder::AsOpenEnum` and the `OpenEnum` shortcut read an opened enum (§5.2) from any JSON string (DECISIONS 362), and `detail::DecodeOrdered` is `Decode` of an `nlohmann::ordered_json` (§5.13, DECISIONS 437); it decodes into a given start value, `T()` by default, which a class built without its `opt_t()` defaults passes as `detail::<P>NoDefaults::New<T>()` (§5.14).

Its text is the embedded file `internal/gen/cpp/runtime/canon_runtime_json.h.txt` (guard `CANON_RUNTIME_JSON_RT_V1`, preceded by §7.4's check on `CANON_RUNTIME_JSON_RT_V1_<stamp>`; namespace `json` of the inline namespace `rt_v1_<stamp>`), written byte for byte but for the stamp (§7.4); this section fixes its contract, not a listing (DECISIONS 415): the byte rules of WIRE.md §3.1–§3.3 and the first-failure messages of §5.13 for `ParseTextFile`, and a `Decoder` whose typed reads check the JSON type first and name the failing key path; the generated decoders also record a value outside its range or length refinement (§5.15) and check nothing else `canon build` checked.

### 7.5a `canon_runtime_bin.h`

Written next to `canon_runtime.h` when the emit is in `data` mode (and `embedded`, once built). It includes only standard headers (`<array>`, `<cstddef>`, `<cstdint>`, `<cstdio>`, `<cstring>`, `<string>`, `<string_view>`, `<vector>`), never nlohmann, throws nothing and builds with exceptions disabled. Its text is the embedded file `internal/gen/cpp/runtime/canon_runtime_bin.h.txt` (guard `CANON_RUNTIME_BIN_RT_V1`, preceded by §7.4's check on `CANON_RUNTIME_BIN_RT_V1_<stamp>`; namespace `bin` of the inline namespace `rt_v1_<stamp>`), written byte for byte but for the stamp; this section fixes its contract, not a listing (DECISIONS 415):

- **Bytes.** Every multi-byte integer is composed from its bytes by shifts, least significant first (`Le16`, `Le32`, `Le64`); a float is that integer copied into the float. No pointer cast, no copy of file bytes into an integer, no branch on the host's byte order, no reliance on alignment (BINARY.md §6.6).
- **CRC-32C** (BINARY.md §3): slicing-by-8 over eight `constexpr` tables of 256 entries at namespace scope (`t[0]` the reflected `0x82F63B78` byte table, `t[k][i] = (t[k−1][i] >> 8) ^ t[0][t[k−1][i] & 0xFF]`), eight bytes a step, then one; equal to the one-table form on every input.
- **`Cursor`**: bounded reads over one row, each checking its item's bytes, then its form, then its range in BINARY.md §6.3's order and failing by value: minimal LEB128 varints of at most 10 bytes, zigzag, an integer within its type's range, an ordinal below a count, an element count within BINARY.md §7 and the bytes left (times 8 only for a list or keyed list of `Bool` or optional elements), a bit set with clear spare bits checked right after its bytes, a `00`/`01` byte, finite floats that are not negative zero, a string as two items (its length, then its UTF-8 bytes), a nesting level of at most 512 judged on entering a value. It knows the file's first byte, so a failure's offset is from the start of the file.
- **`ReadHead`**, **`ReadChunk`**: BINARY.md §6.1's and §6.2's steps in their order, the file's length first, given what the reader expects (kind, key form and key type, flags, retired bits, a coded table's id, the value's count refinement); **`ReadFile`**: a whole file through `std::fopen`/`std::fread` (`fopen_s` where `_MSC_VER` is defined, DECISIONS 716), keeping at most 2^30 bytes and counting the rest, so that a longer file is `length` with its length.
- **Texts**: the template of every `E8154` variant whose arguments hold no `site` (ERRORS.md §1.6; BINARY.md §6.5), but `noValue` and the five TypeScript-only variants, as a literal of `namespace text` named `k` and the variant in UpperCamel (`text::kNotData`); `Fail`, the one refusal function, records the first failure's raw template, offset and arguments, and the text is rendered when `Open` returns by substituting `{file}` (the label), `{offset}` and the named arguments in order. A generated reader passes `Fail` the raw template of a variant with a site, copied from `diag`, with its static arguments as literals. `ReadFile`'s own failures are `cannot open <path>` and `cannot read <path>`. `diaggen -runtime` checks the literals (ERRORS.md §2.1).
- **Speed.** The text may define macros of its own, prefixed `CANON_RUNTIME_BIN_`, for inlining hints, and leaves them defined (an `#undef` would reserve the word against a user's defines, §7.9); it may read a run of fixed-width or one-byte items with one bounds check, and keep the rows a load's refs resolved to for the length of that load, if every verdict, text and offset stays BINARY.md §6's. `CANON_RUNTIME_BIN_KEPT_PROBE` is a hook for the generator's own tests: a program never defines it.

### 7.6 Reader shape

The pipeline golden ([§10](#10-goldens)) is the reference for `data` mode. `detail::<P>Access::Read<T>` per class this package reads (§7.2) reads its bit area and checks it whole, then each field in declaration order, then its stored results, as BINARY.md §4.5 lays them out, each item with its refinement right after it and each optional, absent ones included, through its setter (§7.2), then compares each dependent field's member with a discriminant inside the record; a lookup's cells are read in a loop, never unrolled; a `Read<T>` of more than 1,000 lines calls `Read<T><N>` parts (§2.11). Bit positions and field order come from `binwire.PlanOf`, sites from `binwire.SiteOf`. `detail::<P>Access::Open<V>` checks the head, then each chunk, reads row `i` with `Read<T>` between its row ends, checks its key or code field against the head, sets its id and retired flag from the head, then sets the value's refs (§5.9); `Load<V>` reads the file and calls it; the snapshot's `Load` reads `dir + "/" + <value> + ".cbin"` per `@reload` value, every head first, then every file's rows, in the declaration order of the values (§5.11). A value of another package's record loads through the free `Open<V>`/`Load<V>` of §5.9, which `detail::<P>Access` defines in the same way; a class of another package is read by this package's own reader, which ends in a call of its owner's `detail::<Owner>Make` (§5.14).

### 7.7 Runtime inputs

When a package has input fields, `.gen.cpp` contains, in an anonymous namespace, the fixed helpers
below (the C++ counterpart of `rt.Env` and `rt.Parse*Literal`), followed by `LoadInputs`, which
reads the variables in field declaration order and sets `error` to one line per failure (it
replaces the caller's text, as every `Load` of §7.5 does).
Only the helpers the package's inputs use are written, so the file stays warning-free under
`-Wall` (§9): `EnvText` always; `IsDecDigit` and `AllDigits` for `Int`, `Float` and `Duration`;
`DurationDigits` for `Duration`; `Parse<Kind>Literal` per input kind; `MatchPattern`, last, when a
`String` input has a pattern. A patterned input's block declares one table per distinct pattern of the field's alias chain
(a repeated pattern is kept once), innermost first (alias-chain order): `static constexpr uint32_t kPattern[]`, then `kPattern2[]`, `kPattern3[]` …, each the state count, one row `{op, out, arg, count}` per state (state 0 starts; op 0
accepts; 1 continues at `out` and at `arg`; 2 continues at `out` where the position `arg` names
holds, 1 the start of the text and 2 its end; 3 reads one code point within the `count` sorted
pairs at `kPattern + arg` and continues at `out`), then the code point pairs, each distinct set
once in first-use order; the checks run in that order after the range and length checks,
`!MatchPattern(kPattern, val)` first, and the first that fails gives the variable's one line. The loaded values live in
slots `detail::<P>Inputs::<Class>`, with the flag `detail::<P>InputsLoaded` beside them; Go's
counterparts are the package variables `input_<T>_<store>`, `input_<T>_<store>_OK` and
`input_<T>_<store>_Pattern` (then `_Pattern2`, `_Pattern3` …, one per pattern, same order), and
the flag `inputsLoaded_`. All these names come from the name
plan (§3.5).

```cpp
namespace {
// Unset or empty is unset.
bool EnvText(const char* name, std::string& out) {
    const char* v = std::getenv(name);
    if (v == nullptr || *v == '\0') return false;
    out = v;
    return true;
}
bool IsDecDigit(char c) { return c >= '0' && c <= '9'; }
bool AllDigits(std::string_view s) {
    if (s.empty()) return false;
    for (char c : s) {
        if (c < '0' || c > '9') return false;
    }
    return true;
}
// Integer input: decimal digits with an optional leading '-' (EVALUATION.md §11.3).
bool ParseIntLiteral(std::string_view s, int64_t& out) {
    std::string_view body = s;
    if (!body.empty() && body.front() == '-') body.remove_prefix(1);
    if (!AllDigits(body)) return false;
    std::string text(s);
    errno = 0;
    char* end = nullptr;
    long long v = std::strtoll(text.c_str(), &end, 10);
    if (errno == ERANGE || *end != '\0') return false;
    out = static_cast<int64_t>(v);
    return true;
}
// Float, Bool, Duration and String parsers follow rt.ParseFloatLiteral, rt.ParseBoolLiteral,
// rt.ParseDurationLiteral and rt.ParseStringLiteral exactly (same accepted text, same
// results); floats are read with std::istringstream imbued with std::locale::classic().
}  // namespace
```

### 7.8 Legacy structs

A record can target a hand-written C++ struct instead of a generated class (DECISIONS 5, SPEC
§15.3):

```
record Item @cpp(struct: "ItemProp", header: "ItemProp.h", access: fields) { … }
```

| Argument | Meaning |
|---|---|
| `struct` | the C++ type name (may be qualified) |
| `header` | the header that declares it, as written in `#include "…"`; required for `fields` and `both` (`E8109`) |
| `access` | `fields`, `both` or `getters` (`E8109` for anything else) |

Per field: `@cpp(field: "dwItemKind3")` names the member (default: the Canon field name), and
`@cpp(type: "DWORD")` gives its C++ type (default: the type of §4.1). On a variant case,
`@cpp(value: N)` gives the integer written to the member of the variant field. `@cpp(unit: s)` on a
`Duration` field stores the duration in that unit (default `ms`).

#### 7.8.1 Member types

`@cpp(type:)` takes one of these names; anything else is `E8107`, and so is a name incompatible
with the Canon type. A value that does not fit the member is `E8106` (checked at build time on
every emitted value); a string or list longer than a fixed-size array is `E8103`.

| `@cpp(type:)` | Range | Canon types it accepts |
|---|---|---|
| `bool` | — | `Bool` |
| `BOOL` | 0, 1 | `Bool` |
| `int8_t` | −128..127 | integers, enums, `ref` to defines |
| `BYTE`, `uint8_t`, `unsigned char` | 0..255 | same |
| `short`, `SHORT`, `int16_t` | −32 768..32 767 | same |
| `WORD`, `USHORT`, `uint16_t`, `unsigned short` | 0..65 535 | same |
| `int`, `INT`, `LONG`, `long`, `int32_t` | −2³¹..2³¹−1 | same, and `Duration` |
| `DWORD`, `UINT`, `ULONG`, `unsigned`, `unsigned int`, `unsigned long`, `uint32_t` | 0..2³²−1 | same, and `Duration` |
| `int64_t`, `__int64`, `LONGLONG`, `long long` | 64-bit | same, and `Duration` |
| `uint64_t`, `ULONGLONG`, `unsigned long long`, `DWORD64` | 0..2⁶³−1 (TYP-03) | same, and `Duration` |
| `float`, `double` | finite | `Float`, `Float32` |
| `char[N]` | at most N−1 bytes | `String`, `ref` (the key) |
| `std::string` | — | `String`, `ref` (the key) |
| `T[N]` with `T` above | at most N elements (the rest value-initialized) | lists of the accepted types |

An enum stored in an integer member holds its code (`@codes`) or its index. A `ref` to a define
table stores the define's value. The variant field of an inline variant stores the case's
`@cpp(value:)` (missing: `E8108`); each case field maps to its own member, left value-initialized
when the row's case lacks it. A record containing a map, a non-inline variant, a nested record or
a list of records (a `@json(pairs:)` field included) cannot map onto a legacy struct (`E8109`).

#### 7.8.2 `access: fields`

The struct stays hand-written. Canon generates, in `<last>.gen.h`:

- `#include "<header>"`;
- `static_assert(std::is_default_constructible_v<S> && std::is_move_assignable_v<S>, …)`;
- one `static_assert(std::is_same_v<decltype(S::m), T>, "S::m must be T (<dir>: <Type>.<field>)")`
  per mapped member;
- `bool Fill(const nlohmann::json& row, canon::json::Decoder& dec, S& out);` in the package
  namespace (public: a legacy loader in `types` mode calls it per row). `Fill` starts with
  `out = S{};`, so unmapped members are value-initialized;
- the container of each value of that type, holding `std::vector<S>`, whose lookups return
  `const S*` and `const S&`, so every read compiles and every write is an error.

Worked example: the item table, with the hand-written struct

```cpp
// ItemProp.h (hand-written)
struct ItemProp {
    DWORD dwID;
    char  szName[64];
    DWORD dwItemKind1;
    DWORD dwItemKind3;
    DWORD dwAbilityMin;
    DWORD dwAbilityMax;
    int   nHeal;
    DWORD dwFlags;        // not mapped: value-initialized
};
```

and the Canon source

```
package game.items

local let itemDefines = load.defines("@resource/Server/Define/defineItem.h", prefix: "II_")

enum ItemKind3 @codes(UInt32) { SWORD = 201, AXE = 203, MATERIAL = 400 }

variant ItemKind @json(tag: "dwItemKind1") {
  IK1_WEAPON @cpp(value: 1) {
    attackMin: Int(0..) @json("dwAbilityMin") @cpp(field: "dwAbilityMin", type: "DWORD")
    attackMax: Int(0..) @json("dwAbilityMax") @cpp(field: "dwAbilityMax", type: "DWORD")
  }
  IK1_GENERAL @cpp(value: 4)
}

record Item @cpp(struct: "ItemProp", header: "ItemProp.h", access: fields) {
  define: ref itemDefines  @json("dwID")        @cpp(field: "dwID", type: "DWORD")
  name:   String(1..=63)   @json("szName")      @cpp(field: "szName", type: "char[64]")
  kind3:  ItemKind3        @json("dwItemKind3") @cpp(field: "dwItemKind3", type: "DWORD")
  heal:   Int(0..) = 0     @json("nHeal")       @cpp(field: "nHeal", type: "int")
  kind:   ItemKind         @json(inline)        @cpp(field: "dwItemKind1", type: "DWORD")
}

let items: stable table Item = {}
emit cpp { out: "@source/Generated/items", namespace: "sov::gen", mode: data }
```

generate:

```cpp
// items.gen.h
#include "ItemProp.h"

static_assert(std::is_default_constructible_v<ItemProp> && std::is_move_assignable_v<ItemProp>,
              "ItemProp must be default-constructible and move-assignable (game/items: Item)");
static_assert(std::is_same_v<decltype(ItemProp::dwID), DWORD>, "ItemProp::dwID must be DWORD (game/items: Item.define)");
static_assert(std::is_same_v<decltype(ItemProp::szName), char[64]>, "ItemProp::szName must be char[64] (game/items: Item.name)");
static_assert(std::is_same_v<decltype(ItemProp::dwItemKind1), DWORD>, "ItemProp::dwItemKind1 must be DWORD (game/items: Item.kind)");
static_assert(std::is_same_v<decltype(ItemProp::dwItemKind3), DWORD>, "ItemProp::dwItemKind3 must be DWORD (game/items: Item.kind3)");
static_assert(std::is_same_v<decltype(ItemProp::dwAbilityMin), DWORD>, "ItemProp::dwAbilityMin must be DWORD (game/items: ItemKind.IK1_WEAPON.attackMin)");
static_assert(std::is_same_v<decltype(ItemProp::dwAbilityMax), DWORD>, "ItemProp::dwAbilityMax must be DWORD (game/items: ItemKind.IK1_WEAPON.attackMax)");
static_assert(std::is_same_v<decltype(ItemProp::nHeal), int>, "ItemProp::nHeal must be int (game/items: Item.heal)");

namespace sov::gen {

inline constexpr std::string_view kItemsSchema = "game.items.Item@…";  // FINGERPRINT.md §2

/// Fills `out` from one row of items.json. Members that no field maps stay
/// value-initialized. Returns false (and records the error in `dec`) on a bad row.
bool Fill(const nlohmann::json& row, canon::json::Decoder& dec, ItemProp& out);

class Items {
public:
    static std::shared_ptr<const Items> Load(const std::string& path, std::string& error);
    size_t Len() const;
    const ItemProp& At(size_t i) const;
    const std::vector<ItemProp>& All() const;
    const ItemProp* Find(std::string_view key) const;   // by table key: "II_WEA_AXE_ANGEL"
private:
    friend struct detail::ItemsAccess;
    canon::KeyedList<std::string, ItemProp> rows_;
};

}  // namespace sov::gen
```

```cpp
// items.gen.cpp (Fill)
bool Fill(const nlohmann::json& row, canon::json::Decoder& dec, ItemProp& out) {
    out = ItemProp{};
    std::string s;
    int64_t n = 0;
    if (dec.String(row, "dwID", s)) {
        if (DefineValue(s, n)) out.dwID = static_cast<DWORD>(n);      // baked table of II_* (§5.8)
        else dec.Fail("dwID", "unknown define " + s);
    }
    if (dec.String(row, "szName", s)) std::memcpy(out.szName, s.c_str(), s.size() + 1);  // <= 63 bytes (E8103)
    if (dec.Int(row, "dwItemKind3", n)) out.dwItemKind3 = static_cast<DWORD>(n);           // fits (E8106)
    if (dec.Int(row, "nHeal", n)) out.nHeal = static_cast<int>(n);
    if (dec.String(row, "dwItemKind1", s)) {
        if (s == "IK1_WEAPON") {
            out.dwItemKind1 = 1;
            if (dec.Int(row, "dwAbilityMin", n)) out.dwAbilityMin = static_cast<DWORD>(n);
            if (dec.Int(row, "dwAbilityMax", n)) out.dwAbilityMax = static_cast<DWORD>(n);
        } else if (s == "IK1_GENERAL") {
            out.dwItemKind1 = 4;
        } else {
            dec.Fail("dwItemKind1", "unknown case " + s);
        }
    }
    return dec.Ok();
}
```

Existing code keeps `const ItemProp* p = items->Find(key); p->dwItemKind3` and cannot write
`p->nHeal = 0`.

#### 7.8.3 `access: both`

Canon **generates** the struct and writes it to `@cpp(header:)`, taking the file over (CPP-02):
the first build prints `adopting <path>` and requires `canon build --adopt <path>` (the same
explicit ownership transfer as `canon convert`, GEN-05); afterwards the file carries the marker.
The struct keeps the legacy member names and types, public, followed by getters:

```cpp
struct ItemProp {
    DWORD dwID = 0;
    char  szName[64] = {};
    DWORD dwItemKind1 = 0;
    DWORD dwItemKind3 = 0;
    DWORD dwAbilityMin = 0;
    DWORD dwAbilityMax = 0;
    int   nHeal = 0;

    const std::string& GetDefineKey() const;       // the key, kept by the container
    DWORD GetDefineValue() const { return dwID; }
    std::string_view GetName() const { return szName; }
    ItemKind3 GetKind3() const { return static_cast<ItemKind3>(dwItemKind3); }
    int GetHeal() const { return nHeal; }
    ItemKindKind GetKind() const;                  // from dwItemKind1 through @cpp(value:)
    DWORD GetAttackMin() const { return dwAbilityMin; }   // meaningful when GetKind() is IK1_WEAPON
    DWORD GetAttackMax() const { return dwAbilityMax; }
};
```

Getters of legacy members return the member's own type for integer, float and `bool` members
(so migrated reads keep their signedness), the enum type for enum fields, `std::string_view` for
`char[N]`, `const std::string&` for `std::string`, and `std::chrono::milliseconds` for durations.
Members no Canon field maps disappear from the generated struct; the build lists them.

#### 7.8.4 `access: getters`

The same struct, as a `class` whose members are private: every remaining legacy read fails to
compile, which lists the reads left to migrate. `@reload` becomes allowed (`E8201` no longer
applies).

### 7.9 `@cpp(defines:)`

`@cpp(defines: "P")` on an enum, a `const`, or the `let` of a coded table (§5.3) writes `<last>.defines.gen.h` (DECISIONS 389-391) in every mode, alone in `defines` mode (§2.2):

```cpp
// GENERATED by canon from game/items/. DO NOT EDIT.
#pragma once
#define IK1_WEAPON 1
#define IK1_GENERAL 4
#define MAX_ITEM_KIND3 133
```

- A define name is the member's or constant's name if it starts with the prefix, else prefix +
  name; `""` keeps every name. It must be an identifier (`E8011` `derived`); not a name §3.4 reserves (C++ keywords, alternative
  tokens, `detail`, `conformance`, `canon`, `std`, `nlohmann`) nor an identifier `canon_runtime.h`,
  `canon_runtime_json.h` or `canon_runtime_bin.h` uses (DECISIONS 626), nor one of the C++ standard library that generated code writes (a function,
  type or member it names, such as `memcmp`, `get_if` or `remove_prefix`), since neither those headers nor the
  standard headers can be wrapped (`E8011` `reserved`); nor a C++
  standard-library macro (`E8011` `macro`, §3.4). The `_`-uppercase and `__` shapes are allowed, a
  define naming a legacy macro. Two equal define names in one file are `E8005` `define`.
- A member's value is its code with `@codes`, else its index, in decimal (CPP-03); retired
  members are written. A constant's value is decimal for an integer (`LL` at or below −2^31, DECISIONS 717), the member's value for an
  enum member, `1`/`0` for a `Bool`, a C string literal for a `String`; any other type is
  `E8012` `cppDefine`. Lines follow declaration order (§2.7).
- A coded table writes one define per entry, retired ones included: the key if it starts with the prefix, else prefix + key (the member rule above), valued its code in decimal; its lines follow the codes ascending, since entry order moves with entry files (§2.10). On any other `let` the annotation is `E8012` `definesTable`. A coded table's define names are its entry keys as its declaration and its package's entry files write them, read without evaluating it, so that another package's `E8005` against them never depends on the selection (DECISIONS 403, 681); on a coded table whose entries a `load` gives, the annotation is `E8012` `definesLoaded`. Since that read resolves no type, any `stable table` `let` carrying `@cpp(defines:)` with written entries counts for other packages, coded or not: when it has no code, its own package's `E8012` `definesTable` names the way out that clears both findings. A `defines` emit counts such a `let` as something to write (`E8009` `definesEmpty` otherwise). Table keys are defines only so (DECISIONS 390, 619).
- The defines live in their own header because a macro and an identifier with the same name
  cannot meet: a translation unit that sees `#define IK1_WEAPON 1` cannot spell
  `ItemKind1::IK1_WEAPON`. Legacy code includes `<last>.defines.gen.h`; new code uses the enum.
- Every generated header, source and conformance file wraps each identifier it writes that a
  defines file of its package, or of a package it reads (§2.8), defines, in
  `#pragma push_macro("N")` / `#undef N` … `#pragma pop_macro("N")` (names in sorted order),
  over every region naming one, so a defines header or a legacy header with the same macros
  included earlier cannot break generated code.
- The wrap covers the defines of the package and of the packages it reads, so that a package's output is a function of what it reads. A name that a package's generated C++ declares (any name of §3.5's plan: enumerators, kind and branch enum members, constants, table ids, members, types, namespace segments) and that a package it does not read writes as a `#define` is `E8005`: `foreignDefine` when `@cpp(name:)` on the declaration the finding names renames it: that declaration's own C++ name and every name the generator builds on it (among them a type's class, its enum tables and helpers, kind and branch enums, `Decode<Alias>` in `types` mode, make hooks and `Entry_<T>`, the class an input namespace holds; an enumerator, a kind member, `As<Case>`; a constant and its `k<NAME>Elems`, and, for a constant whose type nests two container levels over keys and leaves a constexpr array holds (a scalar, an enum the emit does not open, a ref through its id enum or such a key, or an optional of these), the numbered `k<NAME>Elems<N>`, N from 1, the latter judged by their pattern whatever the constant's size or contents (DECISIONS 566); a field's getters and its bound constants `k<F>…Min`/`Max`/`End`; a method's or value's getter, a snapshot getter, a package fn; another package's class's reader `Read_…`, and in `data` mode its `detail::k<Pkg>_<T>MinRow` and `detail::<Pkg>_<T>ReadState`, where this package's class has `k<T>MinRow` and `<T>ReadState`; its row class `<Element>Row` and the getters the row class inherits; a constexpr fn's cells); `foreignId` when the name is a table id; `foreignDerived` when it is built on the Canon name of a value, a field, a stored fn, a parameter or a `@text` fn, which `@cpp(name:)` does not change: a value's container, `k<V>Schema`, `Data::<v>`, `<v>_ref`, the snapshot member `<v>_`, `Load<V>`, `detail::<P>Access::Load<V>` and a define table's `k<T>Defines`; a field's or stored fn's storage `<f>_` and `<f>_ref_`, a define value's member, `FindBy<F>` with its two indexes, an input slot and a branch table `k<T><F>Branches`; a fn's `Data::<fn>`, `<Class>_<fn>`, conformance vector struct and table, a parameter's vector field; a decoded `@text` fn's `Decode<Fn>File`; a dependent type's arm names; otherwise `foreignFixed`, whose way out, a use of a type of the defining package, always works: among them the members every entry, container, class, access struct, snapshot, store and conformance namespace has (`GetId`, `Get`, `Decode`, `Parse`, `Data`, `Build`, `Capture` …), the overloads `ToName`, `ToWire`, `IsRetired`, `IsKnown`, `ToCode` and `ToPosition`, `to_json` and `from_json`, names built on the package's last segment, a namespace segment, and the numbered families `Build<N>`, `Decode<N>` and `kBulk<N>`, `t<N>` (N from 1: a header's temporaries of a translated body, declared by an emit holding a translated fn or method) and `n<N>` (N from 0: the loop indices of nested-container lambdas and of a baked `Build`'s nested arrays, declared by a nested constant or any baked emit), `s<N>` (N from 0: the optional-step locals of a translated fn's or method's public function) and `loop<N>` (N from 1: a translated body's loop labels), both declared by an emit holding a translated fn or method, judged by their pattern whatever the data's size (DECISIONS 551, 566); for `<Rec>Id`, `<Rec>IdFromWire`, `<Rec>IdFromCode` and `<Element>Row` the record is named: a translation unit that includes that defines header first could not compile it. A name met in several of these ways for one declaration is one finding for each way, so that no rename leaves another finding for the same name behind. A define name that `E8011` refuses is no define for this rule: its finding is the defining package's (DECISIONS 213). The way out is the one the finding names: `@cpp(name:)` on the declaration, the Canon rename of a derived name's source, renaming a table id's entry, or, when a cpp emit of the defining package writes code, always a use of one of its types. It is judged from the project's declarations whatever the selection (DECISIONS 403), except that a broken declaration (TYPES.md §1) of a package the run type-checked never counts, a finding on it being a cascade (DECISIONS 213); a package the run did not load counts as written. A package writes defines when any of its cpp emits is `baked`, `data`, `types` or `defines`. When the copy a reading copy uses is in `defines` mode, that copy reads nothing of the defining package (§2.8), so a name met in any of the ways above is `E8005` `foreignDefinesOnly`, once per name and declaration, whose ways out always work: another `@cpp(defines:)` prefix for that define, or a `baked`, `data` or `types` cpp emit for the defining package and a use of one of its types here (DECISIONS 569). Under a mode `check` refused, the names judged are those the `baked`, `data` and `types` plans share (DECISIONS 429); `defines` has no plan. A local or a parameter of a translated fn is no plan name (but for the `t<N>`, `n<N>`, `s<N>` and `loop<N>` families above): the C++ compiler reports a clash there. A local or a parameter whose name the generator fixes in the code it writes outside a translated body (a decoder's, a reader's, a `Build`'s, a make hook's) is a plan name of the `foreignFixed` kind, declared by an emit whose code writes it, since no rename of the user's reaches it; one the generator builds on a member's Canon name (`b<N>_<member>`, `e_<member>`, `dk_<member>`, a reader's local or a hook's parameter named after a member) is `foreignDerived`, as that member's storage is. A local only a `.gen.cpp` declares meets a define only in a translation unit that includes both (a forced include, a unity build), and is judged all the same. The names of a class's optional storage (§7.2) and of a `data` emit's readers (§7.6) are plan names too: `opt`, `opt_t`, `presence`, a container's `order_` and `rowOf_` and the member `Open` of a container or of a `data` record value's class are `foreignFixed`; `get_<f>` and `set_<f>` are built on a field's Canon name, as its storage `<f>_` is, and `Open<V>` and `detail::<P>Access::Open<V>` on a value's, as `Load<V>` is (`foreignDerived`); `Read<T>`, the parts `Read<T><N>` (judged by their pattern), `detail::<T>ReadState` and `detail::k<T>MinRow` are built on a type's C++ name, as its `Decode<Alias>` is (`foreignDefine`), and `detail::k<V>AllocPerByte` on a value's (`foreignDerived`).
- A name met only in a comment, a string literal or a character literal is not wrapped: a macro is never expanded there. The guard's scan ends a `//` comment at its first newline, a `\` before it included: C++ reads the line a trailing `\` splices into the comment as comment, while the scan reads it as code, so a name on it is still wrapped (an over-wrap, which is safe; DECISIONS 404).
- A header that `emit text` renders is plain text to Canon. A project that includes one beside generated code puts `@cpp(defines: "P")` on the enums, constants or coded stable tables whose names it defines: the wrap is by name, so it guards that header's macros as well as the defines header's.

---

## 8. TypeScript

### 8.1 File

- One `.ts` file per emit, ESM, no default export. It starts with the marker (§2.5), then
  imports, then the helper block (§8.2), then declarations in the order of §2.7.
- Records are `interface`s with `readonly` properties; values are deep-frozen object literals
  (`canonFreeze`); maps are `CanonMap` (writes throw at runtime); tables and keyed lists are
  `CanonTable` values. `readonly` makes writes fail at compile time, freezing at run time (TS-01).
- Every table holds `CanonRow<T, K>`: a container is `CanonTable<K, CanonRow<T, K>>`, a `table`
  field `ReadonlyArray<CanonRow<T, K>>`, whether its row record `T` is the package's own or another
  package's: a row record's interface declares `id?` and `retired?`
  (§5.4), and `CanonRow` makes both present, `id` of the table's own id type `K` (DECISIONS 323).
  A value of another package's type is an object literal of that package's interface, read by this
  file's own decoder helpers in `data` and `types` mode ([§2.8](#28-cross-package-references)).
- An array literal whose elements are object literals, tuples or arrays (rows, a `table` field,
  a list of records or of lists, a map's or branch table's entries) is
  `canonList<T>(($r) => [$r(e1), …])`, `T` its declared element type (`readonly [K, V]` for an
  entry, `ReadonlyArray<X>` for a list): each element type-checks against `T`
  alone, so tsc never reduces a union of thousands of literal element types (TS2590; DECISIONS
  370). An empty one stays `[]`; a list of scalars is a plain literal.
- **Bundlers.** Every `Object.freeze`, `canonFreeze`, `canonList`, `canonTable`, `canonIndex`, `canonFromCode`, `canonLive`, `Object.keys`, `new CanonMap`, `new Map`, `new WeakMap` and the immediately called arrow that adds a coded table's `findBy<F>` (§5.9) that builds a module-level value is preceded by `/*#__PURE__*/ ` (T22), each call of a chain separately, since a mark covers its call and not its arguments; the formats that write those calls also mark a reader's default, harmlessly, and a value a decoder returns is not marked (a bundler drops an unused function whole). A bundler that finds a top-level `const` unread then drops its declaration, so a program that imports one constant of a module carries that constant alone. The list is closed: a new construction helper joins it. A top-level statement of a generated module is a declaration, never an expression statement, and builds only immutable data, besides the decoders' private lookup caches no program can reach (DECISIONS 631), so a module has no effect at load a program can observe; the `*.conformance.test.ts` file registers tests and is not part of a program. A `$union<N>` constant of a `data` or `types` decoder (an array literal with a spread) is the one top-level value no mark can cover. The helper block stays in each file (DECISIONS 434). The generator writes no `package.json`: an output directory that holds only generated files takes one, `{ "type": "module", "sideEffects": false }`, so a bundler applies `sideEffects` there and nowhere else (ADR-0026 §7 Decision 7), and TypeScript and Node read the files as ESM through `type` (the v0.3 GUIDE ruling, log-2026-11-03).
- The file uses only erasable syntax (no `enum`, no `namespace`, no parameter properties), so it
  also runs under Node's type stripping.
- `data` mode exports, per value, `open<V>(bytes: ArrayBuffer | Uint8Array)` over the value's binary
  data file (WIRE.md §8.6, BINARY.md; §5.9, R1-R7), and performs no I/O (TS-01): the caller fetches
  the bytes (§8.3). It writes no JSON decoder: `decode<V>` and `parse<V>` are `types`-mode API only
  (632).
- `types` mode exports `parse<T>(text)` beside `decode<T>(json)` for every type it decodes, with
  the same exactness (DECISIONS 278), and `parse<Fn>File`/`decode<Fn>File` per decoded `@text`
  fn (§5.13, DECISIONS 363).
- Decoders use private helpers (`dec…`), written after the export fns, only those a file uses;
  §8.2's block is the shared runtime, and these are the decoders' own (DECISIONS 278).
  An enum member or code is found in constant time: the runtime builds one `Set` of an enum's members, or one `Map` from code to member, on first use and keeps it (631).
- Nothing in a TypeScript file is cut into parts (§2.11).

### 8.2 Helper block

The file contains the helpers below that it uses, in this order and with this exact text, and no
others (so that `noUnusedLocals` passes). `CanonEvalError` and `CanonTable` are always present
and exported; `CanonRow` is exported, and present when the file uses it (a table container or a `table`
field, `types` mode included; DECISIONS 323).

Every file declares its own `CanonEvalError`, and the class recognises an error any generated file throws: its constructor sets the key `Symbol.for("canon.evalError")` on the error, and its `static [Symbol.hasInstance]` tests that key, not the prototype, so `instanceof CanonEvalError` is true with the class of any generated module, in any output directory (DECISIONS 547). The key and the error's `code`, `name` and `message` are fixed for the TypeScript runtime v1. Two generated modules still declare two `CanonEvalError` and two `CanonTable` (and two `CanonRow`): `export *` over both is TypeScript's `TS2308`, and a module that re-exports several generated modules names those from one of them (`export { CanonEvalError, type CanonTable } from "./items.js"`).

```ts
// ---------------------------------------------------------------------------
// canon runtime, TypeScript v1 (CODEGEN.md §8.2). Identical in every generated file.
// ---------------------------------------------------------------------------

/** An error the Canon evaluator would also report, with its code ("E4101"); `instanceof` is true for one any generated file throws. */
export class CanonEvalError extends Error {
  readonly code: string;
  constructor(code: string, message: string) {
    super(code + ": " + message);
    this.name = "CanonEvalError";
    this.code = code;
    Object.defineProperty(this, Symbol.for("canon.evalError"), { value: true });
  }
  static [Symbol.hasInstance](x: unknown): x is CanonEvalError {
    return typeof x === "object" && x !== null && Reflect.get(x, Symbol.for("canon.evalError")) === true;
  }
}

function canonFail(code: string, message: string): never {
  throw new CanonEvalError(code, message);
}

/** Every Int crossing a translated function is a safe integer; -0 becomes 0. */
function canonInt(x: number): number {
  if (!Number.isSafeInteger(x)) canonFail("E8303", "integer outside the TypeScript safe range");
  return x === 0 ? 0 : x;
}

function canonAdd(a: number, b: number): number { return canonInt(a + b); }
function canonSub(a: number, b: number): number { return canonInt(a - b); }
function canonMul(a: number, b: number): number { return canonInt(a * b); }
function canonDiv(a: number, b: number): number {
  if (b === 0) canonFail("E4102", "integer division by zero");
  return canonInt(Number(BigInt(a) / BigInt(b)));
}
function canonMod(a: number, b: number): number {
  if (b === 0) canonFail("E4102", "integer division by zero in %");
  return canonInt(Number(BigInt(a) % BigInt(b)));
}
function canonNeg(a: number): number { return canonInt(-a); }
function canonAbs(a: number): number { return canonInt(Math.abs(a)); }
function canonClamp(x: number, lo: number, hi: number): number {
  if (lo > hi) canonFail("E4108", "clamp with lo > hi");
  return x < lo ? lo : x > hi ? hi : x;
}

/** Any Float operation whose result is NaN or infinite is E4104. */
function canonF(x: number): number {
  if (!Number.isFinite(x)) canonFail("E4104", "float result is not finite");
  return x;
}
function canonMinF(a: number, b: number): number {
  if (a < b) return a;
  if (b < a) return b;
  return Object.is(a, -0) ? a : b;
}
function canonMaxF(a: number, b: number): number {
  if (a > b) return a;
  if (b > a) return b;
  return Object.is(a, -0) ? b : a;
}
function canonClampF(x: number, lo: number, hi: number): number {
  if (lo > hi) canonFail("E4108", "clamp with lo > hi");
  return canonMinF(canonMaxF(x, lo), hi);
}
/** Int(f): truncates toward zero. */
function canonToInt(f: number): number {
  if (!(f >= -9223372036854775808 && f < 9223372036854775808)) canonFail("E4103", "float out of the Int range");
  return canonInt(Math.trunc(f));
}
function canonFloor(f: number): number { return canonToInt(Math.floor(f)); }
function canonCeil(f: number): number { return canonToInt(Math.ceil(f)); }
/** Rounds half away from zero. */
function canonRound(f: number): number { return canonToInt(Math.sign(f) * Math.round(Math.abs(f))); }
function canonDivDuration(a: number, b: number): number {
  if (b === 0) canonFail("E4102", "duration division by zero");
  return canonF(a / b);
}
/** The square root, correctly rounded; a negative argument is E4104. */
function canonSqrt(x: number): number { return canonF(Math.sqrt(x)); }
/** pow(x, n) with an Int exponent (STDLIB.md §2.2); never Math.pow, which is approximated. */
function canonPow(x: number, n: number): number {
  let m = Math.abs(n);
  let r = 1;
  let b = x;
  while (m > 0) {
    if (m % 2 === 1) r = r * b;
    m = Math.floor(m / 2);
    if (m > 0) b = b * b;
  }
  if (n < 0) r = 1 / r;
  return canonF(r);
}
/** Bit operations on the 64-bit two's complement pattern (STDLIB.md §2.5), through BigInt. */
function canonBitAnd(...xs: number[]): number { let r = BigInt(xs[0]); for (let i = 1; i < xs.length; i++) r &= BigInt(xs[i]); return canonInt(Number(r)); }
function canonBitOr(...xs: number[]): number { let r = BigInt(xs[0]); for (let i = 1; i < xs.length; i++) r |= BigInt(xs[i]); return canonInt(Number(r)); }
function canonBitXor(...xs: number[]): number { let r = BigInt(xs[0]); for (let i = 1; i < xs.length; i++) r ^= BigInt(xs[i]); return canonInt(Number(r)); }
function canonBitNot(a: number): number { return canonInt(Number(~BigInt(a))); }
/** A shift count outside 0..63 is E4109. */
function canonShiftCount(n: number): bigint {
  if (n < 0 || n > 63) canonFail("E4109", "shift count outside 0..63");
  return BigInt(n);
}
function canonShiftLeft(a: number, n: number): number { const c = canonShiftCount(n); return canonInt(Number(BigInt.asIntN(64, BigInt(a) << c))); }
function canonShiftRight(a: number, n: number): number { const c = canonShiftCount(n); return canonInt(Number(BigInt(a) >> c)); }
/** Range refinement of a parameter or a result: E3204. */
function canonCheckRange(v: number, lo: number, hi: number): number {
  if (v < lo || v > hi) canonFail("E3204", "value outside its refinement range");
  return v;
}
/** Range of a sized integer type: E3201. */
function canonCheckWidth(v: number, lo: number, hi: number): number {
  if (v < lo || v > hi) canonFail("E3201", "value does not fit its sized integer type");
  return v;
}
/** A @ts(bigint) function computes its integers and Durations as exact bigints: whether x fits Int, whose overflow is E4101 (CONFORMANCE.md §4). */
function canonBig(x: bigint): boolean { return x >= -9223372036854775808n && x <= 9223372036854775807n; }
function canonAddBig(a: bigint, b: bigint): bigint { const r = a + b; if (!canonBig(r)) canonFail("E4101", "integer overflow in +"); return r; }
function canonSubBig(a: bigint, b: bigint): bigint { const r = a - b; if (!canonBig(r)) canonFail("E4101", "integer overflow in -"); return r; }
function canonMulBig(a: bigint, b: bigint): bigint { const r = a * b; if (!canonBig(r)) canonFail("E4101", "integer overflow in *"); return r; }
function canonDivBig(a: bigint, b: bigint): bigint {
  if (b === 0n) canonFail("E4102", "integer division by zero");
  const r = a / b;
  if (!canonBig(r)) canonFail("E4101", "integer overflow in /");
  return r;
}
function canonModBig(a: bigint, b: bigint): bigint {
  if (b === 0n) canonFail("E4102", "integer division by zero in %");
  return a % b;
}
function canonNegBig(a: bigint): bigint { if (!canonBig(-a)) canonFail("E4101", "integer overflow in unary -"); return -a; }
function canonAbsBig(a: bigint): bigint { const r = a < 0n ? -a : a; if (!canonBig(r)) canonFail("E4101", "integer overflow in abs"); return r; }
function canonMinBig(...xs: bigint[]): bigint { let r = xs[0]; for (let i = 1; i < xs.length; i++) if (xs[i] < r) r = xs[i]; return r; }
function canonMaxBig(...xs: bigint[]): bigint { let r = xs[0]; for (let i = 1; i < xs.length; i++) if (xs[i] > r) r = xs[i]; return r; }
function canonClampBig(x: bigint, lo: bigint, hi: bigint): bigint {
  if (lo > hi) canonFail("E4108", "clamp with lo > hi");
  return x < lo ? lo : x > hi ? hi : x;
}
/** Int(f) in a @ts(bigint) function: E4103 outside the Int range, then exact. */
function canonToIntBig(f: number): bigint {
  if (!(f >= -9223372036854775808 && f < 9223372036854775808)) canonFail("E4103", "float out of the Int range");
  return BigInt(Math.trunc(f));
}
function canonFloorBig(f: number): bigint { return canonToIntBig(Math.floor(f)); }
function canonCeilBig(f: number): bigint { return canonToIntBig(Math.ceil(f)); }
function canonRoundBig(f: number): bigint { return canonToIntBig(Math.sign(f) * Math.round(Math.abs(f))); }
function canonDivDurationBig(a: bigint, b: bigint): number {
  if (b === 0n) canonFail("E4102", "duration division by zero");
  return canonF(Number(a) / Number(b));
}
/** Float32(i) of a bigint, rounded once: rounded to odd at 53 bits, which a number holds exactly, then to the nearest binary32. */
function canonF32OfBig(i: bigint): number {
  const a = i < 0n ? -i : i;
  const k = Math.max(a.toString(2).length - 53, 0);
  let t = a >> BigInt(k);
  if (t << BigInt(k) !== a) t |= 1n;
  const f = Math.fround(Number(t) * 2 ** k);
  return i < 0n ? -f : f;
}
function canonPowBig(x: number, n: bigint): number {
  let m = n < 0n ? -n : n;
  let r = 1;
  let b = x;
  while (m > 0n) {
    if (m % 2n === 1n) r = r * b;
    m = m / 2n;
    if (m > 0n) b = b * b;
  }
  if (n < 0n) r = 1 / r;
  return canonF(r);
}
function canonShiftCountBig(n: bigint): bigint {
  if (n < 0n || n > 63n) canonFail("E4109", "shift count outside 0..63");
  return n;
}
function canonShiftLeftBig(a: bigint, n: bigint): bigint { const c = canonShiftCountBig(n); return BigInt.asIntN(64, a << c); }
function canonShiftRightBig(a: bigint, n: bigint): bigint { const c = canonShiftCountBig(n); return a >> c; }
/** A @ts(bigint) function's entry and exit checks: its refinement (E3204), its sized type or Duration range, plain Int's range (E3201). */
function canonCheckRangeBig(v: bigint, lo: bigint, hi: bigint): bigint {
  if (v < lo || v > hi) canonFail("E3204", "value outside its refinement range");
  return v;
}
function canonCheckWidthBig(v: bigint, lo: bigint, hi: bigint): bigint {
  if (v < lo || v > hi) canonFail("E3201", "value does not fit its sized integer type");
  return v;
}
function canonCheckIntBig(v: bigint): bigint {
  if (!canonBig(v)) canonFail("E3201", "value does not fit Int");
  return v;
}
/** An integer leaving a @ts(bigint) function for a number: E8303 unless it is safe. */
function canonNum(x: bigint): number { return canonInt(Number(x)); }
/** An optional integer entering a @ts(bigint) function from a number: E8303 unless it is safe. */
function canonBigOf(x: number | null): bigint | null { return x === null ? null : BigInt(canonInt(x)); }
/** Stores a Float into a Float32 (nearest-even); overflow is E3202. */
function canonF32(v: number): number {
  const f = Math.fround(v);
  if (!Number.isFinite(f)) canonFail("E3202", "value overflows Float32");
  return f;
}
function canonFround(x: number): number {
  const f = Math.fround(x);
  if (!Number.isFinite(f)) canonFail("E4104", "float result is not finite");
  return f;
}
/** No `-` before a number whose digits are all zero (STDLIB.md §9.5). */
function canonAllZero(s: string): boolean { return /^-?[0.,]*$/.test(s); }
/** x with exactly n decimals, rounded from its exact binary value, ties away from zero (STDLIB.md §9.5). */
function canonFixed(x: number, n: number): string {
  const a = Math.abs(x);
  const s = a < 1e21 ? a.toFixed(n) : BigInt(a).toString() + (n > 0 ? "." + "0".repeat(n) : "");
  return x < 0 && !canonAllZero(s) ? "-" + s : s;
}
/** An Int with n decimals (STDLIB.md §9.5). */
function canonIntFixed(v: number, n: number): string { return String(v) + (n > 0 ? "." + "0".repeat(n) : ""); }
/** The sign and the hexadecimal magnitude of an Int (STDLIB.md §9.5). */
function canonHex(v: number, upper: boolean): string {
  const s = (v < 0 ? "-" : "") + Math.abs(v).toString(16);
  return upper ? s.toUpperCase() : s;
}
/** Steps 2-4 of STDLIB.md §9.5 on a digits text: `,`, the sign, then padding to width. */
function canonSpec(text: string, plus: boolean, comma: boolean, zero: boolean, width: number): string {
  const neg = text.startsWith("-");
  let digits = neg ? text.slice(1) : text;
  if (comma && !digits.includes("e")) {
    const dot = digits.indexOf(".");
    digits = (dot < 0 ? digits : digits.slice(0, dot)).replace(/\B(?=(\d{3})+$)/g, ",") + (dot < 0 ? "" : digits.slice(dot));
  }
  const sign = neg && !canonAllZero(digits) ? "-" : plus ? "+" : "";
  const pad = Math.max(width - sign.length - digits.length, 0);
  return zero ? sign + "0".repeat(pad) + digits : " ".repeat(pad) + sign + digits;
}
/** The canonical text of a Duration of ms milliseconds (STDLIB.md §9.3). */
function canonDurationText(ms: number): string {
  if (ms === 0) return "0s";
  let out = ms < 0 ? "-" : "";
  let rest = Math.abs(ms);
  for (const [unit, name] of [[86400000, "d"], [3600000, "h"], [60000, "m"], [1000, "s"], [1, "ms"]] as const) {
    const r = rest % unit;
    const q = (rest - r) / unit;
    rest = r;
    if (q !== 0) out += String(q) + name;
  }
  return out;
}
/** An Int of a @ts(bigint) function with n decimals (STDLIB.md §9.5). */
function canonIntFixedBig(v: bigint, n: number): string { return String(v) + (n > 0 ? "." + "0".repeat(n) : ""); }
/** The sign and the hexadecimal magnitude of an Int of a @ts(bigint) function (STDLIB.md §9.5). */
function canonHexBig(v: bigint, upper: boolean): string {
  const s = (v < 0n ? "-" : "") + (v < 0n ? -v : v).toString(16);
  return upper ? s.toUpperCase() : s;
}
/** The canonical text of a Duration of ms milliseconds, of a @ts(bigint) function (STDLIB.md §9.3). */
function canonDurationTextBig(ms: bigint): string {
  if (ms === 0n) return "0s";
  let out = ms < 0n ? "-" : "";
  let rest = ms < 0n ? -ms : ms;
  for (const [unit, name] of [[86400000n, "d"], [3600000n, "h"], [60000n, "m"], [1000n, "s"], [1n, "ms"]] as const) {
    const q = rest / unit;
    rest = rest % unit;
    if (q !== 0n) out += String(q) + name;
  }
  return out;
}
/** Places the digits d of d × 10^(n − d.length) as Number::toString does (STDLIB.md §9.2). */
function canonLayout(d: string, n: number): string {
  const k = d.length;
  if (k <= n && n <= 21) return d + "0".repeat(n - k);
  if (0 < n && n <= 21) return d.slice(0, n) + "." + d.slice(n);
  if (-6 < n && n <= 0) return "0." + "0".repeat(-n) + d;
  return d[0] + (k > 1 ? "." + d.slice(1) : "") + "e" + (n > 0 ? "+" : "-") + Math.abs(n - 1);
}
function canonCeilDiv(a: bigint, b: bigint): bigint {
  const q = a / b;
  return q * b < a ? q + 1n : q;
}
/** A Float32 value's canonical text: the shortest digits that round to it as binary32, the closest, of two the even (STDLIB.md §9.1, §9.2). */
function canonF32Text(x: number): string {
  if (x === 0) return "0";
  const a = Math.abs(x);
  let e = Math.floor(Math.log2(a));
  if (2 ** e > a) e--;
  else if (2 ** (e + 1) <= a) e++;
  const q = Math.max(e, -126) - 23;
  const m = BigInt(a / 2 ** q); // a = m × 2^q exactly
  const p = BigInt(q - 2);      // a = 4m × 2^p
  const lo = 4n * m - (m === 8388608n && e > -126 ? 1n : 2n);
  const hi = 4n * m + 2n;
  const open = m % 2n === 1n;
  for (let k = Math.floor(Math.log10(a)) + 1; ; k--) { // candidates D × 10^k
    const num = (p >= 0n ? 2n ** p : 1n) * (k < 0 ? 10n ** BigInt(-k) : 1n);
    const den = (p < 0n ? 2n ** -p : 1n) * (k >= 0 ? 10n ** BigInt(k) : 1n);
    let dLo = canonCeilDiv(lo * num, den);
    let dHi = (hi * num) / den;
    if (open && dLo * den === lo * num) dLo++;
    if (open && dHi * den === hi * num) dHi--;
    if (dLo > dHi) continue;
    const f = (4n * m * num) / den;
    const r2 = 2n * (4n * m * num - f * den);
    let d = r2 > den || (r2 === den && f % 2n === 1n) ? f + 1n : f;
    d = d < dLo ? dLo : d > dHi ? dHi : d;
    return (x < 0 ? "-" : "") + canonLayout(d.toString().replace(/0+$/, ""), k + d.toString().length);
  }
}
/** `xs[i]`: element i, counted from the end when negative; any other index is E4002. */
function canonAt<T>(xs: ReadonlyArray<T>, i: number): T {
  const n = xs.length;
  if (i < -n || i >= n) canonFail("E4002", "no element at that index or key");
  return xs[i < 0 ? i + n : i];
}
/** A key read of a value with no element at the key: E4002. */
function canonKeyNotFound(): never { canonFail("E4002", "no element at that index or key"); }

/** A read-only Map: set, delete and clear throw. */
class CanonMap<K, V> extends Map<K, V> {
  constructor(entries: ReadonlyArray<readonly [K, V]>) {
    super();
    for (const [k, v] of entries) super.set(k, v);
    Object.freeze(this);
  }
  override set(_k: K, _v: V): this { throw new TypeError("canon: read-only map"); }
  override delete(_k: K): boolean { throw new TypeError("canon: read-only map"); }
  override clear(): void { throw new TypeError("canon: read-only map"); }
}

/** A table or keyed list: entries in source order, lookup by key. */
export interface CanonTable<K, T> {
  readonly length: number;
  readonly all: ReadonlyArray<T>;
  at(i: number): T;
  find(key: K): T | null;
}

/** A row of a table: its record, with this table's id and retired flag present. */
export type CanonRow<T, K> = Omit<T, "id" | "retired"> & { readonly id: K; readonly retired: boolean };

/** A table or keyed list, and a lookup per @stable field (`by`: the method name to the field's property): each an index built once, never a scan (CODEGEN.md §5.9). */
function canonTable<K, T, B extends Record<string, keyof T> = {}>(rows: ReadonlyArray<T>, keyOf: (row: T) => K, by?: B): CanonTable<K, T> & { readonly [P in keyof B]: (value: T[B[P]]) => T | null } {
  const index = new Map<K, number>();
  rows.forEach((row, i) => index.set(keyOf(row), i));
  const table: CanonTable<K, T> = {
    length: rows.length,
    all: rows,
    at: (i: number): T => rows[i],
    find: (key: K): T | null => {
      const i = index.get(key);
      return i === undefined ? null : rows[i];
    },
  };
  const lookups: Record<string, (value: unknown) => T | null> = {};
  for (const [name, prop] of Object.entries((by ?? {}) as Record<string, keyof T>)) {
    const at = new Map<unknown, number>();
    rows.forEach((row, i) => at.set(row[prop], i));
    lookups[name] = (value: unknown): T | null => {
      const i = at.get(value);
      return i === undefined ? null : rows[i];
    };
  }
  return Object.freeze({ ...table, ...lookups }) as CanonTable<K, T> & { readonly [P in keyof B]: (value: T[B[P]]) => T | null };
}

/** Deep-freezes plain objects and arrays (CanonMaps are already read-only). */
function canonFreeze<T>(x: T): T {
  if (typeof x === "object" && x !== null && !Object.isFrozen(x)) {
    Object.freeze(x);
    for (const v of Object.values(x)) canonFreeze(v);
  }
  return x;
}

/** A list of composites, each element typed as T on its own: no union of literal element types (DECISIONS 370). */
function canonList<T>(build: ($r: (x: T) => T) => ReadonlyArray<T>): ReadonlyArray<T> {
  return build((x) => x);
}

/** Each key's position, for this file's own lookups and checks: positions are not ids, so no file exports one. */
function canonIndex<K extends string>(members: ReadonlyArray<K>): Readonly<Record<K, number>> {
  const index = Object.create(null) as Record<K, number>;
  members.forEach((m, i) => { index[m] = i; });
  return Object.freeze(index);
}

/** A code's member, for an @codes enum or a coded id: a Map built once from the codes record; null for any other code. */
function canonFromCode<K extends string, C extends number | bigint>(codes: Readonly<Record<K, C>>): (code: C) => K | null {
  let index: Map<C, K> | null = null;
  return (code) => {
    if (index === null) {
      index = new Map();
      for (const k of Object.keys(codes) as K[]) index.set(codes[k], k);
    }
    return index.get(code) ?? null;
  };
}

/** The members not retired, in members order (DECISIONS 395). */
function canonLive<K extends string>(members: ReadonlyArray<K>, retired: ReadonlyArray<K>): ReadonlyArray<K> {
  const gone = new Set(retired);
  return Object.freeze(members.filter((m) => !gone.has(m)));
}
// ---------------------------------------------------------------------------
```

`Object.keys` keeps entry order because a key is a Canon word, never an array index. A key or member named `__proto__` is written as the computed key `["__proto__"]` in every object literal TypeScript keys by Canon words (an id's or enum's `Codes` and `Names`, a table's records), since a plain `__proto__:` would set the prototype and drop the entry.

### 8.3 Binary data reader

A `data`-mode file reads its values from their binary data files (BINARY.md) and does no I/O. Its
binary helpers follow its readers, like the decoders' helpers (§8.1), only those it uses; the
exported ones below are normative text, and the others are fixed by their contract here
(DECISIONS 415, 632).

```ts
/** Bytes [start, end) of a binary data file (BINARY.md §5.4). */
export interface CanonRange {
  readonly start: number;
  readonly end: number;
}

/** The caller's read of bytes [start, end) of a binary data file, exactly end - start of them (fewer only when canonFetchHead asks for the first 65,536 bytes of a shorter file); chunk is the chunk's number, -1 for the head. Generated code does no I/O and calls it only from load and canonFetchHead. */
export type CanonFetchRange = (start: number, end: number, chunk: number) => Promise<ArrayBuffer | Uint8Array>;

/** A table or keyed list read from a binary data file. The head is checked at open; a chunk's rows are checked and built together at its first use, and kept. A row of a chunk not held throws, naming the chunk and its bytes. */
export interface CanonData<K, T> extends CanonTable<K, T> {
  /** How many chunks the file has; a chunk holds 256 rows, the last one the rest. */
  readonly chunks: number;
  /** The row number of key, or -1 when the file has no such row; reads only the head. */
  indexOf(key: K): number;
  /** The chunk holding row i. */
  chunkOf(i: number): number;
  /** Where the chunk lies in the file. */
  rangeOf(chunk: number): CanonRange;
  /** Whether the chunk's bytes are held. */
  attached(chunk: number): boolean;
  /** Holds the chunk's bytes, exactly rangeOf(chunk) of the file; checks and builds its rows first, and throws, naming the chunk, when they are not that chunk. */
  attach(chunk: number, bytes: ArrayBuffer | Uint8Array): void;
  /** Reads through fetchRange, and attaches, each chunk not held that holds one of keys, or every chunk not held without keys: one call per chunk, issued together, attached in chunk order. */
  load(fetchRange: CanonFetchRange, keys?: Iterable<K>): Promise<void>;
}

/** The byte size of a binary data file's head, from at least its first 24 bytes; throws when they are not the start of a canon-bin/1 file. */
export function canonHeadSize(prefix: ArrayBuffer | Uint8Array): number;

/** The head of a binary data file, for open: one fetchRange of its first 65,536 bytes, and one more only when the head is longer. */
export function canonFetchHead(fetchRange: CanonFetchRange): Promise<Uint8Array>;
```

- **Opening.** `open<V>(bytes)` takes a prefix of the file's bytes from offset 0, a multiple of 8
  bytes long. For a table or keyed list, at least its head (`canonHeadSize`) and at most the whole
  file: every chunk wholly inside them is held; it returns `CanonData<K, CanonRow<T, K>>` for a
  table, with a `findBy<F>` per `@stable` field (§5.9), and `CanonData<K, T>` for a keyed list, `K`
  the key type of §5.9. For a record value it takes the whole file and returns the record. It checks
  the head as BINARY.md §6.1 orders, reading a prefix as §6.4 says (a coded table's id set included,
  against the codes this file holds, §5.3), before it returns.
- **The head.** `canonFetchHead(fetchRange)` calls `fetchRange(0, 65536, -1)`; fewer bytes are
  accepted only there (a shorter file), but not fewer than 32, and more are refused; when the head
  is longer than what it got, it calls `fetchRange(got, H, -1)` once and joins the bytes. A file
  whose head is at most 64 KiB costs one request, and `load(fetchRange, [k])` then one request for
  the chunk holding `k`.
- **Rows.** A chunk is checked (BINARY.md §6.2: its checksum, its row ends, its length and padding,
  then every row to its end, refinements included, §5.15) and its rows are built in one pass, at
  `attach` or at the first read that needs it; they are kept, so a row keeps its identity
  (`find(k) === at(i)`, DECISIONS 401). `load` and `all` attach chunks in ascending order. A row is
  a frozen object of the package's row type, the same shape `baked` writes (`CanonRow<T, K>` with
  this emit's id type, §5.3). `all` builds every chunk; a read that needs a chunk not held throws,
  naming the chunk and its bytes; a lookup that finds no key returns `null` without one. A lookup object a row holds is keyed in its domain's order (§5.10: entry order for a table, member order for an enum, read over `<E>Members`), the order `baked` writes, whatever order the file stores its cells in (BINARY.md §4.12).
  `findBy<F>` builds its index from `all` on its first call, keeping the first row of a repeated
  value, except a coded table's code field,
  which reads the head (`find(<id>FromCode(code))`, §5.3). A dependent value's arm is its tag (§5.6).
  Repeated keys are found by sorting, never by a hash. Opening a file of `n` bytes and building every row retains at most `n × <v>AllocPerByte` bytes, a constant of the value's type that the file exports (BINARY.md §7): the heap the reader keeps once it returns, measured after garbage collection, so its temporaries (key and start arrays, a map's entry pairs, a lookup's cell array) are not counted, and its per-file fixed costs (the container, its head, its closures, each chunk array's fixed part, which grows with the chunk count by well under one byte per kilobyte of file) are a baseline outside the bound. Every array a reader keeps is built at its exact length; the generator computes the constant from upper bounds measured in V8 (the table below), each element charged against the fewest bytes the format writes it in. `at`, `chunkOf`, `rangeOf`
  and `attach` given an index outside the table or its chunks throw a `RangeError`.
- **Bytes.** Integers are composed from their bytes by shifts, floats read with `DataView` getters
  with `littleEndian` `true`; no typed array is laid over the file's bytes (BINARY.md §6.6). Strings
  are decoded by a `TextDecoder("utf-8", { fatal: true, ignoreBOM: true })`; a `String` key is
  compared as its UTF-8 bytes. Positions that are `bigint` (§4.1) are read exactly as bigints; an
  `Int` or `UInt64` held as a number past ±(2^53 − 1) is refused (`E8154` `tsUnsafe`, §5.15).
- **Failures** throw an `Error` (not `CanonEvalError`) whose text is an `E8154` template
  (BINARY.md §6.5) labelled `<value>.cbin`, the same bytes as Go, C++ and `canon decode` give for
  the same failure; `canonHeadSize` and `canonFetchHead` label theirs with their own name. Five
  variants are TypeScript's alone (BINARY.md §6.4): `headShort`, `wholeFile`, `notAttached`,
  `attachLength` and `fetchLength`.
- **Transport.** A range read addresses raw file offsets, so the file is served without content
  coding, or split at deploy into its head (`[0, canonHeadSize)`) and one object per chunk
  (`rangeOf`), each of which may be compressed; `CanonFetchRange`'s `chunk` names the object.
  A chunk of another build, or bytes a server re-encoded, are refused by their length or checksum;
  a server that ignores `Range` is refused by `canonFetchHead` (`fetchLength`) when the file is longer than the first read (64 KiB); a smaller file it serves whole is read.
- Every top-level constant a reader adds is a literal under one `/*#__PURE__*/` per call (§8.1,
  DECISIONS 433), an enum's members sorted by code included; caches are filled on first use.

  | what a TypeScript reader keeps | bytes |
  |---|---|
  | a value slot (a property, an array element) | 8 |
  | a frozen object literal of k properties (a record, a case, a row, `{ branch, value }`) | 64 + 8k up to 127 properties, 64 + 56k beyond |
  | an object built by adds of k properties (a lookup level, a row copied from another package's record) | 64 + 16k up to 1,020 properties, 64 + 56k beyond |
  | a frozen array of n elements | 56 + 8n |
  | a `CanonMap` of e entries | 192 + 56e |
  | a `Float`, or an integer whose range passes ±(2^30 − 1) held as a number | 16 (written in 4 or 8 bytes; a boxed integer in 5 at least) |
  | a `bigint` | 24 |
  | a `String` of L UTF-8 bytes | 24 + 2L |
  | a `@json(bits)` list | an array of its members: up to 7 members against its first byte, 7 per further byte |

### 8.4 Sample (teamboard, abridged)

```ts
// GENERATED by canon from teamboard/. DO NOT EDIT.
import type * as sovcommon_roles from "../roles.generated.js";
import type * as sovcommon_ui from "../ui.generated.js";

export type StatusId = "open" | "taken" | "fixed" | "verified" | "wont_do" | "duplicate";

/** One point of the post lifecycle. */
export interface Status {
  readonly id?: StatusId;
  readonly retired?: boolean;
  readonly tone: sovcommon_ui.Tone;
  readonly label: string;
  /** A terminal status closes the post. It can still be reopened through `next`. */
  readonly terminal: boolean;
  /** The closed set of statuses a post may move to from here. */
  readonly next: ReadonlyArray<StatusId>;
  /** Inputs a transition INTO this status must collect. */
  readonly requires: ReadonlyArray<PostField>;
  readonly optional: ReadonlyArray<PostField>;
  /** Who, besides a triager, may make the transition into this status. */
  readonly by: Actor | null;
}

export const statuses: CanonTable<StatusId, CanonRow<Status, StatusId>> = /*#__PURE__*/ canonTable(/*#__PURE__*/ canonFreeze(/*#__PURE__*/ canonList<CanonRow<Status, StatusId>>(($r) => [
  $r({ id: "open", retired: false, tone: "warning", label: "Open", terminal: false, next: ["taken", "wont_do", "duplicate"], requires: [], optional: [], by: null }),
  // …
])), ($e) => $e.id);

/** sovcommon's CanTransition. */
export function canTransition(from: StatusId, to: StatusId): boolean {
  return CAN_TRANSITION[StatusIdIndex[from] * 6 + StatusIdIndex[to]];
}
```

---

## 8a. C

The C target (`emit c`, DECISIONS 721-733; `data` mode, 769-778). These rules are the public API of generated C ([§1.3](#13-stability): normative), but for §8a.2, which fixes the reference layout of baked data. `pfx` is the emit's prefix (CN-01, §3.3), `V` the UpperCamel of a value, `T` a record type, `X` a variant type, `D` a dependent type, `P` a position path (CN-04). Where this section names a construct C++ also has, the C result equals C++'s `baked` result (CT-01). Rule ids (`CL-`, `CS-`, `CN-`, `CT-`, `CBR-`) are stable; a number missing from a series was never assigned.

### 8a.1 Files and modes

- **CS-01 Files.** Per copy: `<out>/<last>.gen.h`, `<out>/<last>.gen.c` (always written, as `.gen.cpp` is), `<out>/canon_c.h`, in `data` mode `<out>/canon_c_bin.h` and `<out>/canon_c_bin.c` (§8a.12 CBR-12), and `<out>/<last>.defines.gen.h` when a declaration of the package has `@cpp(defines:)`, the same bytes C++ writes (DECISIONS 733). A header includes `"canon_c.h"` from its own directory, then the headers of imported packages by relative path (§2.8). Markers (§2.4): `// GENERATED by canon from <dir>/. DO NOT EDIT.` on `.h` and `.c`; `// GENERATED by canon: C runtime c_v1. DO NOT EDIT.` on `canon_c.h`, `// GENERATED by canon: C runtime c_v1 (binary). DO NOT EDIT.` on `canon_c_bin.h` and `canon_c_bin.c`. Each file's header is its marker alone (§2.5). A C and a C++ emit writing into one directory collide on `<last>.gen.h` (WIRE.md's `E8152`): give them different directories. `canon_c.h`, `canon_c_bin.h` and `canon_c_bin.c` join `build`'s runtime files, so identical copies written by several emits into one directory are no collision (§2.3).
- **CS-02 Options.** `emit c { out, mode, values, prefix, header }`. `out` is a directory, a root name or a list of them (copies, §2.1). `mode` is `baked` (default), `data` (§8a.12) or `types`; `embedded` is `E8019` `unbuilt` with `alt` `baked` (DECISIONS 721, amending 320; 769). `values` as every code target. `prefix` (CN-01). `header` is `inline` (default) or `stable` (CS-05). `package`, `namespace` and `open` are no options of `c` (`E8003` `option`): C has no Go package, no namespace, and no JSON decoder an open enum would serve.
- **CS-03 Several C emits of one package** follow §2.1's rules (`E8002` `root`, `options`); two C emits of one package with one prefix are `E8002` `prefix`, at the later emit's target word (a prefix CN-01 refuses is not compared): a program linking both would hold two definitions of one external symbol, which a C linker reports only when both are linked statically.

**`types` mode.** `types` mode declares constants, enums with their helpers, kind and branch enums, ids (coded ids as enums with their tables; other table ids as `canon_str` keys), view structs and their `Get<F>`, bound constants and the defines header; `.gen.c` holds the enum and id helpers and the pool of their strings. Row types are per position of a value, so `types` mode declares none. No value, no lookup (`E8014`, as C++), no decoder: no JSON exists in C, so §2.2's row "public decoders" reads "C: none" (EMT-07's exception). A `types` header serves 0.5.3: a `data` emit's types are these declarations. What C++ `types` refuses for want of a value (computed defaults, another package's stored functions: `E8014`) C refuses too, though C has no decoder (DECISIONS 738).

### 8a.2 The layout

The storage of a baked value is reference layout (§1.3): no program names it, and it may change in any build. These rules fix it so that the chooser can be written and checked, and so that "the fewest bytes" is a computation, not a judgement (DECISIONS 723). All arithmetic on codes, widths, bases and bit positions is unsigned 64-bit.

#### 8a.2.1 Segments and columns

- **CL-01 Segments.** A baked value is a tree of segments, each an array of rows. The root segment of a value holds: a table's entries in entry order, retired entries included; a keyed list's or list's elements in source order; a map's pairs in source order; a record's or variant's one row. Every field, at any depth, whose type is a list, a keyed list, a `table` field or a map has a child segment whose rows are, in parent-row order, the concatenation of every parent row's elements (a map's pairs, keys and values side by side); a list of lists nests a segment per level. A method with finite parameters has a child segment of D cells per row (D the product of its domain sizes, §5.10's domain order). Segments are numbered in the order their fields are declared, depth first.
- **CL-02 Recursive types.** C++ `baked` accepts a record or a variant that reaches itself through a list, a map, a dependent map, a keyed list, a `table` field or an optional field: `classDeps` makes the collection links weak, `boxed` makes an optional record or variant field that reaches back weak, and `closes` refuses only a cycle held by value. C bakes every one of them:
  - **A recursive type is a record, a variant or a case with fields that lies on a cycle of its package's class graph, the graph whose edges are `ir`'s class dependencies, `deps` (a variant to each case with fields; a record or case to every class its fields and stored results hold, through lists, maps, dependent maps, keyed lists, `table` fields and optionals, weak and strong alike).** It is computed once per package as the strongly connected components of that graph (Tarjan's algorithm over `packageClasses` in its order, `deps` in declaration order), a class being recursive when its component holds more than one class or an edge to itself. Package imports have no cycle, so no component crosses packages.
  - **A cut** is a field of a recursive type whose type holds (`classDeps`) a class of the same component. It is a rule of the type: the same fields are cuts in every value, and the view of the type holds each cut as a handle, never by value, so one view per type serves every value even under mutual recursion (`A { b: B }`, `B { a: A? }`: both `A.b` and `B.a` are cuts).
  - **One segment per recursive class.** A value has one segment for each recursive class it reaches, holding every instance of that class the value holds, wherever it stands. Every occurrence of the class, cut or not (a field, an optional field, a list, keyed list or `table` field element, a map or dependent-map value, the value's own elements when its root is the class), is stored as a row index into that segment: a field as a row-index column (an optional one with a presence form), a collection as a child segment whose element (or value) column holds row indexes. A case with fields is a position of its variant's rows (its fields flattened under the kind guard), recursive with its variant. A recursive class is never flattened into its parent.
  - **Rows.** Rows are appended by one queue. First the occurrences met outside the class segments, in the value's **walk order**: the value's rows in order (its elements, entries or pairs; a record value's one row), and in each row its fields in declaration order, depth first through flattened records and the active case, a collection's elements in order (map values in pair order) before the next field; each occurrence met is appended to its class's segment and put on the queue. Then each queued row in turn, in queue order, contributes its own occurrences, met in the same walk order, appended and queued the same way. A value whose root is a recursive class has its own elements as the segment's first rows, in order, so `Len` and `At` count them and the segment is longer. **The walk order is field-major** (DECISIONS 735): within a segment, one field's occurrences are met over all its rows, in row order, before the next field (fields in declaration order, depth first through flattened records and the active case; a collection's elements in order), rather than all of one row's fields before the next row; queued rows are then taken in queue order the same way. Within one generation, occurrences met in several segments (mutual recursion) are ordered by their slot's schema ordinal (declaration order, depth first). It makes the columns of two non-cut fields of one class identity at 0 bytes where row-major does not.
  - **Values are trees.** A Canon value holds no cycle: every value is immutable (EVALUATION.md §4.1) and a value that reads itself while it is built is a cycle between values (`E4301`, EVALUATION.md §3.2); refs are keys, never followed. So the walk is finite, and an instance written twice in the source (a `let` used at two places) is stored once per occurrence, as every target's data holds it.
  - **Positions.** The segment of class `C` in value `V` is the root position `<V>` when `V`'s rows are instances of `C`, else `<V>_<C>` (CN-04).
  - **No view holds itself by value.** A view's by-value members are field edges of `deps` (a record's or case's field held by value) and the case views inside a variant's union, which `deps` draws from a variant to each case with fields. A cycle of `deps` leaves a case only through a field edge, since variant-to-case edges only enter cases, and every field edge inside a component is a cut, held as a `canon_rec` handle, never by value. A stored result held by value that would close a cycle is refused (`E8019`; DECISIONS 284: a stored export fn "whose result type reaches its receiver's own declaration by value … has no finite set of results to write"). Tarjan's algorithm follows only the package's own classes, and no cycle spans two packages, imports being acyclic (`E2002`, TYPES.md §3.1). So every view struct is finite.
- **CL-03 Columns.** A segment holds one column per leaf position of its row type, in declaration order, depth first:
  - a required nested record of a type that is not recursive is flattened into its parent's columns;
  - an optional nested record adds one Bool presence column, and its fields' columns are absent where it is none;
  - a variant position has a kind column (the case's declaration ordinal) and every case's field columns, absent where another case holds; an optional variant has no presence column, its none being an absent cell of the kind column (CL-04), and an optional dependent value's none is an absent cell of every branch column;
  - a dependent value has one column per branch that is not `Never`, absent where another branch holds. Its branch is computed from the discriminant through the type's `match`, with no column, only where the discriminant is a field of the same row (CS-13); everywhere else (a discriminant read through a ref, through an enclosing record, a dependent map's key, a list's elements sharing their field's discriminant across rows) the segment holds a **branch column** under CL-06's forms (most often the constant form, 0 bytes). Where the discriminant's path crosses a ref into a table C holds no rows of, the branch column is the key-to-branch table C++ writes (§5.6), in column form, computed at build time from the build's values;
  - a stored per-row result (a precomputed method) is a column, as a field is;
  - a table's key and a coded table's `@stable` code field have no column: they are the id's key and code tables (CL-18), read at the row's position. Where a table's rows are a recursive class, the class's segment (CL-02) holds nested instances that are no entries beside the entries, so it keeps the code field as a column over every row (DECISIONS 735); the table's retired bits are its id block's, over the entries only (DECISIONS 757). A keyed list's key field is an ordinary column. A `table` field's keys are per instance (§5.8: a table field's key is a string): they are a string column of its child segment, with a retired column beside it;
  - a table's retired flag is a Bool column (constant `false` in almost every value).
- **CL-04 Codes.** A column maps every present cell to an unsigned 64-bit code, or to a float:
  - integers and `Duration`s (milliseconds) by value, a signed one through its two's-complement bits so that frame of reference subtracts in unsigned 64-bit; `Bool` as 0 or 1; an enum by its declaration position, never its `@codes` code (the enum's code table gives the code, CS-08), except another package's `@codes` enum, held by its code (DECISIONS 754 (3): no array of the owner's translation unit is read, CS-16); a variant kind by the case's ordinal; a branch by its ordinal;
  - a `ref` into a table (not a keyed list) whose rows the build holds in C, a table of a package whose C emit is `baked`, this value's included, and a ref into any coded table of this package in every mode, by the target's entry position; a ref into another package's coded table by the target's code (DECISIONS 753 (1)); a `ref` into a keyed list by its key, in the key's code, since a keyed list has no id and its rows may be another value's; every other `ref` (a `local` or define table, a `let`-path ref, a non-coded table of a package whose C emit is `data` or `types`) by its key, in the key type's code; an occurrence of a recursive class by its row in that class's segment (CL-02);
  - a `String`, asset or literal union by its pool string (CL-15, CL-16); a literal union's string is its wire string, as C++ writes it and BINARY.md §4.10 reads it: a literal, an enum member's wire name, a ref's key as `KeyWire` gives it (an enum-keyed ref, the member's wire name), a base value whose wire string equals a literal being that literal (TYPES.md §13.2; DECISIONS 735);
  - a `Float` or `Float32` by its bits (CL-06's float forms). A cell is absent where its optional is none or its guard (an optional record, a case, a branch) does not hold.

#### 8a.2.2 The forms of a column and the chooser

- **CL-05 Widths.** For an unsigned 64-bit `x`, `W(x)` is 0 for 0, else the bit length of `x` (so `W` of a full-range span `hi − lo` is at most 64). A packed array of `m` codes of width `w` costs `P(m, w)` bytes: 0 when `w = 0`; `⌈m·w/8⌉ + 3` when `1 ≤ w ≤ 25` (the 32-bit window reads 3 bytes past the last code, CL-11); `⌈m·w/8⌉ + 7` when `26 ≤ w ≤ 57`; `8·m` when `w ≥ 58` (a typed 64-bit array, no packing, no tail).
- **CL-06 Forms of a scalar column.** Over the column's `n` rows, with `k` present cells, codes from `lo` to `hi` and `d` distinct codes, the value coding is either **frame of reference** (code − `lo` in unsigned 64-bit, width `W(hi − lo)`; a string's offsets have `lo` = 0) or a **dictionary** (the index of the code among the `d` distinct codes sorted ascending, width `W(d − 1)`, plus the dictionary array, `d` entries at the narrowest of 1, 2, 4 or 8 bytes that holds them, signed when the values are signed and `lo` < 0). Floats: **raw** (a typed `float` or `double` array, 4 bytes per cell for `Float32`, or for `Float` when every value is exactly a binary32, else 8) or a **float dictionary** (the distinct values sorted by their bits as unsigned integers, 4 or 8 bytes each by the same test, plus `W(d − 1)`-bit codes). A column whose cells are row indexes of a ref into a coded table, or of a recursive class, is never dictionary-coded, so its read stays within three dependent loads. A row-index column of a recursive class also allows the **identity** coding: the index is the row (dense forms) or the cell's rank among the present cells (bitmap + rank + present) plus a base written as a literal, at 0 code bytes. It is valid only when **every** present cell's index equals its row (or its rank among the present cells) plus the base, which the chooser tests on the indexes themselves, never infers from the shape; it is then costed with the other codings, and on equal bytes identity comes before frame of reference. With CL-02's walk order it holds, for example, for a field that is the only occurrence of its class in each row's walk, and not for two fields of one class in one row, which interleave (two fields `left` and `right` of one class present in every row give `left` 0, 2, 4 … and `right` 1, 3, 5 …: see CL-02's walk order). The forms, in tie-break order: A `Bool` column's dense form (form 2) is a bitmap; its `bitmap + dense` form keeps packed codes `P(n, 1)` (DECISIONS 737). The identity coding applies in the dense, `bitmap + dense` and `bitmap + rank + present` forms, never the sentinel form, whose code `c + 1` has no bytes to live in (737).
  1. **constant**: every cell present and equal, or every cell absent: 0 bytes; the getter returns the value.
  2. **dense**: `k = n`: `P(n, w)` (raw floats: `n` × 4 or 8).
  3. **sentinel** (`k < n`): `P(n, W(c + 1))`, `c` the largest present code, absence written `c + 1`; not for raw floats, and not when `c = 2^64 − 1`.
  4. **bitmap + dense**: `B + P(n, w)`, absent rows coded 0.
  5. **bitmap + rank + present**: `B + R + P(k, w)`: only present codes, found by rank (CL-08).
  6. **bitmap + constant**: every present cell equal: `B`.

  `B` is `8·⌈n/64⌉`, or 0 when an equal bitmap is already emitted in the segment (CL-07); `R` is the rank directory's bytes, or 0 when that bitmap's directory is already emitted. Each form is costed with each coding the column allows (frame of reference and dictionary; raw and float dictionary), adding the dictionary's bytes; the chooser takes the fewest bytes over every (form, coding) pair, ties broken by the form order above, then frame of reference before dictionary and raw before float dictionary. A `Bool` column is an integer column of width 1 whose dense form is a bitmap (CL-07 shares it). A column's arrays are emitted in this order: its dictionary, its bitmap, its rank directory, its codes.
- **CL-07 Shared bitmaps.** Bitmaps (presence, Bool, non-empty lists) are `uint64_t` arrays, bit `r` of word `r/64` for row `r`. Within one segment, a bitmap equal word for word to one already emitted is not emitted again: the later column reads the earlier array. Costs are charged greedily in column order (CL-21): the first column with a pattern pays for it. Any two arrays of one object, bitmap or not, with equal element type and bytes are written once (CL-21, DECISIONS 766 (4)). On `items.items` 41 sparse columns hold bitmaps of 962 B plus 241 B of rank each.
- **CL-08 Rank.** A rank directory has one counter per 64 rows, `rk[j]` the set bits of words `0 … j−1`, at the narrowest of 1, 2 or 4 bytes that holds `k`. `rank(r) = rk[r/64] + popcount(bm[r/64] & (2^(r mod 64) − 1))`.
- **CL-09 List columns.** A list, keyed list, `table` field, map or finite-parameter method holds, per parent row `r`, `end(r)`, the number of child rows up to and including `r`'s; `begin(r) = end(r − 1)`, 0 for the first row. Forms: empty everywhere (0 bytes); **dense ends** `P(n, W(total))`; **sparse ends** (a non-empty bitmap, its rank and the ends of the non-empty rows only) `B + R + P(k, W(total))`, where a row `r` with `rank(r) = 0` begins at 0 and an empty row ends where it begins; fewest bytes, ties in that order. An optional list or map adds a presence column (absent and empty differ). A cell count `D` per row (methods) needs no ends: row `r`'s cells start at `r·D`.
- **CL-10 Bits lists.** A `@json(bits)` list (a `@codes` enum whose codes are single bits, WIRE.md §5.3) may instead be stored as one integer column of masks under CL-06, **only when every row's list is strictly ascending by code**: then the mask lists exactly its elements in their source order, so the result is the same as C++'s `baked` list. Otherwise, or when it is not fewer bytes, it is a child segment like any list.

**The CPU rule.** A form is refused when a getter stops being constant-time (CL-14), or when it costs more than twice the time of the next-smaller constant-time form for less than 10% of the value's bytes. It decided the form set above once, by measurement (DECISIONS 723); the chooser itself only counts bytes. Refused by it and absent from the set: sorted (row, value) pairs, decode-on-access `canon-bin/1` and compressed strings. A new form needs an ADR.

#### 8a.2.3 The bit reader and the arrays

- **CL-11 Bit order and reading.** Code `i` of a packed array of width `w` sits at bit `i·w`; bit `b` of the stream is bit `b mod 8` of byte `⌊b/8⌋`; a code's least significant bit comes first. The generator writes `unsigned char` arrays, so the bytes do not depend on the host. `canon_c.h` reads `w ≤ 25` through a 4-byte window (`canon_c_bits32`) and `26 ≤ w ≤ 57` through an 8-byte window (`canon_c_bits64`), composing the window from bytes by shifts, each byte widened before it is shifted (`(uint32_t)q[0] | (uint32_t)q[1] << 8 | … | (uint32_t)((uint32_t)q[3] << 24)`), shifting right by `pos mod 8` and masking. Under `__GNUC__` with `__BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__`, the window is loaded with `__builtin_memcpy` instead (never `<string.h>`); `CANON_C_PORTABLE_BITS` forces the shifts. Bit positions are `uint32_t` when the array holds fewer than 2^32 bits (every array of the real project), `uint64_t` otherwise. The 32-bit window serves microcontrollers, where an 8-byte load becomes several loads; its gain there is not measured, and `canon_c.h`'s own tests measure it. A getter on an array of 2^32 bits or more reads `canon_c_bits32(p + (pos >> 3), (uint32_t)(pos & 7u), w)`: `canon_c_bits32`'s position stays `uint32_t` (DECISIONS 739).
- **CL-12 Typed arrays.** Bitmaps are `uint64_t` arrays written as `UINT64_C(0x…)`; rank directories, dictionaries and codes of width ≥ 58 are typed integer arrays at their width; raw floats are `float` or `double` arrays written as hex float literals the generator computes from the bits. The compiler lays typed arrays out, so they are host-independent too; `canon_c.h` refuses a non-IEEE host (CS-31). CL-11 and CL-12 are tested together: `clayout`'s Go reference reader decodes the arrays the generator writes, `canon_c.h`'s own test reads the same bytes through both window paths, and the big-endian row of CT-07 compiles them.
- **CL-13 One array each, no pointer.** Every packed column, bitmap, rank directory, dictionary, id table and pool is its own `const` object, two of equal element type and bytes being one (CL-21), so `-fdata-sections -Wl,--gc-sections` drops what a program never reads. No data object holds a pointer: strings are pool offsets, refs are positions or keys, enums are ordinals. So every data byte is `.rodata` (flash on a microcontroller), file-backed and shared between processes, never dirtied, with no relocation and no initialisation. The guide documents `--gc-sections`.

#### 8a.2.4 Constant time

- **CL-14 The constant-time rule.** Every getter form the generator writes (a field, a presence, a list or map handle, `Len`, `At`, an element, a key or value of a pair, a kind, a branch, `GetId`, `Key`, `Retired`, a cursor's `Next` step, `Get(id)`, and a coded id's or `@codes` enum's code-to-position) is a fixed sequence of at most three dependent loads, shifts and masks, at most one population count, no loop and no search, with **one exception**: CL-17's search form for a code-to-position, kept only where it saves at least 10% of the bytes. The getters are **rendered from one step table**, a table in `internal/gen/c/layout` (`clayout`) mapping each (form, coding, element kind) the chooser can return to the read steps its C is written from, which `gen/c` renders from (`clayout` never imports `gen/c`); `TestFormsConstantTime` walks that same table and accepts every entry within the rule and, for the code-to-position, exactly the search form beside it; `TestChooserMinimal` shows the chooser returns no other form. Every example value's getters are also compiled out of line (`header: stable`, CS-05) with gcc `-O2 -fno-stack-protector` on x86-64 and their object code is checked (CT-16): no backward branch outside CL-17's search form, which is exempt by name; no call outside the other checked getters, the `static` helpers of its own `.gen.c`, and `CANON_C_TRAP()` (`abort`, or the trap instruction), so a rendering that strays from its steps is caught. The population count is inline on every target (CS-32), so a freestanding object has no undefined symbol (CS-34). The operations that are not getters are bounded and named where they are defined: `Find`, `FindBy<F>`, `FromWire`, `FromCode` (boundary lookups, CL-17), a map's `Find` (CS-14), `At` of a mask-form bits list (one select in a 64-bit word, at most 63 steps, CS-14), an enum's `LiveMember` (a scan of at most the member count, DECISIONS 748 (5)), and `Read`, `ReadRec`, `ReadAt`, `ReadValueAt` (they call the getters). The composed reads count too: a mask-form bits list's `Len` (one population count) and a ref into a coded table (its position, then the target's code table) are getters of the step table (737).

#### 8a.2.5 Strings

- **CL-15 The pool.** Each package has one pool holding every string its C output reads: the strings of the values the emit selects, of its functions, constants and type blocks (enum names and wires, kind and branch names, table keys), and no other: a string only an unselected value holds is not written (DECISIONS 766 (3)). A string's bytes are its UTF-8 bytes, an embedded NUL included. The empty string is never stored. The other unique strings are deduplicated and suffix-shared: those that end no other unique string are **kept**, laid out sorted by bytes with nothing between them (keys are unique, so the order has no tie); each other string is placed at the tail of its **host**, the kept string that comes first in byte order among those it ends, at offset `host + len(host) − len(string)`. The array is written as an `unsigned char` brace initialiser of hex bytes, never a string literal: one literal over 4,095 bytes breaks `-std=c99 -pedantic -Werror` (`-Woverlength-strings`), and a pool of real size holds megabytes. It has no terminator; a package whose pool would be empty writes one 0 byte (C has no empty array). Its name is CN-03's, with no hash: the pool's bytes are not in any stamp (CS-04), so a string edit rewrites `.gen.c`, not the header.
- **CL-16 A string cell** is a place in the pool and a length. How the length is stored is **one choice for every package**, made by measurement: the fewest bytes among the constant-time forms (CL-14). The two candidates:
  - **(a) a length column.** The cell is two integer columns, offset and length, sharing one presence. The presence is decided once for the cell: none (`k = n`), a bitmap (`B`), or a sentinel in the offset column (offset code `c + 1`). Over the present cells, the offset column is frame of reference from 0 at `W(max offset)` bits, dense (`n` codes, absent rows 0 or the sentinel) or present-only (`k` codes found by the shared rank, `R`); the length column is constant (0 bytes), or frame of reference from the smallest length at `W(max − min)` bits over the same `n` or `k` codes. Or a **pair dictionary**: the `d` distinct (offset, length) pairs sorted by offset then length, two packed arrays `P(d, W(max offset))` and `P(d, W(max − min length))`, and one code column of `W(d − 1)` bits under CL-06's forms. Cost: the sum of the arrays named, the chooser taking the fewest bytes as in CL-06, ties in CL-06's form order, then columns before the dictionary. Read: the presence; then the code or the two codes (the rank first when present-only); then, for the dictionary, the two dictionary entries (independent loads): at most three dependent loads.
  - **(b) a length prefix** (each kept string preceded in the pool by its length as a varint; suffix sharing stops; one offset column) is refused.
  - A terminated pool with a length taken by `strlen` is not constant-time for `canon_str` and is refused.

  **Every package uses (a)** (DECISIONS 735): over the real project's 155 packages, (a) holds 16,117 bytes fewer than (b), (b)'s offsets counted from 0 as CL-06 says. An absent or empty string reads as offset 0, length 0: its `ptr` is the pool's start, never NULL. A program needing a C string copies it with `canon_str_copy` (CS-32); C++ consumers make a `std::string_view` of `{ptr, len}`.

#### 8a.2.6 Lookups and the id tables

- **CL-17 Lookups.** A lookup by an external key happens at the boundary, once per key, so it takes the fewest bytes; a code-to-position runs on every access by id and follows the getter rule (CL-14): Costs are compared as packed arrays `P()` in bytes, tails included, never in bits (737). A coded table's `@stable` `String` field has its `FindBy<F>` index as a table that is not coded does (CS-10); only the integer code field is served by the code-to-position. In the tenth rule, the bytes of the table's value are its id block's array bytes, its key cells and codes: pool bytes, other indexes, retired bits and the value's segment columns are not counted (737, 757, 760).
  - **by string** (an id's or enum's `FromWire`, a table's `Find`, a `String`-keyed keyed list's `Find`): a sorted index, the positions sorted by key bytes, packed at `W(n − 1)`, binary-searched by comparing the key column in place (no copy of the keys); no index at all when the positions are already in key order. A CHD perfect hash is refused: 25% more bytes than the byte-wide sorted index.
  - **by integer or enum** (`Find` of an integer- or enum-keyed keyed list, `FindBy<F>` of a `@stable` field of a table that is not coded): the smaller of a direct array over the key span (`span × W(n)` bits, `n` for no row) and the sorted index (`n × W(n − 1)` bits, 0 when the rows are in key order), searched through the key column; on equal bytes, the direct array.
  - **by code** (a coded id's and a `@codes` enum's `OrdinalOfCode`, which `Get(id)`, `ToPosition`, `FromCode` and `FindBy<code>` read): offset when every code is the first plus its position (0 bytes); otherwise direct (`span × W(n)` bits, `n` for no entry), unless the search form (the code table read in ascending order: 0 bytes when the members are in ascending code order, else a permutation of `n × W(n − 1)` bits) saves at least 10% of the bytes of the table's value (for an enum, of its code table) plus the direct array; on equal bytes, direct.
- **CL-18 The id tables.** A table's id block holds, by entry position: the keys (CL-16's cell forms), for `ToWire` and `FromWire`; for a coded table the codes (frame of reference from the smallest code), read by the value's `GetId`, its `@stable` field's getter and every ref into it; the sorted key index (CL-17); the code index (CL-17); the retired bits when an entry is retired. The block exists in every mode in which the id is an enum (CS-09), so it is never duplicated by the value.
- **CL-19 Functions' storage.** A lookup's cells are one column in §5.10's domain order, under CL-06's forms (no presence unless the result is optional). A lookup whose result is a record, list, map, variant or dependent value is stored as a value whose rows are its cells, one row per cell (CS-25); a precomputed function's such result is a value of its own type with its natural rows, read through that value's accessors (CS-24: a record one row, a list or map its elements or pairs), named `<Fn>Result` (DECISIONS 737). A precomputed scalar `String` result and the key of a `ref` result are pool strings (CL-15).

#### 8a.2.7 Determinism

- **CL-21** Every choice is a pure function of the IR value and the schema: columns and segments in declaration order, depth first, cases in declaration order, branches in branch order; arrays numbered in emission order (a column's in CL-06's order); a bitmap shared with the first equal one of its segment; two arrays of one object with equal element type and bytes written once, within a block, and across blocks when at least one is `static`, whose readers then name the other (two externs of two blocks stay apart, and a type block's externs holding pool places are never merged with one another); an array's number its place before that merging, an enum's code arrays before its names and wires, so a string-only edit leaves a type block's text and stamp alone (DECISIONS 766 (4)); ties broken by CL-06's, CL-09's and CL-17's fixed orders; dictionaries sorted by value (floats by their bits as unsigned integers); a map's sorted-order permutation (CS-14) sorted by the key's order of §5.9 (strings by bytes, integers and `Duration`s by value, enums by declaration position, ids by entry position, coded ids by code), ties impossible since keys are unique; the pool by bytes; recursive instances by CL-02's queue. No map is iterated, no clock, host or environment is read (DOCTRINE §5).
- **CL-22 The layout record.** `gen/c/layout` returns, per value, a record of every array: its name, form, coding, width, base, count, dictionary length, and the array it shares. Tests compare it as a golden (`gen/c/layout`'s `testdata/records/`), the memory bench prints it beside the bytes (IMPLEMENTATION-PLAN.md §7.6), and it is never written into an output.

### 8a.3 The container, the stamp and the header forms

- **CS-04 The container and the stamp.** Each emitted value `V` has a container type `pfx_<V>`, the first parameter of every accessor of `V`. In `baked` it is `typedef struct pfx_<V> { unsigned char reserved_; } pfx_<V>;` and `static inline const pfx_<V> *pfx_Get<V>(void)` reads its **stamp object** once through a volatile pointer (DECISIONS 753 (2): an inline getter's `(void)v` lets the optimiser drop the container) and returns its address; the stamp object is `pfx_d_<V>_L<h>`, one byte of `.rodata`. Inline accessors do not read the container (`(void)v`). `<h>` is the first 16 hex digits of the SHA-256 of the value's block of the header (its declarations and inline functions, from its first line to its last) with every comment line removed and every stamp in it written as sixteen `0`: a pure function of the source and the compiler's layout rules, which changes exactly when the code the header gives a consumer for `V` changes (in `inline` mode, every data-dependent constant the block holds: a width, a base, a form, a row count, a dictionary length, a constant's value, a literal pool offset, an array's name). Every extern array an inline function of the block reads carries the block's stamp in its name (columns, bitmaps, rank directories, dictionaries; the id tables of CL-18 carry their id block's). The pool's bytes are not in any stamp and its name carries none (CL-15): an edit that only moves strings rewrites `.gen.c` and leaves the header alone. A program obtains `v` only from `pfx_Get<V>()`, which references the stamp object, so a header that does not match the data object it is linked with fails to link (undefined symbols) instead of reading wrong bits. The stamp cannot catch two versions of one header compiled into one program, which C++'s one-definition rule leaves undiagnosed too. In 0.5.3 the same type name is the reader's context, complete in the header and filled by `pfx_<V>_Open` (ADR-0031): a program moves between the modes by changing only how it acquires `v`. **A `data` emit's stamp is the same rule** (ADR-0031): every out-of-line `data` accessor is defined under a stamped name behind a `static inline` wrapper of its public name (only the container's `Len` and `At`, which read the context alone, and a collection's `Len`, which reads its handle alone, stay plain inline); one `<h>` per value hashes the value's block and the type blocks of every type it names or fills, its own package's and others', in package-path order, then declaration order; `Open`'s and the snapshot `Open`'s wrappers read each foreign type's stamp object (rule 4 below); the limit left is a view filled in one translation unit and read by a stale one. It adds `data`-mode files and symbols only: nothing of a `baked` or `types` output changes.

  **Types in the stamp.** A value's accessors cast to enum and id types and store positions in their order, so a stamp over the value block alone would miss an inserted, renamed, retired or reordered member, a changed code, or reordered table entries, which change only the type's block in the header and the tables in `.gen.c`. So:
  1. every enum, id, kind and branch type, and every record, variant and dependent type that has a view (748 (2)), `local` ones included (one rule, no second scope), has a **type block** in its owner's header, **unconditionally**, whether or not any package uses it, as make hooks are written "for each public record, variant case and dependent-type branch of its package, used or not" (§5.14, DECISIONS 323); its stamp is the hash of that block (member names, order, values, codes, counts, and retired flags where the header reads them, DECISIONS 748 (1); for a view, its members, their C types and their order), computed as a value block's is; the block declares a **type stamp object** `pfx_d_<E>_L<h>` (`extern const unsigned char`, one byte of `.rodata`, defined in the owner's `.gen.c`). **An owner's C output never depends on the packages that import it**: its header and `.gen.c` are a function of its own package, its imports and its emit's options. Cost: one byte per type in the data object; each object is its own section under `-fdata-sections`, so `--gc-sections` drops every one no program reads; without `--gc-sections` all are kept;
  2. a value's or a lookup's stamp hashes its own block **together with the type blocks of every type it names**, its own package's and other packages' alike, in package-path order, then declaration order. For another package's type the naming package reads the block from the owner's emit as copy resolution selects it (§2.8): a copy of Q already uses one copy of each imported package P and follows that copy's options (`E8004` `copyOptions`: "a copy's code follows its imports' options"), and Q's generated code already holds P's type names and Q's data P's positions, so depending on the text of P's type blocks adds no input Q's output did not already depend on;
  3. every array an inline helper of a type reads carries the type's stamp, and every helper `.gen.c` defines for a type (`ToName`, `ToWire`, `FromWire`, `IsRetired`, `FromCode`) is defined under the stamped name `pfx_d_<E>_<Fn>_L<h>` and declared in the header with a `static inline` wrapper of the public name, so a program that calls a helper of a type references its stamp. A program that names an enum without calling a helper (a `switch`, a comparison, an enumerator stored in its own struct) references nothing and reads no data: it holds the header's enumerators, which are compile-time constants of the header as a Canon `const` is;
  4. **across packages**: **every accessor of Q that returns or reads a type of another package P references that type's stamp object** with one read, `(void)*(const volatile unsigned char *)&p_d_<E>_L<h>;` (the volatile read cannot be elided, so the reference survives every optimisation level), one read per such type in rule 2's order, in the header (the header is what can be stale): `q_Get<V>()` does it before returning the container, for every type the value's block names; an accessor without a container does it in its own body when inline (a lookup, CS-25) and in its header wrapper when defined in `.gen.c` (a container-less value's `T pfx_Get<V>(void)` of a scalar or a `ref T`, CS-10; a precomputed result, CS-24; a list or map constant's `Len`, `At`, `KeyAt`, `ValueAt`, `Find`, CS-08), the wrapper calling the `.gen.c` function under its stamped name `q_d_<Fn>_L<h>`. Q's header redeclares each such object (`extern const unsigned char p_d_<E>_L<h>;`, identical to the owner's declaration, valid C), so a stale Q header always compiles and fails at link. An inline accessor that takes the container and only casts (a getter returning `p_<E>`) references nothing more, being reachable only through `v`. Cost: one byte load per foreign type per call of such an accessor; in a `-fPIC` consumer the read also costs a GOT entry, as `pfx_Get<V>`'s address of its own stamp object already does.

  Then a changed type changes its stamp and the stamp of every value and lookup naming it in any package, and a consumer compiled against an older header of either package fails to link against the rebuilt one. What a `.gen.c` rebuild can leave stale in a header without changing a stamp: Canon `const` and bound-constant macros and enumerators used without a helper, the documented exception; nothing else (lookup cell counts and parameter types are in the lookup's block; kind and branch enums, coded ids' codes and views are type blocks under rule 1, retired flags are read only by stamped out-of-line helpers (748 (1)), and within a package a view is filled only by a `Read` reached through a stamped container).

  **Inline functions without a container.** The container is what makes a stale header fail at link, so an accessor of a value that returns data and takes no container is never inline: a scalar or `String` value's `pfx_Get<V>`, a `ref T` value's key, a precomputed function's result, a lookup whose cells are in the constant form, a list or map constant's `Len`, `At`, `KeyAt`, `ValueAt` and `Find` are declared in the header and defined in `.gen.c`, in both header modes, so nothing inline reads the pool at a literal offset without a stamped symbol. The inline functions that remain without a container, and why a stale header cannot mislead through them: a lookup whose cells are not constant (it reads its stamped cells array, CL-17's rule for arrays, so a stale header fails at link); an enum's or id's `Member`, `ToPosition`, `pfx_d_<E>OrdinalOfCode` and `pfx_d_<Id>At` (each reads a stamped array, or computes from enumerator values and an offset that are the header's own compile-time constants, consistent with each other); a dependent type's branch-of-discriminant map and the view's `Get<F>` (they read no data, only the type and the caller's view). A Canon `const` stays a macro (CS-08): a compile-time constant of the header, as in any C library, so a program compiled against a stale header holds the old constant, as it would after a library's constant changed; that is the header's API, not data read at run time.
- **CS-05 `header: stable`.** The header holds prototypes only: every accessor is an `extern` function defined in `.gen.c`, every array `static` there, and `pfx_Get<V>` still returns the stamp object, whose hash now covers only the prototypes. A data edit that keeps every table's entries and their order then changes neither the header nor the stamp, so separately built programs and libraries can share the header; an edit that adds, removes or reorders entries changes the id enums (CS-09) and so the header, as in C++. Cost: every getter is a call (DECISIONS 725). The inline header changes more often: with the layout of a column under an edit that brings a new value, and with every row count (`Len`, `At`'s bound, a table's id enum) with every constant cell, and when an edit parts two columns of one value that were equal (CL-21), so an edit that adds a row rewrites it. **Inline stays the default**: it is the fastest form, a stale header fails at link (CS-04), and within one program a header change is a rebuild of the includers, as C++ `baked` is; `header: stable` is the answer for a consumer who minds.
- **CS-06 Row handles per position.** A row of a position `P` is `typedef struct pfx_<P>Row { uint32_t i_; } pfx_<P>Row;` (4 bytes), declared in the value's block: the root (`pfx_<V>Row`), every record or variant position below it (a nested record field, a list's or map's record elements, a variant's position), and every case with fields (`pfx_<P>_<Case>Row`). A record value has no root row (CS-10). A handle of one position passed to another position's accessor is a compile error in C and C++, since the two are different struct types. The index means a row of that position's segment, or the parent's row for a flattened nested record; a program obtains handles only from accessors and never sets `i_`. Another package's records (CS-16) and recursive types (CS-17) follow the same rule: a handle names the position, never the type. The compile error covers row types only: the handles a view holds (`canon_list`, `canon_map`, `canon_rec`) are generic `canon_c.h` types, so one taken from another value or position compiles; the segment-bound check of `At`, `ReadAt`, `ReadValueAt` and `ReadRec` traps when its index passes the segment, and when the index is in range it reads another row of this segment: a misuse C does not catch.

### 8a.4 Types, constants, enums and ids

- **CS-07 Scalars.** `Bool` `bool`; `Int` and `Int(…)` `int64_t`; sized integers `int8_t` … `uint64_t` (§4.1); `Float` `double`, `Float32` `float`; `String`, asset and literal union `canon_str`; `Duration` `int64_t` milliseconds; an enum its enum type; a table id its id type (CS-09); a refinement never changes the type (GEN-02). A getter returns the declared type, never a storage width, so a layout change never changes a signature.
- **CS-08 Constants and enums.** A constant is a macro, so it is a constant expression with no storage: `INT64_C(n)` for an `Int`, the sized type's `INTn_C`/`UINTn_C` for a sized one, a hex float computed from the bits (`f`-suffixed for `Float32`), `true`/`false`, a string literal (octal escapes for bytes ≥ 0x80, `?\?` for `??`, CN-07; its byte length, embedded NULs counted, is `sizeof(pfx_NAME) - 1`), `INT64_C(ms)` for a `Duration`, an enumerator. A list constant is stored like a value without a container: `uint32_t pfx_<NAME>_Len(void)`, `E pfx_<NAME>_At(uint32_t)`; a map constant likewise: `pfx_<NAME>_Len`, `_KeyAt`, `_ValueAt`, `bool pfx_<NAME>_Find(key, uint32_t *at)`. Bound constants (§5.15, T19) are macros `pfx_<T>_k<F>Min`, `…Max`, `…End`. An enum is `typedef enum pfx_E { pfx_E_m = v, … } pfx_E;` with C++'s values (positions, or codes under `@codes`) and `enum { pfx_kECount = n };`; its helpers are `canon_str pfx_E_ToName(pfx_E)`, `canon_str pfx_E_ToWire(pfx_E)`, `bool pfx_E_FromWire(canon_str, pfx_E *out)`, `bool pfx_E_IsRetired(pfx_E)`, `pfx_E pfx_E_Member(size_t position)` (the member at a declaration position, retired ones included, trapping past the count; replaces C++'s `kEMembers`, which would store the enum type) and, with retired members, `pfx_kELiveCount` and `pfx_E_LiveMember(size_t)` (the members not retired, in declaration order); under `@codes`, `bool pfx_E_FromCode(<code type>, pfx_E *out)`, `size_t pfx_E_ToPosition(pfx_E)` and the inline `pfx_d_EOrdinalOfCode` (CL-17's code rule). A code outside `int32_t` is `typedef <code type> pfx_E;` plus one `#define pfx_E_m` per member, `INT64_C(…)` for a signed code and `UINT64_C(…)` for an unsigned one above `INT64_MAX`. The enum type appears in the API only, never in storage (CL-04). Documented limit: C converts an integer to an enum silently (clang's optional `-Wassign-enum` catches it; C++ includers get an error). A variant's kind enum `pfx_<X>Kind` has `ToName`, `ToWire`, `FromWire` as an enum does; a dependent type's branch enum `pfx_<D>Branch` has none, as C++'s has none (§5.6).
- **CS-09 Ids.** A public table's id, in `baked` mode, is `typedef enum pfx_<Rec>Id { pfx_<Rec>Id_<key> = position, … }` with `pfx_k<Rec>IdCount`, `ToWire`, `FromWire`, `IsRetired` (in `.gen.c`) and T15's C text (§2.5); a coded table's id is the enum of its codes in every mode, with `FromCode`, `ToPosition` and T15c's text (§5.3). A key spells its enumerator as C++'s is spelled, escaped as §3.4 escapes C++'s. In `data` and `types` mode a table that is not coded has no enum: its id is a `canon_str` key, as C++'s is a string (§5.3). The id's tables are CL-18's.

### 8a.5 Accessors

- **CS-10 Container accessors.** For a value `V` whose rows are records of type `T` (a table, a keyed list, a list): `uint32_t pfx_<V>_Len(const pfx_<V> *v)`; `pfx_<V>Row pfx_<V>_At(v, uint32_t i)`, trapping when `i ≥ Len`; `bool pfx_<V>_Find(v, <key>, pfx_<V>Row *out)` (a table's key `canon_str`, a keyed list's key in its field's type; false and `*out` the handle 0 when absent); `pfx_<V>Row pfx_<V>_Get(v, pfx_<Rec>Id id)` where the id is an enum, trapping for a value no member holds (C++'s `Get` aborts, DECISIONS 296), the value judged as passed, never narrowed to its code's type first, here and in every function that takes an id or an enum (DECISIONS 781 (1)); `bool pfx_<V>_FindBy<F>(v, <F's type>, pfx_<V>Row *out)` per `@stable` field (false and the handle 0 when absent); `<key> pfx_<V>_Key(v, row)` (a table's key as `canon_str`); `bool pfx_<V>_Retired(v, row)` (tables); `pfx_<Rec>Id pfx_<V>_GetId(v, row)` where the id is an enum; `void pfx_<V>_Read(v, row, pfx_<T>View *out)`. A record or variant value has no row: its getters take the container alone (`pfx_<V>_Get<F>(v)`, `pfx_<V>_GetKind(v)`) and `void pfx_<V>_Read(v, pfx_<T>View *out)`. A list or map value of scalars has `Len` and `At` (`KeyAt`, `ValueAt`, `Find`) as CS-14's collections do, on the container. An optional record, variant, list or map value is acquired as its type's values are, but `pfx_Get<V>()` returns NULL when the value is none, after its stamp read, and its getters take a non-NULL container, as the header's doc says; under `header: stable` the acquisition is defined in `.gen.c` behind a stamped wrapper, so present and none is a data edit (DECISIONS 764). An optional table is `E8019`. A value of a scalar or `String` type has no container: `T pfx_Get<V>(void)`, declared in the header and defined in `.gen.c` (CS-04's sweep); a value of type `ref T` returns the key type (CS-15) the same way.
- **CS-11 Field getters.** At a record position `P`, a field `f` of type `F` gives `F pfx_<P>_Get<F>(v, pfx_<P>Row row)`. An optional field gives `bool pfx_<P>_Get<F>(v, row, F *out)`: true and the value, or false and `*out` zero (an empty `canon_str`, whose `ptr` is valid and non-null, the pool's start; `(E)0`; the handle 0; an empty `canon_list` or `canon_map`): a forgotten check cannot read a value that is not there as 0 without the `bool` saying so. An optional record, variant, list, map or keyed list gives `bool pfx_<P>_Get<F>(v, row, <its handle> *out)`. A stored per-row result is `pfx_<P>_<Fn>(v, row)`, UpperCamel of the function as C++'s method (`IsCheap`); a finite-parameter method `pfx_<P>_<Fn>(v, row, params…)` reads its cells segment at `row·D + ordinal` (CL-09), trapping for a parameter no member holds.
- **CS-12 Nested records.** A required record field that does not recur returns its row at the same index (`pfx_<P>_<F>Row pfx_<P>_Get<F>(v, row)`, flattened, no cost); an optional one `bool pfx_<P>_Get<F>(v, row, pfx_<P>_<F>Row *out)`; its fields are `pfx_<P>_<F>_Get<G>(v, pfx_<P>_<F>Row)`.
- **CS-13 Variants and dependent values.** A variant position `P` has `pfx_<X>Kind pfx_<P>_GetKind(v, pfx_<P>Row)` and, per case with fields, `bool pfx_<P>_As<Case>(v, row, pfx_<P>_<Case>Row *out)` (the same index; false when another case holds), and the case's fields `pfx_<P>_<Case>_Get<G>(v, caseRow)`; a case without fields has no `As` (test the kind). A variant field `f` at `P` is the position `P_F`, reached by `pfx_<P>_Get<F>(v, row)` (its row; `bool` + out when optional). A dependent field `f` of type `D(…)` has `pfx_<D>Branch pfx_<P>_Get<F>Branch(v, row)` (from the discriminant through the type's `match` when the discriminant is a field of the same row, from the branch column otherwise, CL-03), and per branch that is not `Never` `bool pfx_<P>_Get<F>As<Branch>(v, row, T *out)`; a ref branch gives its key (CS-15); a define-ref branch adds `bool pfx_<P>_Get<F>As<Branch>Value(v, row, int64_t *out)`. An optional dependent field's branch getter is `bool pfx_<P>_Get<F>Branch(v, row, pfx_<D>Branch *out)`, false when absent, and every `As<Branch>` is false when absent. A list field `f: [D(…)]` of dependent values, whose elements share the field's discriminant (§5.6), has the same `pfx_<D>Branch pfx_<P>_Get<F>Branch(v, row)`, the branch of every element of that row's list. That branch getter is `baked` only: the view holds no branch member for a list of dependent values, and the way both modes share is the per-element `At<Branch>`.
- **CS-14 Collections inside a row.** A list, keyed list, `table` field or map field is a handle, `canon_list` or `canon_map`, both declared in `canon_c.h` (CS-32) with one shape in both modes. At its position `P_F`, both modes have:
  - `uint32_t pfx_<P>_<F>_Len(v, l)`;
  - for scalar elements, `E pfx_<P>_<F>_At(v, l, uint32_t i)` (a `[T?]` element: `bool …_At(v, l, i, T *out)`); for record or variant elements, `void pfx_<P>_<F>_ReadAt(v, l, i, pfx_<T>View *out)` (a `[T?]` element: `bool`, false when absent, `*out` then as `Read` leaves an absent record field's member); for a nested list or map, its handle (position `P_F_Elem`); for dependent elements, which share their field's discriminant (§5.6), `bool pfx_<P>_<F>_At<Branch>(v, l, i, T *out)` per branch, the branch read once by `pfx_<P>_Get<F>Branch`; for a `[ref D]` list into a define table, `canon_str …_At` (the key) and `int64_t pfx_<P>_<F>_AtValue(v, l, i)` (the define's value);
  - where neither the elements nor a map's values are optional (DECISIONS 750 (2)), a cursor: `void pfx_<P>_<F>_Begin(v, l, canon_cursor *c)` and `bool pfx_<P>_<F>_Next(v, canon_cursor *c, E *out)` (a record element's view; a map's `Next(v, c, K *key, V *value)`), which yields the elements in order and is the loop both modes share: in `data` mode `At`, `KeyAt` and `ValueAt` cost O(i) and `Find` O(n) (ADR-0031), each step of `Next` O(1) plus the element's bytes;
  - maps: `K pfx_<P>_<F>_KeyAt(v, m, i)`, `V pfx_<P>_<F>_ValueAt(v, m, i)` (a `{K: V?}` value: `bool …_ValueAt(v, m, i, V *out)`; record values: `ReadValueAt`, `bool` as `ReadAt`'s for a `{K: V?}` value; a dependent map `{e in t: R(e)}`'s values, in `baked` alone (§5.6): `ReadValueAt` into `R`'s view, the branches of its dependent fields read from their branch columns, CL-03), and `bool pfx_<P>_<F>_Find(v, m, key, uint32_t *at)`, which writes the pair's index (false and `*at` = `Len` when absent). A dependent key `{D(e): V}` is a `canon_str`, as C++'s `FlatMap<std::string, V>` key (§4.2). Keyed lists and `table` fields have the same `Find` by key; a `table` field's keys are per instance strings (CL-03), read by `canon_str pfx_<P>_<F>_Key(v, l, i)`, and its retired bits by `bool pfx_<P>_<F>_Retired(v, l, i)`; it has no `GetId` and no `Get`, having no id enum;
  - `baked` adds, for record and variant elements, `pfx_<P>_<F>Row pfx_<P>_<F>_At(v, l, i)` and `pfx_<P>_<F>_ValueAt` returning the row (`bool` + out for an optional element or value), through which the element's own getters (`pfx_<P>_<F>_Get<G>`) read it.

  A collection whose record elements have no view (CS-20) has no `ReadAt`, `ReadValueAt`, `Begin` or `Next`, but for the presence `data` mode gives of an optional one (DECISIONS 780).

  `At` and its kin trap when `i ≥ Len` or when the handle reaches past its child segment (a forged handle). A map's pairs keep source order; `Find` searches linearly when no map of that column holds more than 16 pairs, else by binary search over a sorted-order permutation of the pairs segment, packed at `W(max pairs − 1)`, sorted by CL-21's key order. A bits list in mask form (CL-10) reads `At(i)` as the `i`-th set bit of the row's mask (one select). In `data` mode, **every accessor that steps over, or measures, a value of a recursive type** (CL-02's definition) carries a fixed explicit array of 512 levels instead of recursion: `Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next`, 0.5.3's `ScratchSize` (ADR-0031) and, where a row, element or cell it passes holds one, `FindBy<F>`, a keyed list's `Find`, `At`, `At<Branch>`, `ValueAt`, `<Fn>Cell` and `Read<Fn>Cell`; the same array for every file, only at recursive positions. Nothing in these signatures changes.
- **CS-15 Refs.** A ref field's getter returns §5.8's key type: the target table's id enum when the target is a coded table or a table of a package whose C emit is `baked`; otherwise the key in its key type (`canon_str` for a string key; a keyed list's key in its key field's type, stored by key, CL-04). There is no resolved getter: the caller resolves with the target's `Get(v, id)` (constant-time) or `Find(v, key, &row)`, which gives the same row C++'s resolved getter gives. `[ref T]` is a list of keys; `ref T?` a `bool` + out. A ref into a `load.defines` table gives its key and `int64_t pfx_<P>_Get<F>Value(v, row)` (`bool` + out when optional), the define's value, a column (§5.8: `int64_t`). In 0.5.3 the same member holds the same type for the same target; a ref into a table of the holding package itself is an id enum in `baked` and a `canon_str` in `data` (a table's id is a string in `data` mode, §2.2), so moving that package's emit changes `Get(v, id)` into `Find(v, key, &row)` at such a use: the one source change the shared subset leaves (CS-23).
- **CS-16 Another package's records.** A value of package Q whose rows or fields are records of package P is stored in Q's own columns, in Q's pool, and read by Q's accessors (`q_<V>_…`) with Q's own row types per position (`q_<P>Row`, CS-06) and P's view type (`p_<T>View`), which P declares in every mode: Q needs P's C emit (`E8004` `noEmit`) and includes its header; no object of P's translation unit is copied or addressed (a `data` emit of Q calls P's public id and enum helpers, DECISIONS 778), and refs inside such a value into P's `baked` tables hold P's id enum values. A table of P's record held by Q is keyed by Q's own id `q_<Element>Id`.
- **CS-17 Recursive types.** Every occurrence of a recursive class `C` in value `V` reads a row of `C`'s segment, whose position `S` is `<V>` or `<V>_<C>` (CL-02): a field's getter returns `pfx_<S>Row` (`bool` + out when optional), and a collection of `C` returns a handle whose `At` (baked) gives `pfx_<S>Row` and whose `ReadAt`, `ReadValueAt` and cursor read into `C`'s view; so a recursive walk stays within the segments' accessors, and no position name grows. `S` has `void pfx_<S>_Read(v, pfx_<S>Row r, pfx_<C>View *out)` and `void pfx_<S>_ReadRec(v, canon_rec h, pfx_<C>View *out)` (a variant's view for a variant), for every recursive class the value reaches; `ReadRec` traps on a handle past the segment. In the view, a cut is a `canon_rec` member (`<f>_` with `Get<F>` when optional), read by `ReadRec`; a non-cut member of a recursive class is held by value, its view being finite (CL-02), and `Read` fills it through its row index with `pfx_<S>_Read`. In `baked`, `canon_rec.at_` is the row of the segment and `p_` is NULL; in `data` (ADR-0031), `p_` points at the nested value's bytes and `at_` is their length.

### 8a.6 The view

- **CS-20 The view.** Each record type `T` has `pfx_<T>View`, declared by its owner in every mode; each variant `pfx_<X>View` (`{ union { pfx_<X><Case>View <case>; … } as; pfx_<X>Kind kind; }`), each case with fields `pfx_<X><Case>View`, each dependent type `pfx_<D>View` (`{ union { … } as; pfx_<D>Branch branch; }`). Members: one per field and stored result, of the getter's C type (CS-07). Every record, variant and dependent type that has a view, `local` ones included, has its type block and type stamp object (CS-04 rule 1, DECISIONS 748 (2)); a dependent arm's `<arm>Value` is a member of the view after the union and before `branch` (747 (3)); a `Never?` field or result has no member; a field or stored result whose record has no view has no member, and an optional one keeps its `has_` bit, read by `bool pfx_<T>View_Get<F>(const pfx_<T>View *view)`, the reader of CS-21 without its `out` (748 (3), 780); a record whose view would hold no member and no `has_` bit has no view, stamp or `Read`, and a collection of it no `ReadAt`, `ReadValueAt`, `Begin` or `Next` (in `data` mode, where no row handle tells an absent element, an optional element's `ReadAt` or `ReadValueAt` and an optional result's `Read<Fn>Cell` stay without their `out`, true when present: DECISIONS 780); a nested record or variant that does not recur inline, by value; a cut (CL-02) a `canon_rec` (CS-17), so the members are a rule of the type, the same in every value; a list or map a `canon_list` or `canon_map` handle; a ref its key type (CS-15), and a ref into a `load.defines` table also `int64_t <f>Value` (its define value; 0 when an optional ref is absent) exactly where the binary reference decoder looks the define up: **a define ref carries a value where it is a record or case field whose type, without its outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`; at any depth, wherever the record stands; a `[ref D?]` list holds keys only** (a list's values are read by `AtValue`, the view holding the list's handle; refs to defines inside maps and nested lists are keys only); a per-row finite-parameter method a `canon_list` of its cells, read by `R pfx_<P>_<Fn>Cell(v, cells, params…)` in both modes, but for a record or variant result, whose `<Fn>Cell` gives a row handle and is `baked`'s alone: a `data` emit reads it by `void pfx_<P>_Read<Fn>Cell(v, cells, params…, pfx_<T>View *out)`, `bool` and false when absent where the result is optional, as `ReadAt` stands to `At` (DECISIONS 779). Members are ordered by alignment (8, 4, 2, 1 bytes; declaration order within a group), as DECISIONS 623 and 628 order C++ and Go records.
- **CS-21 Optional members** hold their value in a member named `<f>_`, whether or not `<f>` needs CN-06's escape (`floor: Int32?` is `floor_`, DECISIONS 767), and their presence in `uint8_t has_[⌈k/8⌉]` (`k` the optional members, bit `i` the `i`-th in declaration order), read only through `static inline bool pfx_<T>View_Get<F>(const pfx_<T>View *view, F *out)`, which returns false when absent and writes the member `Read` stored: zero, and for a `canon_str` the zero-length string with a valid `ptr` (a view accessor cannot reach the container, so it never makes a literal one). Bits, not `bool` members: 1 bit per optional against 1 byte. An optional stored result's member takes `_` and the next bit after the optional fields, read by `pfx_<T>View_Get<Fn>` (747 (7)). The trailing `_` marks the member as reference layout: C has no private members, so a program can still read it, and the guide says not to.
- **CS-22 `Read`.** `void pfx_<P>_Read(v, pfx_<P>Row row, pfx_<T>View *out)` exists for every record or variant position `P` that `At`, `Get<F>` or `ValueAt` reaches in `baked`: one function per position, each filling the view of the position's type, so two positions of one type fill one view type. It writes every member, absent ones as zero, and never fails; it is defined once in `.gen.c`. The view is a copy: its strings point into the pool, its handles into the value, valid for the program's life.
- **CS-23 The subset both modes share** (`baked` and 0.5.3's `data`, ADR-0031): acquisition aside, `Len`, `At`, `Find`, `FindBy<F>`, `Get` (an id that is an enum in both modes: a coded id), `GetId` (the same), `Key`, `Retired`, **the root position's `Read`** (a `data` emit declares no nested position's `Read`, nested rows having no handle there), `ReadRec`, and every accessor of CS-14's first four items (`Len`, `At` of scalars, `ReadAt`, `At<Branch>`, `AtValue`, `Begin`/`Next`, `KeyAt`, `ValueAt` of scalars, `ReadValueAt`, `Find`), each with one name and one signature in both modes, but `ReadAt` and `ReadValueAt` of optional records without a view, which `data` has without `out` and `baked` not at all (DECISIONS 782 (1)); the view types with their `Get<F>`; and `<Fn>Cell` of a result that is no record or variant. `data` alone has `Read<Fn>Cell` (CS-20), but for a required result without a view, which holds nothing to read (782 (2)). `baked` alone has `<Fn>Cell` of a record or variant result, the field getters (`Get<F>`, `Get<F>Value`, `<Fn>`, `GetKind`, `As<Case>`, `Get<F>Branch`, including a list of dependent values' branch, `Get<F>As<Branch>`), the nested positions' `Read`, the row-handle `At`/`ValueAt` of record elements, and `Get` of a table id that is not coded (per-field getters are refused in `data` mode). The promise is source compatibility: the view's members keep their names and C types, and `canon_list`, `canon_map`, `canon_rec` and `canon_cursor` keep one layout in both modes because `canon_c.h` declares them (CS-32), but a program built against one mode's header is rebuilt for the other.

### 8a.7 Functions

- **CS-24 Precomputed functions** (no parameter): a scalar, `String`, enum or id result is `R pfx_<Fn>(void)`, declared in the header and defined in `.gen.c`, returning the literal the build computed (a pool offset and length for a `String`). A structured result is stored as a value named `<Fn>Result` (CL-19), read through its container `pfx_Get<Fn>Result()` and that value's accessors (a record result's getters take the container alone, CS-10); no `pfx_<Fn>` function is written for it.
- **CS-25 Lookups** (§5.10; SPEC §9.4): `R pfx_<Fn>(params…)` inline, reading the cells column at the parameters' ordinals in domain order (an `@codes` enum's position by `ToPosition`, an id's position, `Bool` as 0 or 1), trapping for a value no member holds (C++ aborts). A parameter held as its code (another package's `@codes` enum, or a ref into another package's coded table) maps to its position through Q's own copy of that package's codes, in one of CL-17's code-to-position forms, an array of Q's `.gen.c` (DECISIONS 759 (4)); CL-14 binds this step as it binds a getter. An enum, `Bool` or id parameter takes no `canon_eval`. A lookup whose cells are in the constant form is defined in `.gen.c` (CS-04's sweep). A structured result is stored as `<Fn>Result` (CL-19), whose rows are the cells, and the function returns the row of its cell (`pfx_<Fn>ResultRow`). The lookups a C emit accepts are §5.10's and SPEC §9.4's (DECISIONS 529): every parameter finite (`Bool`, an enum, a `ref` into a table, a package-level integer bounded by its sized type and range), at most 8,192 cells unless a `ref` is among them; everything else is translated and refused (CS-27). A function taking a `ref` whose cells pass 8,192 is `E9002` (SPEC §9.4), as for every target.
- **CS-26 Integer parameters** (package-level lookups only, DECISIONS 530): `R pfx_<Fn>(canon_eval *ev, …, int64_t x)`, `ev` first, decided by the signature, never the body. The function checks each integer argument on entry as CONFORMANCE.md §2.3 checks a declared parameter, in parameter order: its sized type (`canon_c_width_fault(ev)`, `E3201`), then its range (`canon_c_range_fault(ev)`, `E3204`); after a failed check it reads the lower bound's cell, as C++ does when the handler returns. `canon_eval` keeps the first code and text and counts the signals (DECISIONS 586 reads a count); it holds no global state, needs no initialisation beyond zeroing, and never aborts. `ev` is never NULL: a failed check with a NULL `ev` traps, since there is nowhere to report it; a call whose arguments pass reads nothing through `ev`.
- **CS-27 Translated functions are refused in C** in 0.5.2 and 0.5.3: `E8019` `mode` with the kind `CTranslatedFn` and its way out (§8a.9). Every code emit carries every export function of its package (EMT-07), so the refusal keeps a package with a translated function from `emit c`; DECISIONS 730 gives the reason.

### 8a.8 `canon_c.h`

`canon_c.h` is a fixed text written into every C output directory; its text of record is the embedded file (DECISIONS 415, 727), and these rules fix its contract. A `data` emit's directory also gets `canon_c_bin.h` and `canon_c_bin.c`, fixed texts whose text of record is embedded too and whose contract is §8a.12's (CBR-09, CBR-12, CBR-13).

- **CS-30 Standard and headers.** Generated C is C99, also valid C11, C17 and C23; headers compile as C++17 and C++20 inside the `extern "C"` block they open. Headers include only `<stddef.h>`, `<stdint.h>`, `<stdbool.h>`, `<limits.h>` and `<float.h>`, and `<stdlib.h>` (`<cstdlib>` from C++) only in a hosted build, for `abort`. No `<string.h>`, no `<math.h>`, no `<stdio.h>`. No endianness assumption (CL-11). No string literal of generated data passes 4,095 bytes (C99's translation limit, which `-pedantic` enforces): the pool is bytes (CL-15). **`-ffast-math` is not refused**: a `baked` read does no floating-point arithmetic (a float is a stored bit pattern, copied out of a typed array), a lookup returns a stored cell, and an integer-parameter lookup compares integers only (CS-25, CS-26), so a program built with it reads its config exactly; a later release that translates functions to C must refuse it then (`#error`). In the header, the pool's `extern` follows the constants, and the bound constants follow the views (DECISIONS 748 (4)).
- **CS-31 Platform checks.** `canon_c.h` stops the compile with `#error` when `CHAR_BIT != 8`, when `INT_MAX < 2147483647` (enumerators hold positions and codes), or when the floats are not IEEE binary64 and binary32 (`FLT_RADIX`, `DBL_MANT_DIG`, `FLT_MANT_DIG`).
- **CS-32 Its content.** `canon_str {const char *ptr; size_t len;}` (no terminator; a `canon_str` of length 0 has a valid, non-null `ptr` in both modes: the pool's start in `baked`, the pool always holding at least one byte, and the container's bytes in `data`, where a present empty string's `ptr` may be one past the file's last byte; such a `ptr` is valid to form and never dereferenced; an absent string is that value); `canon_list` and `canon_map` `{const unsigned char *p_; uint32_t at_; uint32_t n_;}` (16 B on LP64, 12 on ILP32): `baked` uses `at_` (a row of the child segment) and `n_`, with `p_` NULL; in `data`, `p_` points at the collection's bytes and `at_` is an offset from `p_` (its second section); `canon_rec {const unsigned char *p_; uint32_t at_;}` (16 B on LP64, 8 on ILP32): in `baked`, `at_` is a row of the class's segment (CL-02) and `p_` NULL; in `data`, `p_` points at the nested value's bytes and `at_` is their length in bytes; `canon_cursor {const unsigned char *p_; const unsigned char *q_; uint32_t at_; uint32_t i_; uint32_t n_;}` (32 B on LP64, 20 on ILP32), whose `at_` is, in `data` mode, an offset from the container's bytes (a map's keys and values advance together through `p_` and `q_`); `canon_eval {const char *code; const char *text; uint64_t signals;}`; `canon_c_signal` (trapping on a NULL `ev`), `canon_c_width_fault`, `canon_c_range_fault` (the only places a code and its text are written, ERRORS.md §1.6); `CANON_C_TRAP()`; the bit readers `canon_c_bits32`, `canon_c_bits64`; `canon_c_popcount64`, inline on every target: the portable count, which gcc and clang turn into `popcnt` where the target has it, and `__builtin_popcountll` only under `__POPCNT__`, or `__aarch64__` with `__ARM_NEON`, where the compiler expands it inline (gcc's builtin calls `__popcountdi2` on default x86-64; on AArch64, gcc with `-mgeneral-regs-only` may call it too, hence the NEON test; an AArch64 row, where a toolchain has one, checks it with `nm -u`); `canon_c_bit`, `canon_c_rank8/16/32`, `canon_c_select64`; `canon_c_str`; and for programs `canon_str_eq`, `canon_str_cmp` (byte order, the order keys sort in), `canon_str_of` (a `canon_str` of a NUL-terminated string) and `canon_str_copy` (copies into a caller buffer, NUL-terminates, returns the full length). Everything 0.5.3's shared subset needs is here now, because every C output of 0.5.2 stays byte-identical within 0.5.x (DECISIONS 713). The binary runtime of 0.5.3 is `canon_c_bin.h` with `canon_c_bin.c` (ADR-0031). `CANON_C_PORTABLE_BITS` also selects the portable population count (DECISIONS 739).
- **CS-33 The guard and the stamp** (DECISIONS 436's rule for C): `#ifndef CANON_C_V1` guard, plus `CANON_C_V1_<12 hex>`, the first 12 hex digits of the SHA-256 of the text; a copy of another stamp already included stops the compile with `#error`. The text of record is the embedded file `internal/gen/c/runtime/canon_c.h.txt` (DECISIONS 415): this section fixes its contract, the embedded file its bytes.
- **CS-34 The trap.** `CANON_C_TRAP()` is `abort()` in a hosted build (`std::abort()` from C++), `__builtin_trap()` in a freestanding build under GCC or Clang, and otherwise must be defined by the program (`#error` names it). A program may define it first (a logging handler that does not return). **The undefined-symbol rule**, the same for 0.5.3's `data` mode (ADR-0031): the reference rows name their flags, every row at `-O2` and at `-Os`:
  - **hosted**, gcc and clang, x86-64: `-std=c99 -fno-stack-protector`;
  - **freestanding, clang**: `-std=c99 -ffreestanding -nostdlibinc -fno-stack-protector`, on x86-64 (`--target=x86_64-linux-gnu`), i386 (`--target=i386-linux-gnu`, plus `-fno-pic`: a position-independent i386 object leaves the linker-defined `_GLOBAL_OFFSET_TABLE_` undefined), powerpc (`--target=powerpc-linux-gnu`, plus `-fno-pic`) and Cortex-M4 (`--target=thumbv7em-none-eabi -mcpu=cortex-m4`);
  - **freestanding, gcc** (CS-30 and §9 promise GCC): `-std=c99 -ffreestanding -fno-stack-protector`, without `-nostdlibinc`, which is clang's alone, on x86-64.

  On those rows the undefined-symbol set of every generated and runtime object is a subset of {`abort`} when hosted (an object with no trap has none) and empty when freestanding (CT-09), beside the stamp objects of other packages its header redeclares (CS-04 rule 4, DECISIONS 755 (2)) and, in `data` mode, the stamped externals of `canon_c_bin.c` and of the other packages' helpers it calls (DECISIONS 778). A toolchain that enables the stack protector adds its own `__stack_chk_fail` and `__stack_chk_guard` to any function with a local array: documented as the toolchain's, not ours.

### 8a.9 Errors, traps and refusals

**At run time.** Total accessors trap (`CANON_C_TRAP()`): `At` past `Len`, `Get` with an id no member holds, a collection's `At`, `ReadAt` or `ReadValueAt` past its count or its segment, `ReadRec` past its class's segment, in `data` mode a handle that leads outside the container's file or, not being the field's own, to bytes that are no value of its type (§8a.12 CBR-04, DECISIONS 784), `Key` and `GetId` on a recursive table's nested row (DECISIONS 760; `Retired` returns false there), `Member` past the count, `ToWire` of a value no member holds, a lookup parameter no member holds, an integer lookup's failed check with a NULL `canon_eval`. Partial accessors (`Find`, `FindBy<F>`, `FromWire`, `FromCode`, optional getters, the view's `Get<F>`) return `bool`, always write `*out` (the handle 0, zero, or `Len` for a map's index when absent), and never trap. Integer-parameter lookups signal through `canon_eval` (CS-26). Nothing but `data` mode's `Open` and `ScratchSize` (§8a.12 CBR-09) returns an error, and nothing allocates or reads a global that changes.

**At build time** (stage E; each names its way out, DECISIONS 305; texts in ERRORS.md):

| Refused | Finding | Way out |
|---|---|---|
| `mode: embedded` | `E8019` `unbuilt`, `alt` `baked` | `baked`, or `data` |
| a translated function in the package | `E8019` `mode`, kind `CTranslatedFn` | make it a lookup (finite parameters, at most 8,192 cells) or a precomputed function, or give the package no C emit |
| an `input` field | `E8019` `mode`, kind `CInputField` (`InputField`'s way, "emit the package in baked or data mode", is false for C) | keep the input fields in a package of their own with no C emit |
| a `String` constant over 4,095 UTF-8 bytes, in every mode (CS-08's literal and its define; C99 §5.2.4.1, `-Woverlength-strings`) | `E8019` `mode`, kind `CLongString` | shorten it, or make it a `let` read in `baked` mode, whose string the pool holds |
| a list or map constant whose elements, keys or values are not scalars, `String`s, enums or ids, optional or not | `E8019` `mode`, kind `CStructuredConstant` | make it a `let` |
| a ref parameter or precomputed ref result whose C type is not an id (a non-coded table of a package whose C emit is `data` or `types`; a ref result keyed by a key that is neither a `String` nor an id) | `E8019` `mode`, kind `CRefNoId` | emit the table's package in `baked` mode, or pass the key |
| `@reload` on a value | `E8202`, as every `baked` and `types` emit | keep the value without `@reload`, or read it in `data` mode with the snapshot's open (§8a.12) |
| what C++ `baked` refuses (its common and `baked` rules but legacy structs; a case used as a type is refused as in C++) | `E8019` with those kinds and ways | those ways out. Nothing C++ `baked` writes is refused in C; C may lift one of these later with a reviewed reason. A c emit judges no translation (DECISIONS 738): the findings about what a translated function reads (`E8019` `UnselectedTableRead`, `SelfReadNotAPath`; `E8014` `TableRead` in `types` mode) are not reported under it, its translated functions being `CTranslatedFn` alone. |
| precomputed or lookup functions in `types` | `E8014`, as C++ | `baked` |
| a type of a package without a C emit | `E8004` `noEmit` (and `noCopy`, `consumerCopy`, `copyOptions`; `copyMix` when this copy reaches two copies of one package, DECISIONS 756 (2), 758) | give that package a C emit; for `copyMix`, one copy of that package reachable from this root, or one C emit of it |
| `package`, `namespace`, `open` in `emit c` | `E8003` `option` | remove the option |
| a bad `prefix` (CN-01), or a `header` that is not `inline` or `stable` | `E8009` `cPrefix`, `cHeader` | a prefix of letters and digits in `_`-joined words, starting with a letter, outside the reserved shapes |
| two C emits of one package with one prefix | `E8002` `prefix` | another prefix for one of them |
| two generated C names equal in the program-wide scope | `E8005` `both`, `derived`, `idType`, `finder` with target `c`; `prefix` between packages | `@c(name:)`, a Canon rename, or another prefix |
| a derived C name that is a C or C++ keyword or reserved, or a C library name | `E8011` `cReserved`, `cLibrary` (the `reserved` and `macro` templates say "C++") | `@c(name:)` or a rename |
| `@c` on a declaration no generator writes | `E1118`, as `@cpp` | remove it |
| a C and a C++ emit in one directory | `E8152` | different directories |

### 8a.10 Sample

The sample is `examples/features/c` (`features.c`, prefix `shop`, and `features.c.zoo`, `header: stable`), shaped as ADR-0030 §4.9's: `expected/` holds what the generator writes, never hand-copied (DOCTRINE §4), and `consumer/consumer.c` a program that reads both through their public surface, its output beside it (CT-07).

### 8a.11 Tests and gates

- **CT-01 The same result.** A C accessor gives the same result as C++'s `baked` accessor for the same source: (1) **values**: integers, enumerator values (positions or codes), `Duration` milliseconds, floats bit for bit, strings byte for byte with their embedded NULs, define values; (2) **order**: entries in entry order, list elements and map pairs in source order, enum members in declaration order (`Member`) and the live ones in declaration order (`LiveMember`), lookup cells in domain order, a bits list in its source order (CL-10), a recursive value's nodes as C++ reaches them; (3) **lookups**: `Find`, `FindBy<F>`, `Get`, `FromWire`, `FromCode` and a map's `Find` hit and **miss** as C++'s do, a miss writing the handle 0 (or `Len`) and returning false; (4) **refusals**: a trap where C++ aborts (and also where C++ leaves `At` unchecked), and an integer lookup's first code, signal count and lower-bound cell as C++'s with a handler that returns. The reference is `binwire.DumpValue` of the IR value, in CONFORMANCE.md §9.2's dump format, against which every target's reader is already compared; where `emit bin` refuses a value C bakes (`DumpValue` gives ""), the reference is the C++ `baked` program's dump of the same value, in the same format; a bits list's order, which the dump does not hold, is CT-06's.

| Test | What it proves | Package |
|---|---|---|
| `TestCValues` (CT-02) | `DriverSource` writes, per package, a C program that dumps every value through the public surface in CONFORMANCE.md §9.2's dump format; compiled by `testkit/cc` and run, its output equals `binwire.DumpValue`, or, where that is "", `TestCppBakedDump`'s C++ `baked` dump, for every value of every example with a C emit | `gen/c`, `testkit/golden` |
| `TestCppBakedDump` (CT-02's oracle) | `gen/cpp`'s `BakedDriverSource` dumps a C++ `baked` package through its public API in the same format; equals `DumpValue` wherever that is not "" | `gen/cpp` |
| `TestCViewsEqualGetters` (CT-03) | the same driver dumps every value twice, through the getters and through `Read`, `ReadAt`, `ReadRec` and the cursors: equal over every member a view holds: optional nested records and variants, a dependent member's arm through its branch forms, a bits field's handle and length, the define value members (DECISIONS 763 (2)) | `gen/c` |
| `TestCAddresses` (CT-04; DECISIONS 401 for C) | `Find(key)`, `At(i)`, `Get(id)`, `FindBy<F>` give equal handles for one row; a string's `ptr` is equal across calls | `ir` |
| `TestCLookups` (CT-05) | every cell of every lookup read through C equals `ir`'s `LookupTable`; integer arguments outside the range give the code, the signal count and the lower bound's cell | `gen/c` |
| `TestCBitsOrder` (CT-06) | the mask form is chosen only where every row is ascending; a source-ordered list keeps its order in C as in C++ | `gen/c/layout`, `gen/c` |
| `TestCMisses` (CT-13) | for every example: `Find` and `FindBy<F>` of a key no row holds, for every key type where one exists (none for a `Bool` key holding both or an id filling its range; the driver says so in a comment, DECISIONS 763 (1)), `FromWire` of a wire no member holds, `FromCode` of a code no member holds (each enum and coded id, the codes just outside and inside the span), a map's `Find` of an absent key: false, and `*out` written as CS-10, CS-14 and §8a.9 say; `Member(i)` and `LiveMember(i)` for every `i` in declaration order | `gen/c` |
| `TestCTraps` (CT-14) | death tests, one process each: `At(Len)`, `Get` of a value no member holds, a collection's `At` past its count, `ReadAt` and `ReadValueAt` past the count, `ReadRec` past its segment, `Key` and `GetId` on a recursive table's nested row, `Member(count)`, `ToWire` of a non-member, a lookup with a non-member parameter, an integer lookup out of range with a NULL `canon_eval`: each ends by `CANON_C_TRAP()` (SIGABRT hosted, SIGILL or SIGTRAP freestanding-style `__builtin_trap`) | `gen/c` |
| `TestExamplesCCompile` (CT-07) | every C golden and driver compiles with gcc and clang at `-std=c99` and the warning promise (§9) with `-Werror`; the example subset also at C11, C17, C23; every header as C++17 and C++20 from a C++ file; every `.gen.c` freestanding for `thumbv7em-none-eabi` (clang `-Os`) and, with `CANON_C_PORTABLE_BITS`, for `powerpc-linux-gnu` (big-endian, compiled); a fixture whose pool passes 4 KB | `testkit/cc`, `testkit/golden` |
| `TestCSanitized` (CT-08) | the drivers at `-O2 -fsanitize=address,undefined -fno-sanitize-recover=all`, and with `-DCANON_C_PORTABLE_BITS`, give the same dump | `testkit/golden` |
| `TestCNoAlloc` (CT-09; DECISIONS 728) | each driver linked with `-Wl,--wrap=malloc,--wrap=calloc,--wrap=realloc,--wrap=free` wrappers that abort, writing its dump with `write(2)` from a static buffer (stdio may allocate), runs to the end; each data object has 0 bytes of `.data` and `.bss`, no relocation section against data (`-fPIC`), no `.init_array`; on CS-34's reference rows with their named flags the undefined-symbol set (`nm -u`) of every generated and runtime object is, beside the stamped names CS-34 allows, a subset of {`abort`} when hosted (gcc and clang, x86-64) and empty when freestanding (clang on x86-64, i386, powerpc and Cortex-M4; gcc on x86-64), at `-O2` and `-Os`, and on AArch64 when `testkit/cc` has that row (CS-34's rule) | `gen/c`, `testkit/golden` A relocation counts when it points into the value's data (`.data*`, `.data.rel.ro*`, `.bss`, thread-local, `.init_array`, `.fini_array`); a compiler's jump table in `.rodata`, PC-relative and resolved at static link, does not (DECISIONS 740). The freestanding AArch64 rows are optional: dropped and logged when the compiler lacks the backend. |
| `TestCStampLinks` (CT-10) | a header regenerated after a data edit that changes a width, linked with the old data object, fails with undefined symbols; with `header: stable`, an edit that keeps every entry leaves the header byte-identical; an edit that only moves pool strings leaves an `inline` header byte-identical unless a constant string cell's offset moves | `gen/c` |
| `TestFormsConstantTime` (CT-11) | CL-14 on the one step table the getters are rendered from: every entry within the rule, and exactly the code-to-position search form as its exception | `gen/c/layout` |
| `TestGetterObjects` (CT-16) | every example value's getters compiled out of line (`header: stable`, gcc `-O2 -fno-stack-protector`, x86-64): no backward branch outside CL-17's search form, exempt by name; no call outside the other checked getters, the `static` helpers of the same `.gen.c`, and `CANON_C_TRAP()` | `gen/c` |
| `TestCStampTypes` (CT-17) | for every example: a member inserted, renamed, retired or reordered within an enum, kind or branch type, a changed `@codes` code, two table entries reordered, and a view's member added, each change that type's stamp and the stamp of every value and lookup naming it, in its package and in another; a consumer built against the older header of either package fails to link against the rebuilt one; a consumer that calls a helper of only the changed type fails too, while one that only switches on its enumerators references nothing and links (documented, rule 3 of CS-04); an unrelated type's consumer still links; across packages, a consumer of each accessor kind that reads another package's type (`Get<V>()`, a lookup, a precomputed result, a list constant) fails against a rebuilt owner; every public record, variant and enum of every example has its type stamp object whether or not another package uses it, and an owner's output is byte-identical with and without an importer | `gen/c` |
| `TestCPositionTypes` (CT-15) | a generated program passing one position's handle to another position's accessor does not compile, in C and C++ | `gen/c` |
| `TestLayoutReadBack`, `TestChooserMinimal`, `TestLayoutRecord`, `TestLayoutRecursive` (CT-12) | `clayout`'s Go reference reader returns every value of every example and of generated programs (`testkit/progen`); the chosen form of every column is the minimum of CL-06's costs by brute force; the layout record golden; recursive values (records and variants through lists, maps, dependent maps, keyed lists, `table` fields and optionals; mutual recursion; a class first met at an optional field, at a list that is no cut, at two non-cut fields; three levels and a 1,000-deep chain) read back, their cuts as CL-02's type rule says, one segment per class, rows in its queue order, the identity form where it applies; two runs byte-identical | `gen/c/layout` |
| `FuzzCLayout`, `FuzzCIdent`, `FuzzCStringLiteral` | random columns of every kind round-trip through the chooser and the Go reader; identifier escaping is injective and never yields a keyword or a reserved name; any bytes printed as a C literal (constants) read back as the same bytes (a sampled compile-and-run oracle, `-std=c99` for trigraphs) | `gen/c/layout`, `ir`, `gen/c` |
| `TestCoverage`, `TestMutations` | new codes and variants reachable, with operators or `gaps.txt` lines | `testkit/progen` |
| findings txtars | one per new code or variant: `E8002` `prefix`, `E8005` `prefix`, `E8009` `cPrefix`, `cHeader`, `E8011` `cReserved`, `cLibrary`, `E8019` `CTranslatedFn`, `CInputField`, `CLongString`, `unbuilt` for C, `CaseField` for C | `check`, `ir` |

The fuzz targets run 3 minutes at `-parallel 4` in phase A of the release, as every module fuzz target does (IMPLEMENTATION-PLAN.md §7.7). The memory gate is IMPLEMENTATION-PLAN.md §7.6's `bench-c-mem` (CM-01-CM-06, DECISIONS 729), the real-data gate DECISIONS 732's.

### 8a.12 Binary data reader

Written by a C emit in `data` mode (DECISIONS 769-774, 778). Rule ids (`CBR-`) are stable, as §8a's others.

- **CBR-01** For each value `V` that is not `@reload`: `bool pfx_<V>_Open(pfx_<V> *v, const uint8_t *bytes, size_t len, canon_bin_error *err)`; a value that takes a scratch (CBR-08) takes `uint32_t *scratch, size_t scratch_bytes` before `err` and has `bool pfx_<V>_ScratchSize(bytes, len, size_t *need, canon_bin_error *err)`. `Open` reads `bytes[0..len)` and nothing else, does no I/O, calls no library function and allocates nothing; it, `ScratchSize` and the snapshot's two (CBR-14) trap on NULL `bytes` with a `len` other than 0, and take NULL with 0 as an empty file (DECISIONS 786). Every out-of-line accessor of a `data` emit is defined in `.gen.c` as `pfx_d_<S>_<Word>_L<h>` behind a `static inline` wrapper of its public name, `<h>` hashing the value's header block with the blocks of every type it names or fills, in package-path then declaration order, and `Open`'s wrapper reads the stamp object of every type of another package the value names, so a unit compiled against a stale header, or a stale package beside a rebuilt one, fails to link; only the container's `Len` and `At` and a collection's `Len(v, l)`, which reads the handle alone, are plain inline functions.
- **CBR-02** It checks the file in BINARY.md §6's order as a whole reader (§6.4): `len` against 2^30 as a 64-bit number first, the head (the identifier byte for byte, flags 0, a coded table's codes and member count, the row count against the value's count refinement), then each chunk and each row, every item's bytes, form and range, every refinement of §5.15 right after its value, a record's dependent tags against discriminants inside it, a keyed list's key field and a coded table's code field against the head. A coded ref's code is judged as BINARY.md §6.3 says (`intRange`, then `unknownValue`) wherever it stands. A ref whose chain ends at another package's table whose C emit is `baked` names one of its keys, found by that id's `FromWire` (DECISIONS 689, 778), and a ref into a `load.defines` table names a define of the emit's table where CBR-04 gives it a value (`unknownValue`). Only then does a ref into the file's own key column, or in a snapshot into another of its values (CBR-14), name a key there (`noEntry`). Any other ref, one through a `let` path included, is a key.
- **CBR-15** It checks the order section without memory: entry `i`'s row below `R` (`order`) before any key of it is read; only where its key does not exceed the previous entry's does it search the earlier entries for the same row (`order`), else the failure is `keyTwice` or `keySort`.
- **CBR-03** On acceptance `*v` holds the caller's bytes and the offsets a read needs (16 to 40 bytes on LP64, 8 to 32 on ILP32; at most 56).
- **CBR-09** On refusal `Open` returns `false`, sets `*err` to the first failure and leaves `*v` empty; on acceptance `err->code` is `CANON_BIN_OK`. `err` is never NULL. `canon_c_bin.h` declares, as public API:

  ```c
  typedef enum canon_bin_code { CANON_BIN_OK = 0, CANON_BIN_LENGTH, CANON_BIN_NOT_DATA, /* … one per variant */ } canon_bin_code;
  typedef enum canon_bin_form { CANON_BIN_TEXT_ARG = 0, CANON_BIN_UNSIGNED = 1, CANON_BIN_SIGNED = 2 } canon_bin_form;
  typedef struct canon_bin_arg {
      const char *text;       /* CANON_BIN_TEXT_ARG: len bytes, in the caller's bytes or static */
      uint32_t len;
      uint8_t form;           /* canon_bin_form */
      uint64_t num;           /* CANON_BIN_UNSIGNED: the value; CANON_BIN_SIGNED: an int64_t's two's complement */
  } canon_bin_arg;
  typedef struct canon_bin_error {
      canon_bin_code code;    /* the E8154 variant */
      uint32_t offset;        /* BINARY.md §6's offset, from the start of the file; 0 for the four variants below */
      uint16_t value;         /* in a snapshot (CBR-14), the value's position; else 0 */
      uint8_t nargs;
      const char *tmpl;       /* the raw template; NULL under CANON_BIN_NO_TEXT */
      canon_bin_arg args[3];  /* in the template's order, file and offset left out */
  } canon_bin_error;
  size_t canon_bin_render(const canon_bin_error *e, const char *file, char *buf, size_t cap);
  ```

  `offset` is 0 for `length`, `notData`, `version` and `noRow`, whose texts name no byte; `schema`'s text names none either, and its `offset` is 26, the identifier's first byte, as in the C++ reader. `code` has one enumerator per `E8154` variant a C reader meets (those a Go or C++ reader meets, and `scratch`), `CANON_BIN_` and the variant in upper snake case (`keyTwice`: `CANON_BIN_KEY_TWICE`); a program compares names, a number may change with the compiler. An argument in the caller's bytes is read while they live. Under `CANON_BIN_NO_TEXT` an argument whose text is compiled out with the templates (a site, a bound, a type, a section's name) has `text` NULL and `len` 0; `code`, `offset`, `value`, `nargs` and every other argument stay, `schema`'s `want` and a key's or member's wire text included.
- **CBR-04** Nothing after `Open` fails: `Len`, `At`, `Find` (a binary search over the head's order; the handle 0 and `false` when absent; on a coded table the key is first turned into its id by `FromWire`, then found as `Get` finds it), `Get` and `GetId` of a coded table (a binary search by the id's code), `FindBy<F>` (a coded table's code field as `Get`; any other `@stable` field a scan of the rows in file order, the first match), `Key` (a coded table's from its id), `Retired`, and `pfx_<V>_Read(v, pfx_<V>Row, view)`, or `pfx_<V>_Read(v, view)` for a record value, which has no row type (CS-10), which decodes a row into the caller's `pfx_<T>View` (§8a.6's view; a `data` emit declares the root position's row type and `Read` only; strings are `canon_str` into the bytes; a cut (a record or variant field on a cycle of the type graph, CL-02; a collection keeps its handle) is a `canon_rec` whose `p_` is the value's first byte and `at_` its length, read by `pfx_<S>_ReadRec`, which a `data` emit declares for every recursive class `C` the value reaches (`S` = `<V>` when the value's rows are instances of `C`, else `<V>_<C>`), and a non-cut member of a recursive class is held by value, read in place; a collection is a `canon_list` or `canon_map` into the row's bytes, read with `canon_cursor`, and `At`, `At<Branch>`, `AtValue`, `ReadAt`, `KeyAt`, `ValueAt`, `ReadValueAt` and a `table` field's `Key` on it cost the elements before them except for `Bool`, presence, retired, fixed-width and mask elements, and a map's `Find` is a scan; a ref into a `load.defines` table gives its key and, where it is a record or case field whose type, without its outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`, at any depth, wherever the record stands, `<f>Value`, found in the define table the emit carries (a `[ref D?]` list, and a define ref anywhere else, holds keys only)). A row handle past `Len`, a collection or `canon_rec` handle outside the container's file, an index past a collection's count and an id no member holds trap, but a collection's `Len` reads its handle alone, and its `Find` on such a handle is a miss (DECISIONS 751 (1)). An accessor that takes a `canon_list`, `canon_map`, `canon_rec` or `canon_cursor` decodes against the end of the container's file: whatever the handle holds, another field's of the same file and one kept from before the container was opened again among them, it reads nothing outside `bytes[0..len)`, writes nothing outside its caller's objects and its own frame, and traps or gives values made of the file's own bytes (DECISIONS 784 (1)); `Read` of a row by its row handle reads bytes `Open` checked, without checking again (784 (2)). A refused container is the empty one: its own `Len` is 0, its `Find` and `FindBy<F>` return `false`, and every other accessor that reads it traps.
- **CBR-05** The caller keeps the bytes alive and unchanged while the container is used.
- **CBR-06** The container is written only by `Open`, so any number of threads read it.
- **CBR-07** `Open` validates a non-recursive type with a stack its type bounds, stated per value in the generated header as a bound no reference row passes at `-O2` or `-Os` (DECISIONS 781 (5)); a recursive type's levels live in the scratch, never on the stack; after `Open`, every accessor that steps over or measures a value of a recursive type (`Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next`, `ScratchSize` and, where a row, element or cell it passes holds one, `FindBy<F>`, a keyed list's `Find`, `At`, `At<Branch>`, `ValueAt`, `<Fn>Cell` and `Read<Fn>Cell`) does so on a fixed explicit stack of 512 levels of at most `Lv` bytes each (4,096 bytes for a type that keeps two words a level), the same for every file, stated beside it in the header (DECISIONS 783 (1)), and traps where a handle that is not the type's own would enter a 513th, but a `Find`, which misses there (784 (1), 787 (1)); no accessor takes more stack than its value's `Open` states, or the header states that accessor's own bound beside it (787 (6)); a recursive type is CL-02's (every type on a cycle of the type graph, through any weak link), and every record or variant field on such a cycle is a `canon_rec` in the view, a collection keeping its `canon_list` or `canon_map`.
- **CBR-08** Repeated `String`, integer and literal-union keys, and enum keys of a type of more than 512 members, are found by heapsorting key positions in the scratch, ties by position, other enum and `Bool` keys with a bitset on the stack, except an enum-keyed keyed list held by a class of a recursive type's cycle, which uses the scratch as integer keys do (783 (2)). The scratch is one stack of 4-byte key positions and `Lv`-byte levels (`Lv` a multiple of 4, each value's own, stated beside its `Open`: DECISIONS 783 (1)). A position is charged when its key, or a keyed list's element, has been read, never when a count is read, and a collection gives its positions back once its repeats are judged; a level is charged when it is entered. The need at a point is the bytes then held, so a value needs its peak, and no file, accepted or refused, needs more than `4 × len + 512 × Lv` bytes. A charge the scratch cannot hold is `E8154` `scratch`: its `need` is the bytes held with that charge, its offset the one `keyRepeat` would have there (the key; a keyed list's element), or the first byte of the value that opens the level, after `depth`; being API misuse and no verdict, it is reported at once, before a repeat among the keys already read. `ScratchSize` is a pass in `Open`'s order without repeat detection that gives the peak, or the first failure it meets with the peak up to it; `Open` given that many bytes gives the verdict of record. Needs are computed in 64 bits; one past `SIZE_MAX` is given as the largest multiple of 4 a `size_t` holds, which no caller can supply.
- **CBR-14** `@reload` values open together (§5.11).
- **CBR-10** Every multi-byte number is composed by shifts and a float copied from its integer byte by byte, one path on every host; `len` and offsets are judged in 64 and 32 bits so that a 32-bit `size_t` changes nothing.
- **CBR-11** BINARY.md §7's limits hold; nothing is allocated, which no undefined allocator symbol in the objects proves.
- **CBR-12** The runtime is `canon_c_bin.h` and `canon_c_bin.c`, written by `data` emits beside `canon_c.h`, identical in every directory for one compiler; a program compiles one `canon_c_bin.c`. Their stamp is the first 12 hexadecimal digits of the SHA-256 of the texts of `canon_c.h`, `canon_c_bin.h` and `canon_c_bin.c` as embedded, joined in that order; the header's guard is `CANON_C_BIN_V1` with `CANON_C_BIN_V1_<12 hex>`, as CS-33's (`#error` on another stamp already included), and it checks `canon_c.h`'s stamp macro; every external name of `canon_c_bin.c` is `<name>_<12 hex>`, which the header's macros give the public name.
- **CBR-13** Both are C99 over `canon_c.h` and the freestanding headers and include no `string.h`; they and every `.gen.c` hold no pointer in static data (so no relocation, no `.data`, no `.bss`) and, on the reference rows with their flags (`-fno-stack-protector` among them), leave undefined, beside the stamped names of `canon_c_bin.c` that a `.gen.c` calls and the stamped names of other packages' types it reads (their stamp objects and their helpers: CS-34, DECISIONS 755 (2), 778), a subset of {`abort`} in a hosted build (`CANON_C_TRAP()`, CS-34) and nothing in a freestanding one; the rows are CS-34's and, for the reader, freestanding clang on armv7m and riscv32 too; a toolchain that enables the stack protector adds its own `__stack_chk_fail` and `__stack_chk_guard`, which are the toolchain's; 64-bit numbers are rendered without 64-bit division. A compiler may emit calls to `memcpy`, `memmove`, `memset` and `memcmp` even for freestanding code (GCC requires a freestanding environment to provide them); on a toolchain outside the reference rows, the program supplies those four functions. CRC-32C is slicing-by-8 over literal tables, or a 64-byte nibble table when `CANON_BIN_CRC_SMALL` is defined. The one refusal function is `canon_bin_fail`; the templates of the site-less `E8154` variants a C reader meets are one `static const` object of `char` arrays, one array per text (together they pass the 4,095 bytes C99 guarantees a string literal), listed as `CANON_BIN_TEXT(k<Variant>, "<template>")`, which `diaggen -runtime` checks (ERRORS.md §1.6, §2.1), and a `.gen.c`'s site templates, sites and bounds are one such object, whose texts refusal descriptors address by offset; `canon_bin_render(err, file, buf, cap)` writes at most `cap` bytes of a refusal's text, with `file` the caller's label (`<value>.cbin` by convention), NUL-terminated when `cap` > 0, and returns the full text's length; `CANON_BIN_NO_TEXT` compiles the runtime's templates, the renderer and every `.gen.c`'s templates out.

What an accessor means over file bytes (rule ids `CBS-`; names and shapes are §8a.5's and §8a.6's, the same in both modes):

- **CBS-01 The container.** `Len` is the file's row count, `At(v, i)` the handle `{i}`. `Find` compares in the key column's order (strings by bytes, a prefix first; integers and codes by value; enum keys by ordinal, the caller's value turned into it first, one no member holds a miss), sorts and allocates nothing, and finds retired rows as any other. `Key` is a `canon_str` into the file's key column, or the static name a coded table's id gives; `Retired` reads the head's bit. Every lookup of one row gives the same handle while the container and its bytes live.
- **CBS-02 `Read`.** It decodes a row once, in the file's field order, writes every member, absent ones as zero, cannot fail, and costs the row's bytes, with one name lookup for each ref held as another package's `baked` id and one search of the define's table for each ref whose member is its value (DECISIONS 787).
- **CBS-03 Scalars, enums, strings.** A number has its declared C type, never a storage width. An enum is `Member` of its ordinal: the position, or the code under `@codes`. A `@json(bits)` list is a handle on its mask, read in ascending code order. A `String` is a `canon_str` into the file, never NULL: an empty one points after its length. A literal union is a `canon_str`: a literal's static text, else its base's text (a `String` in the file, an enum member's wire, a ref's key).
- **CBS-04 Optionals.** The file's presence bit becomes the view's; an absent member is zero, an absent string or collection the container's first byte with the length or count 0 (DECISIONS 787).
- **CBS-05 Nested values.** A record or variant field on no cycle is held by value; a cut is a `canon_rec`, its first byte and its length. A variant's `kind` is its case ordinal. A dependent field's `branch` comes from the file's tag, never from a table of keys.
- **CBS-06 Collections.** A handle's `p_` is the first element, or the bit set the collection opens with (`Bool` elements, the presence of optional ones, a `table` field's retired rows), or a map's first key; `n_` the count (of a mask, its set bits); `at_` an offset from `p_`: the first present element of an optional list, the first record of a `table` field, a map's values; else 0. A method's cells are a list. A cursor's `p_` is the current element or key, `q_` the current value, `at_` the offset in the file of a bit set it steps through. `Find` scans the keys in file order. A cursor's step costs its element.
- **CBS-07 Refs.** A ref holds what §5.8's key getter returns: its key, a coded table's id, or another package's `baked` id. A define ref that CS-20 gives a value has it from the emit's table of define names (`Read`, `AtValue`), never from the file; anywhere else it is a key that is not looked up. An absent one has the value 0.
- **CBS-08 Coded ids.** No accessor resolves a ref: the caller does, by the target's `Find` or `Get`, which cannot miss for a target checked at open (the same value, or another of the snapshot).
- **CBS-09 Stored results.** A precomputed result is a member like a field; a finite method's cells are read by `<Fn>Cell` or `Read<Fn>Cell`, a `Bool`, `Float` or `Float32` cell in constant time, any other by stepping over those before it (DECISIONS 787).
- **CBS-10 Refinements.** `Open` checked them, so a view read through its field's own handle holds no value outside its declared range, length or count; through another handle it holds what the file's bytes say (DECISIONS 784, 787).

---

## 9. Toolchain floors

| Target | Floor | Why |
|---|---|---|
| Go | the current release only: generated Go is built, vetted and smoke-tested with the installed Go; no older release is targeted (DECISIONS 205) | no consumer needs an older release |
| C++ | C++17 on GCC ≥ 9, Clang ≥ 10, MSVC 19.20 (VS 2019); a translated template that writes a `Float` or `Float32` also needs floating-point `std::to_chars` (libstdc++ ≥ 11, libc++ ≥ 14, MSVC ≥ 19.24), which `canon_runtime.h` checks with a `static_assert` naming the way out | inline variables, `std::optional`, `std::string_view`, `if constexpr` |
| C | C99 (also C11, C17, C23) on GCC ≥ 9 and Clang ≥ 10; the headers also compile as C++17 and C++20 inside their own `extern "C"`; a freestanding build needs no library and defines `CANON_C_TRAP()` off GCC and Clang (GCC's rule that a freestanding environment supplies `memcpy`, `memset`, `memmove` and `memcmp` is documented for other toolchains; the generated objects reference none); MSVC (VS 2019 16.8, `/std:c11`) proposed and not verified (DECISIONS 731) | `<stdint.h>`, `<stdbool.h>`, `static inline`, hex float literals, `//` comments |
| bash | 4.2 for a `bash` file that holds an array; a file without one is POSIX sh, read by dash and busybox ash (SHELL.md SH-21, SH-26) | `declare -g`, `declare -A` |
| nlohmann/json | ≥ 3.9 | `json_fwd.hpp`, `sax_parse` (every document read), `parse(…, allow_exceptions)` (an integer map key) |
| TypeScript | ≥ 5.0, ESM, target ES2020 or later; options `--strict --noUnusedLocals` (Canon's tests add `--noEmit --types node`); `noUnusedParameters` is not promised | `override`, `BigInt`, `DataView`, and the globals `TextDecoder` and `TextEncoder` (§8.3); conformance tests use `node:test` (Node ≥ 20) |

Float exactness needs no contraction flag; the options that break it, and what `canon_runtime.h`
refuses or checks, are in CONFORMANCE.md §5. Generated C++ compiles warning-free with `-Wall -Wextra -Wpedantic` (GCC,
Clang) and `/W4` (MSVC); to that end a reader opens files with `fopen_s` under MSVC (DECISIONS 716) and an `Int` literal
at or below −2^31 carries `LL` (DECISIONS 717).

Generated C compiles warning-free under `-Wall -Wextra -Wpedantic -Wconversion -Wsign-conversion -Wshadow
-Wstrict-prototypes -Wmissing-prototypes -Wcast-qual -Wundef -Wdouble-promotion -Wvla` (GCC, Clang). The C row is verified
on gcc 15.2 and clang 21.1.8 only; its GCC 9 and Clang 10 floors are copied from the C++ row, unverified. No generated C
string literal passes C99's 4,095-byte limit (§8a.8 CS-30): the pool is a byte array; MSVC's limits on large
initialisers are unverified.

The MSVC row is verified only by the golden compile on a Windows runner with `cl.exe` (IMPLEMENTATION-PLAN.md §7.8), at the goldens' size. The bulk array forms of §7.3 (DECISIONS 392) are not compiled under MSVC or clang-cl at the scale that motivated them (tens of thousands of elements); their limits there are unverified, and nothing in this repository runs `cl.exe` at that size. A generated function body is at most 1,000 lines (§2.11); MSVC's reaction to larger ones (C1053, C4883) is not verified on `cl.exe`.

---

## 10. Goldens

`examples/pipeline/expected/` holds the reference output of `canon build` for
`examples/pipeline/potion.canon`, regenerated for this document:

| File | Owner | Notes |
|---|---|---|
| `pipeline.gen.h`, `pipeline.gen.cpp` | this document | C++ `data` mode, snapshot and store |
| `pipeline_conformance.gen.cpp` | CONFORMANCE.md | vectors of CONFORMANCE.md §6 |
| `canon_runtime.h`, `canon_runtime_bin.h` | this document | §7.4, §7.5a |
| `go/potions.gen.go` | this document | Go `data` mode, snapshot and store |
| `go/potions_conformance_test.go` | CONFORMANCE.md | |
| `go/rt/rt.go` | this document | §6.3 |
| `potions.json` | WIRE.md | regenerated here following WIR-01 and WIR-06; its byte layout is WIRE.md's to fix |
| `potion.view.json` | VIEWMODEL.md | not touched |

- The fingerprint in every golden is `pipeline.Potion@4a455977` (FINGERPRINT.md vector 1), the
  same in `potions.json`, `kPotionsSchema` and `PotionsSchema`.
- The Go goldens assume a root `pipeline_go: "pipeline/out/go"` and `go_module { pipeline_go:
  "example.com/potions" }` in `project.canon`, so `rt` is imported as `example.com/potions/rt`.
- Verified with: `g++` 15 and `clang++` 21, `-std=c++17 -Wall -Wextra -Wpedantic -Werror`, with and
  without `-fno-exceptions`, also `-std=c++20` and `-fsanitize=address,undefined`; loading the
  data, the schema-mismatch and missing-file errors, `RunPipelineConformance() == 0`. Go 1.25 with
  `go 1.23` in `go.mod`: `gofmt -l` clean, `go vet ./...` clean, `go test -race ./...` passing.
  (This record predates DECISIONS 205, which drops the Go 1.23 floor.)
- A C `data` emit's golden tree holds its `.gen.h`, `.gen.c`, `canon_c.h`, `canon_c_bin.h` and `canon_c_bin.c`; the data files its drivers read are `binwire`'s, never typed.
- A `data` emit's golden tree holds its `.gen.h`, `.gen.cpp`, `canon_runtime.h` and `canon_runtime_bin.h`; the data files its drivers read are `binwire`'s, never typed.
- **C goldens** (DECISIONS 721, 728). Every example with an `emit c` holds its `.gen.h`, `.gen.c` and `canon_c.h` (and its `.defines.gen.h`) under `expected/`, written by `-update` (DOCTRINE §4); `canon_c.h` is a runtime copy, whose stamp moves only when its text does. Every example that carries a C++ `baked` emit C accepts also carries `emit c`, in its own `out` directory; one that holds a translated function carries none, the refusal proven by `E8019` `CTranslatedFn`'s findings txtar. Each golden is compiled and its driver run by §8a.11's tests (CT-02, CT-07).

---

## 11. Changes needed in other documents

This section listed what the other documents had to restate. The consistency pass of 2026-09-23
applied every item; each rule now lives in its owning document:

| Rule | Where it is stated |
|---|---|
| generated headers per §2.4, no line numbers (§1.3) | SPEC §15.1 |
| Go `Load<V>(path)`, baked accessors `Get<V>()`, `At`, `Get(id)`, the `rt` package | SPEC §15.2 |
| C++ `<Enum>FromWire`, `ToName`, `const X& GetX()`, `canon_runtime_json.h`, public default constructors | SPEC §15.3 |
| TS `CanonTable` values, the `branch` discriminant | SPEC §15.4 |
| one `<P>Snapshot` and one `<P>Store` per package, `Reload(dir)` | SPEC §15.5 |
| conformance file names | SPEC §15.6, CONFORMANCE.md §7.1 |
| the branch enum `<Alias>Branch` | TYPES.md §11.7, SPEC §5.11 |
| Go errors are `*rt.EvalError` | DECISIONS 19 |
| `--adopt` on `canon build` and `canon convert` | CLI.md §3.4, §3.10 |
| `@cpp(value:)`, `@cpp(unit:)` | GRAMMAR.md §8.3 |
| the `Duration` range ±9 223 372 036 854 ms | TYPES.md §7.2, EVALUATION.md §6.3 |
| `-0.0` before `+0.0` in `min`, `max`, `clamp` | STDLIB.md §2.2 |
| the pipeline fingerprint `pipeline.Potion@4a455977` | WIRE.md §8.3, FINGERPRINT.md §7, the goldens (§10) |
| a root and a `go_module` entry for every Go emit | `examples/project.canon` |
| an `emit cpp` for `sovcommon.time`, in any mode (`E8004`; DECISIONS 323 removed `E8018`) | `examples/sovcommon/time/time.canon` |

---

## 12. Diagnostics

Messages (templates and typed arguments) are defined only in [ERRORS.md](ERRORS.md), the single
source of diagnostics (DECISIONS 27); this table says when each code fires.

| Code | Severity | Trigger |
|---|---|---|
| E8001 | error | the target file exists and its first line is not a canon marker (§2.4) |
| E8002 | error | two emits of `json`, `bin`, `bash`, `env`, `view` or `text` in one package; two emits of a code target whose copies share an owning root or whose options are the same; two `cpp` emits outside `defines` mode with one namespace; two `c` emits of one package with one prefix (§8a.1) |
| E8003 | error | target or option not in §2.1 |
| E8004 | error | cross-package type without an emit for the same target, or without a copy this copy can use (§2.8), or whose package's cpp emit writes only defines (§2.8) |
| E8005 | error | two generated names equal in one scope (§3.5); for C, the program's one scope, two packages meeting being `prefix` (CN-08) |
| W8006 | warning | §3.5 list |
| E8007 | error | Go emit outside every mapped root |
| E8008 | error | two Go emits write into one directory (one Go package); two outputs with one path are WIRE.md's `E8152` |
| E8009 | error | bad mode, package, namespace, out or values; an `out` resolving to a path segment outside `A-Z a-z 0-9 . _ -` (§2.1, DECISIONS 424); an option value of the wrong kind; an invalid `out` list: empty, two entries sharing an owning root, different last elements without `package`, JSON files mixed with directories (§2.1, §2.8); an `emit text` with no `@text` fn (§2.9); an `out` root name with no template for its target, or a quoted root name (§2.1, DECISIONS 439); `namespace` or `values` in a `defines` emit, or a `defines` emit with nothing to write (§2.1); a C `prefix` or `header` (§2.1, CN-01, CS-05) |
| E8010 | error | `ordered` + `@codes` out of order |
| E8011 | error | override not an identifier, reserved, or (Go) not exported; a name derived without override that is not an identifier (§3.5); a derived C name that is a C or C++ keyword, reserved, or a name of the C library list (CN-08) |
| E8012 | error | `Range`, `Pair`, function type, `_`, non-optional `Never` in an emitted type or value; a `Define` record or define table in a `data` or `embedded` emit (§4.4) |
| E8013 | error | package-level export fn, or a finite method with a `ref` parameter, in `data` mode |
| E8014 | error | precomputed or finite export fn, or computed default, in `types` mode |
| E8015 | error | other value types in `data`/`embedded` |
| E8017 | error | §5.6 |
| E8021 | error | misplaced `@text`, invalid file name (a `.canon` one included), one name twice (§2.9) |
| E8022 | error | a relative include or import crossing two roots this machine places otherwise than `project.canon` does (§2.8) |
| E8023 | error | `build --check` with outputs under an optional root absent on this machine (§2.4) |
| W8024 | warning | outputs under an optional root absent on this machine skipped; one per root (§2.4) |
| E8025 | error | a relative include or import that would climb above the project's parent directories, wrong on every checkout (§2.8) |
| E8026 | error | a file a load of the project reads that an emit of the same build writes (§2.4), whether or not the file exists yet (DECISIONS 451) |
| E8027 | error | an output path with a symbolic link below its root's directory (§2.4) |
| E8028 | error | `build --only-root` when the build would change `canon.lock` or a `canon.outputs` (§2.4) |
| E8029 | error | `build --check`: a file with a generated marker that no emit writes (§2.4) |
| W8030 | warning | a plain build: a file with a generated marker that no emit writes (§2.4) |
| W8031 | warning | an entry position written to an output (§2.10) |
| E8101 | error | emitted Int outside ±(2⁵³−1) (SPEC §15.4) |
| E8103 | error | string or list longer than a fixed-size C++ array |
| E8104 | error | package with inputs has a TS emit |
| E8106 | error | value outside a legacy member's range |
| E8107 | error | §7.8.1 |
| E8108 | error | inline variant on a legacy struct |
| E8109 | error | missing `header`, bad `access`, unmappable field |
| E8201 | error | SPEC §15.5 |
| E8202 | error | RLD-02 |
| E8301 | runtime | signalled by `embedded` accessors |
| E8302 | runtime | input getter before `LoadInputs` |
| E8303 | runtime | TS translated code (CONFORMANCE.md §4) |
| E8304 | runtime | a translated match without `_` met a value no Canon program holds (§5.10) |

Codes `E9001`–`E9010` (portability of translated functions) are in CONFORMANCE.md §8; `E8102` and
`E8150`–`E8153` are in WIRE.md §13. The single catalogue is [ERRORS.md](ERRORS.md).
