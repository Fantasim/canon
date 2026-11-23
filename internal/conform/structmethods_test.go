package conform_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/ir"
)

// foreignB declares a record with a precomputed method; foreignA reads it through a parameter of that record.
const (
	foreignB = `/// B.
package b

/// An item.
record Item {
  /// Its x.
  x: Int

  /// Twice x, stored.
  export fn twice(self) -> Int { return x * 2 }
}

emit ts { out: "@features/b/b.ts" }
`
	foreignA = `/// A.
package a

import b { Item }

/// The item's stored double plus n.
export fn f(i: Item, n: Int) -> Int { return i.twice() + n }

test "t" {
  let it: Item = { x: 3 }
  expect f(it, 1) == 7
}

emit ts { out: "@features/a/a.ts" }
`
)

// filled is the world of files with only selected built at stage E, filled from its test calls; it fails on any error finding.
func filled(t *testing.T, selected []string, files ...string) *world {
	t.Helper()
	w := selectedWorld(t, selected, files...)
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, &recorded{w: w}, w.bags); err != nil {
		t.Fatal(err)
	}
	if got := w.findings(t); strings.Contains(got, "error[") {
		t.Fatalf("findings, want none:\n%s", got)
	}
	return w
}

// firstInputs is the inputs of fn name's first vector, of the IR package pkg.
func firstInputs(t *testing.T, w *world, pkg, owner, name string) string {
	t.Helper()
	fn, _ := w.fn(t, pkg, owner, name)
	return inputs(nth(fn.Vectors, 0))
}

// CONFORMANCE.md §2.2, §6.1 (DECISIONS 524 (D-STRUCTPARAM)): another package's precomputed method read through a parameter is computed, that package unselected.
func TestForeignMethodThroughParam(t *testing.T) {
	w := filled(t, []string{"a"}, "b/b.canon", foreignB, "a/a.canon", foreignA)
	if got := firstInputs(t, w, "a", "", "f"); got != "6 | - 1" {
		t.Errorf("f's first vector %q, want b.Item.twice's 6 and n", got)
	}
	for _, p := range w.pkgs {
		if p.Name == "b" && len(p.Types) != 0 {
			t.Errorf("package b has IR types: the test does not leave it unbuilt")
		}
	}
}

// ownersSrc reads a case's own precomputed method in a case method, and an applied record's in its own method.
const ownersSrc = `/// Owners.
package ow

/// A size.
enum Kind {
  /// Small.
  small
  /// Large.
  large
}

/// A shape.
variant Shape {
  /// A dot.
  dot
  /// A box.
  box {
    /// Its side.
    side: Int

    /// The area, stored.
    export fn area(self) -> Int { return side * side }

    /// The area plus n.
    export fn grow(self, n: Int) -> Int { return area() + n }
  }
}

/// A box of a kind.
record Crate(k: Kind) {
  /// Its weight.
  w: Int

  /// Twice the weight, stored.
  export fn heavy(self) -> Int { return w * 2 }

  /// The stored weight plus n.
  export fn more(self, n: Int) -> Int { return heavy() + n }
}

/// A yard holding a crate of its kind.
record Yard {
  /// The kind.
  k: Kind = small
  /// The crate.
  c: Crate(k)
}

test "t" {
  let bx: Shape.box = box { side: 3 }
  expect bx.grow(1) == 10
  let y: Yard = { c: { w: 4 } }
  expect y.c.more(1) == 9
}

emit ts { out: "@features/ow/ow.ts" }
`

// CONFORMANCE.md §2.2, §6.1 (DECISIONS 524 (D-STRUCTPARAM)): a case method reads its own case's precomputed method, an applied record's method its record's.
func TestCaseAndAppliedOwners(t *testing.T) {
	w := filled(t, nil, "ow/ow.canon", ownersSrc)
	var grow *ir.ExportFn
	for _, p := range w.pkgs {
		for _, typ := range p.Types {
			if v, ok := typ.(*ir.Variant); ok && v.Name == "Shape" && len(v.Cases) > 1 && len(v.Cases[1].Methods) > 1 {
				grow = v.Cases[1].Methods[1]
			}
		}
	}
	if grow == nil || inputs(nth(grow.Vectors, 0)) != "9 | 1" {
		t.Errorf("Shape.box.grow's first vector, want area's 9 and n")
	}
	if got := firstInputs(t, w, "ow", "Crate", "more"); got != "8 | 1" {
		t.Errorf("Crate.more's first vector %q, want heavy's 8 and n", got)
	}
}
