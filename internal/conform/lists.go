package conform

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// listCandidates are a [T] parameter's candidates, T's own taking the tuple's reads and the keys read by, no test value (CONFORMANCE.md §6.2's [T] row; DECISIONS 526 (D-LISTPARAM), 531, 592).
func listCandidates(lt *types.ListType, elemRng, count *types.Bound, sd seeds) []value.Value {
	set := testLists(lt, sd.tests)
	set = append(set, &value.List{T: lt})
	for _, e := range scalarCandidates(lt.Elem, elemRng, sd.keys, sd.reads) {
		set = append(set, &value.List{T: lt, Elems: []value.Value{e}})
	}
	set = append(set, edgeLists(lt)...)
	set = append(set, countLists(lt, elemRng, count)...)
	slices.SortStableFunc(set, compareArg)
	return slices.CompactFunc(set, func(a, b value.Value) bool {
		ka, _ := keyOf(a)
		kb, _ := keyOf(b)
		return ka == kb
	})
}

// countLists are the lists of b−1, b, b+1 copies of T's zero clamped into elemRng, for each finite bound b of count with b+1 ≤ maxCopies; none past it (DECISIONS 592).
func countLists(lt *types.ListType, elemRng, count *types.Bound) []value.Value {
	zero := zeroOf(lt.Elem, elemRng)
	var out []value.Value
	for _, b := range intBounds(count) {
		if zero == nil || b >= maxCopies {
			continue
		}
		for _, n := range []int64{b - 1, b, b + 1} {
			if n >= 0 && n <= maxCopies {
				out = append(out, &value.List{T: lt, Elems: slices.Repeat([]value.Value{zero}, int(n))})
			}
		}
	}
	return out
}

// testLists are the test lists whose every element is finite and in T's type range, a Float32 one rounded (CONFORMANCE.md §6.2 step 1).
func testLists(lt *types.ListType, tests []value.Value) []value.Value {
	var out []value.Value
	for _, v := range tests {
		l, ok := v.(*value.List)
		if !ok {
			continue
		}
		elems := make([]value.Value, len(l.Elems))
		for i, e := range l.Elems {
			elems[i] = inTypeRange(lt.Elem, e)
		}
		if !slices.Contains(elems, nil) {
			out = append(out, &value.List{T: lt, Elems: elems})
		}
	}
	return out
}

// inTypeRange is e, an element of type ty, when finite and in ty's type range, a Float32 rounded to binary32; nil otherwise.
func inTypeRange(ty types.Type, e value.Value) value.Value {
	t, ok := ty.Base().(types.Basic)
	if !ok {
		return e
	}
	if lo, hi, ranged := t.Limits(); ranged {
		n, isInt := intOf(t.K, e)
		if !isInt || n < lo || n > hi {
			return nil
		}
		return e
	}
	f, isFloat := e.(*value.Float)
	if !isFloat {
		return e
	}
	hi := floatMax(t)
	if math.IsNaN(f.V) || f.V < -hi || f.V > hi {
		return nil
	}
	if t.Bits == types.Float32Type.Bits {
		return &value.Float{V: float64(float32(f.V)), T: t}
	}
	return e
}

// floatMax is the largest finite value of a Float or Float32 type.
func floatMax(t types.Basic) float64 {
	if t.Bits == types.Float32Type.Bits {
		return math.MaxFloat32
	}
	return math.MaxFloat64
}

// edgeLists are [false, true] for Bool, and [lo, lo] and [hi, hi] of the type range for an integer or float T; none for any other T.
func edgeLists(lt *types.ListType) []value.Value {
	t, ok := lt.Elem.Base().(types.Basic)
	if !ok {
		return nil
	}
	pair := func(v value.Value) value.Value { return &value.List{T: lt, Elems: []value.Value{v, v}} }
	if t.K == types.Bool {
		return []value.Value{&value.List{T: lt, Elems: []value.Value{&value.Bool{V: false}, &value.Bool{V: true}}}}
	}
	if lo, hi, _ := t.Limits(); t.K == types.Int {
		return []value.Value{pair(&value.Int{V: lo, T: t}), pair(&value.Int{V: hi, T: t})}
	}
	if t.K == types.Float {
		hi := floatMax(t)
		return []value.Value{pair(&value.Float{V: -hi, T: t}), pair(&value.Float{V: hi, T: t})}
	}
	return nil
}

// zeroOf is T's zero clamped into rng: 0 (0 ms, 0.0), false, "", the first member; nil for an enum without members.
func zeroOf(ty types.Type, rng *types.Bound) value.Value {
	switch t := ty.Base().(type) {
	case *types.EnumType:
		if len(t.Members) == 0 {
			return nil
		}
		return &value.Member{Enum: t, Index: 0}
	case types.Basic:
		return basicZero(t, rng)
	}
	return nil
}

// basicZero is a scalar's zero clamped into rng.
func basicZero(t types.Basic, rng *types.Bound) value.Value {
	if t.K == types.Bool {
		return &value.Bool{V: false}
	}
	if t.K == types.String {
		return &value.Str{V: "", T: t}
	}
	if t.K == types.Float {
		return &value.Float{V: floatZero(rng, t.Bits == types.Float32Type.Bits), T: t}
	}
	if t.K == types.Duration {
		return &value.Dur{Ms: intZero(rng)}
	}
	return &value.Int{V: intZero(rng), T: t}
}

// intZero is 0 clamped into an integer or Duration refinement's inclusive bounds (`a..b` ends at b − 1).
func intZero(rng *types.Bound) int64 {
	var z int64
	if rng == nil {
		return z
	}
	if rng.HasLo {
		z = max(z, rng.Lo.I)
	}
	switch {
	case !rng.HasHi:
	case rng.HiIncluded:
		z = min(z, rng.Hi.I)
	case rng.Hi.I > math.MinInt64:
		z = min(z, rng.Hi.I-1)
	}
	return z
}

// floatZero is 0.0 clamped into a Float refinement at the width: at least its lower bound, at most (below, exclusive) its upper one.
func floatZero(rng *types.Bound, narrow bool) float64 {
	z := 0.0
	if rng == nil {
		return z
	}
	if rng.HasLo && z < rng.Lo.F {
		z = toward(rng.Lo.F, narrow, toUpper, false)
	}
	if rng.HasHi && (z > rng.Hi.F || z == rng.Hi.F && !rng.HiIncluded) {
		z = toward(rng.Hi.F, narrow, toLower, !rng.HiIncluded)
	}
	return z
}

// toward is the value of the width nearest b on b's side dir: b itself when the width holds it and strict is false.
func toward(b float64, narrow bool, dir int, strict bool) float64 {
	c := b
	if narrow {
		c = float64(float32(b))
	}
	beyond := cmp.Compare(c, b) * dir
	if beyond > 0 || beyond == 0 && !strict {
		return c
	}
	if narrow {
		return float64(math.Nextafter32(float32(c), float32(math.Inf(dir))))
	}
	return math.Nextafter(c, math.Inf(dir))
}

// compareList orders lists by length, then element by element (CONFORMANCE.md §6.2 step 2).
func compareList(a, b *value.List) int {
	if c := cmp.Compare(len(a.Elems), len(b.Elems)); c != 0 {
		return c
	}
	for i := range a.Elems {
		if c := compareArg(a.Elems[i], b.Elems[i]); c != 0 {
			return c
		}
	}
	return 0
}
