package conform_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// shopSrc has translated fns with structured inputs: a record parameter two of whose test values project alike, an
// optional record and a variant parameter, a precomputed method read through a parameter, an optional scalar and a list
// parameter, and methods reading a presence and a list of self.
const shopSrc = `/// Shop.
package shop

/// A shape.
variant Shape {
  /// A dot.
  dot
  /// A box.
  box {
    /// Its side.
    side: Int
  }
}

/// Stats.
record Stats {
  /// Attack.
  atk: Int
  /// Defence, which no body reads.
  def: Int
}

/// An item.
record Item {
  /// Its stats.
  stats: Stats
  /// A bonus, maybe.
  bonus: Stats?
  /// Its counts.
  counts: [Int]

  /// Twice the attack, stored.
  export fn heavy(self) -> Int { return stats.atk * 2 }

  /// n, or n plus one with a bonus.
  export fn bare(self, n: Int) -> Int {
    if bonus == none {
      return n
    }
    return n + 1
  }

  /// The first count, the count of counts, and n.
  export fn sum(self, n: Int) -> Int { return counts[0] + counts.len() + n }
}

/// The attack plus n.
export fn atkOf(s: Stats, n: Int) -> Int { return s.atk + n }

/// The item's stored weight plus n.
export fn heavyOf(i: Item, n: Int) -> Int { return i.heavy() + n }

/// The box's side plus n, else n.
export fn side(v: Shape, n: Int) -> Int {
  if v is box {
    return v.side + n
  }
  return n
}

/// The attack plus n, or n with none.
export fn opt(q: Stats?, n: Int) -> Int {
  if q != none {
    return q.atk + n
  }
  return n
}

/// x, or 0 with none.
export fn orZero(x: Int(0..=10)?) -> Int { return x ?? 0 }

/// The first element plus the count.
export fn firstPlus(xs: [Int(0..=5)](..=2)) -> Int { return xs[0] + xs.len() }

test "t" {
  let a: Stats = { atk: 1, def: 2 }
  let b: Stats = { atk: 1, def: 9 }
  let c: Stats = { atk: 4, def: 2 }
  expect atkOf(a, 1) == 2
  expect atkOf(b, 1) == 2
  expect atkOf(c, 2) == 6
  let i: Item = { stats: a, bonus: none, counts: [1, 2] }
  let j: Item = { stats: c, bonus: a, counts: [3] }
  expect i.bare(1) == 1
  expect j.bare(1) == 2
  expect i.sum(1) == 4
  expect heavyOf(j, 1) == 9
  let bx: Shape = box { side: 3 }
  expect side(bx, 1) == 4
  expect side(dot, 1) == 1
  expect opt(none, 3) == 3
  expect opt(a, 3) == 4
  expect orZero(4) == 4
  expect firstPlus([3]) == 4
}

emit ts { out: "@features/shop/shop.ts" }
`

// shop fills the shop world from its test calls run by eval.
func shop(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, "shop/shop.canon", shopSrc)
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, &recorded{w: w}, w.bags); err != nil {
		t.Fatal(err)
	}
	if got := w.findings(t); strings.Contains(got, "error[") {
		t.Fatalf("the shop has findings, every fn translates and has a test call:\n%s", got)
	}
	return w
}

// inputs is each vector's projected structured inputs, then its arguments, `-` for a structured one (nil).
func inputs(vs []*ir.Vector) string {
	rows := make([]string, len(vs))
	for i, v := range vs {
		parts := make([]string, 0, len(v.Recv)+len(v.Args))
		for _, r := range v.Recv {
			parts = append(parts, textOf(r))
		}
		row := strings.Join(parts, " ") + " |"
		for _, a := range v.Args {
			row += " " + textOf(a)
		}
		rows[i] = row
	}
	return strings.Join(rows, "\n")
}

// CONFORMANCE.md §6.1, §6.3, §6.4 (DECISIONS 528 (D-STRUCTVEC)): tuples are projections (b's is a's), first seen first; Args nil at a structured parameter.
func TestStructuredTuples(t *testing.T) {
	w := shop(t)
	fn, _ := w.fn(t, "shop", "", "atkOf")
	want := strings.Join([]string{
		"1 | - 1", "4 | - 2",
		"1 | - -9223372036854775808", "1 | - -1", "1 | - 0", "1 | - 2", "1 | - 9223372036854775807",
		"4 | - -9223372036854775808", "4 | - -1", "4 | - 0", "4 | - 1", "4 | - 3", "4 | - 4", "4 | - 5", "4 | - 9223372036854775807",
	}, "\n")
	if got := inputs(fn.Vectors); got != want {
		t.Errorf("atkOf's vectors\n%s\nwant\n%s", got, want)
	}
	for _, v := range fn.Vectors {
		if v.Args[0] != nil {
			t.Errorf("atkOf's vector %s holds its structured argument", inputs([]*ir.Vector{v}))
		}
	}
	if got := text(nth(fn.Vectors, 0)); got != "\n  1 | - 1 -> 2 [] / 2 []" {
		t.Errorf("atkOf's first vector%s, want the evaluator's 2 on a's tuple", got)
	}
}

