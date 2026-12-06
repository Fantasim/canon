package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	codedA = `package a

/// A tier.
record Tier {
  /// Its code.
  code: UInt8 @stable
  /// Its label.
  label: String
}

/// A rung, held by a local table.
record Rung {
  /// Its number.
  n: Int @stable
}

/// The tiers.
let tiers: stable table Tier = {
  gold { code: 9, label: "g" }
  retired bronze { code: 5, label: "b" }
  silver { code: 3, label: "s" }
}

/// The rungs: local, so no id.
local let rungs: stable table Rung = {
  low { n: 1 }
}

/// A pick.
record Pick {
  /// The tier picked.
  tier: ref tiers
  /// A weight per tier.
  weights: {t in tiers: Int}
  /// Tiers in order.
  order: [ref tiers]
  /// A rung.
  rung: ref rungs
}

/// The pick.
let pick: Pick = { tier: gold, weights: { gold: 1, bronze: 2, silver: 3 }, order: [silver], rung: low }

emit go { out: "@features/a", package: "a" }
`
	codedB = `package b

import a

/// A choice.
record Choice {
  /// Another package's tier.
  tier: ref a.tiers
}

/// The choice.
let choice: Choice = { tier: silver }

emit go { out: "@features/b", package: "b" }
`
	codedTiers  = `{ "gold": { "code": 9, "label": "g" }, "bronze": { "$retired": true, "code": 5, "label": "b" }, "silver": { "code": 3, "label": "s" } }`
	codedPick   = `{ "tier": "gold", "weights": { "gold": 1, "bronze": 2, "silver": 3 }, "order": ["silver"], "rung": "low" }`
	codedRungs  = `{ "low": { "n": 1 } }`
	codedChoice = `{ "tier": "silver" }`
)

// codedWorld builds codedA and codedB: a public coded table, a local one, and refs into them.
func codedWorld(t *testing.T) map[string]*ir.Package {
	t.Helper()
	w := newWorld(t)
	for name, data := range map[string]string{"a/a.canon": codedA, "b/b.canon": codedB, "a.tiers.json": codedTiers, "a.pick.json": codedPick, "a.rungs.json": codedRungs, "b.choice.json": codedChoice} { //canon:unordered each file added alone
		w.add(t, name, []byte(data))
	}
	out := map[string]*ir.Package{}
	for _, p := range w.build(t) {
		out[p.Name] = p
	}
	if got := w.findings(t); !strings.HasPrefix(got, noFindings) {
		t.Fatalf("findings:\n%s", got)
	}
	return out
}

// codedField is field name of record rec of p.
func codedField(t *testing.T, p *ir.Package, rec, name string) *ir.Field {
	t.Helper()
	i := slices.IndexFunc(p.Types, func(ty ir.Type) bool { return ty.QName() == p.Name+"."+rec })
	r, _ := p.Types[max(i, 0)].(*ir.Record)
	if i < 0 || r == nil {
		t.Fatalf("no record %s in %s", rec, p.Name)
	}
	j := slices.IndexFunc(r.Fields, func(f *ir.Field) bool { return f.Name == name })
	if j < 0 {
		t.Fatalf("no field %s.%s in %s", rec, name, p.Name)
	}
	return r.Fields[j]
}

// TestCodedTypeRefs proves IMPLEMENTATION-PLAN §4.5's TypeRef.Coded (DECISIONS 619; ADR-0028 §5.12, adjudication A18): a public coded table's let carries its IDSet, keys, codes and retired flags in entry order with the code field's type and CodeIndexOf's strategy; every ref into it, at any depth and in another package, a dependent map's domain key included, shares that one pointer; a local coded table's refs have none.
func TestCodedTypeRefs(t *testing.T) {
	pkgs := codedWorld(t)
	a, b := pkgs["a"], pkgs["b"]
	i := slices.IndexFunc(a.Values, func(v *ir.Value) bool { return v.Name == "tiers" })
	if i < 0 {
		t.Fatal("no value tiers")
	}
	set := a.Values[i].Type.Coded
	if set == nil {
		t.Fatal("tiers has no Coded")
	}
	want := ir.IDSet{Table: "a.tiers", Bits: 8, Keys: []string{"gold", "bronze", "silver"}, Codes: []int64{9, 5, 3}, Retired: []bool{false, true, false}, Index: ir.CodeIndexOf([]int64{9, 5, 3})}
	if set.Table != want.Table || set.Bits != want.Bits || set.Signed || !slices.Equal(set.Keys, want.Keys) || !slices.Equal(set.Codes, want.Codes) || !slices.Equal(set.Retired, want.Retired) || set.Index != want.Index {
		t.Errorf("IDSet = %+v, want %+v", *set, want)
	}
	refs := map[string]*ir.IDSet{
		"a.Pick.tier":            codedField(t, a, "Pick", "tier").Type.Coded,
		"a.Pick.weights' domain": codedField(t, a, "Pick", "weights").Type.Key.Coded,
		"a.Pick.order's element": codedField(t, a, "Pick", "order").Type.Elem.Coded,
		"b.Choice.tier":          codedField(t, b, "Choice", "tier").Type.Coded,
	}
	for what, got := range refs { //canon:unordered each ref checked alone
		if got != set {
			t.Errorf("%s: Coded = %p, want the table's %p", what, got, set)
		}
	}
	if got := codedField(t, a, "Pick", "rung").Type.Coded; got != nil {
		t.Errorf("a ref into a local coded table: Coded = %+v, want nil", *got)
	}
	for _, v := range a.Values {
		if v.Name != "tiers" && v.Type.Coded != nil {
			t.Errorf("value %s: Coded = %+v, want nil", v.Name, *v.Type.Coded)
		}
	}
}

