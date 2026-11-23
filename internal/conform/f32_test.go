package conform_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// f32Src is a package of Float32 translated fns: a product, a quotientand a refined parameter.
const f32Src = `/// Floats.
package fl

/// Twice x, in binary32.
export fn twice(x: Float32) -> Float32 { return x * 2.0 }

/// A third of x, in binary32.
export fn third(x: Float32) -> Float32 { return x / 3.0 }

/// A bias.
export fn biased(b: Float32(0.0..=0.05)) -> Float32 { return b + 0.0 }

emit cpp { out: "@features/fl" }
`

// f32World fills the vectors of f32Src's fns, one test call each with the given argument.
func f32World(t *testing.T, tests map[string][]float64) *world {
	t.Helper()
	w := newWorld(t, "fl/fl.canon", f32Src)
	if out := w.findings(t); strings.Contains(out, "error[") {
		t.Fatalf("source does not check:\n%s", out)
	}
	ref := &reference{w: w}
	for _, name := range []string{"twice", "third", "biased"} {
		_, obj := w.fn(t, "fl", "", name)
		for _, x := range tests[name] {
			x = float64(float32(x))
			ref.calls = append(ref.calls, conform.Call{Fn: obj, Args: []value.Value{&value.Float{V: x, T: types.Float32Type}}})
		}
	}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	return w
}

// vectorOf is the vector of fn name whose argument has the bits of x at binary32 (binary64 when wide).
func vectorOf(t *testing.T, w *world, name string, x float64, wide bool) *ir.Vector {
	t.Helper()
	fn, _ := w.fn(t, "fl", "", name)
	for _, v := range fn.Vectors {
		a := v.Args[0].(*value.Float).V
		if wide && math.Float64bits(a) == math.Float64bits(x) || !wide && math.Float32bits(float32(a)) == math.Float32bits(float32(x)) {
			return v
		}
	}
	t.Fatalf("%s has no vector for %v", name, x)
	return nil
}

// CONFORMANCE.md §5, ADR-0027 §8 R9: a Float32 result is the binary32 value, printed with binary32 digits; -0.0 and a subnormal keep their bits.
func TestFloat32ResultVectors(t *testing.T) {
	w := f32World(t, map[string][]float64{"third": {1}, "twice": {1.401298464324817e-45}})
	cases := []struct {
		fn      string
		arg     float64
		text    string
		bits    uint32
		negZero bool
	}{
		{"third", 1, "0.33333334", 0x3eaaaaab, false},
		{"twice", math.Copysign(0, -1), "0", 0x80000000, true},
		{"twice", 1.401298464324817e-45, "3e-45", 0x00000002, false},
	}
	for _, c := range cases {
		v := vectorOf(t, w, c.fn, c.arg, false)
		got := v.Want.(*value.Float)
		if v.Code != "" || got.T.(types.Basic).Bits != types.Float32Type.Bits {
			t.Fatalf("%s(%v): code %q, type %v", c.fn, c.arg, v.Code, got.T)
		}
		if bits := math.Float32bits(float32(got.V)); bits != c.bits || float64(float32(got.V)) != got.V {
			t.Errorf("%s(%v) = %#x (%v), want binary32 bits %#x", c.fn, c.arg, bits, got.V, c.bits)
		}
		if got.CanonText() != c.text || math.Signbit(got.V) != c.negZero {
			t.Errorf("%s(%v) prints %q (negative %v), want %q (negative %v)", c.fn, c.arg, got.CanonText(), math.Signbit(got.V), c.text, c.negZero)
		}
	}
}

// CONFORMANCE.md §6.2, ADR-0027 §8.1.6: a result at ±FLT_MAX is a value, an overflow is E4104 (a binary32 operation) .
func TestFloat32OverflowVectors(t *testing.T) {
	w := f32World(t, nil)
	e4104 := diag.E4104.Def().Code
	for _, c := range []struct {
		fn   string
		arg  float64
		code diag.Code
	}{
		{"twice", math.MaxFloat32, e4104}, {"twice", -math.MaxFloat32, e4104},
		{"third", math.MaxFloat32, ""}, {"third", -math.MaxFloat32, ""},
	} {
		v := vectorOf(t, w, c.fn, c.arg, false)
		if v.Code != c.code {
			t.Errorf("%s(%v): code %q, want %q", c.fn, c.arg, v.Code, c.code)
		}
		if c.code == "" && math.Abs(v.Want.(*value.Float).V) != float64(float32(math.MaxFloat32)/3) {
			t.Errorf("%s(%v) = %v", c.fn, c.arg, v.Want.(*value.Float).V)
		}
	}
}

// CONFORMANCE.md §6.2, ADR-0027 §8 F13: two test arguments that differ only past binary32 precision are one candidate and one key; a refined parameter's bounds are binary32 neighbours.
func TestFloat32KeysAndRefinement(t *testing.T) {
	a := 0.1
	b := math.Nextafter(0.1, 1) // the same binary32 after rounding
	w := f32World(t, nil)
	fn, obj := w.fn(t, "fl", "", "third")
	ref := &reference{w: w, calls: []conform.Call{
		{Fn: obj, Args: []value.Value{&value.Float{V: a, T: types.Float32Type}}},
		{Fn: obj, Args: []value.Value{&value.Float{V: b, T: types.Float32Type}}},
	}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range fn.Vectors[2:] { // after the two test vectors
		if math.Float32bits(float32(v.Args[0].(*value.Float).V)) == math.Float32bits(float32(0.1)) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d generated vectors at binary32 0.1, want one", n)
	}
	bf, _ := w.fn(t, "fl", "", "biased")
	out, ok := diag.E3204.Def().Code, diag.Code("")
	want := map[uint32]diag.Code{
		math.Float32bits(math.Nextafter32(0.05, 0)): ok, math.Float32bits(0.05): ok, math.Float32bits(math.Nextafter32(0.05, 1)): out,
		math.Float32bits(0): ok, math.Float32bits(math.Float32frombits(1)): ok, math.Float32bits(math.Nextafter32(0, -1)): out,
	}
	seen := map[uint32]bool{}
	for _, v := range bf.Vectors {
		bits := math.Float32bits(float32(v.Args[0].(*value.Float).V))
		if c, in := want[bits]; in {
			seen[bits] = true
			if v.Code != c {
				t.Errorf("biased(%#x): code %q, want %q", bits, v.Code, c)
			}
		}
	}
	if len(seen) != len(want) {
		t.Errorf("biased: vectors at %d of the %d binary32 bound neighbours", len(seen), len(want))
	}
}
