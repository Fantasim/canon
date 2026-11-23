package conform_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// structWidthSrc's tests give Float32 slots of structured inputs a float past binary32: rk's record argument, Lr.first's
// list of self, firstOf's list element, optOf's optional argument; each fn also has a good call, but rk and Lr.first.
const structWidthSrc = `/// Widths.
package sw

/// A reading.
record Rd {
  /// Its value.
  k: Float32
}

/// Readings.
record Lr {
  /// Its values.
  ks: [Float32]

  /// The first value plus a.
  export fn first(self, a: Float32) -> Float32 { return ks[0] + a }
}

/// r's value plus a.
export fn rk(r: Rd, a: Float32) -> Float32 { return r.k + a }

/// The first of xs.
export fn firstOf(xs: [Float32]) -> Float32 { return xs[0] }

/// x, or 0.0 with none.
export fn optOf(x: Float32?) -> Float32 { return x ?? 0.0 }

test "t" {
  let big: Float = 1.0e39
  let bad: Rd = { k: big }
  expect rk(bad, 1.0) == 0.0
  let badL: Lr = { ks: [big] }
  expect badL.first(1.0) == 0.0
  expect firstOf([big]) == 0.0
  expect firstOf([0.5]) == 0.5
  expect optOf(big) == 0.0
  expect optOf(0.25) == 0.25
}

emit ts { out: "@features/sw/sw.ts" }
`

// DECISIONS 587; CONFORMANCE.md §6.1, §6.4: a structured or list leaf past binary32 gives no tuple, an element or optional no vector; each counts.
func TestStructuredPastWidth(t *testing.T) {
	w := newWorld(t, "sw/sw.canon", structWidthSrc)
	ev := &recorded{w: w}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ev, w.bags); err != nil {
		t.Fatal(err)
	}
	if got, want := ev.counts("rk", "first", "firstOf", "optOf"), "rk 1, first 1, firstOf 2, optOf 2"; got != want {
		t.Errorf("test calls %s, want %s", got, want)
	}
	if got := receiverE9008(w); len(got) != 0 {
		t.Errorf("findings %q: every call counts", got)
	}
	for _, c := range []struct {
		owner, name, first string
	}{{"", "rk", ""}, {"Lr", "first", ""}, {"", "firstOf", " | [0.5]"}, {"", "optOf", " | 0.25"}} {
		fn, _ := w.fn(t, "sw", c.owner, c.name)
		got := inputs(nth(fn.Vectors, 0))
		if got != c.first {
			t.Errorf("%s's first vector %q, want %q", c.name, got, c.first)
		}
		for _, v := range fn.Vectors {
			if !binary32Floats(append(append([]value.Value(nil), v.Recv...), v.Args...)) {
				t.Errorf("%s's vector %q holds a float no binary32 value is", c.name, inputs([]*ir.Vector{v}))
			}
		}
	}
}

// binary32Floats reports every float of vs, list elements included, a binary32 value.
func binary32Floats(vs []value.Value) bool {
	for _, v := range vs {
		if !binary32Floats(listed(v)) {
			return false
		}
		if f, ok := v.(*value.Float); ok && (math.Abs(f.V) > math.MaxFloat32 || float64(float32(f.V)) != f.V) {
			return false
		}
	}
	return true
}

// unpassedSrc has a fn and a method with a structured parameter that no test calls, and a fn with none.
const unpassedSrc = `/// Unpassed.
package up

/// Stats.
record Stats {
  /// Attack.
  atk: Int

  /// The attack plus o's.
  export fn plus(self, o: Stats) -> Int { return atk + o.atk }
}

/// The attack.
export fn atkOf(s: Stats) -> Int { return s.atk }

/// Twice n.
export fn double(n: Int) -> Int { return n * 2 }

emit ts { out: "@features/up/up.ts" }
`

// CONFORMANCE.md §6.1 (DECISIONS 528 (D-STRUCTVEC)): unpassed, a structured parameter is `param`, a method `receiver`; no input needs no test.
func TestStructuredUnpassedE9008(t *testing.T) {
	w := newWorld(t, "up/up.canon", unpassedSrc)
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, &recorded{w: w}, w.bags); err != nil {
		t.Fatal(err)
	}
	double, _ := w.fn(t, "up", "", "double")
	atkOf, atkObj := w.fn(t, "up", "", "atkOf")
	got := strings.Join(receiverE9008(w), "\n")
	want := message(w, diag.E9008.AtReceiver(source.Span{}, "Stats", "plus", "up")) + "\n" +
		message(w, diag.E9008.AtParam(source.Span{}, "atkOf", "s", atkObj.Type().(*types.FuncType).Params[0], "up"))
	if got != want {
		t.Errorf("findings\n%s\nwant\n%s", got, want)
	}
	if len(double.Vectors) == 0 || len(atkOf.Vectors) != 0 {
		t.Errorf("double has %d vectors, atkOf %d: want some, then none", len(double.Vectors), len(atkOf.Vectors))
	}
	if atkOf.Params[0].Type.Kind != types.Record {
		t.Errorf("atkOf's parameter is %v, want the record", atkOf.Params[0].Type.Kind)
	}
}

// message is the text b reports.
func message(w *world, b *diag.Builder) string {
	bag := diag.NewBag(w.fs, "")
	b.Report(bag)
	return bag.Findings()[0].Message
}
