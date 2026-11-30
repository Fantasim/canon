package eval_test

import (
	"context"
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// widthsSrc calls functions whose float parameters have the other width than their arguments,
// next to a later argument or an earlier parameter that fails (DECISIONS 534, 587).
const widthsSrc = `/// Widths.
package widths

/// a plus b, a at most 1.0.
export fn p(a: Float32(..=1.0), b: Float32) -> Float32 { return a + b }

/// p of x and f.
export fn q(x: Float32, f: Float) -> Float32 { return p(x, f) }

/// a.
export fn two(a: Float32, b: Float) -> Float32 { return a }

/// g divided by zero.
export fn half(g: Float) -> Float { return g / 0.0 }

/// two of f and a division by zero.
export fn direct(f: Float, g: Float) -> Float32 { return two(f, g / 0.0) }

/// two of a branch and a division by zero.
export fn branch(c: Bool, f: Float, g: Float) -> Float32 { return two(if c { f } else { 0.5 }, g / 0.0) }

/// two of w or 0.5, and a division by zero.
export fn coalesce(w: Float?, g: Float) -> Float32 { return two(w ?? 0.5, g / 0.0) }

/// a, widened.
export fn wide(a: Float, b: Float) -> Float { return a }

/// wide of x and a division by zero: a widening never fails.
export fn widening(x: Float32, g: Float) -> Float { return wide(x, g / 0.0) }

/// wide of x and g.
export fn widened(x: Float32, g: Float) -> Float { return wide(x, g) }

/// two of f and a call that fails.
export fn later(f: Float, g: Float) -> Float32 { return two(f, half(g)) }

/// two of an inner two, whose own arguments come first, and 0.0.
export fn inner(f: Float, g: Float) -> Float32 { return two(two(f, g / 0.0), 0.0) }

/// b, past a map whose sized keys entry checks.
export fn mp(m: {Int8: Float32}, b: Float32) -> Float32 { return b }

/// mp of a map keyed by i and f: f rounds before the key's range is checked.
export fn viaMp(i: Int, f: Float) -> Float32 { return mp({(i): 0.5}, f) }

/// b.
export fn opt(a: Float32?, b: Float) -> Float { return b }

/// opt of f and a division by zero: an optional argument rounds first.
export fn viaOpt(f: Float, g: Float) -> Float { return opt(f, g / 0.0) }

/// b.
export fn lst(xs: [Float32], b: Float) -> Float { return b }

/// lst of a literal holding f and a division by zero.
export fn viaLst(f: Float, g: Float) -> Float { return lst([f], g / 0.0) }

/// lst of a Float list holding f and a division by zero.
export fn viaFloats(f: Float, g: Float) -> Float {
  let ys: [Float] = [f]
  return lst(ys, g / 0.0)
}

/// b, past elements at most 1.0.
export fn rl(xs: [Float32(..=1.0)], b: Float32) -> Float32 { return b }

/// rl of a list holding e, and f: e's refinement waits for rl's entry.
export fn viaRl(e: Float, f: Float) -> Float32 { return rl([e], f) }

/// Readings.
record R {
  /// A reading.
  k: Float32

  /// a.
  export fn m(self, a: Float32, b: Float) -> Float32 { return a }

  /// m of f and a division by zero, a method callee.
  export fn viaMethod(self, f: Float, g: Float) -> Float32 { return m(f, g / 0.0) }
}

/// The reading of the vectors.
let r: R = { k: 1.0 }
`

// f32Max is the largest binary32 value; f32Huge and f64Huge overflow binary32.
const (
	f32Max  = math.MaxFloat32
	f32Huge = 1e39
	f64Huge = 1e300
)

var (
	codeRound  = diag.E3202.Def().Code
	codeFinite = diag.E4104.Def().Code
	codeSized  = diag.E3201.Def().Code
)

// argCase is one vector of a widths fn: its arguments, then its result or first error, alike in both modes.
type argCase struct {
	name string
	fn   string
	args []value.Value
	want float64
	code diag.Code
}

// wf is a Float argument, wf32 a Float32 one, flag a Bool, absent a none Float?.
func wf(f float64) value.Value   { return &value.Float{V: f, T: types.FloatType} }
func wf32(f float64) value.Value { return &value.Float{V: f, T: types.Float32Type} }
func flag(b bool) value.Value    { return &value.Bool{V: b} }
func absent() value.Value {
	return &value.None{T: &types.OptionalType{Elem: types.FloatType}}
}

// DECISIONS 534, 587; CONFORMANCE.md §2.3: each argument takes its parameter's width before the next; refinements at entry.
func TestVectorArgumentWidths(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "widths/widths.canon", widthsSrc)
	recv := b.values[eval.Root{Pkg: "widths", Name: "r"}]
	for _, c := range []argCase{
		{"rounding an earlier argument before a later one fails", "direct", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a later argument fails after an earlier one rounds", "direct", []value.Value{wf(0.1), wf(1)}, 0, codeFinite},
		{"a branch argument rounds before the later one", "branch", []value.Value{flag(true), wf(f64Huge), wf(1)}, 0, codeRound},
		{"the other branch, then the later one fails", "branch", []value.Value{flag(false), wf(f64Huge), wf(1)}, 0, codeFinite},
		{"a ?? argument rounds before the later one", "coalesce", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a ?? argument's right side, then the later one fails", "coalesce", []value.Value{absent(), wf(1)}, 0, codeFinite},
		{"rounding a later argument before an earlier parameter's refinement", "q", []value.Value{wf32(f32Max), wf(f64Huge)}, 0, codeRound},
		{"an earlier parameter's refinement after a later argument rounded", "q", []value.Value{wf32(f32Max), wf(0.5)}, 0, codeRange},
		{"a later argument's rounding past binary32", "q", []value.Value{wf32(0.25), wf(f32Huge)}, 0, codeRound},
		{"both arguments fit", "q", []value.Value{wf32(0.25), wf(0.5)}, 0.75, ""},
		{"a widening never fails", "widening", []value.Value{wf32(f32Max), wf(1)}, 0, codeFinite},
		{"an argument rounds before a later call fails", "later", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a later call fails after an argument rounded", "later", []value.Value{wf(0.1), wf(1)}, 0, codeFinite},
		{"an inner call's arguments, in order, inside the outer's first", "inner", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"an inner call's later argument fails", "inner", []value.Value{wf(0.1), wf(1)}, 0, codeFinite},
		{"a later argument rounds before a map key's sized range", "viaMp", []value.Value{integer(200), wf(f64Huge)}, 0, codeRound},
		{"a map key's sized range at entry", "viaMp", []value.Value{integer(200), wf(0.5)}, 0, codeSized},
		{"an optional argument rounds before the later one fails", "viaOpt", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a list literal's element rounds before the later one fails", "viaLst", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a Float list's element rounds before the later one fails", "viaFloats", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"an element's refinement waits for entry, a later argument rounds first", "viaRl", []value.Value{wf(2), wf(f64Huge)}, 0, codeRound},
	} {
		call := eval.Call{Fn: fnObj(t, b, "widths", "", c.fn), Args: c.args}
		t.Run(c.name, func(t *testing.T) {
			expectFloat(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), c.want, c.code)
			expectFloat(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), c.want, c.code)
		})
	}
	for _, c := range []argCase{
		{"a method callee's argument rounds before a later one fails", "viaMethod", []value.Value{wf(f64Huge), wf(1)}, 0, codeRound},
		{"a method callee's later argument fails", "viaMethod", []value.Value{wf(0.1), wf(1)}, 0, codeFinite},
	} {
		call := eval.Call{Fn: fnObj(t, b, "widths", "R", c.fn), Recv: recv, Args: c.args}
		t.Run(c.name, func(t *testing.T) {
			expectFloat(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), c.want, c.code)
			expectFloat(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), c.want, c.code)
		})
	}
	assertEmpty(t, b.bags)
}

