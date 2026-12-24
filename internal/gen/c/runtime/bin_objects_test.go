package cruntime

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	cckit "github.com/fantasim/canonlang/internal/testkit/cc"
)

// The rows CBR-13 adds to CS-34's for the reader, and what the object tests build and read.
const (
	armv7mRow     = "freestanding clang armv7m"
	riscv32Row    = "freestanding clang riscv32"
	armv7mTarget  = "--target=armv7m-none-eabi"
	riscv32Target = "--target=riscv32-unknown-elf"
	noCommonFlag  = "-fno-common"
	pieFlag       = "-pie"
	noStartFiles  = "-nostartfiles"
	entryFlag     = "-Wl,-e,canon_entry"
	pieSource     = "pie.c"
	pieText       = "#include \"canon_c_bin.h\"\nvoid canon_entry(void);\nvoid canon_entry(void) {}\nvoid abort(void) { for (;;) continue; }\n" // the one symbol canon_c_bin.o leaves undefined on a hosted row
	pieFile       = "reader.pie"
	readelfName   = "readelf"
	relocsFlag    = "-rW"
	noRelocs      = "There are no relocations in this file."
	renderName    = "canon_bin_render"
	clampSource   = "clamp.c"
	clampWrong    = "canon_wrong_need"
	cxxSource     = "bin_header.cpp"
	cxxText       = "#include \"canon_c_bin.h\"\nint canon_two();\nint canon_two() { return canon_bin_bit(nullptr, 0u) ? 1 : 0; }\n"
)

// binTexts are the pairs of builds of canon_c_bin.c: slicing-by-8 with its texts, and neither.
var binTexts = [][]string{nil, {crcSmallFlag, noTextFlag}}

// binRowsOf are CS-34's rows and CBR-13's two more.
func binRowsOf(t *testing.T) []cckit.Row {
	t.Helper()
	rows := cckit.Rows(t)
	for _, r := range [][2]string{{armv7mRow, armv7mTarget}, {riscv32Row, riscv32Target}} {
		flags := append([]string{r[1], freestanding, noStdlibInc, std99, noProtector, noCommonFlag}, cStrict()...)
		targetRow(t, clangName, flags)
		rows = append(rows, cckit.Row{Name: r[0], Compiler: tool(t, clangName), Flags: flags})
	}
	return rows
}

// CODEGEN.md §8a.12 CBR-13 (DECISIONS 773), CS-34: on every reference row, freestanding armv7m and riscv32 included, and at -O2 and -Os, with the texts and slicing-by-8 or with neither, canon_c_bin.o compiles warning-free and leaves nothing undefined but abort on a hosted row: no string function, no allocator (CBR-11) and, on the 32-bit rows, no 64-bit division helper; its external names are its header's, each with the stamp.
func TestCBinSymbols(t *testing.T) {
	t.Parallel()
	for _, row := range binRowsOf(t) {
		for _, opt := range []string{optO2, optOs} {
			for _, flags := range binTexts {
				t.Run(row.Name+opt+strings.Join(flags, ""), func(t *testing.T) {
					t.Parallel()
					obj := cckit.Object(t, binScratch(t, nil), row, binSourceFile, append(slices.Clone(flags), opt)...)
					if bad := row.Unexpected(cckit.UndefinedSymbols(t, obj)); len(bad) > 0 {
						t.Errorf("%s leaves %v undefined", row.Name, bad)
					}
					if row.Hosted {
						checkExternals(t, obj, len(flags) > 0)
					}
					t.Logf("%s %s %v: %v", row.Name, opt, flags, cckit.Size(t, obj))
				})
			}
		}
	}
}

