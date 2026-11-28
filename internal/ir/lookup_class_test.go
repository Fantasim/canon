package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// lookupClass declares a fn of each class SPEC §9.4 reads off the signature: 13 and 14 Bools, a package Int(0..=20), a method's (damageAt), a ref beside a UInt8.
const lookupClass = `/// Classes.
package bonus

/// A potion.
record Potion {
  /// Hit points.
  heal: Int(1..=1000)

  /// The damage a thrown potion does at level.
  export fn damageAt(self, level: Int(1..=150)) -> Int { return heal * level / 100 }
}

/// A tier.
record Tier {
  /// Its rank.
  rank: Int
}

/// The tiers.
let tiers: table Tier = {
  low { rank: 1 }
  high { rank: 2 }
}

/// The bonus at upgrade.
export fn upgradeBonus(upgrade: Int(0..=20)) -> Int { return upgrade + 1 }

/// A rank, whatever the step.
export fn stepRank(t: ref tiers, step: UInt8(1..=3)) -> Int { return 0 }

/// A verdict over thirteen flags.
export fn small(a: Bool, b: Bool, c: Bool, d: Bool, e: Bool, f: Bool, g: Bool, h: Bool, i: Bool, j: Bool, k: Bool, l: Bool, m: Bool) -> Bool { return a }

/// A verdict over fourteen flags.
export fn verdict(a: Bool, b: Bool, c: Bool, d: Bool, e: Bool, f: Bool, g: Bool, h: Bool, i: Bool, j: Bool, k: Bool, l: Bool, m: Bool, n: Bool) -> Bool { return a and not n }

emit go { out: "@features/bonus", package: "bonus" }
`

// lookupCalls answers upgradeBonus with upgrade + 1, stepRank with the step, small with its first flag.
func lookupCalls(fn check.Object, _ value.Value, args []value.Value) (value.Value, bool) {
	switch fn.Name() {
	case "upgradeBonus":
		return &value.Int{V: args[0].(*value.Int).V + 1, T: types.IntType}, true
	case "stepRank":
		return &value.Int{V: args[1].(*value.Int).V, T: types.IntType}, true
	case "small":
		return args[0], true
	}
	return nil, false
}

// lookupClassPackage is package bonus of lookupClass after stage E, with no error, and its world.
func lookupClassPackage(t *testing.T) (*ir.Package, *world) {
	t.Helper()
	w := newWorld(t)
	w.add(t, "bonus/bonus.canon", []byte(lookupClass))
	w.add(t, "bonus.tiers.json", []byte(`{ "low": { "rank": 1 }, "high": { "rank": 2 } }`))
	w.calls = lookupCalls
	pkgs := w.build(t, "bonus")
	if out := w.findings(t); !strings.HasPrefix(out, "0 errors") {
		t.Fatalf("findings:\n%s", out)
	}
	return pkgs[0], w
}

