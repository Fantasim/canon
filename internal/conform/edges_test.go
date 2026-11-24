package conform_test

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// edgesSrc holds one translated fn per row of CONFORMANCE.md §6.2.1, and fns holding none of their operations.
const edgesSrc = `/// Edges.
package ed

/// The bits a and b share.
export fn both(a: Int, b: Int) -> Int { return bitAnd(a, b) }

/// a moved n bits left.
export fn shl(a: Int32, n: Int) -> Int { return shiftLeft(a, n) }

/// i as a Float.
export fn wide(i: Int) -> Float { return Float(i) }

/// i as a Float32.
export fn narrow(i: Int) -> Float32 { return Float32(i) }

/// The binary32 sum.
export fn sum32(x: Float32, y: Float32) -> Float32 { return x + y }

/// x to the n.
export fn power(x: Float, n: Int) -> Float { return pow(x, n) }

/// The square root of x.
export fn root(x: Float) -> Float { return sqrt(x) }

/// One more than a.
export fn plain(a: Int) -> Int { return a + 1 }

/// Twice x.
export fn twice(x: Float) -> Float { return x * 2.0 }

/// The larger of y and 0.
export fn floor32(y: Float32) -> Float32 { return max(y, 0.0) }

emit cpp { out: "@features/ed" }
`

// The values of CONFORMANCE.md §6.2.1's rows, as the tests below expect them.
var (
	bitEdgeValues = []int64{-1 << 32, -1<<31 - 1, -1 << 31, 1<<31 - 1, 1 << 31, 1<<32 - 1, 1 << 32, 31, 32, 63, 64}
	toFloatValues = []int64{1<<24 + 1, -(1<<24 + 1), 1<<53 + 1, -(1<<53 + 1), 1<<53 + 1<<29 + 1, -(1<<53 + 1<<29 + 1)}
	float32Values = []float64{1.401298464324817e-45, -1.401298464324817e-45, 1.1754943508222875e-38, -1.1754943508222875e-38,
		16777216, -16777216, 16777218, -16777218, 0.3333333432674408, -0.3333333432674408}
	powValues  = []int64{2, 3}
	sqrtValues = []float64{2.0}
	tenths     = []float64{0.1, -0.1}
)

// ints is ns as Int values.
func ints(ns ...int64) []value.Value {
	out := make([]value.Value, len(ns))
	for i, n := range ns {
		out[i] = integer(n)
	}
	return out
}

// floatValues is fs as values of the float type t.
func floatValues(t types.Basic, fs ...float64) []value.Value {
	out := make([]value.Value, len(fs))
	for i, f := range fs {
		out[i] = &value.Float{V: f, T: t}
	}
	return out
}

// sameScalar reports a and b the same integer, or the same float bits.
func sameScalar(a, b value.Value) bool {
	switch x := a.(type) {
	case *value.Int:
		y, ok := b.(*value.Int)
		return ok && x.V == y.V
	case *value.Float:
		y, ok := b.(*value.Float)
		return ok && math.Float64bits(x.V) == math.Float64bits(y.V)
	}
	return false
}

// argsAt is argument i of every vector, in order.
func argsAt(vs []*ir.Vector, i int) []value.Value {
	out := make([]value.Value, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.Args[i])
	}
	return out
}

// edgesWorld is edgesSrc with its vectors filled; its fns have no test call.
func edgesWorld(t *testing.T) *world {
	t.Helper()
	return filled(t, nil, "ed/ed.canon", edgesSrc)
}

