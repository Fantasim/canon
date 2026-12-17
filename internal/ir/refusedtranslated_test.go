package ir_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	// refusedCppEmit, refusedGoEmit and refusedTSEmit are a's code emits in a mode check refuses (E8009); bakedGoEmit is a go emit that translates.
	refusedCppEmit  = "emit cpp { out: \"@features/a\", mode: zzmode }\n"
	definesCppEmit  = "emit cpp { out: \"@features/a\", mode: defines }\n"
	bakedCppEmit    = "emit cpp { out: \"@features/a\", mode: baked }\n"
	embeddedCppEmit = "emit cpp { out: \"@features/a\", mode: embedded }\n"
	refusedGoEmit   = "emit go { out: \"@features/ago\", package: \"a\", mode: zzmode }\n"
	bakedGoEmit     = "emit go { out: \"@features/ago\", package: \"a\" }\n"
	refusedTSEmit   = "emit ts { out: \"@features/a/a.ts\", mode: zzmode }\n"
	jsonEmit        = "emit json { out: \"out/\" }\n"
	// windowFn is examples/features/definesonly as the nightly's counterexample shrank it: an export fn reading a const outside the portable subset (E9001 wherever it is translated).
	windowFn = "/// The largest window id.\nconst MAX_WINDOW = 2\n\n/// Whether id names a window.\nexport fn isWindow(id: Int) -> Bool {\n  return id <= MAX_WINDOW\n}\n\n"
	// belowFn is a while loop, outside the portable subset (E9001).
	belowFn = "/// Steps up to n.\nexport fn below(n: Int) -> Int {\n  var total = 0\n  while total < n {\n    total += 1\n  }\n  return total\n}\n\n"
	// wideFn is a lookup over the cell cap (E9002 `cells`), with the table its ref reads.
	wideFn      = "/// A wide enum.\nenum Wide { m0, m1, m2, m3, m4, m5, m6, m7, m8, m9, m10, m11, m12, m13, m14, m15, m16, m17, m18, m19, m20, m21, m22, m23, m24, m25, m26, m27, m28, m29, m30, m31, m32, m33, m34, m35, m36, m37, m38, m39, m40, m41, m42, m43, m44, m45, m46, m47, m48, m49, m50, m51, m52, m53, m54, m55, m56, m57, m58, m59, m60, m61, m62, m63, m64, m65, m66, m67, m68, m69, m70, m71, m72, m73, m74, m75, m76, m77, m78, m79, m80, m81, m82, m83, m84, m85, m86, m87, m88, m89, m90 }\n\n/// A tier.\nrecord Tier {\n  /// Its rank.\n  rank: Int\n}\n\n/// The tiers.\nlet tiers: table Tier = {\n  low { rank: 1 }\n}\n\n/// Whether two members are alike for a tier.\nexport fn same(t: ref tiers, x: Wide, y: Wide) -> Bool { return x == y }\n\n"
	wideFixture = "a.tiers.json"
	wideValue   = `{ "low": { "rank": 1 } }`
)

// TestRefusedModeTranslatedFns is DECISIONS 700, extending 429 to translated functions: under an emit mode check refused (E8009), a finding about a translated function (E9001, E9002 and the rest of the portable subset) is reported for that emit only when every valid mode of its target reports it. C++'s defines mode translates nothing, so a refused cpp emit judges no translated function; Go and TypeScript translate in every mode, so their refused emits keep judging; another emit of the package keeps every finding it gives.
func TestRefusedModeTranslatedFns(t *testing.T) {
	e8009, e8019, e9001, e9002 := diag.E8009.Def().Code, diag.E8019.Def().Code, diag.E9001.Def().Code, diag.E9002.Def().Code
	for _, tc := range []struct {
		name, body string
		files      map[string]string
		want       []diag.Code
	}{
		{name: "refused cpp alone", body: windowFn + refusedCppEmit, want: []diag.Code{e8009}},
		{name: "refused cpp alone, a while loop", body: belowFn + refusedCppEmit, want: []diag.Code{e8009}},
		{name: "refused cpp alone, a lookup over the cell cap", body: wideFn + refusedCppEmit, files: map[string]string{wideFixture: wideValue}, want: []diag.Code{e8009}},
		{name: "refused cpp beside a json emit keeps the json emit's cell cap", body: wideFn + refusedCppEmit + jsonEmit, files: map[string]string{wideFixture: wideValue}, want: []diag.Code{e8009, e9002}},
		{name: "refused cpp beside a baked go emit", body: windowFn + refusedCppEmit + bakedGoEmit, want: []diag.Code{e8009, e9001}},
		{name: "refused go", body: windowFn + refusedGoEmit, want: []diag.Code{e8009, e9001}},
		{name: "refused ts", body: windowFn + refusedTSEmit, want: []diag.Code{e8009, e9001}},
		{name: "refused cpp beside a refused go emit", body: windowFn + refusedCppEmit + refusedGoEmit, want: []diag.Code{e8009, e8009, e9001}},
		{name: "defines", body: windowFn + definesCppEmit, want: nil},
		{name: "baked cpp", body: windowFn + bakedCppEmit, want: []diag.Code{e9001}},
		{name: "unbuilt cpp embedded alone judges as baked", body: windowFn + embeddedCppEmit, want: []diag.Code{e8019, e9001}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{definesPkgFile: definesPackage + definesKind + tc.body}
			for name, data := range tc.files { //canon:unordered fills a map
				files[name] = data
			}
			if got := definesCodes(t, files); !slices.Equal(got, tc.want) {
				t.Errorf("codes %v, want %v", got, tc.want)
			}
		})
	}
}
