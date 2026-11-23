package conform

import (
	"cmp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/value"
)

// capRoom is how many generated vectors a function may still keep (CONFORMANCE.md §6.3).
type capRoom struct {
	left int
}

// full reports that the cap is reached.
func (c *capRoom) full() bool {
	return c.left <= 0
}

// fill offers vs in order to keep; a vector counts once kept: not dropped by §6.4 rule 3 (CONFORMANCE.md §6.3, DECISIONS 542).
func (c *capRoom) fill(vs []input, keep func(input) (bool, error)) error {
	for _, in := range vs {
		if c.full() {
			return nil
		}
		added, err := keep(in)
		if err != nil {
			return err
		}
		if added {
			c.left--
		}
	}
	return nil
}

// testValues are a parameter's distinct test arguments, sorted; past maxTestValues, those at ranks ⌊i·(d−1)/15⌋ (CONFORMANCE.md §6.2).
func testValues(args []value.Value) []value.Value {
	seen := map[string]bool{}
	var distinct []value.Value
	for _, a := range args {
		key, ok := keyOf(a)
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		distinct = append(distinct, a)
	}
	slices.SortStableFunc(distinct, compareArg)
	d := len(distinct)
	if d <= maxTestValues {
		return distinct
	}
	out := make([]value.Value, maxTestValues)
	for i := range out {
		out[i] = distinct[i*(d-1)/rankSpan]
	}
	return out
}

// compareArg orders test values as §6.2's step 2 does: none first, numbers ascending (-0.0 first), strings by bytes, false first, members, lists.
func compareArg(a, b value.Value) int {
	if c := cmp.Compare(noneRank(b), noneRank(a)); c != 0 {
		return c
	}
	switch x := a.(type) {
	case *value.Int:
		if y, ok := b.(*value.Int); ok {
			return cmp.Compare(x.V, y.V)
		}
	case *value.Dur:
		if y, ok := b.(*value.Dur); ok {
			return cmp.Compare(x.Ms, y.Ms)
		}
	case *value.Float:
		if y, ok := b.(*value.Float); ok {
			return compareFloat(x.V, y.V)
		}
	case *value.Str:
		if y, ok := b.(*value.Str); ok {
			return strings.Compare(x.V, y.V)
		}
	}
	return compareOther(a, b)
}

// compareOther is compareArg on Bools, members and lists; 0 for values of two kinds.
func compareOther(a, b value.Value) int {
	switch x := a.(type) {
	case *value.Bool:
		if y, ok := b.(*value.Bool); ok {
			return cmp.Compare(boolRank(x.V), boolRank(y.V))
		}
	case *value.Member:
		if y, ok := b.(*value.Member); ok {
			return cmp.Compare(x.Index, y.Index)
		}
	case *value.List:
		if y, ok := b.(*value.List); ok {
			return compareList(x, y)
		}
	}
	return 0
}

// noneRank is 1 for none, which sorts first.
func noneRank(v value.Value) int {
	_, none := v.(*value.None)
	return boolRank(none)
}
