package conform_test

import (
	"context"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// overflowSrc's tests give Float32 slots a float past binary32: two's argument through only, m's
// through via, plus's receiver field, n's receiver's nested and optional fields; ranged a binary32
// value outside its refinement; no test calls unused.
const overflowSrc = `/// Widths.
package widths

/// a.
export fn two(a: Float32, b: Float) -> Float32 { return a }

/// two of f and 0.0.
export fn only(f: Float) -> Float32 { return two(f, 0.0) }

/// a, at most 1.0.
export fn ranged(a: Float32(..=1.0)) -> Float32 { return a }

/// ranged of f.
export fn viaRanged(f: Float) -> Float32 { return ranged(f) }

/// Readings.
record R {
  /// A reading.
  k: Float32

  /// a.
  export fn m(self, a: Float32) -> Float32 { return a }

  /// m of f.
  export fn via(self, f: Float) -> Float32 { return m(f) }

  /// k plus a.
  export fn plus(self, a: Float32) -> Float32 { return k + a }

  /// a, called by no test.
  export fn unused(self, a: Float32) -> Float32 { return a }
}

/// A nested reading.
record In {
  /// A value.
  v: Float32
}

/// Readings, nested and optional.
record S {
  /// A reading inside.
  inner: In

  /// An optional reading.
  o: Float32?

  /// a plus inner's value and o.
  export fn n(self, a: Float32) -> Float32 { return a + inner.v + (o ?? 0.0) }
}

test "t" {
  expect only(1.0e39) == 0.0
  expect viaRanged(2.0) == 2.0
  let r: R = { k: 1.0 }
  expect r.via(1.0e39) == 0.0
  let big: Float = 1.0e39
  let bad: R = { k: big }
  expect bad.plus(0.5) == 0.0
  let badNested: S = { inner: { v: big }, o: 0.5 }
  expect badNested.n(1.0) == 0.0
  let badOptional: S = { inner: { v: 0.5 }, o: big }
  expect badOptional.n(1.0) == 0.0
  let good: S = { inner: { v: 0.5 }, o: 0.25 }
  expect good.n(2.0) == 2.75
}

emit ts { out: "@features/widths/widths.ts" }
`

// recorded is conform.Evaluator over eval: tests on a fresh evaluator, vectors on the world's (CONFORMANCE.md §6.1, §6.5).
type recorded struct {
	w     *world
	calls []conform.Call
}

// counts is the number of test calls RecordTests returned of each fn named.
func (r *recorded) counts(names ...string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		n := 0
		for _, c := range r.calls {
			if c.Fn.Name() == name {
				n++
			}
		}
		parts[i] = name + " " + strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func (r *recorded) RecordTests(ctx context.Context, pkg string, fns []check.Object) conform.Tests {
	out := runTests(ctx, r.w, pkg, fns, eval.Options{})
	r.calls = append(r.calls, out.Calls...)
	return out
}

// runTests runs pkg's tests on a fresh evaluator with opt, its findings into bags nothing reads, as build does (CONFORMANCE.md §6.1).
func runTests(ctx context.Context, w *world, pkg string, fns []check.Object, opt eval.Options) conform.Tests {
	bags := check.Bags{}
	for _, p := range w.prog.Packages {
		bags[p.Path] = diag.NewBag(w.fs, p.Path)
	}
	rec, err := eval.New(w.prog, served{}, bags, opt).RecordTests(ctx, pkg, fns, unbuilt{})
	if err != nil {
		return conform.Tests{}
	}
	out := make([]conform.Call, len(rec.Calls))
	for i, c := range rec.Calls {
		out[i] = conform.Call{Fn: c.Fn, Recv: c.Recv, Args: c.Args}
	}
	return conform.Tests{Calls: out, Stopped: rec.Stopped}
}

func (r *recorded) Evaluate(ctx context.Context, c conform.Call, m conform.Mode) conform.Outcome {
	o := r.w.ev.Vector(ctx, eval.Call{Fn: c.Fn, Recv: c.Recv, Args: c.Args}, eval.VectorMode{Steps: m.Steps, TS: m.TS})
	if o.Exceeded != eval.NoLimit {
		return conform.Outcome{Exceeded: conform.StepLimit}
	}
	return conform.Outcome{Value: o.Value, Code: o.Code}
}

// unbuilt builds no subject: the tests here have none.
type unbuilt struct{}

func (unbuilt) Build(context.Context, value.Value, *diag.Bag) {}

// DECISIONS 587; CONFORMANCE.md §6.1, §6.4: a Float32 argument or projected leaf that is no binary32 value gives no vector, yet counts.
func TestPastWidthCallsCount(t *testing.T) {
	w := newWorld(t, "widths/widths.canon", overflowSrc)
	ev := &recorded{w: w}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ev, w.bags); err != nil {
		t.Fatal(err)
	}
	if got, want := ev.counts("two", "m", "plus", "n"), "two 1, m 1, plus 1, n 3"; got != want {
		t.Errorf("test calls %s, want %s", got, want)
	}
	if got := receiverE9008(w); len(got) != 1 || !strings.Contains(got[0], "R.unused") {
		t.Errorf("receiver findings %q, want one, naming R.unused", got)
	}
	for _, c := range []struct {
		owner, name string
		vectors     bool
	}{{"", "two", true}, {"R", "m", true}, {"R", "plus", false}, {"S", "n", true}} {
		fn, _ := w.fn(t, "widths", c.owner, c.name)
		if c.vectors != (len(fn.Vectors) > 0) {
			t.Errorf("%s has %d vectors, want some: %t", c.name, len(fn.Vectors), c.vectors)
		}
		for _, v := range fn.Vectors {
			if !binary32Inputs(fn, v) {
				t.Errorf("%s's vector %s has a Float32 input that is no binary32 value", c.name, text([]*ir.Vector{v}))
			}
		}
	}
	ranged, _ := w.fn(t, "widths", "", "ranged")
	refused := string(diag.E3204.Def().Code)
	if want := "\n  | 2 -> - [" + refused + "] / - [" + refused + "]"; len(ranged.Vectors) == 0 || text(ranged.Vectors[:1]) != want {
		t.Errorf("ranged's vectors%s, want first %q: decided by the value, a binary32 one", text(ranged.Vectors), want)
	}
	n, _ := w.fn(t, "widths", "S", "n")
	for i, v := range n.Vectors {
		recv := make([]string, len(v.Recv))
		for k, r := range v.Recv {
			recv[k] = textOf(r)
		}
		if strings.Join(recv, " ") != "0.5 0.25" || i == 0 && textOf(v.Args[0]) != "2" {
			t.Errorf("n's vector %d %s: want good's receiver only, its test call first", i, text([]*ir.Vector{v}))
		}
	}
}

// receiverE9008 is the message of each finding of diag.E9008 Fill reported.
func receiverE9008(w *world) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(w.bags)) {
		for _, f := range w.bags[name].Findings() {
			if f.Code == diag.E9008.Def().Code {
				out = append(out, f.Message)
			}
		}
	}
	return out
}

// binary32Inputs reports a vector whose every float at a Float32 read or parameter is a binary32 value.
func binary32Inputs(fn *ir.ExportFn, v *ir.Vector) bool {
	var slots []ir.TypeRef
	for _, r := range fn.Reads {
		slots = append(slots, r.Type)
	}
	for _, p := range fn.Params {
		slots = append(slots, p.Type)
	}
	for i, x := range append(slices.Clone(v.Recv), v.Args...) {
		f, ok := x.(*value.Float)
		narrow := i < len(slots) && types.Basic{K: slots[i].Kind, Bits: slots[i].Bits, Signed: slots[i].Signed} == types.Float32Type
		if ok && narrow && (math.Abs(f.V) > math.MaxFloat32 || float64(float32(f.V)) != f.V) {
			return false
		}
	}
	return true
}
