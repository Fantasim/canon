package cruntime

import (
	"slices"
	"strings"
	"testing"

	cckit "github.com/fantasim/canonlang/internal/testkit/cc"
)

// The C++ source, what builds the position-independent object, and what the window test reads of nm.
const (
	cppSource  = "use.cpp"
	picFlag    = "-fPIC"
	hexBase    = 16
	sizeBits   = 64
	symbolsFmt = "%s: undefined symbols %v, want %v"
	dataFmt    = "data sections %v, data relocations %v: want none"
)

// CODEGEN.md §8a.8 CS-30 and §9 (DECISIONS 727, 731), CT-07's header rows: canon_c.h compiles warning-free under §9's promise with -Werror, by gcc and clang at C99, C11, C17 and C23 on both window paths, and as C++17 and C++20 inside the extern "C" block it opens.
func TestHeaderCompiles(t *testing.T) {
	t.Parallel()
	for _, row := range cckit.StandardRows(t) {
		for _, window := range [][]string{nil, {portableFlag}} {
			t.Run(row.Name+strings.Join(window, ""), func(t *testing.T) { compileUse(t, row, useSource, window...) })
		}
	}
	for _, row := range cckit.CXXRows(t) {
		t.Run(row.Name, func(t *testing.T) { compileUse(t, row, cppSource) })
	}
}

// compileUse compiles source on row with flags at -O2, failing t on any diagnostic.
func compileUse(t *testing.T, row cckit.Row, source string, flags ...string) {
	t.Parallel()
	cckit.Object(t, scratch(t, Header, source), row, source, append(flags, optO2)...)
}

// CODEGEN.md §8a.8 CS-34 (DECISIONS 727, 740), CT-09's rule for runtime objects: on every reference row at -O2 and -Os an object using every function of canon_c.h references at most abort when hosted and nothing when freestanding.
func TestUndefinedSymbols(t *testing.T) {
	t.Parallel()
	for _, row := range cckit.Rows(t) {
		for _, opt := range []string{optO2, optOs} {
			t.Run(row.Name+opt, func(t *testing.T) {
				t.Parallel()
				obj := cckit.Object(t, scratch(t, Header, useSource), row, useSource, opt)
				if got := cckit.UndefinedSymbols(t, obj); !slices.Equal(got, row.Allowed()) {
					t.Errorf(symbolsFmt, row.Name, got, row.Allowed())
				}
			})
		}
	}
}

// ADR-0030 §7.4 (DECISIONS 728), CT-09's object rule: canon_c.h defines no object, so an object using all of it, built position-independent by gcc and clang at -O2 and -Os, has no .data, .bss or thread-local bytes, no relocated read-only data (gcc's pair constant of canon_c_signal's two stores was one) and no .init_array.
func TestNoDataNoRelocation(t *testing.T) {
	t.Parallel()
	for _, row := range cckit.Rows(t) {
		if !row.Hosted || row.Optional {
			continue
		}
		for _, opt := range []string{optO2, optOs} {
			t.Run(row.Name+opt, func(t *testing.T) { noData(t, row, opt) })
		}
	}
}

// noData builds use.c position-independent on row at opt and fails t on a data section or a data relocation.
func noData(t *testing.T, row cckit.Row, opt string) {
	t.Parallel()
	obj := cckit.Object(t, scratch(t, Header, useSource), row, useSource, opt, picFlag)
	data, relocs := cckit.DataSections(cckit.Size(t, obj)), cckit.Relocs(t, obj)
	if len(data)+len(relocs) > 0 {
		t.Errorf(dataFmt, data, relocs)
	}
}
