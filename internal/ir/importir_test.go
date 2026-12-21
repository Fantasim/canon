package ir_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// importIRProject declares two roots, east and west, so a package can offer two copies of one emit (CODEGEN.md §2.8).
const importIRProject = `project acme {
  canon: "0.2"
  roots {
    east: "east"
    west: "west"
  }
}
`

// importIRSources are three packages: r's enum, p's record holding it, q's record holding p's; p and r offer a c copy under each root, q one under east, so q names p directly and reaches r only through p's type.
var importIRSources = map[string]string{
	"r/r.canon": "package r\n\n/// A colour.\nenum Tone { red, blue }\n\nemit c { out: [\"@east/r\", \"@west/r\"] }\n",
	"p/p.canon": "package p\n\nimport r { Tone }\n\n/// A badge.\nrecord Badge {\n  /// Its colour.\n  tone: Tone\n}\n\nemit c { out: [\"@east/p\", \"@west/p\"] }\n",
	"q/q.canon": "package q\n\nimport p { Badge }\n\n/// A holder.\nrecord Holder {\n  /// Its badge.\n  badge: Badge\n}\n\nemit c { out: \"@east/q\" }\n",
}

// byName is the built package named name, nil when stage E built none.
func byName(pkgs []*ir.Package, name string) *ir.Package {
	if i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == name }); i >= 0 {
		return pkgs[i]
	}
	return nil
}

// importOf is p's import named name, nil when p lists none.
func importOf(p *ir.Package, name string) *ir.PackageRef {
	if i := slices.IndexFunc(p.Imports, func(r *ir.PackageRef) bool { return r.Name == name }); i >= 0 {
		return p.Imports[i]
	}
	return nil
}

// TestImportCarriesItsIR is DECISIONS 752 (1) (CODEGEN.md §2.8, IMPLEMENTATION-PLAN.md §4.5): an import's PackageRef holds the imported package's IR, the very package stage E built, for a package the IR names (p) and one its code emit reaches only through another package's type (r); ir.CopyOf narrows each import's emits to the copy the emit uses and keeps that IR.
func TestImportCarriesItsIR(t *testing.T) {
	w := newWorld(t)
	w.useProject(t, []byte(importIRProject))
	for _, name := range slices.Sorted(maps.Keys(importIRSources)) {
		w.add(t, name, []byte(importIRSources[name]))
	}
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("want no finding:\n%s", out)
	}
	q := byName(pkgs, "q")
	if q == nil || len(q.Emits) != 1 {
		t.Fatalf("q not built with its one emit: %v", pkgs)
	}
	view := ir.CopyOf(w.proj, q, q.Emits[0])
	for _, dep := range []string{"p", "r"} {
		built, ref, seen := byName(pkgs, dep), importOf(q, dep), importOf(view, dep)
		if built == nil || ref == nil || seen == nil {
			t.Fatalf("%s: built %v, q's import %v, its copy's %v", dep, built, ref, seen)
		}
		if ref.Package != built {
			t.Errorf("q's import of %s holds %p, want the IR stage E built, %p", dep, ref.Package, built)
		}
		if seen.Package != built {
			t.Errorf("q's east copy's import of %s holds %p, want %p", dep, seen.Package, built)
		}
		if len(ref.Emits) != len(built.Emits) || len(seen.Emits) != 1 || seen.Emits[0] != built.Emits[0] || !strings.HasPrefix(seen.Emits[0].Dir, "east/") {
			t.Errorf("%s: q's emits %v, its east copy's %v, want both copies, then the east one", dep, ref.Emits, seen.Emits)
		}
	}
}

// TestTextImportCarriesItsIR is DECISIONS 752 (1) for an import only a decoded @text result reaches (DECISIONS 340): it holds the imported package's IR too.
func TestTextImportCarriesItsIR(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte("package a\n\n/// A kind.\nenum Kind { one, two }\n\nemit go { out: \"@features/a/\", package: \"a\" }\n"))
	w.add(t, "r/r.canon", []byte("package r\n\nimport a { Kind }\n\n/// Counts by kind.\n@text(\"counts.json\")\nexport fn counts() -> {Kind: Int} { return { one: 1 } }\n\nemit go { out: \"@features/r/\", package: \"r\", mode: types }\nemit text { out: \"out/r\" }\n"))
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("want no finding:\n%s", out)
	}
	r, a := byName(pkgs, "r"), byName(pkgs, "a")
	if r == nil || a == nil || len(r.Types) > 0 || len(r.TextFns) != 1 {
		t.Fatalf("want r with one @text fn and no type, and a: %v", pkgs)
	}
	if ref := importOf(r, "a"); ref == nil || ref.Package != a {
		t.Errorf("r's import of a, reached only by its @text result: %+v, want a's IR %p", ref, a)
	}
}

