package cruntime

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The C and C++ standards the header promises (CODEGEN.md §8a.8 CS-30, §9), the C++ source, and what the object checks read.
const (
	cppSource    = "use.cpp"
	trapSymbol   = "abort"
	picFlag      = "-fPIC"
	sectionsFlag = "-SW"
	hexBase      = 16
	sizeBits     = 64
	aarch64Skip  = "no hosted AArch64 headers: the row is not run (ADR-0030 K8, CS-32's AArch64 check)"
	symbolsFmt   = "%s: undefined symbols %v, want at most [%s] hosted and none freestanding"
)

var (
	cStandards   = []string{std99, "-std=c11", "-std=c17", std23}
	cxxStandards = []string{"-std=c++17", std20}
	// reSection is a section of readelf -SW: its name and its size in hex.
	reSection = regexp.MustCompile(`\]\s+(\S+)\s+\S+\s+[0-9a-f]+\s+[0-9a-f]+\s+([0-9a-f]+)`)
	// dataSections are the sections an object holding a mutable or relocated global would have (DECISIONS 728).
	dataSections = []string{".data", ".bss", ".init_array", ".rela.data", ".rel.data", ".tbss", ".tdata"}
)

// ccRow is one of CS-34's reference rows: a compiler and its flags, hosted or freestanding.
type ccRow struct {
	name     string
	compiler string
	flags    []string
	hosted   bool
}

// referenceRows are CODEGEN.md §8a.8 CS-34's rows, with the freestanding AArch64 one CS-32's popcount rule asks for, with and without NEON.
var referenceRows = []ccRow{
	{"hosted gcc x86-64", gccName, nil, true},
	{"hosted clang x86-64", clangName, nil, true},
	{"freestanding clang x86-64", clangName, []string{"--target=x86_64-linux-gnu", freestanding, noStdlibInc}, false},
	{"freestanding clang i386", clangName, []string{"--target=i386-linux-gnu", freestanding, noStdlibInc, noPIC}, false},
	{"freestanding clang powerpc", clangName, []string{"--target=powerpc-linux-gnu", freestanding, noStdlibInc, noPIC}, false},
	{"freestanding clang cortex-m4", clangName, []string{"--target=thumbv7em-none-eabi", "-mcpu=cortex-m4", freestanding, noStdlibInc}, false},
	{"freestanding gcc x86-64", gccName, []string{freestanding}, false},
	{"freestanding clang aarch64", clangName, []string{"--target=aarch64-none-elf", freestanding, noStdlibInc}, false},
	{"freestanding clang aarch64 without NEON", clangName, []string{"--target=aarch64-none-elf", freestanding, noStdlibInc, "-mgeneral-regs-only"}, false},
}

// CODEGEN.md §8a.8 CS-30 and §9 (DECISIONS 727, 731), CT-07's header rows: canon_c.h compiles warning-free under §9's promise with -Werror, by gcc and clang at C99, C11, C17 and C23 on both window paths, and as C++17 and C++20 inside the extern "C" block it opens.
func TestHeaderCompiles(t *testing.T) {
	t.Parallel()
	for _, compiler := range []string{gccName, clangName} {
		for _, std := range cStandards {
			for _, window := range [][]string{nil, {portableFlag}} {
				flags := append(append([]string{std}, cStrict()...), window...)
				t.Run(compiler+std+strings.Join(window, ""), func(t *testing.T) { compileUse(t, compiler, useSource, flags) })
			}
		}
	}
	for _, compiler := range []string{gxxName, clangxxName} {
		for _, std := range cxxStandards {
			flags := append([]string{std}, commonWarnings...)
			t.Run(compiler+std, func(t *testing.T) { compileUse(t, compiler, cppSource, flags) })
		}
	}
}

// compileUse compiles source with flags at -O2, failing t on any diagnostic.
func compileUse(t *testing.T, compiler, source string, flags []string) {
	t.Parallel()
	dir := scratch(t, Header, source)
	args := append(slices.Clone(flags), optO2, compileOnly, outFlag, objectFile, source)
	mustCC(t, dir, tool(t, compiler), args...)
}

