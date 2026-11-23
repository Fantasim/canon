package ir

import (
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP): a count past int64 is huge, never printed; one equal to the largest int64 is exact, and a zero factor makes any product exact.
func TestCellCount(t *testing.T) {
	full := &types.Refined{Of: types.IntType, Range: &types.Bound{HasLo: true, HasHi: true, Lo: types.Limit{I: math.MinInt64}, Hi: types.Limit{I: math.MaxInt64}, HiIncluded: true}}
	upper := &types.Refined{Of: types.IntType, Range: &types.Bound{HasLo: true, HasHi: true, Lo: types.Limit{I: 1}, Hi: types.Limit{I: math.MaxInt64}, HiIncluded: true}}
	huge := cellCount{n: math.MaxInt64, huge: true}
	counts := []struct {
		name string
		t    types.Type
		want cellCount
	}{
		{"UInt8: 256", types.UInt8Type, cellCount{n: 256}},
		{"UInt64: 2^63, past int64", types.UInt64Type, huge},
		{"Int(min..=max): 2^64, past int64", full, huge},
		{"Int(1..=max): exactly the largest int64", upper, cellCount{n: math.MaxInt64}},
	}
	for _, c := range counts {
		if got, ok := intCount(c.t, false); !ok || got != c.want {
			t.Errorf("intCount(%s) = %+v, %v, want %+v", c.name, got, ok, c.want)
		}
	}
	products := []struct {
		name    string
		a, b    cellCount
		product cellCount
	}{
		{"2^32 × 2^32 is past int64", cellCount{n: 1 << 32}, cellCount{n: 1 << 32}, huge},
		{"the largest int64 × 1 stays exact", cellCount{n: math.MaxInt64}, cellCount{n: 1}, cellCount{n: math.MaxInt64}},
		{"huge × an empty table is no cell", huge, cellCount{}, cellCount{}},
		{"an empty table × huge is no cell", cellCount{}, huge, cellCount{}},
		{"huge × 2 stays huge", huge, cellCount{n: 2}, huge},
	}
	for _, c := range products {
		if got := c.a.times(c.b); got != c.product {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