// checkExternals fails t unless the names obj defines for others are the stamped ones of canon_c_bin.h, the renderer among them only when the texts are built (CBR-12, CBR-13).
func checkExternals(t *testing.T, obj string, noText bool) {
	t.Helper()
	var want, got []string
	for _, m := range reStampedName.FindAllStringSubmatch(BinHeader, -1) {
		if !noText || m[1] != renderName {
			want = append(want, m[1]+"_"+BinStamp)
		}
	}
	for _, line := range strings.Split(output(t, filepath.Dir(obj), nmName, "-g", "--defined-only", obj), newline) {
		if f := strings.Fields(line); len(f) > 0 {
			got = append(got, f[len(f)-1])
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("canon_c_bin.o defines %v, want %v", got, want)
	}
}

// reStampedName is one of canon_c_bin.h's macros that give an external name its stamp.
var reStampedName = regexp.MustCompile(`(?m)^#define (canon_bin_[a-z0-9_]+) canon_bin_`)

// CODEGEN.md §8a.12 CBR-13 (DECISIONS 773), CT-09's object rule: canon_c_bin.o, built position-independent by gcc and clang at -O2 and -Os, has no .data, no .bss and no relocated read-only data, and a position-independent executable linked from it, with an abort of its own, holds no relocation: every page of it is the file's.
func TestCBinNoRelocation(t *testing.T) {
	t.Parallel()
	for _, row := range binRowsOf(t) {
		if !row.Hosted || row.Optional {
			continue
		}
		for _, opt := range []string{optO2, optOs} {
			t.Run(row.Name+opt, func(t *testing.T) {
				t.Parallel()
				dir := binScratch(t, map[string]string{pieSource: pieText})
				obj := cckit.Object(t, dir, row, binSourceFile, opt, picFlag)
				if data, relocs := cckit.DataSections(cckit.Size(t, obj)), cckit.Relocs(t, obj); len(data)+len(relocs) > 0 {
					t.Errorf(dataFmt, data, relocs)
				}
				mustCC(t, dir, row.Compiler, append(slices.Clone(row.Flags), opt, picFlag, pieFlag, noStartFiles, entryFlag, outFlag, pieFile, pieSource, obj)...)
				if got := strings.TrimSpace(output(t, dir, readelfName, relocsFlag, pieFile)); got != noRelocs {
					t.Errorf("the linked reader holds relocations:\n%s", got)
				}
			})
		}
	}
}

// CODEGEN.md §8a.12 CBR-13, CBR-10 (DECISIONS 773), CT-07's rows: canon_c_bin.c compiles warning-free at every C standard of §9 by gcc and clang, and canon_c_bin.h as C++17 and C++20; without texts it holds neither the renderer nor a template (CBR-09, CANON_BIN_NO_TEXT).
func TestCBinFreestanding(t *testing.T) {
	t.Parallel()
	for _, row := range cckit.StandardRows(t) {
		for _, flags := range binTexts {
			t.Run(row.Name+strings.Join(flags, ""), func(t *testing.T) {
				t.Parallel()
				cckit.Object(t, binScratch(t, nil), row, binSourceFile, append(slices.Clone(flags), optO2)...)
			})
		}
	}
	for _, row := range cckit.CXXRows(t) {
		t.Run(row.Name, func(t *testing.T) {
			t.Parallel()
			cckit.Object(t, binScratch(t, map[string]string{cxxSource: cxxText}), row, cxxSource, optO2)
		})
	}
	var includes []string
	for _, m := range reAnyInclude.FindAllStringSubmatch(BinHeader+BinSource, -1) {
		includes = append(includes, m[1])
	}
	if want := []string{`"canon_c.h"`, `"canon_c_bin.h"`}; !slices.Equal(includes, want) {
		t.Errorf("the binary runtime includes %v, want %v", includes, want)
	}
}

// clampText calls canon_wrong_need, defined nowhere, when a need is told otherwise than CBR-08 says: whole where a size_t holds it, else SIZE_MAX's largest multiple of 4.
const clampText = `#include "canon_c_bin.c"
void canon_wrong_need(void);
void canon_told(void);
static void told(uint64_t peak) {
    canon_bin_scratch s;
    canon_bin_scratch_measure(&s);
    s.peak = peak;
    if (canon_bin_need(&s) != (peak > SIZE_MAX ? SIZE_MAX - 3u : (size_t)peak)) canon_wrong_need();
}
void canon_told(void) {
    told(0u);
    told(UINT64_C(0xFFFFFFFC));
    told(UINT64_C(0x100000000));
    told(UINT64_C(0x100000004));
    told(UINT64_C(0xFFFFFFFFFFFFFFFC));
}
`

// CODEGEN.md §8a.12 CBR-08, CBR-10 (DECISIONS 773): on a 32-bit target a scratch need past SIZE_MAX is told as SIZE_MAX's largest multiple of 4, never as its low bits. No 32-bit program is run: the compiler works the five needs out, and leaves canon_wrong_need undefined in the object when one is wrong.
func TestCBinNeedClamp(t *testing.T) {
	t.Parallel()
	for _, row := range binRowsOf(t) {
		if row.Hosted {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			t.Parallel()
			obj := cckit.Object(t, binScratch(t, map[string]string{clampSource: clampText}), row, clampSource, optO2)
			if slices.Contains(cckit.UndefinedSymbols(t, obj), clampWrong) {
				t.Errorf("%s: a need past SIZE_MAX is not clamped", row.Name)
			}
		})
	}
}