// TestImportIRInExamples is DECISIONS 752 (1) over every example: every import of every package stage E builds holds the IR of the package it names, the built one when stage E built it.
func TestImportIRInExamples(t *testing.T) {
	w := newWorld(t)
	w.examples(t, "balance", "features", "game", "pipeline", "resource", "service", "sovcommon", "studio", "teamboard")
	pkgs := w.build(t)
	refs := 0
	for _, p := range pkgs {
		for _, ref := range p.Imports {
			refs++
			switch built := byName(pkgs, ref.Name); {
			case ref.Package == nil || ref.Package.Name != ref.Name:
				t.Errorf("%s's import of %s holds %v", p.Name, ref.Name, ref.Package)
			case built != nil && ref.Package != built:
				t.Errorf("%s's import of %s is not the IR stage E built", p.Name, ref.Name)
			}
		}
	}
	if refs == 0 {
		t.Fatal("no import in the examples")
	}
}

// orderSources are one package in two files, the later one in path order added first: declarations are ranked by file path, then offset.
var orderSources = [...][2]string{
	{"o/b.canon", "package o\n\n/// A shape.\nvariant Shape {\n  /// A dot.\n  dot\n  /// A box.\n  box {\n    /// Its side.\n    side: Int\n  }\n}\n\n/// A fit.\ntype Fit(k: Kind) = match k {\n  one => Int\n  two => String\n}\n\n/// The most.\nconst MOST = 9\n\n/// The second.\nlet second: Rec = { n: 2 }\n"},
	{"o/a.canon", "package o\n\n/// A record.\nrecord Rec {\n  /// Its number.\n  n: Int\n}\n\n/// A kind.\nenum Kind { one, two }\n\n/// The first.\nlet first: Rec = { n: 1 }\n\nemit go { out: \"@features/o/\", package: \"o\" }\n"},
}

// TestDeclarationOrder is DECISIONS 752 (2) (CODEGEN.md §2.7): records, variants, dependent types and values carry their rank in their package by source position, file path then offset, as enums and constants do, so one order ranks every block.
func TestDeclarationOrder(t *testing.T) {
	w := newWorld(t)
	for _, f := range orderSources {
		w.add(t, f[0], []byte(f[1]))
	}
	w.add(t, "o.first.json", []byte(`{ "n": 1 }`))
	w.add(t, "o.second.json", []byte(`{ "n": 2 }`))
	o := byName(w.build(t), "o")
	if o == nil {
		t.Fatal("o not built")
	}
	rank := map[string]int{}
	for _, typ := range o.Types {
		switch x := typ.(type) {
		case *ir.Record:
			rank[x.Name] = x.Order
		case *ir.Enum:
			rank[x.Name] = x.Order
		case *ir.Variant:
			rank[x.Name] = x.Order
		case *ir.Dependent:
			rank[x.Name] = x.Order
		}
	}
	for _, c := range o.Consts {
		rank[c.Name] = c.Order
	}
	for _, v := range o.Values {
		rank[v.Name] = v.Order
	}
	want := []string{"Rec", "Kind", "first", "Shape", "Fit", "MOST", "second"}
	if len(rank) != len(want) {
		t.Fatalf("ranks %v, want one per %v", rank, want)
	}
	for i := 1; i < len(want); i++ {
		if rank[want[i]] <= rank[want[i-1]] {
			t.Errorf("%s ranked %d, not after %s's %d: ranks %v, want source order %v", want[i], rank[want[i]], want[i-1], rank[want[i-1]], rank, want)
		}
	}
}

