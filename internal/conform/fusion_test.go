package conform_test

import (
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// fusionSrc holds each shape of CONFORMANCE.md §6.3.1 at both widths, the shape under a branch, and a product summed with no parameter.
const fusionSrc = `/// Fusion.
package fu

/// x*y+z.
export fn addAfter(x: Float, y: Float, z: Float) -> Float { return x * y + z }

/// z+x*y.
export fn addBefore(x: Float, y: Float, z: Float) -> Float { return z + x * y }

/// x*y-z.
export fn subAfter(x: Float, y: Float, z: Float) -> Float { return x * y - z }

/// z-x*y.
export fn subBefore(x: Float, y: Float, z: Float) -> Float { return z - x * y }

/// x*y+z in binary32.
export fn addAfter32(x: Float32, y: Float32, z: Float32) -> Float32 { return x * y + z }

/// z+x*y in binary32.
export fn addBefore32(x: Float32, y: Float32, z: Float32) -> Float32 { return z + x * y }

/// x*y-z in binary32.
export fn subAfter32(x: Float32, y: Float32, z: Float32) -> Float32 { return x * y - z }

/// z-x*y in binary32.
export fn subBefore32(x: Float32, y: Float32, z: Float32) -> Float32 { return z - x * y }

/// x*x+z when k is positive.
export fn gated(k: Int, x: Float, z: Float) -> Float {
  if k > 0 {
    return x * x + z
  }
  return 0.0
}

/// x*x+z when on.
export fn tested(k: Int, x: Float, z: Float, on: Bool) -> Float {
  if on {
    return x * x + z + Float(k)
  }
  return 0.0
}

/// x*y+z, its fusion vector a test call.
export fn twin(x: Float, y: Float, z: Float) -> Float { return x * y + z }

/// A product plus a literal.
export fn literal(x: Float, y: Float) -> Float { return x * y + 1.0 }

test "t" {
  expect tested(7, 1.0, 2.0, true) == 10.0
  expect twin(1.0000000009313226, 1.0000000009313226, -1.0000000018626451) == 0.0
}

emit cpp { out: "@features/fu" }
`

// The values of CONFORMANCE.md §6.3.1: x = y = s, z = ∓t, binary64 and binary32.
const (
	fuseS64 = 1 + 0x1p-30
	fuseT64 = 1 + 0x1p-29
	fuseS32 = 1 + 0x1p-13
	fuseT32 = 1 + 0x1p-12
)

// isFusion reports v's arguments at x, y and z (at) the fusion vector's: s, s and tz, ∓t.
func isFusion(v *ir.Vector, at [3]int, s, tz float64) bool {
	return sameScalar(v.Args[at[0]], &value.Float{V: s}) && sameScalar(v.Args[at[1]], &value.Float{V: s}) && sameScalar(v.Args[at[2]], &value.Float{V: tz})
}

// CONFORMANCE.md §6.3.1, §6.4 rule 4 (DECISIONS 544 (D-OPEDGES)): each shape's fusion vector comes last; the evaluator gives 0 on it, and math.FMA, the fused product, does not (binary64 and binary32).
func TestFusionVectorsCatchContraction(t *testing.T) {
	w := filled(t, nil, "fu/fu.canon", fusionSrc)
	cases := []struct {
		fn     string
		s, tz  float64
		narrow bool
		fused  func(x, y, z float64) float64
	}{
		{"addAfter", fuseS64, -fuseT64, false, math.FMA},
		{"addBefore", fuseS64, -fuseT64, false, math.FMA},
		{"subAfter", fuseS64, fuseT64, false, func(x, y, z float64) float64 { return math.FMA(x, y, -z) }},
		{"subBefore", fuseS64, fuseT64, false, func(x, y, z float64) float64 { return math.FMA(-x, y, z) }},
		{"addAfter32", fuseS32, -fuseT32, true, math.FMA},
		{"addBefore32", fuseS32, -fuseT32, true, math.FMA},
		{"subAfter32", fuseS32, fuseT32, true, func(x, y, z float64) float64 { return math.FMA(x, y, -z) }},
		{"subBefore32", fuseS32, fuseT32, true, func(x, y, z float64) float64 { return math.FMA(-x, y, z) }},
	}
	for _, c := range cases {
		fn, _ := w.fn(t, "fu", "", c.fn)
		last := fn.Vectors[len(fn.Vectors)-1]
		if !isFusion(last, [3]int{0, 1, 2}, c.s, c.tz) {
			t.Errorf("§6.3.1: %s's last vector is %s, want its fusion vector (%v, %v, %v)", c.fn, inputs([]*ir.Vector{last}), c.s, c.s, c.tz)
			continue
		}
		want, ok := last.Want.(*value.Float)
		if !ok || math.Float64bits(want.V) != 0 || last.Code != "" {
			t.Errorf("§6.3.1: %s's fusion vector expects %v [%s], want +0.0", c.fn, last.Want, last.Code)
		}
		fused := c.fused(c.s, c.s, c.tz)
		if c.narrow {
			fused = float64(float32(fused))
		}
		if fused == 0 {
			t.Errorf("§6.3.1: %s's fusion vector gives 0 fused too: it detects nothing", c.fn)
		}
	}
}

// CONFORMANCE.md §6.3.1: the other parameters take the first test vector's values, else the candidate closest to 0 (false for a Bool); a product summed with no parameter has none.
func TestFusionVectorOthers(t *testing.T) {
	w := filled(t, nil, "fu/fu.canon", fusionSrc)
	gated, _ := w.fn(t, "fu", "", "gated")
	if last := gated.Vectors[len(gated.Vectors)-1]; !isFusion(last, [3]int{1, 1, 2}, fuseS64, -fuseT64) || intOf(last.Args[0]) != 0 {
		t.Errorf("gated's fusion vector is %s, want k = 0, the candidate closest to 0", inputs([]*ir.Vector{last}))
	}
	tested, _ := w.fn(t, "fu", "", "tested")
	last := tested.Vectors[len(tested.Vectors)-1]
	on, _ := last.Args[3].(*value.Bool)
	if !isFusion(last, [3]int{1, 1, 2}, fuseS64, -fuseT64) || intOf(last.Args[0]) != 7 || on == nil || !on.V {
		t.Errorf("tested's fusion vector is %s, want k = 7 and on = true, the first test vector's", inputs([]*ir.Vector{last}))
	}
	literal, _ := w.fn(t, "fu", "", "literal")
	if slices.ContainsFunc(literal.Vectors, func(v *ir.Vector) bool { return sameScalar(v.Args[0], &value.Float{V: fuseS64}) }) {
		t.Errorf("literal has a fusion vector: x*y+1.0 sums no parameter")
	}
}

// CONFORMANCE.md §6.4 rule 3 applies to fusion vectors: one equal to a test vector is dropped.
func TestFusionVectorDeduplicated(t *testing.T) {
	w := filled(t, nil, "fu/fu.canon", fusionSrc)
	twin, _ := w.fn(t, "fu", "", "twin")
	n := 0
	for _, v := range twin.Vectors {
		if isFusion(v, [3]int{0, 1, 2}, fuseS64, -fuseT64) {
			n++
		}
	}
	if n != 1 || !isFusion(twin.Vectors[0], [3]int{0, 1, 2}, fuseS64, -fuseT64) {
		t.Errorf("twin has %d vectors at (s, s, -t), want one: its test vector, first", n)
	}
}

// CONFORMANCE.md §6.3, §6.3.1 (DECISIONS 542 (D-VECCAP)): a fusion vector is kept past the cap of 4,096, its receiver the first test vector's.
func TestFusionVectorsNotCapped(t *testing.T) {
	fn, _ := wideWorld(t).fn(t, "wm", "M", "fused")
	if got, want := len(fn.Vectors), wideReceivers+capVectors+1; got != want {
		t.Fatalf("§6.3: %d vectors, want %d test vectors, %d generated and the fusion vector", got, wideReceivers, capVectors)
	}
	last := fn.Vectors[len(fn.Vectors)-1]
	if !isFusion(last, [3]int{0, 1, 2}, fuseS64, -fuseT64) || intOf(last.Recv[0]) != 0 {
		t.Errorf("the last vector is %s, want the fusion vector on the first test vector's receiver", inputs([]*ir.Vector{last}))
	}
	if want, ok := last.Want.(*value.Float); !ok || math.Float64bits(want.V) != 0 {
		t.Errorf("the fusion vector expects %v, want +0.0", last.Want)
	}
}
