package eval_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The package every source of this file declares, and the Go module its emit's root maps to.
const (
	bonusPkg       = "bonus"
	featuresRoot   = "features"
	featuresModule = "example.com/features"
)

// classShapes are internal/ir/lookup_class_test.go's shapes: 13 and 14 Bools, a package
// Int(0..=20), a method's Int(1..=150) (damageAt), a ref beside a UInt8.
const classShapes = `/// Classes.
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

// stageHost serves stage E from the build's own evaluator, as a build does.
type stageHost struct{ ev *eval.Evaluator }

func (h stageHost) Value(ctx context.Context, pkg, name string) (value.Value, bool) {
	return h.ev.Force(ctx, eval.Root{Pkg: pkg, Name: name})
}

func (h stageHost) Call(ctx context.Context, fn check.Object, recv value.Value, args []value.Value) (value.Value, bool) {
	return h.ev.Call(ctx, fn, recv, args)
}

// SPEC §9.4, CONFORMANCE.md §4, DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP): TS mode runs as TS-mode code exactly the fns ir translates.
func TestTSModeClassMatchesIR(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "bonus/bonus.canon", classShapes)
	proj := exampleProject()
	proj.GoModules = []project.GoModule{{Root: featuresRoot, Module: featuresModule}}
	pkgs := ir.Build(context.Background(), ir.Input{Program: b.checked, Project: proj, Bags: b.bags, Host: stageHost{b.ev}, Fold: eval.NewFolder(b.bags, eval.Options{})})
	if len(pkgs) != 1 {
		t.Fatalf("stage E built %d packages, want 1", len(pkgs))
	}
	want := map[string]bool{"damageAt": true, "upgradeBonus": false, "stepRank": false, "small": false, "verdict": true}
	seen := 0
	compare := func(owner string, fn *ir.ExportFn) {
		obj := fnObj(t, b, bonusPkg, owner, fn.Name)
		irTranslated := fn.Kind == ir.FnTranslated
		if got := eval.TranslatedInTS(obj, owner != ""); got != irTranslated || got != want[fn.Name] {
			t.Errorf("%s: TS mode translated %v, ir %v, want %v", fn.Name, got, irTranslated, want[fn.Name])
		}
		seen++
	}
	for _, fn := range pkgs[0].Fns {
		compare("", fn)
	}
	for _, typ := range pkgs[0].Types {
		if r, ok := typ.(*ir.Record); ok {
			for _, fn := range r.Methods {
				compare(r.Name, fn)
			}
		}
	}
	if seen != len(want) {
		t.Errorf("compared %d fns, want %d", seen, len(want))
	}
	assertEmpty(t, b.bags)
}

// classBodies are classShapes' signatures over bodies that overflow int64: a TS-mode body says
// E8303, a lookup's body, evaluated natively, E4101; viaSmall and viaVerdict call them from TS-mode code.
const classBodies = `/// Classes.
package bonus

/// 2^60.
let big: Int = 1_152_921_504_606_846_976

/// A potion.
record Potion {
  /// Hit points.
  heal: Int(1..=1000)

  /// big times 16, plus level.
  export fn damageAt(self, level: Int(1..=150)) -> Int { return big * 16 + level }
}

/// A potion.
let potion: Potion = { heal: 10 }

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

/// big times 16, plus upgrade.
export fn upgradeBonus(upgrade: Int(0..=20)) -> Int { return big * 16 + upgrade }

/// big times 16, plus upgrade: an unbounded integer.
export fn openBonus(upgrade: Int(0..)) -> Int { return big * 16 + upgrade }

/// big times 16, plus step.
export fn stepRank(t: ref tiers, step: UInt8(1..=3)) -> Int { return big * 16 + step }

/// big times 16.
export fn small(a: Bool, b: Bool, c: Bool, d: Bool, e: Bool, f: Bool, g: Bool, h: Bool, i: Bool, j: Bool, k: Bool, l: Bool, m: Bool) -> Int { return big * 16 }

/// big times 16.
export fn verdict(a: Bool, b: Bool, c: Bool, d: Bool, e: Bool, f: Bool, g: Bool, h: Bool, i: Bool, j: Bool, k: Bool, l: Bool, m: Bool, n: Bool) -> Int { return big * 16 }

/// small, plus x.
export fn viaSmall(x: Int) -> Int { return small(true, true, true, true, true, true, true, true, true, true, true, true, true) + x }

