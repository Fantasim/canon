package conform

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// distinctArgs are n integer test arguments, each given twice, descending: n·1000 … 1000.
func distinctArgs(n int) []Call {
	var calls []Call
	for k := int64(n); k >= 1; k-- {
		arg := &value.Int{V: k * 1000, T: types.IntType}
		calls = append(calls, Call{Args: []value.Value{arg}}, Call{Args: []value.Value{arg}})
	}
	return calls
}

// keptTestValues are the multiples of 1000 among a lone Int parameter's candidates.
func keptTestValues(n int) map[int64]bool {
	s := &site{fn: &ir.ExportFn{Params: []*ir.Param{{}}}, sig: &types.FuncType{Params: []types.Type{types.IntType}}}
	got := map[int64]bool{}
	for _, v := range s.candidates(0, nil, distinctArgs(n)) {
		if k := v.(*value.Int).V; k >= 1000 && k <= 20000 {
			got[k] = true
		}
	}
	return got
}

// ordered returns n values, ascending in §6.2's order, built by mk.
func ordered(n int, mk func(i int) value.Value) []value.Value {
	out := make([]value.Value, n)
	for i := range out {
		out[i] = mk(i)
	}
	return out
}

// CONFORMANCE.md §6.2, DECISIONS 542 (D-VECCAP): test values sorted, past 16 the ranks ⌊i·(d−1)/15⌋; each kind sorts its own way.
func TestTestValuesByRank(t *testing.T) {
	ints := func(n int) []value.Value {
		return ordered(n, func(i int) value.Value { return &value.Int{V: int64(i) - 5, T: types.IntType} })
	}
	floats := ordered(20, func(i int) value.Value { // -0.0, 0.0, 1 … 18
		switch i {
		case 0:
			return &value.Float{V: math.Copysign(0, -1), T: types.FloatType}
		case 1:
			return &value.Float{V: 0, T: types.FloatType}
		}
		return &value.Float{V: float64(i - 1), T: types.FloatType}
	})
	strs := ordered(20, func(i int) value.Value { return &value.Str{V: "s" + strconv.Itoa(100+i), T: types.StringType} })
	cases := []struct {
		name  string
		vals  []value.Value // ascending, distinct
		ranks []int
	}{
		{"16 values: all kept", ints(16), []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}},
		{"17 values: rank 15 dropped", ints(17), []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 16}},
		{"20 integers", ints(20), []int{0, 1, 2, 3, 5, 6, 7, 8, 10, 11, 12, 13, 15, 16, 17, 19}},
		{"20 floats, -0.0 before 0.0", floats, []int{0, 1, 2, 3, 5, 6, 7, 8, 10, 11, 12, 13, 15, 16, 17, 19}},
		{"20 strings by bytes", strs, []int{0, 1, 2, 3, 5, 6, 7, 8, 10, 11, 12, 13, 15, 16, 17, 19}},
	}
	for _, c := range cases {
		in := slices.Concat(slices.Clone(c.vals), c.vals) // duplicated
		slices.Reverse(in)
		var want []value.Value
		for _, r := range c.ranks {
			want = append(want, c.vals[r])
		}
		got := testValues(in)
		if len(got) != len(want) {
			t.Errorf("%s: %d values kept, want %d", c.name, len(got), len(want))
			continue
		}
		for i := range want {
			if a, _ := keyOf(got[i]); a != mustKey(want[i]) {
				t.Errorf("%s: kept[%d] = %s, want %s", c.name, i, got[i].CanonText(), want[i].CanonText())
			}
		}
	}
	for n, want := range map[int]int{16: 16, 20: 16} {
		if got := keptTestValues(n); len(got) != want {
			t.Errorf("%d distinct integer test arguments through candidates: %d kept, want %d", n, len(got), want)
		}
	}
}

// mustKey is v's key; the values of these tests all have one.
func mustKey(v value.Value) string {
	k, _ := keyOf(v)
	return k
}

// CONFORMANCE.md §6.3, DECISIONS 542 (D-VECCAP): exactly maxGenerated kept vectors all stay, one more is dropped; a repeat is not counted.
func TestCapRoomBoundary(t *testing.T) {
	for _, c := range []struct {
		name          string
		offered, kept int
	}{{"exactly the cap", maxGenerated, maxGenerated}, {"one past the cap", maxGenerated + 1, maxGenerated}, {"under the cap", maxGenerated - 1, maxGenerated - 1}} {
		var out []int
		keep := func(in input) (bool, error) {
			out = append(out, int(in.args[0].(*value.Int).V))
			return true, nil
		}
		vs := make([]input, c.offered)
		for i := range vs {
			vs[i] = input{args: []value.Value{&value.Int{V: int64(i)}}}
		}
		room := &capRoom{left: maxGenerated}
		if err := room.fill(vs, keep); err != nil {
			t.Fatal(err)
		}
		if len(out) != c.kept || (len(out) > 0 && out[len(out)-1] != c.kept-1) {
			t.Errorf("%s: %d kept, want the first %d", c.name, len(out), c.kept)
		}
	}
	repeats := make([]input, 2*maxGenerated)
	for i := range repeats {
		repeats[i] = input{args: []value.Value{&value.Int{V: int64(i / 2)}}}
	}
	seen := map[int64]bool{}
	var kept int
	room := &capRoom{left: maxGenerated}
	_ = room.fill(repeats, func(in input) (bool, error) {
		n := in.args[0].(*value.Int).V
		if seen[n] {
			return false, nil
		}
		seen[n] = true
		kept++
		return true, nil
	})
	if kept != maxGenerated || len(seen) != maxGenerated {
		t.Errorf("repeats counted: %d kept of %d distinct", kept, len(seen))
	}
}
