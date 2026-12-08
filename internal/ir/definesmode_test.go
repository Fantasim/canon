package ir_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	definesPkg     = "a"
	definesPkgFile = definesPkg + "/a.canon"
	definesPackage = "package a\n\n"
	// definesKind is a public enum a's defines header writes, so a defines emit has something to write (no definesEmpty).
	definesKind = "/// Kinds the legacy code includes.\nenum Kind @cpp(defines: \"AK_\") {\n  /// One.\n  one\n}\n\n"
	// definesEmitLine is a's cpp emit in the mode %s, its namespace defaulted: a defines emit refuses one (definesOption).
	definesEmitLine = "emit cpp { out: \"@features/a\", mode: %s }\n"
	modeBaked       = "baked"
	modeDefines     = "defines"
	modeRefused     = "zzmode"
)

// definesRow is one rule of the gate matrix: a's imports and body around definesKind, the other files of the project, and the codes the build reports with a's cpp emit in baked mode and in defines mode.
type definesRow struct {
	name    string
	imports string
	body    string
	files   map[string]string
	baked   []diag.Code
	defines []diag.Code
}

// definesRows are the rules about generated C++ (CODEGEN.md §2.2, DECISIONS 569 (D-CPPDEFINESONLY)): each fires in baked mode and none in defines mode, where the package has no cpp emit; §7.9's define rules and @cpp(name:)'s validity fire in both.
var definesRows = []definesRow{
	{name: "legacy struct", body: "/// An item.\nrecord Item @cpp(struct: \"ItemProp\", header: \"ItemProp.h\", access: fields) {\n  /// Its key.\n  id: String\n}\n\n",
		baked: []diag.Code{diag.E8019.Def().Code}},
	{name: "reload", body: "/// A place.\nrecord Place {\n  /// Its key.\n  id: String\n}\n\n/// Every place.\n@reload let places: [Place] keyed by id = [{ id: \"home\" }]\n\nemit json { out: \"out/\" }\nemit bin { out: \"out/\" }\n",
		files: map[string]string{"a.places.json": `[{ "id": "home" }]`}, baked: []diag.Code{diag.E8202.Def().Code}},
	{name: "untranslatable fn", body: "/// Steps up to n.\nexport fn below(n: Int) -> Int {\n  var total = 0\n  while total < n {\n    total += 1\n  }\n  return total\n}\n\n",
		baked: []diag.Code{diag.E9001.Def().Code}},
	{name: "decreasing ordered enum", body: "/// A rank.\nenum Rank ordered @codes(UInt8) { low = 2, high = 1 }\n\n", baked: []diag.Code{diag.E8010.Def().Code}},
	{name: "range let", body: "/// A span.\nlet span: Range = 1..3\n\n", baked: []diag.Code{diag.E8012.Def().Code}},
	// a go types emit, which writes no value, makes the package-level rules run: the values a defines emit selects are none.
	{name: "range let beside a go types emit", body: "/// A span.\nlet span: Range = 1..3\n\nemit go { out: \"@features/ago\", package: \"a\", mode: types }\n",
		baked: []diag.Code{diag.E8012.Def().Code}},
	{name: "record cycle through a stored method", body: "/// A node.\nrecord Node {\n  /// Its value.\n  v: Int\n\n  /// Its next node.\n  export fn next(self) -> Node? { return none }\n}\n\n",
		baked: []diag.Code{diag.E8019.Def().Code}},
	{name: "two plan names", body: "/// One.\nrecord First @cpp(name: \"Same\") {\n  /// Its value.\n  v: Int\n}\n\n/// Two.\nrecord Second @cpp(name: \"Same\") {\n  /// Its value.\n  w: Int\n}\n\n",
		baked: []diag.Code{diag.E8005.Def().Code}},
	{name: "type of a package with no cpp emit", imports: "import b { Tone }\n\n", body: "/// A badge.\nrecord Badge {\n  /// Its colour.\n  tone: Tone\n}\n\n",
		files: map[string]string{"b/b.canon": "package b\n\n/// A colour.\nenum Tone { red, blue }\n\nemit go { out: \"@features/b\", package: \"b\" }\n"},
		baked: []diag.Code{diag.E8004.Def().Code}},
	// DECISIONS 531 (D-KEYREAD), a v0.4 rule: the helpers of a translated fn's key reads are cpp plan names.
	{name: "key-read helpers", body: "/// An inner row.\nrecord Inner {\n  /// Its y.\n  y: Int\n}\n\n/// A row.\nrecord Row {\n  /// A field with an underscore.\n  x_y: Int\n  /// A nested row.\n  x: Inner\n}\n\n/// The rows.\nlet rates: table Row = {\n  one { x_y: 1, x: { y: 2 } }\n}\n\n/// Reads rates by the field.\nexport fn first(k: String) -> Int { return rates[k].x_y }\n\n/// Reads rates by the path.\nexport fn second(k: String) -> Int { return rates[k].x.y }\n\n",
		baked: []diag.Code{diag.E8005.Def().Code}},
	// CODEGEN.md §2.10, DECISIONS 379: stage E walks the values of a package with an emit other than view for entry positions; a defines emit writes no value, so it walks none.
	{name: "entry position in a value", body: "/// A row.\nrecord Row {\n  /// Its place.\n  n: Int\n  /// Its label.\n  label: String\n}\n\n/// The rows.\nlet rows: [Row] = []\n\n",
		files: map[string]string{"a.rows.json": `[{ "n": 8, "label": "x" }]`, marksFile: "a.rows 8"}, baked: []diag.Code{diag.W8031.Def().Code}},
	// DECISIONS 529, 569: a defines emit translates nothing and does not count, so a package whose only emit is one judges no fn signature (no E9002).
	{name: "lookup over the cell limit", body: "/// A wide enum.\nenum Wide { m0, m1, m2, m3, m4, m5, m6, m7, m8, m9, m10, m11, m12, m13, m14, m15, m16, m17, m18, m19, m20, m21, m22, m23, m24, m25, m26, m27, m28, m29, m30, m31, m32, m33, m34, m35, m36, m37, m38, m39, m40, m41, m42, m43, m44, m45, m46, m47, m48, m49, m50, m51, m52, m53, m54, m55, m56, m57, m58, m59, m60, m61, m62, m63, m64, m65, m66, m67, m68, m69, m70, m71, m72, m73, m74, m75, m76, m77, m78, m79, m80, m81, m82, m83, m84, m85, m86, m87, m88, m89, m90 }\n\n/// A tier.\nrecord Tier {\n  /// Its rank.\n  rank: Int\n}\n\n/// The tiers.\nlet tiers: table Tier = {\n  low { rank: 1 }\n}\n\n/// Whether two members are alike for a tier.\nexport fn same(t: ref tiers, x: Wide, y: Wide) -> Bool { return x == y }\n\n",
		files: map[string]string{"a.tiers.json": `{ "low": { "rank": 1 } }`}, baked: []diag.Code{diag.E9002.Def().Code}},
	// a defines emit does not count: beside a json emit the package judges as with the json emit alone (E9002_1).
	{name: "lookup over the cell limit, defines plus json", body: "/// A wide enum.\nenum Wide { m0, m1, m2, m3, m4, m5, m6, m7, m8, m9, m10, m11, m12, m13, m14, m15, m16, m17, m18, m19, m20, m21, m22, m23, m24, m25, m26, m27, m28, m29, m30, m31, m32, m33, m34, m35, m36, m37, m38, m39, m40, m41, m42, m43, m44, m45, m46, m47, m48, m49, m50, m51, m52, m53, m54, m55, m56, m57, m58, m59, m60, m61, m62, m63, m64, m65, m66, m67, m68, m69, m70, m71, m72, m73, m74, m75, m76, m77, m78, m79, m80, m81, m82, m83, m84, m85, m86, m87, m88, m89, m90 }\n\n/// A tier.\nrecord Tier {\n  /// Its rank.\n  rank: Int\n}\n\n/// The tiers.\nlet tiers: table Tier = {\n  low { rank: 1 }\n}\n\n/// Whether two members are alike for a tier.\nexport fn same(t: ref tiers, x: Wide, y: Wide) -> Bool { return x == y }\n\nemit json { out: \"out/\" }\n",
		files: map[string]string{"a.tiers.json": `{ "low": { "rank": 1 } }`}, baked: []diag.Code{diag.E9002.Def().Code}, defines: []diag.Code{diag.E9002.Def().Code}},
	{name: "define name", body: "/// Legacy kinds.\nenum Bad @cpp(defines: \"*\") {\n  /// First.\n  first\n}\n\n",
		baked: []diag.Code{diag.E8011.Def().Code}, defines: []diag.Code{diag.E8011.Def().Code}},
	{name: "constant no define holds", body: "/// A rate.\n@cpp(defines: \"\")\nconst RATE = 1.5\n\n",
		baked: []diag.Code{diag.E8012.Def().Code}, defines: []diag.Code{diag.E8012.Def().Code}},
	{name: "define written twice", body: "/// First kinds.\nenum First @cpp(defines: \"X_\") {\n  /// One.\n  one\n}\n\n/// A constant named like the define.\n@cpp(defines: \"X_\")\nconst one = 1\n\n",
		baked: []diag.Code{diag.E8005.Def().Code}, defines: []diag.Code{diag.E8005.Def().Code}},
	{name: "cpp name override", body: "/// A record.\nrecord R @cpp(name: \"x y\") {\n  /// Its value.\n  v: Int\n}\n\n",
		baked: []diag.Code{diag.E8011.Def().Code}, defines: []diag.Code{diag.E8011.Def().Code}},
}