// wholeP is a package with a stage-E finding of its own (E8011 cOverride, DECISIONS 722), a constant first so every later declaration ranks above 0, and a table; wholeQ holds a ref into that table, its emit given by the case.
const (
	wholeP     = "package p\n\n/// The most.\nconst MOST = 9\n\n/// A colour.\nenum Tone @c(name: \"2tone\") {\n  /// Red.\n  red\n}\n\n/// A tier.\nrecord Tier {\n  /// Its code.\n  code: Int @stable\n}\n\n/// The tiers.\nlet tiers: stable table Tier = {\n  gold { code: 9 }\n  retired bronze { code: 5 }\n  silver { code: 3 }\n}\n\nemit c { out: \"@features/p/c\" }\nemit go { out: \"@features/p/\", package: \"p\" }\n"
	wholeQ     = "package q\n\nimport p\n\n/// A choice.\nrecord Choice {\n  /// Its tier.\n  tier: ref p.tiers\n}\n\n"
	wholeTiers = `{ "gold": { "code": 9 }, "bronze": { "$retired": true, "code": 5 }, "silver": { "code": 3 } }`
)

// wholeWorld is p and q, q's emit as given, built with the packages selected.
func wholeWorld(t *testing.T, qEmit string, selected ...string) (*world, []*ir.Package) {
	t.Helper()
	w := newWorld(t)
	w.add(t, "p/p.canon", []byte(wholeP))
	w.add(t, "q/q.canon", []byte(wholeQ+qEmit))
	w.add(t, "p.tiers.json", []byte(wholeTiers))
	return w, w.build(t, selected...)
}

// TestCImportsAssembled is DECISIONS 752 (5): q selected alone, with a c emit, imports p, which is not selected; stage E still assembles p whole, its table's entries in entry order and every declaration ranked, and reports none of p's own findings, which a run selecting p reports.
func TestCImportsAssembled(t *testing.T) {
	w, pkgs := wholeWorld(t, "emit c { out: \"@features/q/c\" }\n", "q")
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Errorf("q selected alone: want no finding, p's included:\n%s", out)
	}
	q := byName(pkgs, "q")
	if q == nil || byName(pkgs, "p") != nil {
		t.Fatalf("want q built alone: %v", pkgs)
	}
	ref := importOf(q, "p")
	if ref == nil || ref.Package == nil {
		t.Fatalf("q's import of p: %+v", ref)
	}
	p := ref.Package
	rank := map[string]int{}
	for _, typ := range p.Types {
		switch x := typ.(type) {
		case *ir.Record:
			rank[x.Name] = x.Order
		case *ir.Enum:
			rank[x.Name] = x.Order
		}
	}
	for _, v := range p.Values {
		rank[v.Name] = v.Order
		if v.Name == "tiers" && (v.V == nil || !slices.Equal(v.IDs, []string{"gold", "bronze", "silver"})) {
			t.Errorf("p.tiers: value %v, ids %v, want evaluated, its entries in order", v.V, v.IDs)
		}
	}
	if len(p.Consts) != 1 || rank["Tone"] <= p.Consts[0].Order || rank["Tier"] <= rank["Tone"] || rank["tiers"] <= rank["Tier"] {
		t.Errorf("p not whole or not ranked: consts %v, ranks %v", p.Consts, rank)
	}
	w, _ = wholeWorld(t, "emit c { out: \"@features/q/c\" }\n")
	if out := w.findings(t); !strings.Contains(out, string(diag.E8011.Def().Code)) || !strings.Contains(out, "2tone") {
		t.Errorf("p selected: want its own @c(name:) finding, got:\n%s", out)
	}
}

// TestNoCImportsNotAssembled is DECISIONS 752 (5)'s bound: q selected alone with no c emit leaves p unassembled, as before (no extra assembly): its import holds p's emits alone and p's types keep rank 0, so its C++ defines keep their order. It fails if a package without a c emit pulls its imports in.
func TestNoCImportsNotAssembled(t *testing.T) {
	w, pkgs := wholeWorld(t, "emit go { out: \"@features/q/\", package: \"q\" }\n", "q")
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Errorf("want no finding:\n%s", out)
	}
	q := byName(pkgs, "q")
	if q == nil {
		t.Fatalf("q not built: %v", pkgs)
	}
	ref := importOf(q, "p")
	if ref == nil || ref.Package == nil || len(ref.Package.Types) > 0 || len(ref.Package.Values) > 0 || len(ref.Package.Emits) == 0 {
		t.Fatalf("q's import of p: %+v, want p's emits alone", ref)
	}
	for _, f := range q.Types[0].(*ir.Record).Fields {
		if e, ok := f.Type.Ref.Elem.(*ir.Record); !ok || e.Order != 0 {
			t.Errorf("p's Tier through q's ref: %+v, want rank 0", f.Type.Ref.Elem)
		}
	}
}