// expectFloat fails unless o is the float want, or the code when there is one.
func expectFloat(t *testing.T, o eval.Outcome, want float64, code diag.Code) {
	t.Helper()
	if code != "" || o.Code != "" || o.Exceeded != eval.NoLimit {
		if o.Code != code || o.Exceeded != eval.NoLimit {
			t.Errorf("outcome %+v, want code %q", o, code)
		}
		return
	}
	if f, ok := o.Value.(*value.Float); !ok || f.V != want {
		t.Errorf("outcome %+v, want %v", o, want)
	}
}

// overflowSrc's tests pass Float32 slots a float past binary32: an argument, a list element, a receiver's and a structured argument's field.
const overflowSrc = `/// Widths.
package widths

/// a.
export fn two(a: Float32, b: Float) -> Float32 { return a }

/// two of f and 0.0.
export fn only(f: Float) -> Float32 { return two(f, 0.0) }

/// The first of xs.
export fn firstOf(xs: [Float32]) -> Float32 { return xs[0] }

/// firstOf of a list holding f.
export fn listed(f: Float) -> Float32 { return firstOf([f]) }

/// a, at most 1.0.
export fn ranged(a: Float32(..=1.0)) -> Float32 { return a }

/// ranged of f.
export fn viaRanged(f: Float) -> Float32 { return ranged(f) }

/// Readings.
record R {
  /// A reading.
  k: Float32

  /// k plus a.
  export fn plus(self, a: Float32) -> Float32 { return k + a }
}

/// r's reading.
export fn reading(r: R) -> Float32 { return r.k }

test "t" {
  expect only(1.0e39) == 0.0
  expect only(0.5) == 0.5
  expect listed(1.0e39) == 0.0
  expect viaRanged(2.0) == 2.0
  expect listed(0.1) > 0.0
  let big: Float = 1.0e39
  let bad: R = { k: big }
  expect bad.plus(0.5) == 0.0
  expect reading(bad) == 0.0
}
`

