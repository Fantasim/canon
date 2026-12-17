package conform_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	// boxPkg is a package whose translated method no test calls (E9008 wherever it is translated), before its emits.
	boxFile = "a/a.canon"
	boxPkg  = "package a\n\n/// A box.\nrecord Box {\n  /// Size.\n  size: Int\n\n  /// Scaled.\n  export fn scaled(self, n: Int) -> Int { return size * n }\n}\n\n"
	// deepPkg is a package whose translated fn's vectors pass the step cap (E9009 wherever it is translated).
	deepPkg = "package a\n\n/// Deep.\nexport fn deep(n: Int) -> Int {\n  var total = 0\n  for i in 0..1000 {\n    for j in 0..999 {\n      total += i * j\n    }\n  }\n  return total + n\n}\n\n"
	// refusedCpp, bakedCpp, refusedGo and bakedGo are box's code emits; a refused one is E8009.
	refusedCpp = "emit cpp { out: \"@features/a\", mode: zzmode }\n"
	bakedCpp   = "emit cpp { out: \"@features/a\", mode: baked }\n"
	refusedGo  = "emit go { out: \"@features/ago\", package: \"a\", mode: zzmode }\n"
	bakedGo    = "emit go { out: \"@features/ago\", package: \"a\" }\n"
	refusedTS  = "emit ts { out: \"@features/a/a.ts\", mode: zzmode }\n"
	// stepCapVectors are the vectors of deep the step cap cuts, each its own E9009.
	stepCapVectors = 5
)

// TestFillSkipsRefusedCppMode is DECISIONS 700 (extending 429, with 569): a cpp emit whose mode check refused judges no translated fn, since defines, which translates nothing, is one of its valid modes; so a package whose only code emit is one fills no vector and reports no E9008 or E9009. A go emit translates in every mode, so its refused mode still counts, and another emit keeps its findings.
func TestFillSkipsRefusedCppMode(t *testing.T) {
	e8009, e9008, e9009 := diag.E8009.Def().Code, diag.E9008.Def().Code, diag.E9009.Def().Code
	for _, tc := range []struct {
		name, src string
		want      []diag.Code
	}{
		{"refused cpp alone", boxPkg + refusedCpp, []diag.Code{e8009}},
		{"refused cpp beside a baked go emit", boxPkg + refusedCpp + bakedGo, []diag.Code{e8009, e9008}},
		{"refused go", boxPkg + refusedGo, []diag.Code{e8009, e9008}},
		{"refused ts", boxPkg + refusedTS, []diag.Code{e8009, e9008}},
		{"baked cpp", boxPkg + bakedCpp, []diag.Code{e9008}},
		{"refused cpp alone, past the step cap", deepPkg + refusedCpp, []diag.Code{e8009}},
		{"baked cpp, past the step cap", deepPkg + bakedCpp, slices.Repeat([]diag.Code{e9009}, stepCapVectors)}, // one per vector cut
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, boxFile, tc.src)
			if err := conform.Fill(context.Background(), w.prog, w.pkgs, &wrapped{reference: &reference{w: w}}, w.bags); err != nil {
				t.Fatal(err)
			}
			if got := worldCodes(w); !slices.Equal(got, tc.want) {
				t.Errorf("codes %v, want %v:\n%s", got, tc.want, w.findings(t))
			}
		})
	}
}

// worldCodes are the codes of w's parse findings and of every package's, sorted.
func worldCodes(w *world) []diag.Code {
	all := w.parse.Findings()
	for _, name := range slices.Sorted(maps.Keys(w.bags)) {
		all = append(all, w.bags[name].Findings()...)
	}
	out := make([]diag.Code, 0, len(all))
	for _, f := range all {
		out = append(out, f.Code)
	}
	slices.Sort(out)
	return out
}
