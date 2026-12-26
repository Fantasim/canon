package cc

import "regexp"

// Standards are the C standards CT-07 compiles at; cxxStandards the C++ ones a header is compiled as.
var (
	Standards    = []string{std99, std11, std17, std23}
	cxxStandards = []string{stdCXX17, stdCXX20}
	// WideReads are wrong bodies of the shared 32-bit read, which every scan of ByteOrderPatterns is tried on.
	WideReads = []string{
		"    uint32_t v;\n    __builtin_memcpy(&v, p, 4);\n    return v;\n",
		"    return *(const uint32_t *)p;\n",
		"    const uint32_t *word = (const uint32_t *)p;\n    return word[0];\n",
	}
	// Allocators are what a reader's object could name to allocate or free (CODEGEN.md §8a.12 CBR-11, DECISIONS 728).
	Allocators = []string{
		"malloc", "calloc", "realloc", "reallocarray", "free", "aligned_alloc", "memalign", "posix_memalign", "valloc", "pvalloc",
		"strdup", "strndup", "wcsdup", "asprintf", "vasprintf", "getline", "getdelim", "open_memstream", "fmemopen", "fopen",
		"getcwd", "realpath", "mmap", "mremap", "brk", "sbrk",
	}
)

// The declarations of pointers to bytes, the reads of a cast to them, and the one such read a generated header makes by
// right, of its stamp object.
var (
	reByteDecl   = regexp.MustCompile(`\b(?:uint8_t|unsigned\s+char)(?:\s+(?:const|volatile))*\s*((?:\*[*\s]*(?:(?:const|volatile|restrict)\s+)*[A-Za-z_]\w*\s*(?:=[^,;()]*)?,?\s*)+)`)
	reDeclarator = regexp.MustCompile(`^\s*(\*[*\s]*)(?:(?:const|volatile|restrict)\s+)*([A-Za-z_]\w*)`)
	reCastRead   = regexp.MustCompile(`(?:\*\s*(?:\(\s*)*` + rawCast + `|\(\s*` + rawCast + `\s*(?:\([^;]*?\)|[\w.>-]+)\s*\)\s*\[)`)
	reCharCopy   = regexp.MustCompile(`\bchar(?:\s+const)?\s*\*\s*(?:const\s+)?([A-Za-z_]\w*)\s*=\s*\(\s*(?:const\s+)?char\s*\*\s*\)\s*(?:[A-Za-z_]\w*\s*(?:\.|->)\s*)*([A-Za-z_]\w*)`)
	reStampRead  = regexp.MustCompile(`^\*\(const volatile unsigned char \*\)&\w+_d_\w+_L[0-9a-f]{16}\b`)
	// A write through such a pointer, the subscript closed first, is no read; nor is a Bool's one byte, which has no order.
	reWritten  = regexp.MustCompile(`^(?:[^\[\];]*\])?\)*\s*=[^=]`)
	reBoolByte = regexp.MustCompile(`^[^*;{}]{0,2}\*\w+\+\+ != 0u;`)
	// What bounds a definition: braces and ends, literals aside; and the lines C++ alone reads, dropped.
	reBraceOrEnd = regexp.MustCompile(`"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|[{};]`)
	reCxxGuard   = regexp.MustCompile(`(?m)^#ifdef __cplusplus\n.*\n#endif$`)
)

