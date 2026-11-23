package conform

import (
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// upTo is the count refinement ..=n.
func upTo(n int64) *types.Bound {
	return &types.Bound{HasHi: true, HiIncluded: true, Hi: types.Limit{I: n}}
}

// lengths are the lengths of the lists among vs longer than two, in order.
func lengths(vs []value.Value) []int {
	var out []int
	for _, v := range vs {
		if n := len(v.(*value.List).Elems); n > 2 {
			out = append(out, n)
		}
	}
	return out
}

// CONFORMANCE.md §6.2's [T] row (DECISIONS 592): the lists of b−1, b, b+1 zeros only when b+1 ≤ 64; a bound alone allocates nothing.
func TestCountListsBounded(t *testing.T) {
	intRef := ir.TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	if got := lengths(listValues(types.IntType, intRef, nil, upTo(63))); !slices.Equal(got, []int{62, 63, 64}) {
		t.Errorf("..=63: lists of %v zeros, want 62, 63, 64", got)
	}
	if got := lengths(listValues(types.IntType, intRef, nil, upTo(64))); len(got) != 0 {
		t.Errorf("..=64: lists of %v zeros, want none", got)
	}
	for _, n := range []int64{1_000_000_000, math.MaxInt64} {
		start := time.Now()
		got := listValues(types.IntType, intRef, nil, upTo(n))
		if l := lengths(got); len(l) != 0 || time.Since(start) > time.Second {
			t.Errorf("..=%d: lists of %v zeros in %v, want none, at once", n, l, time.Since(start))
		}
	}
	lo := &types.Bound{HasLo: true, Lo: types.Limit{I: math.MinInt64}}
	if got := lengths(listValues(types.IntType, intRef, nil, lo)); len(got) != 0 {
		t.Errorf("%d..: lists of %v zeros, want none", int64(math.MinInt64), got)
	}
}

// pairOf is the two-element list of vs whose first element is not an edge of the type range, nil when none.
func pairOf(vs []value.Value, edge float64) *value.List {
	for _, v := range vs {
		l := v.(*value.List)
		if len(l.Elems) == 2 && math.Abs(l.Elems[0].(*value.Float).V) != edge {
			return l
		}
	}
	return nil
}

// CONFORMANCE.md §6.2's [T] row and step 1 (DECISIONS 526 (D-LISTPARAM)): zeros clamped into the element's refinement at its width; a Float32 test list rounded to binary32 bits.
func TestListZerosAndWidth(t *testing.T) {
	intRef := ir.TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	oneToFive := &types.Bound{HasLo: true, HasHi: true, HiIncluded: true, Lo: types.Limit{I: 1}, Hi: types.Limit{I: 5}}
	got := listParam(types.IntType, intRef, oneToFive, upTo(1))
	if !slices.Contains(got, "[1, 1]") || slices.Contains(got, "[0, 0]") {
		t.Errorf("[Int(1..=5)](..=1): %q, want [1, 1], no [0, 0]", got)
	}
	f32Ref := ir.TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	for _, c := range []struct {
		lo   float64
		want float64
	}{
		{0.1, float64(float32(0.1))},
		{0.7, float64(math.Nextafter32(float32(0.7), float32(math.Inf(1))))},
	} {
		rng := &types.Bound{HasLo: true, Lo: types.Limit{F: c.lo}}
		pair := pairOf(listValues(types.Float32Type, f32Ref, rng, upTo(1)), math.MaxFloat32)
		if pair == nil || math.Float64bits(pair.Elems[0].(*value.Float).V) != math.Float64bits(c.want) {
			t.Errorf("[Float32(%v..)](..=1): zeros %s, want the least binary32 at or above the bound, %v", c.lo, listText(pair), c.want)
		}
	}
	tenth := listOf(types.Float32Type, floats(types.Float32Type, 0.1)...)
	rounded := false
	for _, v := range listValues(types.Float32Type, f32Ref, nil, nil, tenth) {
		for _, e := range v.(*value.List).Elems {
			bits := math.Float64bits(e.(*value.Float).V)
			rounded = rounded || bits == math.Float64bits(float64(float32(0.1)))
			if bits == math.Float64bits(0.1) {
				t.Errorf("a Float32 candidate holds binary64 0.1")
			}
		}
	}
	if !rounded {
		t.Errorf("the test list [0.1] is not among the candidates at binary32")
	}
}

// CONFORMANCE.md §2.3, §6.1 (DECISIONS 524 (D-STRUCTPARAM)): a case step through an optional variant field, and a read of an absent optional parameter, read none of the read's own type.
func TestCaseStepThroughOptional(t *testing.T) {
	v := &types.VariantType{Name: "Shape"}
	box := &types.CaseType{Variant: v, Name: "box", Index: 1, Fields: []*types.Field{{Name: "side", Type: types.IntType}}}
	dot := &types.CaseType{Variant: v, Name: "dot"}
	v.Cases = []*types.CaseType{dot, box}
	holder := &types.RecordType{Name: "Holder", Fields: []*types.Field{{Name: "shape", Type: &types.OptionalType{Elem: v}}}}
	at := func(shape value.Value) value.Value {
		rec := &value.Record{T: holder, Fields: []value.Value{shape}}
		got, _, err := project(roots{args: []value.Value{rec}, types: []types.Type{holder}}, []*ir.Read{{Path: []string{"shape", "box", "side"}, Param: 1}}, noSelfFn)
		if err != nil {
			t.Fatalf("shape %v: %v", shape, err)
		}
		return got[0]
	}
	if got := at(&value.Record{T: box, Fields: []value.Value{&value.Int{V: 2, T: types.IntType}}}); got.CanonText() != "2" {
		t.Errorf("a box's side reads %s, want 2", got.CanonText())
	}
	optStats := &types.OptionalType{Elem: &types.RecordType{Name: "Stats", Fields: []*types.Field{{Name: "atk", Type: types.IntType}}}}
	absentParam, _, err := project(roots{args: []value.Value{&value.None{T: optStats}}, types: []types.Type{optStats}}, []*ir.Read{{Path: []string{"atk"}, Param: 1}}, noSelfFn)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		got  value.Value
	}{{"dot", at(&value.Record{T: dot})}, {"none", at(&value.None{T: &types.OptionalType{Elem: v}})}, {"absent parameter", absentParam[0]}} {
		n, isNone := c.got.(*value.None)
		if !isNone || n.T == nil {
			t.Errorf("%s reads %v, want none", c.name, c.got)
			continue
		}
		if o, isOpt := n.T.Base().(*types.OptionalType); !isOpt || o.Elem != types.Type(types.IntType) {
			t.Errorf("%s reads none of type %v, want Int?", c.name, n.T)
		}
	}
}

// listText is l's elements' binary64 values, "none" for nil.
func listText(l *value.List) string {
	if l == nil {
		return "none"
	}
	out := ""
	for _, e := range l.Elems {
		out += strconv.FormatFloat(e.(*value.Float).V, 'g', -1, 64) + " "
	}
	return out
}
