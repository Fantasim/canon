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

// ByteOrderPatterns are the reads of a file's bytes no generated C reader holds (ADR-0031 §5.4).
var ByteOrderPatterns = []ByteOrderPattern{
	{
		Name:    "memory copy",
		re:      regexp.MustCompile(`\w*mem(?:cpy|move)\w*`),
		Samples: []string{"memcpy(&v, p, 4);", "std::memmove(a, b, n);", "__builtin_memcpy(&v, p, sizeof v);", "__builtin___memmove_chk(a, b, n, m);"},
		Fine:    []string{"/* memcpy */ v = p[0];"},
	},
	{
		Name:    "memory fill or compare",
		re:      regexp.MustCompile(`\w*mem(?:set|cmp)\w*`),
		Samples: []string{"memset(&v, 0, sizeof v);", "if (__builtin_memcmp(a, b, 4)) x();"},
	},
	{
		Name: "cast to a wider pointer",
		re: regexp.MustCompile(`\(\s*(?:(?:const|volatile|signed|unsigned)\s+)*(?:std::)?(?:` + wideType + `|unsigned)` +
			`(?:\s+(?:const|volatile|short|int|long|double))*\s*(?:\*\s*(?:(?:const|volatile|restrict)\s*)*)+\)`),
		Samples: []string{
			"v = *(const uint32_t *)p;", "const uint32_t *w = (const uint32_t *)p;", "w = (uint32_t const *)p;", "w = (volatile uint32_t *)p;",
			"x = *(uint64_t*)(p + 4);", "d = *(const double *)p;", "f = (float * const)p;", "n = (size_t *)p;", "u = (const unsigned *)p;",
			"s = (unsigned short *)p;", "i = (signed int *)p;", "l = (long long *)p;", "h = ((const int16_t *)p)[0];", "c = (canon_str *)p;",
		},
		Fine: []string{"from = (const unsigned char *)&u;", "b = (const uint8_t *)p;", "v = (uint32_t)p[0] | (uint32_t)p[1] << 8;", "n = sizeof(uint32_t) * 2u;"},
	},
	{
		Name:    "union of bytes and a wider type",
		re:      regexp.MustCompile(`\bunion\b[^{};]*\{[^{}]*(?:` + byteArray + `[^{}]*` + unionWide + `|` + unionWide + `[^{}]*` + byteArray + `)[^{}]*\}`),
		Samples: []string{"union { uint8_t b[4]; uint32_t v; } as;", "union pun {\n    float f;\n    unsigned char bytes[4];\n};", "union { char c[2]; unsigned u; } x;"},
		Fine:    []string{"union {\n    int64_t count;\n    canon_str name;\n} as;"},
	},
	{
		Name:    "union other than a view's",
		re:      regexp.MustCompile(`\bunion\b`),
		allowed: regexp.MustCompile(`^union\s*\{[^{}]*\}\s*as\s*;`),
		Samples: []string{"union { double d; uint64_t u; } v;", "typedef union word word;"},
		Fine:    []string{"union {\n    canon_str text;\n    int64_t sound;\n} as;"},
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