// TestDefinesModeWritesNoCode is the gate matrix of DECISIONS 569 (D-CPPDEFINESONLY; CODEGEN.md §2.2, §7.9, §3.5): one package built with its cpp emit in baked mode, then in defines mode; every rule about generated C++ (generator refusals, E8202, translation, plan names, E8004 for its own imports) fires in baked mode only, while §7.9's define rules and @cpp(name:)'s validity (E8011 `override`) fire in both.
func TestDefinesModeWritesNoCode(t *testing.T) {
	for _, row := range definesRows {
		t.Run(row.name, func(t *testing.T) {
			for _, m := range []struct {
				mode string
				want []diag.Code
			}{{modeBaked, row.baked}, {modeDefines, row.defines}} {
				files := maps.Clone(row.files)
				if files == nil {
					files = map[string]string{}
				}
				files[definesPkgFile] = definesPackage + row.imports + definesKind + row.body + fmt.Sprintf(definesEmitLine, m.mode)
				if got := definesCodes(t, files); !slices.Equal(got, m.want) {
					t.Errorf("mode %s: codes %v, want %v", m.mode, got, m.want)
				}
			}
		})
	}
}

// TestDefinesModeOnlyForCpp is DECISIONS 569 with 213 and 429: `defines` is a mode of the cpp target only, so `emit ts { mode: defines }` is E8009 `mode` and stage E reads it as refused, exactly as any other invalid word: the findings equal `mode: zzmode`'s, E8010 on a decreasing ordered enum kept (a package-level rule of a code emit, whatever its mode).
func TestDefinesModeOnlyForCpp(t *testing.T) {
	src := "package a\n\n/// A rank.\nenum Rank ordered @codes(UInt8) { low = 2, high = 1 }\n\nemit ts { out: \"@features/a/a.ts\", mode: %s }\n"
	findings := map[string]string{}
	for _, mode := range []string{modeDefines, modeRefused} {
		w := newWorld(t)
		w.add(t, definesPkgFile, fmt.Appendf(nil, src, mode))
		w.calls = w.fixtureCalls
		for _, p := range w.build(t) {
			if e := p.Emits[0]; e.Mode != ir.ModeNone {
				t.Errorf("mode %s: the ts emit reads as mode %d, want the refused ModeNone", mode, e.Mode)
			}
		}
		findings[mode] = w.findings(t)
		if got, want := worldCodes(w), []diag.Code{diag.E8009.Def().Code, diag.E8010.Def().Code}; !slices.Equal(got, want) {
			t.Errorf("mode %s: codes %v, want %v", mode, got, want)
		}
	}
	if got, want := findings[modeDefines], strings.ReplaceAll(findings[modeRefused], modeRefused, modeDefines); got != want {
		t.Errorf("ts defines findings differ from zzmode's:\n%s\nwant\n%s", got, want)
	}
}