const (
	codedDefinesA = `package a

/// A tier.
record Tier {
  /// Its code.
  code: Int @stable
}

/// The tiers.
@cpp(defines: "TIER_")
let tiers: stable table Tier = {
  gold { code: 9 }
  retired TIER_bronze { code: 5 }
  silver { code: 3 }
}

emit cpp { out: "@features/a", namespace: "a", mode: types }
`
	codedDefinesB = `package b

import a

/// A choice.
record Choice {
  /// Its tier.
  tier: ref a.tiers
}

emit cpp { out: "@features/b", namespace: "b", mode: types }
`
)

// TestCodedDefines proves CODEGEN.md §7.9 (DECISIONS 390, 619; IMPLEMENTATION-PLAN §4.5's PackageRef.CppDefines): @cpp(defines:) on a coded table's let writes one define per entry, retired ones included, the key when it starts with the prefix, else prefix + key; its package's define names and an importer's PackageRef.CppDefines hold them.
func TestCodedDefines(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(codedDefinesA))
	w.add(t, "b/b.canon", []byte(codedDefinesB))
	w.add(t, "a.tiers.json", []byte(`{ "gold": { "code": 9 }, "TIER_bronze": { "$retired": true, "code": 5 }, "silver": { "code": 3 } }`))
	want := []string{"TIER_bronze", "TIER_gold", "TIER_silver"}
	for _, p := range w.build(t) {
		switch p.Name {
		case "a":
			if got := ir.CppDefineNames(p); !slices.Equal(got, want) {
				t.Errorf("a's define names = %v, want %v", got, want)
			}
		case "b":
			i := slices.IndexFunc(p.Imports, func(r *ir.PackageRef) bool { return r.Name == "a" })
			if i < 0 || !slices.Equal(p.Imports[i].CppDefines, want) {
				t.Errorf("b's import of a: %+v, want CppDefines %v", p.Imports, want)
			}
		}
	}
	if got := w.findings(t); !strings.HasPrefix(got, noFindings) {
		t.Errorf("findings:\n%s", got)
	}
}

const (
	codedForeignB = `package b

/// A tier.
record Tier {
  /// Its code.
  code: Int @stable
}

/// The tiers: the key Box is a define.
@cpp(defines: "")
let tiers: stable table Tier = {
  gold { code: 1 }
}

/// Box, in an entry declaration.
entry tiers.Box { code: 2 }

emit cpp { out: "@features/b", namespace: "b", mode: types }
`
	codedForeignA = `package a

/// A box: named like a define of b, which a does not read.
record Box {
  /// Its size.
  size: Int
}

emit cpp { out: "@features/a", namespace: "a", mode: types }
`
)

// TestCodedForeignDefinesWhateverTheSelection proves CODEGEN.md §7.9 (DECISIONS 403, 681): a coded table's define names are its entry keys as written, an entry declaration's included, so a name of another package equal to one is E8005 `foreignDefine` whether or not the run selects the defining package.
func TestCodedForeignDefinesWhateverTheSelection(t *testing.T) {
	code := "[" + string(diag.E8005.Def().Code) + "]  a/a.canon"
	for _, selected := range [][]string{nil, {"a"}} {
		w := newWorld(t)
		w.add(t, "a/a.canon", []byte(codedForeignA))
		w.add(t, "b/b.canon", []byte(codedForeignB))
		w.add(t, "b.tiers.json", []byte(`{ "gold": { "code": 1 }, "Box": { "code": 2 } }`))
		w.build(t, selected...)
		if out := w.findings(t); !strings.Contains(out, code) || !strings.Contains(out, "b.tiers.Box") {
			t.Errorf("selection %v: want %s for b.tiers.Box:\n%s", selected, code, out)
		}
	}
}
