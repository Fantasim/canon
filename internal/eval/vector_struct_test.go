package eval_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
)

// structSrc holds translated functions over structured parameters, list parameters and list
// reads, and values past TypeScript's safe range (2^60) at the end of each kind of read.
const structSrc = `/// Structured inputs.
package shop

/// A stat block.
record Stats {
  /// Attack.
  atk: Int
  /// A bonus.
  bonus: Int?
  /// Marks.
  marks: [Int]

  /// Divides by zero.
  fn broken(self) -> Int { return atk / (atk - atk) }
}

/// An item.
record Item {
  /// Its stats.
  stats: Stats
  /// Its spare stats.
  spare: Stats?

  /// stats.atk, precomputed.
  export fn power(self) -> Int { return stats.atk }

  /// The spare's attack, or x.
  export fn spareOpt(self, x: Int) -> Int { return spare?.atk ?? x }
}

/// A reward.
variant Reward {
  /// Some items.
  item {
    /// How many.
    count: Int
  }
  /// Some gold.
  gold {
    /// How much.
    amount: Int
  }
}

/// A holder of a reward and of marks.
record Holder {
  /// Its reward.
  reward: Reward
  /// Its marks.
  marks: [Int]
  /// Maybe an item.
  maybe: Item?

  /// 1 when the reward holds items, more than x, through a case of self; else 0.
  export fn more(self, x: Int) -> Int {
    if reward is item {
      if reward.count > x {
        return 1
      }
    }
    return 0
  }

  /// Mark i.
  export fn mark(self, i: Int) -> Int { return marks[i] }

  /// s broken, plus the count of marks: a parameter's read written before self's.
  export fn both(self, s: Stats) -> Int { return s.broken() + marks.len() }

  /// The spare attack of the item it may hold, or x.
  export fn deep(self, x: Int) -> Int { return maybe?.spare?.atk ?? x }
}

/// A unit.
enum Unit { count, label }

/// The payload of a unit.
type Load(u: Unit) = match u {
  count => Int
  label => String
}

/// A tagged payload.
record Tagged {
  /// Its unit.
  u: Unit
  /// Its payload.
  v: Load(u)
}

/// 1 when both payloads are equal, else 0.
export fn same(a: Tagged, b: Tagged) -> Int {
  if a.v == b.v {
    return 1
  }
  return 0
}

/// The spare attack of i, or x.
export fn deepP(i: Item?, x: Int) -> Int { return i?.spare?.atk ?? x }

/// The attack of i, or x.
export fn order(x: Int(0..=5), i: Item?) -> Int { return i?.stats.atk ?? x }

/// 1 when s.atk exceeds x, else 0.
export fn above(s: Stats, x: Int) -> Int {
  if s.atk > x {
    return 1
  }
  return 0
}

/// s.atk when x is positive, else x.
export fn pick(x: Int, s: Stats) -> Int {
  if x > 0 {
    return s.atk
  }
  return x
}

/// s.atk plus a.
export fn ranged(a: Int(0..=5), s: Stats) -> Int { return s.atk + a }

/// 1 when b's attack exceeds a's, else 0; c refined.
export fn pair(a: Stats, b: Stats, c: Int(0..=5)) -> Int {
  if b.atk > a.atk {
    return 1
  }
  return c
}

/// The item's attack.
export fn nested(i: Item) -> Int { return i.stats.atk }

/// The bonus, or 0.
export fn bonus(s: Stats) -> Int { return s.bonus ?? 0 }

/// The spare's attack, or x.
export fn spareAtk(i: Item, x: Int) -> Int { return i.spare?.atk ?? x }

/// The spare's attack when there is one, else x.
export fn spareNarrow(i: Item, x: Int) -> Int {
  if i.spare != none {
    return i.spare.atk
  }
  return x
}

/// The item's attack, or x.
export fn maybeAtk(i: Item?, x: Int) -> Int { return i?.stats.atk ?? x }

/// The item's attack when there is one, else x.
export fn maybeNarrow(i: Item?, x: Int) -> Int {
  if i != none {
    return i.stats.atk
  }
  return x
}

/// The item's precomputed power.
export fn powerOf(i: Item) -> Int { return i.power() }

/// What the reward is worth.
export fn worth(r: Reward, x: Int) -> Int {
  if r is item {
    return r.count
  }
  if r is gold {
    return r.amount
  }
  return x
}

/// x or 0.
export fn opt(x: Int?) -> Int { return x ?? 0 }

/// Element 1 of xs.
export fn second(xs: [Int]) -> Int { return xs[1] }

/// Element 0 of xs.
export fn first(xs: [Int(0..=5)]) -> Int { return xs[0] }

/// Mark i of s.
export fn markAt(s: Stats, i: Int) -> Int { return s.marks[i] }

/// Safe stats.
let small: Stats = { atk: 3, marks: [1, 2] }

/// Stats past the safe range.
let big: Stats = { atk: 1_152_921_504_606_846_976, bonus: 1_152_921_504_606_846_976, marks: [1, 1_152_921_504_606_846_976] }

/// An item with safe stats and no spare.
let plain: Item = { stats: small }

/// An item with a big spare.
let spared: Item = { stats: small, spare: big }

/// An item with big stats.
let strong: Item = { stats: big }

/// An item reward past the safe range.
let loot: Reward = item { count: 1_152_921_504_606_846_976 }

/// A safe item reward.
let few: Reward = item { count: 3 }

/// A gold reward past the safe range.
let hoard: Reward = gold { amount: 1_152_921_504_606_846_976 }

/// A holder of gold past the safe range, holding no item.
let rich: Holder = { reward: hoard, marks: [2, 1_152_921_504_606_846_976] }

/// A holder of big loot and of an item with no spare.
let looted: Holder = { reward: loot, marks: [2, 3], maybe: plain }

/// A count past the safe range.
let tagBig: Tagged = { u: count, v: 1_152_921_504_606_846_976 }

/// A label.
let tagName: Tagged = { u: label, v: "x" }

/// A list past the safe range in its element 1.
let bigSecond: [Int] = [1, 1_152_921_504_606_846_976, 3]

/// A list past the safe range in its element 0.
let bigFirst: [Int] = [1_152_921_504_606_846_976, 2, 3]

/// A list out of its element range first, then past the safe range.
let rangeThenBig: [Int] = [9, 1_152_921_504_606_846_976]
`