// TestDefinesEmptyLocalEnum is DECISIONS 569 with 443 and 550 (D-UNGENANN): a defines emit whose only @cpp(defines:) sits on a local enum writes nothing, `definesEmpty` (check), and the annotation on a declaration no generator writes is E1118 (stage E, positional and independent of emits): both stand.
func TestDefinesEmptyLocalEnum(t *testing.T) {
	src := "package a\n\n/// Kinds no header writes.\nlocal enum Kind @cpp(defines: \"K_\") {\n  /// One.\n  one\n}\n\n" + fmt.Sprintf(definesEmitLine, modeDefines)
	got := definesCodes(t, map[string]string{definesPkgFile: src})
	if want := []diag.Code{diag.E1118.Def().Code, diag.E8009.Def().Code}; !slices.Equal(got, want) {
		t.Errorf("codes %v, want %v", got, want)
	}
}

// TestDefinesModeReadsNoPackage is DECISIONS 569 (D-CPPDEFINESONLY; CODEGEN.md §2.8, DECISIONS 340): a defines emit names no other package, so a package whose only code emit is one lists no package it reaches only through other packages' types; and a cpp emit's @text result reaching a defines-only package has no decoder and imports nothing for it, with no finding.
func TestDefinesModeReadsNoPackage(t *testing.T) {
	w, pkgs := definesWorld(t, map[string]string{
		"c/c.canon":    "package c\n\n/// A hue.\nenum Hue { red }\n\nemit cpp { out: \"@features/c\", mode: types }\n",
		"b/b.canon":    "package b\n\nimport c { Hue }\n\n/// A paint.\nrecord Paint {\n  /// Its hue.\n  hue: Hue\n}\n\nemit cpp { out: \"@features/b\", mode: types }\n",
		definesPkgFile: definesPackage + "import b { Paint }\n\n" + definesKind + "/// A holder.\nrecord Holder {\n  /// Its paint.\n  paint: Paint\n}\n\n" + fmt.Sprintf(definesEmitLine, modeDefines),
		"r/r.canon":    "package r\n\nimport a { Kind }\n\n/// Counts by kind.\n@text(\"counts.json\")\nexport fn counts() -> {Kind: Int} { return { one: 1 } }\n\nemit cpp { out: \"@features/r\", mode: types }\nemit text { out: \"out/r\" }\n",
	})
	if got := worldCodes(w); len(got) > 0 {
		t.Fatalf("codes %v, want none:\n%s", got, w.findings(t))
	}
	want := map[string][]string{definesPkg: {"b"}, "b": {"c"}, "c": nil, "r": nil}
	for _, p := range pkgs {
		var names []string
		for _, ref := range p.Imports {
			names = append(names, ref.Name)
		}
		if !slices.Equal(names, want[p.Name]) {
			t.Errorf("package %s imports %v, want %v", p.Name, names, want[p.Name])
		}
		for _, e := range p.Emits {
			if e.Target == ir.TargetCpp && (e.Mode == ir.ModeDefines) != (p.Name == definesPkg) {
				t.Errorf("package %s: cpp emit in mode %d, want defines for %s alone", p.Name, e.Mode, definesPkg)
			}
			if fns := ir.TextDecoded(ir.CopyOf(w.proj, p, e), e); len(fns) > 0 {
				t.Errorf("package %s: %d decoded @text results, want none", p.Name, len(fns))
			}
		}
	}
}