// DECISIONS 587; CONFORMANCE.md §6.1: every call is kept, a float past binary32 included, for conform to count; no slot holds another non-binary32 float.
func TestTestCallsKeepPastWidthCalls(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "widths/widths.canon", overflowSrc)
	var fns []check.Object
	for _, name := range []string{"two", "only", "firstOf", "listed", "ranged", "viaRanged", "reading"} {
		fns = append(fns, fnObj(t, b, "widths", "", name))
	}
	fns = append(fns, fnObj(t, b, "widths", "R", "plus"))
	ev, sub, bags := freshTests(b, eval.Options{})
	calls, err := recordCalls(context.Background(), ev, "widths", fns, sub)
	want := `-.only(1e+39)
-.two(+.Inf, 0)
-.only(0.5)
-.two(0.5, 0)
-.listed(1e+39)
-.firstOf([1e+39])
-.viaRanged(2)
-.ranged(2)
-.listed(0.1)
-.firstOf([0.1])
R{k: +.Inf}.plus(0.5)
-.reading(R{k: +.Inf})
`
	if err != nil || callText(calls) != want {
		t.Errorf("calls, %v:\n%s\nwant:\n%s", err, callText(calls), want)
	}
	for _, c := range calls {
		ft, _ := c.Fn.Type().(*types.FuncType)
		for i, v := range c.Args {
			if f, ok := finiteNonBinary32(v, ft.Params[i]); ok {
				t.Errorf("%s's argument %d holds %v, finite and no binary32 value", c.Fn.Name(), i, f)
			}
		}
		if c.Recv != nil {
			if f, ok := finiteNonBinary32(c.Recv, c.Recv.Type()); ok {
				t.Errorf("%s's receiver holds %v, finite and no binary32 value", c.Fn.Name(), f)
			}
		}
	}
	assertEmpty(t, bags)
}

// finiteNonBinary32 is a float below binary32's overflow at a Float32 slot of t inside v that rounding to binary32 would change.
func finiteNonBinary32(v value.Value, t types.Type) (float64, bool) {
	if o, ok := t.Base().(*types.OptionalType); ok {
		t = o.Elem
	}
	if x, ok := v.(*value.Float); ok {
		narrow := t.Base() == types.Type(types.Float32Type)
		return x.V, narrow && math.Abs(x.V) < binary32Overflow && float64(float32(x.V)) != x.V
	}
	parts, slots := slotsOf(v, t)
	for i, p := range parts {
		if f, ok := finiteNonBinary32(p, slots[i]); ok {
			return f, true
		}
	}
	return 0, false
}

// slotsOf is a list's elements or a record's fields, each with its declared type.
func slotsOf(v value.Value, t types.Type) ([]value.Value, []types.Type) {
	var parts []value.Value
	var slots []types.Type
	switch x := v.(type) {
	case *value.List:
		if lt, ok := t.Base().(*types.ListType); ok {
			for _, el := range x.Elems {
				parts, slots = append(parts, el), append(slots, lt.Elem)
			}
		}
	case *value.Record:
		rt, _ := x.T.Base().(*types.RecordType)
		for i := 0; rt != nil && i < len(rt.Fields) && i < len(x.Fields); i++ {
			if x.Fields[i] != nil {
				parts, slots = append(parts, x.Fields[i]), append(slots, rt.Fields[i].Type)
			}
		}
	}
	return parts, slots
}

// binary32Overflow is the smallest magnitude that rounds to an infinity in binary32.
const binary32Overflow = 3.4028235677973366e38

// DECISIONS 587; EVALUATION.md §4.3, §12.1: an argument's conversion spends no step; these costs were measured before it moved.
func TestArgumentWidthsCost(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "widths/widths.canon", widthsSrc)
	for _, c := range []struct {
		fn             string
		args           []value.Value
		native, tsMode int64
	}{
		{"q", []value.Value{wf32(0.25), wf(0.5)}, 12, 12},
		{"widened", []value.Value{wf32(0.25), wf(0.5)}, 10, 10},
	} {
		call := eval.Call{Fn: fnObj(t, b, "widths", "", c.fn), Args: c.args}
		if n, ts := stepsToComplete(b, call, false), stepsToComplete(b, call, true); n != c.native || ts != c.tsMode {
			t.Errorf("%s costs %d native, %d in TS mode; want %d, %d", c.fn, n, ts, c.native, c.tsMode)
		}
	}
}