// reAnyInclude is an #include line and what it names.
var reAnyInclude = regexp.MustCompile(`(?m)^\s*#\s*include\s+(.+)$`)

// byteOrderFaults are the reads CBR-10 and BINARY.md §6.6 forbid in C: a pointer cast to an integer wider than a byte, a memory function, canon_c.h's little-endian load, a union, a host byte-order branch, a string.h.
var byteOrderFaults = []*regexp.Regexp{
	regexp.MustCompile(`\(\s*(?:const\s+)?(?:u?int(?:16|32|64)_t|unsigned(?:\s+(?:int|short|long))?|int|short|long|size_t|float|double)\s*(?:const\s*)?\*\s*\)`),
	regexp.MustCompile(`\bmem(?:cpy|move|set|cmp)\b|string\.h`),
	regexp.MustCompile(`CANON_C_LE_LOAD|__BYTE_ORDER|(?i:endian)|\bunion\b`),
}

// byteOrderProblems lists the forbidden reads of C text, comments aside.
func byteOrderProblems(text string) []string {
	var out []string
	for _, re := range byteOrderFaults {
		out = append(out, re.FindAllString(cppruntime.Code(text), -1)...)
	}
	return out
}

// CODEGEN.md §8a.12 CBR-10, BINARY.md §6.6 (ADR-0031 §5.4): neither text of the binary runtime casts file bytes to a wider type, calls a memory function or branches on the host's byte order; the scan finds each fault it is given and passes the composed read.
func TestCBinByteOrder(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		"x = *(const uint32_t *)p;", "x = *(uint64_t*)(p + 4);", "memcpy(&x, p, 4);", "#include <string.h>", "#if __BYTE_ORDER == 1",
		"#if CANON_C_LE_LOAD", "union { double d; uint64_t u; } v;", "d = *(const double *)p;",
	} {
		if len(byteOrderProblems(bad)) == 0 {
			t.Errorf("%q passes the scan", bad)
		}
	}
	if got := byteOrderProblems("v = (uint32_t)p[0] | (uint32_t)p[1] << 8; from = (const unsigned char *)&u; /* memcpy, endian */"); len(got) != 0 {
		t.Errorf("a composed read fails the scan: %v", got)
	}
	for name, text := range map[string]string{binHeaderFile: BinHeader, binSourceFile: BinSource} { //canon:unordered each text is judged alone
		for _, p := range byteOrderProblems(text) {
			t.Errorf("%s: %s", name, p)
		}
	}
}