// ByteOrderPatterns are the reads of a file's bytes no generated C reader holds (ADR-0031 §5.4).
var ByteOrderPatterns = []ByteOrderPattern{
	{
		Name:    "memory copy",
		re:      regexp.MustCompile(`\w*mem(?:p?cpy|move)\w*`),
		Samples: []string{"memcpy(&v, p, 4);", "std::memmove(a, b, n);", "__builtin_memcpy(&v, p, sizeof v);", "__builtin___memmove_chk(a, b, n, m);", "mempcpy(&v, p, 4);", "__builtin_mempcpy(&v, p, 4);"},
		Fine:    []string{"/* memcpy */ v = p[0];"},
	},
	{
		Name:    "memory fill or compare",
		re:      regexp.MustCompile(`\w*mem(?:set|cmp)\w*`),
		Samples: []string{"memset(&v, 0, sizeof v);", "if (__builtin_memcmp(a, b, 4)) x();"},
	},
	{
		// A void pointer converts to any other without a cast, so a cast to one is a wider read's first half.
		Name: "cast to a pointer of no byte type",
		re: regexp.MustCompile(`\(\s*` + castQuals + `(?:std::)?\w+(?:\s+(?:const|volatile|short|int|long|double|char))*\s*(?:(?:` + castStar +
			`)+\)|\(\s*\*[^()]*\)\s*\[[^\]]*\]\s*\))`),
		// A byte type's; and the generated scratch of a value that nests without bound, from the scratch it begins with.
		allowed: regexp.MustCompile(`^(?:` + byteCast + `|\(\s*\w+_d_levels\s*\*\s*\)\s*s\b)`),
		Samples: []string{
			"v = *(const uint32_t *)p;", "const uint32_t *w = (const uint32_t *)p;", "w = (uint32_t const *)p;", "w = (volatile uint32_t *)p;",
			"x = *(uint64_t*)(p + 4);", "d = *(const double *)p;", "f = (float * const)p;", "n = (size_t *)p;", "u = (const unsigned *)p;",
			"s = (unsigned short *)p;", "i = (signed int *)p;", "l = (long long *)p;", "h = ((const int16_t *)p)[0];", "c = (canon_str *)p;",
			"const uint32_t *w = (const void *)p;", "return ((const wide *)(const uint8_t *)p)->v;", "v = ((const struct wide *)p)->v;",
			"v = (*(const uint32_t (*)[1])p)[0];", "b = (const uint8_t **)p;", "m = (x_d_levels *)p;",
		},
		Fine: []string{
			"from = (const unsigned char *)v;", "b = (const uint8_t *)p;", "t = (const char *)(k->b + 4);", "m = (features_d_levels *)s;",
			"v = (uint32_t)p[0] | (uint32_t)p[1] << 8;", "n = sizeof(uint32_t) * 2u;", "typedef int (*compare)(const void *with, uint32_t a);",
		},
	},
	{
		// Bytes named as such; the runtime's header takes a double's bits so, a text table and a stamp are static objects.
		Name:     "address taken as bytes",
		re:       regexp.MustCompile(byteCast + `\s*\(?\s*&\s*\w+`),
		allowed:  regexp.MustCompile(`^\(const char \*\)&(?:canon_bin|\w+_d)_texts\b|^\(const volatile unsigned char \*\)&\w+_d_\w+_L[0-9a-f]{16}\b`),
		spared:   regexp.MustCompile(`^\(const unsigned char \*\)&u;`),
		sparedIn: regexp.MustCompile(binHeaderName),
		Samples:  []string{"t = (unsigned char *)&v;", "t = (uint8_t *)&as.s;", "t = (const char *)&v;", "from = (const unsigned char *)&u;"},
		Fine:     []string{"return (const char *)&features_d_texts + at;", "t = (const char *)&canon_bin_texts;", "t = (unsigned char *)v;", "(void)*(const volatile unsigned char *)&ids_d_BadgeId_L5ab28be3c493a7bf;"},
	},
	{
		Name: "union holding bytes",
		re:   regexp.MustCompile(`\bunion\b[^{};]*\{(?:[^{}]|\{[^{}]*\})*?(?:\{[^{}]*?)?\b` + byteType + `\s+\w+\s*[\[;,]`),
		Samples: []string{
			"union { uint8_t b[4]; uint32_t v; } as;", "union pun {\n    float f;\n    unsigned char bytes[4];\n};", "union { char c[2]; unsigned u; } x;",
			"union { uint8_t b; uint32_t word; } as;", "union { struct { uint8_t a, b; } s; uint16_t word; } as;", "union { uint8_t half[2]; uint16_t word; } as;",
		},
		Fine: []string{"union {\n    int64_t count;\n    canon_str name;\n} as;", "union {\n    const char *text;\n} as;"},
	},
	{
		// A generated variant's view is a union named as: allowed in generated files, never in the runtime's.
		Name:     "union other than a view's",
		re:       regexp.MustCompile(`\bunion\b`),
		spared:   regexp.MustCompile(`^union\s*\{[^{}]*\}\s*as\s*;`),
		sparedIn: regexp.MustCompile(`\.gen\.[ch]$`),
		Samples:  []string{"union { double d; uint64_t u; } v;", "typedef union word word;"},
		Fine:     []string{"union {\n    canon_str text;\n    int64_t sound;\n} as;"},
	},
	{
		Name:    "host byte-order macro",
		re:      regexp.MustCompile(`__BYTE_ORDER(?:__)?`),
		Samples: []string{"#if __BYTE_ORDER == 1", "#if __BYTE_ORDER__ == 1"},
	},
	{
		Name:    "endian name",
		re:      regexp.MustCompile(`(?i)\w*endian\w*`),
		Samples: []string{"#include <endian.h>", "x = htole32(x) + BIG_ENDIAN;", "if (isLittleEndian) x();"},
		Fine:    []string{"/* little-endian */ v = p[0];"},
	},
	{
		Name:    "string.h",
		re:      regexp.MustCompile(`\bstring\.h\b`),
		Samples: []string{"#include <string.h>", "#  include \"string.h\""},
		Fine:    []string{"#include <stddef.h>"},
	},
	{
		Name:    "canon_c.h's little-endian load",
		re:      regexp.MustCompile(`CANON_C_LE_LOAD`),
		Samples: []string{"#if CANON_C_LE_LOAD"},
	},
}

// rowSpec is one reference row before its compiler is looked up: the compiler's name and the flags that make the row.
type rowSpec struct {
	name, compiler string
	target         []string
	hosted         bool
	optional       bool
}

// referenceSpecs are CODEGEN.md §8a.8 CS-34's rows and the AArch64 rows its popcount rule asks for (CS-32), with and without NEON; the AArch64 rows are optional (DECISIONS 740).
var referenceSpecs = []rowSpec{
	{"hosted gcc x86-64", gccName, nil, true, false},
	{"hosted clang x86-64", clangName, nil, true, false},
	{"freestanding clang x86-64", clangName, []string{targetX86_64, freestanding, noStdlibInc}, false, false},
	{"freestanding clang i386", clangName, []string{targetI386, freestanding, noStdlibInc, noPIC}, false, false},
	{"freestanding clang powerpc", clangName, []string{targetPowerpc, freestanding, noStdlibInc, noPIC}, false, false},
	{"freestanding clang cortex-m4", clangName, []string{targetM4, cortexM4, freestanding, noStdlibInc}, false, false},
	{"freestanding gcc x86-64", gccName, []string{freestanding}, false, false},
	{"freestanding clang aarch64", clangName, []string{targetAArch64, freestanding, noStdlibInc}, false, true},
	{"freestanding clang aarch64 without NEON", clangName, []string{targetAArch64, freestanding, noStdlibInc, generalRegs}, false, true},
	{"hosted clang aarch64", clangName, []string{targetAArch64Hosted}, true, true},
}
