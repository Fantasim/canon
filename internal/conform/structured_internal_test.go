package conform

import (
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// listOf is a list of type elem holding vs.
func listOf(elem types.Type, vs ...value.Value) *value.List {
	return &value.List{T: &types.ListType{Elem: elem}, Elems: vs}
}

// floats are Float values of type t.
func floats(t types.Basic, fs ...float64) []value.Value {
	out := make([]value.Value, len(fs))
	for i, f := range fs {
		out[i] = &value.Float{V: f, T: t}
	}
	return out
}

// CONFORMANCE.md §6.4: a list's key is its length, then its elements' keys (floats by bits); a projection's its values'.
func TestListKeys(t *testing.T) {
	one, two := &value.Int{V: 1, T: types.IntType}, &value.Int{V: 2, T: types.IntType}
	k := func(vs ...value.Value) string {
		key, ok := keysOf(vs)
		if !ok {
			t.Fatalf("%v has no key", vs)
		}
		return key
	}
	if k(listOf(types.IntType, one, two)) != k(listOf(types.IntType, one, two)) {
		t.Error("two equal lists have two keys")
	}
	for _, c := range []struct {
		name string
		a, b []value.Value
	}{
		{"[1] [2] against [1, 2] []", []value.Value{listOf(types.IntType, one), listOf(types.IntType, two)}, []value.Value{listOf(types.IntType, one, two), listOf(types.IntType)}},
		{"[0.0] against [-0.0]", []value.Value{listOf(types.FloatType, floats(types.FloatType, 0)...)}, []value.Value{listOf(types.FloatType, floats(types.FloatType, math.Copysign(0, -1))...)}},
		{"none against []", []value.Value{&value.None{}}, []value.Value{listOf(types.IntType)}},
		{"[1] against 1", []value.Value{listOf(types.IntType, one)}, []value.Value{one}},
	} {
		if k(c.a...) == k(c.b...) {
			t.Errorf("%s: one key", c.name)
		}
	}
	if _, ok := keyOf(listOf(types.IntType, &value.Record{T: &types.RecordType{}})); ok {
		t.Error("a list holding a record has a key")
	}
}

// listParam is the candidates of a lone [elem] parameter, its element refined by elemRng and its count by count, given
// the test lists tests.
func listParam(elem types.Type, elemRef ir.TypeRef, elemRng, count *types.Bound, tests ...value.Value) []string {
	var out []string
	for _, v := range listValues(elem, elemRef, elemRng, count, tests...) {
		out = append(out, v.CanonText())
	}
	return out
}

// listValues is listParam's candidates as values.
func listValues(elem types.Type, elemRef ir.TypeRef, elemRng, count *types.Bound, tests ...value.Value) []value.Value {
	elemRef.Range = elemRng
	ref := ir.TypeRef{Kind: types.List, Elem: &elemRef, Range: count}
	s := &site{fn: &ir.ExportFn{Params: []*ir.Param{{Type: ref, Range: count}}}, sig: &types.FuncType{Params: []types.Type{&types.ListType{Elem: elem}}}}
	var calls []Call
	for _, l := range tests {
		calls = append(calls, Call{Args: []value.Value{l}})
	}
	return s.candidates(0, nil, calls)
}

// CONFORMANCE.md §6.2's [T] row and step 1 (DECISIONS 526 (D-LISTPARAM)): per element type; test lists dropped or rounded; zeros clamped.
func TestListCandidates(t *testing.T) {
	boolRef, floatRef := ir.TypeRef{Kind: types.Bool}, ir.TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
	f32Ref := ir.TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	durRef, enumRef := ir.TypeRef{Kind: types.Duration}, ir.TypeRef{Kind: types.Enum}
	oneToTwo := &types.Bound{HasLo: true, HasHi: true, HiIncluded: true, Lo: types.Limit{F: 1}, Hi: types.Limit{F: 2}}
	below := &types.Bound{HasHi: true, Hi: types.Limit{F: -1}}
	exactly1 := &types.Bound{HasLo: true, HasHi: true, HiIncluded: true, Lo: types.Limit{I: 1}, Hi: types.Limit{I: 1}}
	for _, c := range []struct {
		name string
		got  []string
		want []string
	}{
		{"Bool", listParam(types.BoolType, boolRef, nil, nil), []string{"[]", "[false]", "[true]", "[false, true]"}},
		{"enum: every member once", listParam(doorState(), enumRef, nil, nil), []string{"[]", "[open]", "[jammed]", "[closed]"}},
		{"Duration: no [lo, lo]", listParam(types.DurationType, durRef, nil, nil),
			[]string{"[]", "[-106751d23h47m16s854ms]", "[-1ms]", "[0s]", "[1ms]", "[106751d23h47m16s854ms]"}},
		{"Float(1.0..=2.0)(1..=1): zeros clamped to 1.0", listParam(types.FloatType, floatRef, oneToTwo, exactly1), []string{
			"[]", "[-1.7976931348623157e+308]", "[-1e+300]", "[-1]", "[-0.5]", "[-0.1]", "[0]", "[0]", "[0.1]", "[0.5]", "[0.9999999999999999]", "[1]",
			"[1.0000000000000002]", "[1.9999999999999998]", "[2]", "[2.0000000000000004]", "[1e+300]", "[1.7976931348623157e+308]",
			"[-1.7976931348623157e+308, -1.7976931348623157e+308]", "[1, 1]", "[1.7976931348623157e+308, 1.7976931348623157e+308]",
		}},
		{"Float(..-1.0): a zero clamped below an exclusive bound", window(listParam(types.FloatType, floatRef, below, exactly1), 16, 17), []string{"[-1.0000000000000002, -1.0000000000000002]"}},
		{"Float32 test lists: 0.1 rounded, 1e39 dropped", window(listParam(types.Float32Type, f32Ref, nil, nil,
			listOf(types.Float32Type, floats(types.Float32Type, 0.1)...), listOf(types.Float32Type, floats(types.Float32Type, 1e39)...)), 6, 8),
			[]string{"[0]", "[0.1]"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	got := listParam(types.Float32Type, f32Ref, nil, nil, listOf(types.Float32Type, floats(types.Float32Type, 0.1)...))
	if len(got) != 13 {
		t.Errorf("Float32 with one test list: %q, want 13 lists, the test list rounded among the singletons", got)
	}
}

// window is xs[i:j], nil when xs is shorter.
func window(xs []string, i, j int) []string {
	if len(xs) < j {
		return nil
	}
	return xs[i:j]
}

// CONFORMANCE.md §6.2 step 2: test values sort none first, then numbers, then lists by length and element by element.
func TestTestValuesOrder(t *testing.T) {
	one, two := &value.Int{V: 1, T: types.IntType}, &value.Int{V: 2, T: types.IntType}
	args := []value.Value{listOf(types.IntType, two), listOf(types.IntType, one, one), &value.None{}, listOf(types.IntType, one), listOf(types.IntType)}
	var got []string
	for _, v := range testValues(args) {
		got = append(got, v.CanonText())
	}
	if want := []string{"none", "[]", "[1]", "[2]", "[1, 1]"}; !slices.Equal(got, want) {
		t.Errorf("test values %q, want %q", got, want)
	}
}