// CONFORMANCE.md §2.3, §6.1 (DECISIONS 525 (D-OPTPARAM), 526 (D-LISTPARAM)): self's presence read and list read give tuples.
func TestSelfPresenceAndListReads(t *testing.T) {
	w := shop(t)
	bare, _ := w.fn(t, "shop", "Item", "bare")
	if got, want := inputs(bare.Vectors), strings.Join([]string{
		"false | 1", "true | 1",
		"false | -9223372036854775808", "false | -1", "false | 0", "false | 9223372036854775807",
		"true | -9223372036854775808", "true | -1", "true | 0", "true | 9223372036854775807",
	}, "\n"); got != want {
		t.Errorf("bare's vectors\n%s\nwant\n%s", got, want)
	}
	sum, _ := w.fn(t, "shop", "Item", "sum")
	if got, want := inputs(sum.Vectors), strings.Join([]string{
		"[1, 2] | 1",
		"[1, 2] | -9223372036854775808", "[1, 2] | -1", "[1, 2] | 0", "[1, 2] | 2", "[1, 2] | 3", "[1, 2] | 9223372036854775807",
	}, "\n"); got != want {
		t.Errorf("sum's vectors\n%s\nwant\n%s", got, want)
	}
	if got := text(nth(sum.Vectors, 0)); got != "\n  [1, 2] | 1 -> 4 [] / 4 []" {
		t.Errorf("sum's test vector%s, want 1 + 2 + 1", got)
	}
}

// CONFORMANCE.md §2.3, §6.1 (DECISIONS 524 (D-STRUCTPARAM), 528 (D-STRUCTVEC)): case kind and fields, presence, a parameter's precomputed method.
func TestStructuredReads(t *testing.T) {
	w := shop(t)
	for _, c := range []struct {
		name, want string
	}{
		{"side", "box{side: 3} 3 | - 1"},
		{"opt", "false none | - 3"},
		{"heavyOf", "8 | - 1"},
	} {
		fn, _ := w.fn(t, "shop", "", c.name)
		if got := inputs(nth(fn.Vectors, 0)); got != c.want {
			t.Errorf("%s's first vector %q, want %q", c.name, got, c.want)
		}
	}
	side, _ := w.fn(t, "shop", "", "side")
	if got := inputs(nth(side.Vectors, 1)); got != "dot none | - 1" {
		t.Errorf("side's second test vector %q, want the dot's kind and no side", got)
	}
	opt, _ := w.fn(t, "shop", "", "opt")
	if got := text(nth(opt.Vectors, 1)); got != "\n  true 1 | - 3 -> 4 [] / 4 []" {
		t.Errorf("opt's second test vector%s, want a's presence and attack", got)
	}
}

// CONFORMANCE.md §6.2 (DECISIONS 525 (D-OPTPARAM)): `T?` takes none, first, then T's candidates, its refinement's bounds included.
func TestOptionalParamCandidates(t *testing.T) {
	w := shop(t)
	fn, _ := w.fn(t, "shop", "", "orZero")
	want := " | 4\n | none\n | -9223372036854775808\n | -1\n | 0\n | 1\n | 9\n | 10\n | 11\n | 9223372036854775807"
	if got := inputs(fn.Vectors); got != want {
		t.Errorf("orZero's vectors\n%s\nwant\n%s", got, want)
	}
	if got := text(nth(fn.Vectors, 1)); got != "\n  | none -> 0 [] / 0 []" {
		t.Errorf("orZero's none vector%s, want 0", got)
	}
}

// CONFORMANCE.md §6.2's [T] row (DECISIONS 526 (D-LISTPARAM)): test lists, [], singletons, [lo, lo], [hi, hi], b−1, b, b+1 zeros; by length.
func TestListParamCandidates(t *testing.T) {
	w := shop(t)
	fn, _ := w.fn(t, "shop", "", "firstPlus")
	want := strings.Join([]string{
		" | [3]", " | []",
		" | [-9223372036854775808]", " | [-1]", " | [0]", " | [1]", " | [4]", " | [5]", " | [6]", " | [9223372036854775807]",
		" | [-9223372036854775808, -9223372036854775808]", " | [0, 0]", " | [9223372036854775807, 9223372036854775807]",
		" | [0, 0, 0]",
	}, "\n")
	if got := inputs(fn.Vectors); got != want {
		t.Errorf("firstPlus's vectors\n%s\nwant\n%s", got, want)
	}
	code := string(diag.E4002.Def().Code)
	if got := text(nth(fn.Vectors, 1)); !strings.HasSuffix(got, "-> - ["+code+"] / - ["+code+"]") {
		t.Errorf("firstPlus on []%s, want %s", got, code)
	}
}

// DOCTRINE §5: two runs give the same structured vectors in the same order.
func TestStructuredDeterministic(t *testing.T) {
	var runs [2]string
	for i := range runs {
		w := shop(t)
		for _, name := range []string{"atkOf", "heavyOf", "side", "opt", "orZero", "firstPlus"} {
			fn, _ := w.fn(t, "shop", "", name)
			runs[i] += name + text(fn.Vectors) + "\n"
		}
	}
	if runs[0] != runs[1] {
		t.Errorf("two runs differ:\n%s\nvs\n%s", runs[0], runs[1])
	}
}

// nth is vs[i] alone, none when vs is shorter.
func nth(vs []*ir.Vector, i int) []*ir.Vector {
	if i >= len(vs) {
		return nil
	}
	return vs[i : i+1]
}

// listed is v as a list value's elements, nil for any other value.
func listed(v value.Value) []value.Value {
	if l, ok := v.(*value.List); ok {
		return l.Elems
	}
	return nil
}