// structCase is one vector of a shop fn: its receiver and arguments (named lets, or integers),
// then the Go/C++ and TS expectations.
type structCase struct {
	name         string
	owner, fn    string
	recv         string
	args         []any
	want, tsWant int64
	code, tsCode diag.Code
}

// structCases are TestVectorStructuredTS's vectors (DECISIONS 524, 525, 526).
var structCases = []structCase{
	{name: "524: a field of a record parameter", fn: "above", args: []any{"big", int64(1)}, want: 1, tsCode: codeTS},
	{name: "524: a safe field of a record parameter", fn: "above", args: []any{"small", int64(1)}, want: 1, tsWant: 1},
	{name: "524: a branch not taken, read on entry anyway", fn: "pick", args: []any{int64(0), "big"}, want: 0, tsCode: codeTS},
	{name: "524, §2.3: reads before an earlier declared parameter", fn: "ranged", args: []any{int64(9), "big"}, code: codeRange, tsCode: codeTS},
	{name: "§2.3: a declared parameter after safe reads", fn: "ranged", args: []any{int64(9), "small"}, code: codeRange, tsCode: codeRange},
	{name: "524, §2.3: a second record parameter's reads before a later declared parameter", fn: "pair", args: []any{"small", "big", int64(9)}, code: codeRange, tsCode: codeTS},
	{name: "524: the first of two record parameters", fn: "pair", args: []any{"big", "small", int64(4)}, want: 4, tsCode: codeTS},
	{name: "524: a nested record path", fn: "nested", args: []any{"strong"}, want: pow60, tsCode: codeTS},
	{name: "525: an optional field, present", fn: "bonus", args: []any{"big"}, want: pow60, tsCode: codeTS},
	{name: "525: an optional field, none", fn: "bonus", args: []any{"small"}},
	{name: "524: through an optional record field, present", fn: "spareAtk", args: []any{"spared", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: through an optional record field, none", fn: "spareAtk", args: []any{"plain", int64(7)}, want: 7, tsWant: 7},
	{name: "524: a narrowed optional record field, present", fn: "spareNarrow", args: []any{"spared", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: a narrowed optional record field, none", fn: "spareNarrow", args: []any{"plain", int64(7)}, want: 7, tsWant: 7},
	{name: "524: an optional record parameter, present", fn: "maybeAtk", args: []any{"strong", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: an optional record parameter, none", fn: "maybeAtk", args: []any{"none", int64(7)}, want: 7, tsWant: 7},
	{name: "524: a narrowed optional record parameter, present", fn: "maybeNarrow", args: []any{"strong", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: a narrowed optional record parameter, none", fn: "maybeNarrow", args: []any{"none", int64(7)}, want: 7, tsWant: 7},
	{name: "524 (pin, a precomputed result read like a field): a method of a record parameter", fn: "powerOf", args: []any{"strong"}, want: pow60, tsCode: codeTS},
	{name: "524: a case field, the case held", fn: "worth", args: []any{"loot", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: another case's field, the case held", fn: "worth", args: []any{"hoard", int64(7)}, want: pow60, tsCode: codeTS},
	{name: "524: a case not held is none, unchecked", fn: "worth", args: []any{"few", int64(7)}, want: 3, tsWant: 3},
	{name: "524 (pin, self's case read already on entry): a case of self, held", owner: "Holder", fn: "more", recv: "looted", args: []any{int64(1)}, want: 1, tsCode: codeTS},
	{name: "524: a case of self, not held", owner: "Holder", fn: "more", recv: "rich", args: []any{int64(1)}},
	{name: "525 (pin): an optional scalar parameter", fn: "opt", args: []any{int64(pow60)}, want: pow60, tsCode: codeTS},
	{name: "526: a list parameter's element read", fn: "second", args: []any{"bigSecond"}, want: pow60, tsCode: codeTS},
	{name: "526: a list parameter's element not read", fn: "second", args: []any{"bigFirst"}, want: 2, tsCode: codeTS},
	{name: "526: every element safe before the first element's range", fn: "first", args: []any{"rangeThenBig"}, code: codeRange, tsCode: codeTS},
	{name: "526: a list read through a record parameter", fn: "markAt", args: []any{"big", int64(0)}, want: 1, tsCode: codeTS},
	{name: "526: a safe list read through a record parameter", fn: "markAt", args: []any{"small", int64(1)}, want: 2, tsWant: 2},
	{name: "526: a list read of self", owner: "Holder", fn: "mark", recv: "rich", args: []any{int64(0)}, want: 2, tsCode: codeTS},
	{name: "524: a ?. path of self through none", owner: "Item", fn: "spareOpt", recv: "plain", args: []any{int64(7)}, want: 7, tsWant: 7},
	{name: "524: a ?. chain of self through a none receiver", owner: "Holder", fn: "deep", recv: "rich", args: []any{int64(7)}, want: 7, tsWant: 7},
	{name: "524: a ?. chain of self through a none field", owner: "Holder", fn: "deep", recv: "looted", args: []any{int64(7)}, want: 7, tsWant: 7},
	{name: "524: a ?. chain of a none record parameter", fn: "deepP", args: []any{"none", int64(7)}, want: 7, tsWant: 7},
	{name: "524, §2.3: a ?. path of a none record parameter after a declared one", fn: "order", args: []any{int64(3), "none"}, want: 3, tsWant: 3},
	{name: "524: a dependent field read past the safe range", fn: "same", args: []any{"tagBig", "tagName"}, tsCode: codeTS},
	{name: "524, §2.3 (pin, order of reads): self's read before a parameter's written first", owner: "Holder", fn: "both", recv: "rich", args: []any{"small"}, code: diag.E4102.Def().Code, tsCode: codeTS},
	{name: "524: a dependent field read, safe", fn: "same", args: []any{"tagName", "tagName"}, want: 1, tsWant: 1},
}

// DECISIONS 524, 525, 526, CONFORMANCE.md §2.3, §4: TS mode checks reads of structured parameters and list elements on entry.
func TestVectorStructuredTS(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "shop/shop.canon", structSrc)
	for _, c := range structCases {
		t.Run(c.name, func(t *testing.T) {
			call := eval.Call{Fn: fnObj(t, b, "shop", c.owner, c.fn), Recv: shopValue(t, b, c.recv), Args: shopArgs(t, b, c.args)}
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), c.want, c.code)
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), c.tsWant, c.tsCode)
		})
	}
	assertEmpty(t, b.bags)
}

// stepProbe bounds the caps stepsToComplete tries, past every structCases vector's cost.
const stepProbe = 400

// CONFORMANCE.md §6.5: with no path reread in a loop, a TS vector that completes spends at least the native steps.
func TestVectorStructuredSteps(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "shop/shop.canon", structSrc)
	for _, c := range structCases {
		if c.code != "" || c.tsCode != "" {
			continue // an error stops a vector where it occurs: only completed vectors compare costs
		}
		t.Run(c.name, func(t *testing.T) {
			call := eval.Call{Fn: fnObj(t, b, "shop", c.owner, c.fn), Recv: shopValue(t, b, c.recv), Args: shopArgs(t, b, c.args)}
			native, ts := stepsToComplete(b, call, false), stepsToComplete(b, call, true)
			t.Logf("native %d, TS %d", native, ts)
			if native <= 1 || ts < native {
				t.Fatalf("native completes at %d steps, TS at %d: want 1 < native <= TS", native, ts)
			}
			for _, mode := range []eval.VectorMode{{Steps: native - 1}, {Steps: native - 1, TS: true}} {
				if o := b.ev.Vector(context.Background(), call, mode); o.Exceeded != eval.StepLimit {
					t.Errorf("TS %v at native's cost minus one: %+v, want cut", mode.TS, o)
				}
			}
		})
	}
}

// stepsToComplete is the smallest cap at which call completes, in TS mode when ts; 0 for none up to stepProbe.
func stepsToComplete(b *build, call eval.Call, ts bool) int64 {
	for steps := int64(1); steps <= stepProbe; steps++ {
		if o := b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: steps, TS: ts}); o.Exceeded == eval.NoLimit {
			return steps
		}
	}
	return 0
}

// shopArgs is each argument: an integer, `none`, or the value of the named let.
func shopArgs(t *testing.T, b *build, args []any) []value.Value {
	t.Helper()
	out := make([]value.Value, len(args))
	for i, a := range args {
		switch x := a.(type) {
		case int64:
			out[i] = integer(x)
		case string:
			out[i] = shopValue(t, b, x)
		}
	}
	return out
}

// shopValue is the value of let name of package shop, `none` for "none", nil for "".
func shopValue(t *testing.T, b *build, name string) value.Value {
	t.Helper()
	switch name {
	case "":
		return nil
	case "none":
		return &value.None{}
	}
	v := b.values[eval.Root{Pkg: "shop", Name: name}]
	if v == nil {
		t.Fatalf("no let %s", name)
	}
	return v
}