/// verdict, plus x.
export fn viaVerdict(x: Int) -> Int { return verdict(true, true, true, true, true, true, true, true, true, true, true, true, true, true) + x }
`

// SPEC §9.4, CONFORMANCE.md §4, DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP): in TS mode a translated fn's overflow is E8303, a lookup's E4101.
func TestTSModeClassFromSignature(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "bonus/bonus.canon", classBodies)
	rank := fnObj(t, b, bonusPkg, "", "stepRank").Type().(*types.FuncType)
	tier := &value.Ref{T: rank.Params[0], Key: value.Key{S: "low"}}
	flags := func(n int) []value.Value {
		out := make([]value.Value, n)
		for i := range out {
			out[i] = &value.Bool{V: true}
		}
		return out
	}
	overflow := diag.E4101.Def().Code
	for _, c := range []struct {
		name, owner, fn string
		recv            string
		args            []value.Value
		ts              diag.Code
	}{
		{name: "13 Bools: a lookup", fn: "small", args: flags(13), ts: overflow},
		{name: "14 Bools: translated", fn: "verdict", args: flags(14), ts: codeTS},
		{name: "a package Int(0..=20): a lookup", fn: "upgradeBonus", args: ints(4), ts: overflow},
		{name: "a package Int(0..): translated", fn: "openBonus", args: ints(4), ts: codeTS},
		{name: "a ref beside a UInt8: a lookup", fn: "stepRank", args: []value.Value{tier, integer(2)}, ts: overflow},
		{name: "a method's Int(1..=150): translated", owner: "Potion", fn: "damageAt", recv: "potion", args: ints(10), ts: codeTS},
		{name: "a lookup called from TS-mode code", fn: "viaSmall", args: ints(1), ts: overflow},
		{name: "a translated fn called from TS-mode code", fn: "viaVerdict", args: ints(1), ts: codeTS},
	} {
		t.Run(c.name, func(t *testing.T) {
			var recv value.Value
			if c.recv != "" {
				recv = b.values[eval.Root{Pkg: bonusPkg, Name: c.recv}]
			}
			call := eval.Call{Fn: fnObj(t, b, bonusPkg, c.owner, c.fn), Recv: recv, Args: c.args}
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), 0, overflow)
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), 0, c.ts)
		})
	}
}

// intLookups are package-level lookups over bounded integers, and translated fns calling them.
const intLookups = `/// Integer lookups.
package bonus

/// Past TypeScript's safe range: 2^53 + 1.
let far: Int = 9_007_199_254_740_993

/// n plus one.
export fn bonus(n: Int(0..=20)) -> Int { return n + 1 }

/// n itself.
export fn widthOf(n: UInt8) -> Int { return n }

/// a times 100 plus b.
export fn both(a: Int(0..=20), b: Int(0..=20)) -> Int { return a * 100 + b }

/// bonus of far, plus x.
export fn viaFar(x: Int) -> Int { return bonus(far) + x }

/// bonus of 4, plus x.
export fn viaSafe(x: Int) -> Int { return bonus(4) + x }
`

// unsafeArg is 2^53 + 1, the least integer above TypeScript's safe range.
const unsafeArg = maxSafe + 2

// CONFORMANCE.md §2.3, §4, §6, DECISIONS 311, 530 (D-INTLOOKUP): a lookup's integer argument from TS mode is E8303, E3201, E3204 in parameter order, else the cell.
func TestTSModeIntLookupArg(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "bonus/bonus.canon", intLookups)
	width := diag.E3201.Def().Code
	for _, c := range []struct {
		name         string
		fn           string
		args         []value.Value
		want, tsWant int64
		code, tsCode diag.Code
	}{
		{name: "in its domain: the cell", fn: "bonus", args: ints(4), want: 5, tsWant: 5},
		{name: "past its range", fn: "bonus", args: ints(21), code: codeRange, tsCode: codeRange},
		{name: "past the safe range", fn: "bonus", args: ints(unsafeArg), code: codeRange, tsCode: codeTS},
		{name: "below the safe range", fn: "bonus", args: ints(-unsafeArg), code: codeRange, tsCode: codeTS},
		{name: "past its sized type", fn: "widthOf", args: ints(256), code: width, tsCode: width},
		{name: "past the safe range and its sized type", fn: "widthOf", args: ints(unsafeArg), code: width, tsCode: codeTS},
		{name: "a range before a later unsafe argument", fn: "both", args: ints(21, unsafeArg), code: codeRange, tsCode: codeRange},
		{name: "an unsafe argument before a later range", fn: "both", args: ints(unsafeArg, 21), code: codeRange, tsCode: codeTS},
		{name: "from a translated fn: unsafe", fn: "viaFar", args: ints(1), code: codeRange, tsCode: codeTS},
		{name: "from a translated fn: in its domain", fn: "viaSafe", args: ints(1), want: 6, tsWant: 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			call := eval.Call{Fn: fnObj(t, b, bonusPkg, "", c.fn), Args: c.args}
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), c.want, c.code)
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), c.tsWant, c.tsCode)
		})
	}
	assertEmpty(t, b.bags)
}