// TestDefinesModeDataFnsWayOut is DECISIONS 569 with 320: E8013's way out names baked as soon as the package has a go or cpp emit that writes code, and a defines emit writes none, so a ts data emit's finding beside one is the finding with no cpp emit: baked or embedded.
func TestDefinesModeDataFnsWayOut(t *testing.T) {
	src := definesPackage + definesKind + "/// Doubles a flag.\nexport fn weight(heavy: Bool) -> Int { return if heavy { 2 } else { 1 } }\n\nemit ts { out: \"@features/a/a.ts\", mode: data }\n"
	alone, _ := definesWorld(t, map[string]string{definesPkgFile: src})
	beside, _ := definesWorld(t, map[string]string{definesPkgFile: src + fmt.Sprintf(definesEmitLine, modeDefines)})
	if got := worldCodes(beside); !slices.Equal(got, []diag.Code{diag.E8013.Def().Code}) {
		t.Errorf("codes %v, want %v", got, []diag.Code{diag.E8013.Def().Code})
	}
	if got, want := beside.findings(t), alone.findings(t); got != want {
		t.Errorf("beside a defines emit:\n%s\nwant, as with no cpp emit:\n%s", got, want)
	}
}

// definesCodes builds the project of files and returns the codes of every finding, sorted.
func definesCodes(t *testing.T, files map[string]string) []diag.Code {
	t.Helper()
	w, _ := definesWorld(t, files)
	return worldCodes(w)
}

// definesWorld builds the project of files (a `.json` name is a value fixture, marks.txt the position marks), every package selected.
func definesWorld(t *testing.T, files map[string]string) (*world, []*ir.Package) {
	t.Helper()
	w := newWorld(t)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if name == marksFile {
			w.markLines(files[name])
			continue
		}
		w.add(t, name, []byte(files[name]))
	}
	w.calls = w.fixtureCalls
	return w, w.build(t)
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