// CODEGEN.md §8a.8 CS-34 (DECISIONS 727), CT-09's rule for runtime objects: on every reference row at -O2 and -Os, with -std=c99 -fno-stack-protector and §9's warnings, an object using every function of canon_c.h references at most abort when hosted and nothing when freestanding.
func TestUndefinedSymbols(t *testing.T) {
	t.Parallel()
	for _, row := range referenceRows {
		for _, opt := range []string{optO2, optOs} {
			t.Run(row.name+opt, func(t *testing.T) {
				t.Parallel()
				got := undefined(t, row, opt)
				if row.hosted && !slices.Equal(got, []string{trapSymbol}) || !row.hosted && len(got) > 0 {
					t.Errorf(symbolsFmt, row.name, got, trapSymbol)
				}
			})
		}
	}
	t.Run(hostedAArch64.name, func(t *testing.T) {
		t.Parallel()
		if _, err := probe(t, tool(t, clangName), hostedAArch64.flags); err != nil {
			t.Skip(aarch64Skip)
		}
		if got := undefined(t, hostedAArch64, optO2); !slices.Equal(got, []string{trapSymbol}) {
			t.Errorf(symbolsFmt, hostedAArch64.name, got, trapSymbol)
		}
	})
}

// hostedAArch64 is the row a toolchain with AArch64 headers adds (ADR-0030 K8): run where it compiles, skipped and logged elsewhere.
var hostedAArch64 = ccRow{"hosted clang aarch64", clangName, []string{"--target=aarch64-linux-gnu"}, true}

// undefined compiles use.c on row at opt and returns nm -u's names, sorted.
func undefined(t *testing.T, row ccRow, opt string) []string {
	t.Helper()
	path := tool(t, row.compiler)
	targetRow(t, path, row.flags)
	dir := scratch(t, Header, useSource)
	args := append(append(slices.Clone(row.flags), std99, opt, noProtector, compileOnly, outFlag, objectFile), cStrict()...)
	mustCC(t, dir, path, append(args, useSource)...)
	var names []string
	for _, line := range strings.Split(output(t, dir, nmName, "-u", objectFile), newline) {
		if f := strings.Fields(line); len(f) > 0 {
			names = append(names, f[len(f)-1])
		}
	}
	slices.Sort(names)
	return names
}

// ADR-0030 §7.4 (DECISIONS 728), CT-09's object rule: canon_c.h defines no object, so an object using all of it, built position-independent by gcc and clang at -O2 and -Os, has no .data, .bss or thread-local bytes, no relocated read-only data (gcc's pair constant of canon_c_signal's two stores was one) and no .init_array.
func TestNoDataNoRelocation(t *testing.T) {
	t.Parallel()
	for _, compiler := range []string{gccName, clangName} {
		for _, opt := range []string{optO2, optOs} {
			t.Run(compiler+opt, func(t *testing.T) { noData(t, compiler, opt) })
		}
	}
}

// noData builds use.c position-independent at opt and fails t on a section of dataSections holding bytes.
func noData(t *testing.T, compiler, opt string) {
	t.Parallel()
	dir := scratch(t, Header, useSource)
	args := append([]string{std99, opt, picFlag, compileOnly, outFlag, objectFile}, cStrict()...)
	mustCC(t, dir, tool(t, compiler), append(args, useSource)...)
	for _, m := range reSection.FindAllStringSubmatch(output(t, dir, readelfName, sectionsFlag, objectFile), -1) {
		size, err := strconv.ParseUint(m[2], hexBase, sizeBits)
		if err == nil && size > 0 && isDataSection(m[1]) {
			t.Errorf("section %s holds %d bytes", m[1], size)
		}
	}
}

// isDataSection reports a section of dataSections, or one of their -fdata-sections forms.
func isDataSection(name string) bool {
	for _, s := range dataSections {
		if name == s || strings.HasPrefix(name, s+".") {
			return true
		}
	}
	return false
}