// CONFORMANCE.md §6.2.1 (DECISIONS 544 (D-OPEDGES)), one case per row: a body holding the operation gives each parameter of the row's kind its values; §6.2's step 1 drops those outside the type range (Int32).
func TestOperationEdges(t *testing.T) {
	w := edgesWorld(t)
	cases := []struct {
		rule, fn string
		param    int
		want     []value.Value
		dropped  []value.Value
	}{
		{"§6.2.1 bit builtin, first operand", "both", 0, ints(bitEdgeValues...), nil},
		{"§6.2.1 bit builtin, second operand", "both", 1, ints(bitEdgeValues...), nil},
		{"§6.2.1 bit builtin on an Int32, past its range dropped", "shl", 0, ints(-1<<31, 1<<31-1, 31, 32, 63, 64), ints(-1<<32, -1<<31-1, 1<<31, 1<<32-1, 1<<32)},
		{"§6.2.1 bit builtin, shift count", "shl", 1, ints(bitEdgeValues...), nil},
		{"§6.2.1 Float(i) on an integer", "wide", 0, ints(toFloatValues...), nil},
		{"§6.2.1 Float32(i) on an integer", "narrow", 0, ints(toFloatValues...), nil},
		{"§6.2.1 Float32 arithmetic, x", "sum32", 0, floatValues(types.Float32Type, float32Values...), nil},
		{"§6.2.1 Float32 arithmetic, y", "sum32", 1, floatValues(types.Float32Type, float32Values...), nil},
		{"§6.2.1 pow with an Int exponent", "power", 1, ints(powValues...), nil},
		{"§6.2.1 sqrt", "root", 0, floatValues(types.FloatType, sqrtValues...), nil},
		{"§6.2.1 no row: a sum of Ints", "plain", 0, nil, ints(slices.Concat(bitEdgeValues[:7], toFloatValues, powValues)...)},
		{"§6.2.1 no row: a Float product", "twice", 0, nil, floatValues(types.FloatType, slices.Concat(sqrtValues, float32Values)...)},
		{"§6.2.1 no row: max is no Float32 arithmetic", "floor32", 0, nil, floatValues(types.Float32Type, float32Values...)},
	}
	for _, c := range cases {
		fn, _ := w.fn(t, "ed", "", c.fn)
		got := argsAt(fn.Vectors, c.param)
		for _, v := range c.want {
			if !slices.ContainsFunc(got, func(g value.Value) bool { return sameScalar(g, v) }) {
				t.Errorf("%s: %s's parameter %d has no vector at %s", c.rule, c.fn, c.param, textOf(v))
			}
		}
		for _, v := range c.dropped {
			if slices.ContainsFunc(got, func(g value.Value) bool { return sameScalar(g, v) }) {
				t.Errorf("%s: %s's parameter %d has a vector at %s", c.rule, c.fn, c.param, textOf(v))
			}
		}
	}
}

// CONFORMANCE.md §6.2: every Float and Float32 parameter takes ±0.1, rounded to binary32 for a Float32 one.
func TestFloatSeedsTenth(t *testing.T) {
	w := edgesWorld(t)
	cases := []struct {
		fn   string
		want []value.Value
	}{
		{"twice", floatValues(types.FloatType, tenths...)},
		{"floor32", floatValues(types.Float32Type, float64(float32(tenths[0])), float64(float32(tenths[1])))},
	}
	for _, c := range cases {
		fn, _ := w.fn(t, "ed", "", c.fn)
		got := argsAt(fn.Vectors, 0)
		for _, v := range c.want {
			if !slices.ContainsFunc(got, func(g value.Value) bool { return sameScalar(g, v) }) {
				t.Errorf("CONFORMANCE.md §6.2: %s has no vector at %s", c.fn, textOf(v))
			}
		}
	}
}

// CONFORMANCE.md §6.2 step 2, §6.4: a one-parameter fn's generated vectors are its candidates, edges among them, ascending and each once, a test value equal to an edge included.
func TestEdgesSortedOnce(t *testing.T) {
	const src = `/// Shifts.
package sh

/// One moved n bits left.
export fn bit(n: Int) -> Int { return shiftLeft(1, n) }

test "t" {
  expect bit(31) == 2147483648
}

emit cpp { out: "@features/sh" }
`
	w := filled(t, nil, "sh/sh.canon", src)
	fn, _ := w.fn(t, "sh", "", "bit")
	generated := argsAt(fn.Vectors[1:], 0)
	for i := 1; i < len(generated); i++ {
		if intOf(generated[i-1]) >= intOf(generated[i]) {
			t.Fatalf("§6.2 step 2: generated vector %d (%d) does not follow %d in ascending order", i, intOf(generated[i]), intOf(generated[i-1]))
		}
	}
	if n, want := len(fn.Vectors), len(bitEdgeValues)+len(intEdgeBase); n != want {
		t.Errorf("§6.4: %d vectors, want %d: the test vector at 31, then the other candidates once each", n, want)
	}
}

// intEdgeBase are the candidates of an unrefined Int parameter that reads nothing: 0, 1, −1, lo, hi (CONFORMANCE.md §6.2).
var intEdgeBase = []int64{0, 1, -1, math.MinInt64, math.MaxInt64}

// wideSrc is a method of three Int parameters holding a bit builtin and one of three Float parameters holding x*y+z, called on many receivers.
const wideSrc = `/// Masks.
package wm

/// A mask.
record M {
  /// Its bits.
  k: Int

  /// The bits of a, b, c and k.
  export fn mask(self, a: Int, b: Int, c: Int) -> Int { return bitAnd(a, b, c, k) }

  /// x*y+z, then k.
  export fn fused(self, x: Float, y: Float, z: Float) -> Float { return x * y + z + Float(k) }
}

/// A receiver.
let m0: M = { k: 0 }

emit cpp { out: "@features/wm" }
`