// fnNamed is p's package-level export fn name, or its record's method.
func fnNamed(t *testing.T, p *ir.Package, owner, name string) *ir.ExportFn {
	t.Helper()
	fns := p.Fns
	for _, typ := range p.Types {
		if r, ok := typ.(*ir.Record); ok && r.Name == owner {
			fns = r.Methods
		}
	}
	for _, fn := range fns {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("no fn %s %s", owner, name)
	return nil
}

// SPEC §9.4, DECISIONS 529 (D-ONE-RULE): 13 Bools are a lookup, 14 translated with a body and no table, and CONFORMANCE.md §6.6's damageAt stays translated.
func TestLookupClassFromSignature(t *testing.T) {
	p, _ := lookupClassPackage(t)
	cases := []struct {
		owner, name string
		kind        ir.FnKind
	}{
		{"", "small", ir.FnLookup},
		{"", "verdict", ir.FnTranslated},
		{"", "upgradeBonus", ir.FnLookup},
		{"", "stepRank", ir.FnLookup},
		{"Potion", "damageAt", ir.FnTranslated},
	}
	for _, c := range cases {
		fn := fnNamed(t, p, c.owner, c.name)
		if fn.Kind != c.kind {
			t.Errorf("%s: kind %s, want %s", c.name, kindNames[fn.Kind], kindNames[c.kind])
			continue
		}
		translated := c.kind == ir.FnTranslated
		if translated != (fn.Body != nil) || translated != (fn.Table == nil) {
			t.Errorf("%s: body %v, table %v: a translated fn has a body and no table, a lookup the reverse", c.name, fn.Body != nil, fn.Table != nil)
		}
	}
	if small := fnNamed(t, p, "", "small"); small.Table != nil && len(small.Table.Cells) != types.MaxLookupCells {
		t.Errorf("small: %d cells, want %d", len(small.Table.Cells), types.MaxLookupCells)
	}
}

// SPEC §9.4, CODEGEN.md §5.10, DECISIONS 530 (D-INTLOOKUP): Int(0..=20) is a 21-cell lookup over 0..20 ascending; beside a ref the first parameter varies slowest.
func TestIntegerLookupDomains(t *testing.T) {
	p, w := lookupClassPackage(t)
	declared := declaredParam(t, w, "upgradeBonus")
	bonus := fnNamed(t, p, "", "upgradeBonus")
	if len(bonus.Domains) != 1 || bonus.Table == nil || len(bonus.Table.Cells) != 21 {
		t.Fatalf("upgradeBonus: domains %d, table %v, want one domain and 21 cells", len(bonus.Domains), bonus.Table)
	}
	for i, v := range bonus.Domains[0] {
		if n, ok := v.(*value.Int); !ok || n.V != int64(i) || n.T != declared {
			t.Errorf("upgradeBonus domain %d = %v, want %d typed as declared", i, v, i)
		}
		if n, ok := bonus.Table.Cells[i].(*value.Int); !ok || n.V != int64(i)+1 {
			t.Errorf("upgradeBonus cell %d = %v, want %d", i, bonus.Table.Cells[i], i+1)
		}
	}
	step := fnNamed(t, p, "", "stepRank")
	if len(step.Domains) != 2 || len(step.Domains[0]) != 2 || len(step.Domains[1]) != 3 || step.Table == nil {
		t.Fatalf("stepRank: domains %v, want 2 tiers × 3 steps and a table", step.Domains)
	}
	want := []int64{1, 2, 3, 1, 2, 3}
	for i, c := range step.Table.Cells {
		if n, ok := c.(*value.Int); !ok || n.V != want[i] {
			t.Errorf("stepRank cell %d = %v, want %d", i, c, want[i])
		}
	}
}

// emptyWide declares lookups of no cell: an empty enum × Int32 and an empty table ref × UInt64.
const emptyWide = `/// Empty domains.
package empty

/// No member.
enum Nothing {}

/// A tier.
record Tier {
  /// Its rank.
  rank: Int
}

/// No tier.
let tiers: table Tier = {}

/// A rank, of no member.
export fn byMember(e: Nothing, step: Int32) -> Int { return 0 }

/// A rank, of no tier.
export fn byTier(t: ref tiers, step: UInt64) -> Int { return 0 }

emit json { out: "@features/empty/empty.json", values: [tiers] }
`

// DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP): an empty enum or table makes a lookup of no cell, whose wide integer is never listed: its Domains entry is nil, its table has no cell.
func TestZeroCellLookupListsNoWideInteger(t *testing.T) {
	w := newWorld(t)
	w.add(t, "empty/empty.canon", []byte(emptyWide))
	w.add(t, "empty.tiers.json", []byte(`{}`))
	pkgs := w.build(t, "empty")
	if out := w.findings(t); !strings.HasPrefix(out, "0 errors") {
		t.Fatalf("findings:\n%s", out)
	}
	for _, name := range []string{"byMember", "byTier"} {
		fn := fnNamed(t, pkgs[0], "", name)
		if fn.Kind != ir.FnLookup || len(fn.Domains) != 2 || len(fn.Domains[0]) != 0 || fn.Domains[1] != nil {
			t.Errorf("%s: kind %s, domains %d, want a lookup over an empty domain and an unlisted integer", name, kindNames[fn.Kind], len(fn.Domains))
		}
		if fn.Table == nil || len(fn.Table.Cells) != 0 {
			t.Errorf("%s: table %v, want one of no cell", name, fn.Table)
		}
	}
}

// declaredParam is the declared type of the first parameter of package fn name, as w's checker typed it.
func declaredParam(t *testing.T, w *world, name string) types.Type {
	t.Helper()
	for _, p := range w.prog.Packages {
		for _, o := range p.Decls {
			if sig, ok := o.Type().(*types.FuncType); ok && o.Name() == name {
				return sig.Params[0]
			}
		}
	}
	t.Fatalf("no fn %s", name)
	return nil
}

// letPathRefs declares fns over a ref into a table a let path reaches, a package fn and a method, beside a top-level table's lookup, in a json-only package.
const letPathRefs = `/// Let-path refs.
package lp

/// A row.
record Row {
  /// Its weight.
  w: Int
}

/// A holder.
record Holder {
  /// Its rows.
  rows: table Row
  /// Its weight.
  w: Int

  /// A method over a ref into a let-path table.
  export fn at(self, q: ref h.rows, b: Bool) -> Int { return if b { self.w } else { 0 } }
}

/// The holder.
let h: Holder = {
  rows: {
    x { w: 1 }
  }
  w: 4
}

/// The tiers.
let tiers: table Row = {
  low { w: 1 }
}

/// A weight, whatever q.
export fn wOf(q: ref h.rows) -> Int { return 1 }

/// A weight, whatever t.
export fn rankOf(t: ref tiers) -> Int { return 1 }

emit json { out: "@features/lp/lp.json", values: [h] }
`

// SPEC §9.4, CODEGEN.md §5.8, §5.10, TYPES.md §10.2, DECISIONS 320: a ref into a table a let path reaches is key-only, so not finite: a fn taking one, a package fn or a method, is translated (no table; only a code emit gives it a body, CONFORMANCE.md §2.1), so a json emit stores no result of it (jsongen used to stop on the method); a top-level table's ref stays a lookup.
func TestLetPathRefIsNotFinite(t *testing.T) {
	w := newWorld(t)
	w.add(t, "lp/lp.canon", []byte(letPathRefs))
	pkgs := w.build(t, "lp")
	if out := w.findings(t); !strings.HasPrefix(out, "0 errors") {
		t.Fatalf("findings:\n%s", out)
	}
	cases := []struct {
		owner, name string
		kind        ir.FnKind
	}{
		{"", "wOf", ir.FnTranslated},
		{"Holder", "at", ir.FnTranslated},
		{"", "rankOf", ir.FnLookup},
	}
	for _, c := range cases {
		fn := fnNamed(t, pkgs[0], c.owner, c.name)
		if fn.Kind != c.kind || c.kind == ir.FnTranslated && fn.Table != nil {
			t.Errorf("%s: kind %s, table %v, want %s", c.name, kindNames[fn.Kind], fn.Table != nil, kindNames[c.kind])
		}
	}
}