// CONFORMANCE.md §6.2.1, §6.3 (DECISIONS 542 (D-VECCAP)): on a wide fn the edges do not lift the cap: 4,096 generated vectors after the test vectors, and the first tuple's cover every edge of every parameter.
func TestEdgesWithinCaps(t *testing.T) {
	fn, _ := wideWorld(t).fn(t, "wm", "M", "mask")
	if got, want := len(fn.Vectors), wideReceivers+capVectors; got != want {
		t.Fatalf("§6.3: %d vectors, want %d test vectors and %d generated", got, wideReceivers, capVectors)
	}
	var first []*ir.Vector
	for _, v := range fn.Vectors[wideReceivers:] {
		if intOf(v.Recv[0]) == 0 {
			first = append(first, v)
		}
	}
	for p := range 3 {
		got := argsAt(first, p)
		for _, n := range bitEdgeValues {
			if !slices.ContainsFunc(got, func(g value.Value) bool { return intOf(g) == n }) {
				t.Errorf("§6.2.1: the first tuple's vectors have no parameter %d at %d", p, n)
			}
		}
	}
}

// wideReceivers is more receivers than 4,096 generated vectors cover.
const wideReceivers = 64

// wideWorld is wideSrc with mask called on (1, 2, 3) and fused on (1.0, 2.0, 3.0) by receivers k = 0 … wideReceivers−1, in that order.
func wideWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, "wm/wm.canon", wideSrc)
	_, mask := w.fn(t, "wm", "M", "mask")
	_, fused := w.fn(t, "wm", "M", "fused")
	ref := &reference{w: w}
	m0 := w.value(t, "wm", "m0").(*value.Record)
	for k := range int64(wideReceivers) {
		recv := *m0
		recv.Fields = []value.Value{integer(k)}
		ref.calls = append(ref.calls, conform.Call{Fn: mask, Recv: &recv, Args: ints(1, 2, 3)},
			conform.Call{Fn: fused, Recv: &recv, Args: floatValues(types.FloatType, 1, 2, 3)})
	}
	fillOK(t, w, ref)
	return w
}

// fillOK fills w through ev and fails on an error or an error finding.
func fillOK(t *testing.T, w *world, ev conform.Evaluator) {
	t.Helper()
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ev, w.bags); err != nil {
		t.Fatal(err)
	}
	if out := w.findings(t); strings.Contains(out, "error[") {
		t.Fatalf("findings:\n%s", out)
	}
}

// CONFORMANCE.md §6 (DECISIONS 530 (D-INTLOOKUP), 544): a lookup's vectors read its table; its body, which the IR does not hold, adds no edge (a pin: a lookup has no IR body, LK-CONFORM).
func TestLookupAddsNoEdges(t *testing.T) {
	const src = `/// Lookups.
package lk

/// The low bits of n.
export fn low(n: Int(0..=20)) -> Int { return bitAnd(n, 3) }

emit cpp { out: "@features/lk" }
`
	w := filled(t, nil, "lk/lk.canon", src)
	fn, _ := w.fn(t, "lk", "", "low")
	if fn.Kind != ir.FnLookup || len(fn.Vectors) == 0 {
		t.Fatalf("low is kind %d with %d vectors, want a lookup with vectors", fn.Kind, len(fn.Vectors))
	}
	got := argsAt(fn.Vectors, 0)
	for _, n := range bitEdgeValues {
		if slices.ContainsFunc(got, func(g value.Value) bool { return intOf(g) == n }) {
			t.Errorf("a lookup has a vector at the bit edge %s", strconv.FormatInt(n, 10))
		}
	}
}

// CONFORMANCE.md §6.2.1, int-to-float row: at 2⁵³+2²⁹+1, Float32(i) expects the value rounded once to binary32, 2⁵³+2³⁰, not 2⁵³ as rounding through binary64 first gives.
func TestFloat32OfIntRoundsOnce(t *testing.T) {
	fn, _ := edgesWorld(t).fn(t, "ed", "", "narrow")
	for _, v := range fn.Vectors {
		if intOf(v.Args[0]) != toFloatValues[4] {
			continue
		}
		if want, ok := v.Want.(*value.Float); !ok || want.V != 1<<53+1<<30 {
			t.Errorf("narrow(2⁵³+2²⁹+1) expects %v, want 2⁵³+2³⁰", v.Want)
		}
		return
	}
	t.Errorf("narrow has no vector at 2⁵³+2²⁹+1")
}
