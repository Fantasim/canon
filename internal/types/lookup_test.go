package types_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// Fixtures of the lookup rule: finite and non-finite parameter types (SPEC §9.4).
var (
	tiers     = &types.Collection{Kind: types.CollLet, Pkg: "shop", Name: "tiers"}
	tierRef   = &types.RefType{Target: tiers}
	keyedRef  = &types.RefType{Target: &types.Collection{Kind: types.CollLet, Pkg: "shop", Name: "lanes", KeyedBy: &types.Field{Name: "id", Type: types.IntType}}}
	localRef  = &types.RefType{Target: &types.Collection{Kind: types.CollLet, Pkg: "shop", Name: "rows", Local: true}}
	pathRef   = &types.RefType{Target: &types.Collection{Kind: types.CollLet, Pkg: "shop", Name: "h", FieldPath: []string{"sub", "rows"}}}
	brokenRef = &types.RefType{}
	upgrade   = intRange(types.IntType, 0, 20, true)
	inclusive = intRange(types.IntType, -5, 5, false)
	ranged    = intRange(types.UInt8Type, 1, 10, true)
	wideUInt8 = intRange(types.UInt8Type, -1000, 1000, true)
	capped    = intRange(penya, 0, 1000, true)
	empty     = intRange(intRange(types.IntType, 0, 5, true), 10, 20, true)
	openInt   = &types.Refined{Of: types.IntType, Range: &types.Bound{HasLo: true}}
	fullInt   = intRange(types.IntType, math.MinInt64, math.MaxInt64, true)
	evens     = &types.Refined{Of: upgrade, Where: positive}
	shortWait = &types.Refined{Of: types.DurationType, Range: &types.Bound{HasLo: true, HasHi: true, Hi: types.Limit{I: 20}, HiIncluded: true}}
	optBool   = &types.OptionalType{Elem: types.BoolType}
	whereBool = &types.Refined{Of: types.BoolType, Where: positive}
	whereEnum = &types.Refined{Of: retiring, Where: positive}
	evenAlias = &types.Alias{Pkg: "shop", Name: "Even", Def: evens}
	evenRange = intRange(evenAlias, 0, 10, true)
	retiring  = &types.EnumType{Pkg: "shop", Name: "Tier", Members: []*types.Member{{Name: "basic"}, {Name: "gold", Index: 1, Retired: true}, {Name: "plus", Index: 2}}}
)

// intRange is of refined by lo..=hi (included) or lo..hi.
func intRange(of types.Type, lo, hi int64, included bool) *types.Refined {
	return &types.Refined{Of: of, Range: &types.Bound{HasLo: true, HasHi: true, Lo: types.Limit{I: lo}, Hi: types.Limit{I: hi}, HiIncluded: included}}
}

// enumOf is an enum of n members.
func enumOf(n int) *types.EnumType {
	e := &types.EnumType{Pkg: "shop", Name: fmt.Sprintf("E%d", n)}
	for i := range n {
		e.Members = append(e.Members, &types.Member{Name: fmt.Sprintf("m%d", i), Index: i})
	}
	return e
}

// params is n copies of t, then rest.
func params(n int, t types.Type, rest ...types.Type) []types.Type {
	return append(slices.Repeat([]types.Type{t}, n), rest...)
}

// TestFnStored proves SPEC §9.4's class rule; DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP).
func TestFnStored(t *testing.T) {
	cases := []struct {
		name   string
		params []types.Type
		method bool
		want   bool
	}{
		{"no parameter: precomputed (SPEC §9.4)", nil, true, true},
		{"13 Bools: 8,192 combinations (DECISIONS 529)", params(13, types.BoolType), false, true},
		{"14 Bools: 16,384 combinations, translated (DECISIONS 529)", params(14, types.BoolType), false, false},
		{"13 Bools of a method: as at package level (DECISIONS 529)", params(13, types.BoolType), true, true},
		{"125×65 enum members: 8,125 (DECISIONS 529)", []types.Type{enumOf(125), enumOf(65)}, false, true},
		{"125×66 enum members: 8,250, translated (DECISIONS 529)", []types.Type{enumOf(125), enumOf(66)}, false, false},
		{"a ref into a table plus a 100-member enum (DECISIONS 529)", []types.Type{tierRef, enumOf(100)}, false, true},
		{"a ref into a table at any count (DECISIONS 529)", params(14, types.BoolType, tierRef), false, true},
		{"a ref into a keyed list (SPEC §9.4)", []types.Type{keyedRef}, false, false},
		{"a ref into a local let table (SPEC §9.4)", []types.Type{localRef}, false, false},
		{"a ref into a table a let path reaches: key-only, not finite (CODEGEN §5.8; TYPES §10.2)", []types.Type{pathRef}, false, false},
		{"a method's ref into a let-path table (CODEGEN §5.8; TYPES §10.2)", []types.Type{pathRef, types.BoolType}, true, false},
		{"a ref with no target (SPEC §9.4)", []types.Type{brokenRef}, false, false},
		{"package Int(0..=20): 21 cells (DECISIONS 530)", []types.Type{upgrade}, false, true},
		{"method Int(0..=20): never finite (DECISIONS 530)", []types.Type{upgrade}, true, false},
		{"package UInt8: 256 cells (DECISIONS 530)", []types.Type{types.UInt8Type}, false, true},
		{"package UInt8(1..=10): 10 cells (DECISIONS 530)", []types.Type{ranged}, false, true},
		{"package Int16: 65,536 values, over the limit (DECISIONS 530)", []types.Type{types.Int16Type}, false, false},
		{"package UInt16: 65,536 values, over the limit (DECISIONS 530)", []types.Type{types.UInt16Type}, false, false},
		{"package Int(0..): one side open (DECISIONS 530)", []types.Type{openInt}, false, false},
		{"package Int: unsized, no range (TYPES §7.2; DECISIONS 530)", []types.Type{types.IntType}, false, false},
		{"package where-refined Int(0..=20) (DECISIONS 529)", []types.Type{evens}, false, false},
		{"package ranged Duration (DECISIONS 529)", []types.Type{shortWait}, false, false},
		{"Float (DECISIONS 529)", []types.Type{types.FloatType}, false, false},
		{"String (DECISIONS 529)", []types.Type{types.StringType}, false, false},
		{"an optional Bool (SPEC §9.4)", []types.Type{optBool}, false, false},
		{"Int(0..=20) × 8 Bools: 5,376 cells (DECISIONS 529, 530)", params(8, types.BoolType, upgrade), false, true},
		{"Int(0..=20) × 9 Bools: 10,752, translated (DECISIONS 529, 530)", params(9, types.BoolType, upgrade), false, false},
		{"a ref and a package Int(0..=20) (DECISIONS 529)", []types.Type{tierRef, upgrade}, false, true},
		{"a ref and a package Int32: bounded by its sized type (TYPES §7.2; DECISIONS 529)", []types.Type{tierRef, types.Int32Type}, false, true},
		{"a ref and an Int: translated (SPEC §9.4)", []types.Type{tierRef, types.IntType}, false, false},
		{"a ref and a method's Int(0..=20) (DECISIONS 530)", []types.Type{tierRef, upgrade}, true, false},
		{"Int(0..=5)(10..=20): no value passes, not finite (DECISIONS 530)", []types.Type{empty}, false, false},
		{"Int32 × Int32: 2^64 combinations saturate, translated (DECISIONS 529)", []types.Type{types.Int32Type, types.Int32Type}, false, false},
		{"UInt64 × UInt64: the product saturates at the int64 edge, translated (DECISIONS 529)", []types.Type{types.UInt64Type, types.UInt64Type}, false, false},
		{"a ref and Int32 × Int32: a ref makes it a lookup at any count (DECISIONS 529)", []types.Type{tierRef, types.Int32Type, types.Int32Type}, false, true},
		{"a where-refined Bool and enum stay finite: 6 cells (DECISIONS 529)", []types.Type{whereBool, whereEnum}, false, true},
		{"Even(0..=10) over Even = Int(0..=20) where …: not finite (DECISIONS 529)", []types.Type{evenRange}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := types.FnStored(&types.FuncType{Params: tc.params, Result: types.IntType}, tc.method); got != tc.want {
				t.Errorf("FnStored = %v, want %v", got, tc.want)
			}
		})
	}
	if !types.FnStored(nil, false) {
		t.Error("FnStored(nil) = false, want true: a signature not known is no translation (WIRE §5.11)")
	}
	if types.MaxLookupCells != 8_192 {
		t.Errorf("MaxLookupCells = %d, want 8192 (DECISIONS 529)", types.MaxLookupCells)
	}
}

// TestDomainSize proves SPEC §9.4's finite counts; DECISIONS 529 (D-ONE-RULE), 530 (D-INTLOOKUP).
func TestDomainSize(t *testing.T) {
	cases := []struct {
		name   string
		t      types.Type
		method bool
		n      int64
		ok     bool
	}{
		{"Bool (SPEC §9.4)", types.BoolType, false, 2, true},
		{"an enum, its retired member counted (SPEC §9.4)", retiring, true, 3, true},
		{"UInt8 (DECISIONS 530)", types.UInt8Type, false, 256, true},
		{"Int8 (DECISIONS 530)", types.Int8Type, false, 256, true},
		{"UInt8(1..=10) (DECISIONS 530)", ranged, false, 10, true},
		{"UInt8(-1000..=1000): the sized type's limits win (DECISIONS 530)", wideUInt8, false, 256, true},
		{"Int(0..=20) (DECISIONS 530)", upgrade, false, 21, true},
		{"Int(-5..5): the upper bound excluded (DECISIONS 530)", inclusive, false, 10, true},
		{"Penya(0..=1000) over Penya = Int(0..): alias layers intersected (DECISIONS 530)", capped, false, 1001, true},
		{"Int16 (DECISIONS 530)", types.Int16Type, false, 65_536, true},
		{"Int32 (DECISIONS 530)", types.Int32Type, false, 1 << 32, true},
		{"UInt64: saturated (DECISIONS 530)", types.UInt64Type, false, math.MaxInt64, true},
		{"Int(min..=max): saturated (DECISIONS 530)", fullInt, false, math.MaxInt64, true},
		{"Int(0..=20) in a method (DECISIONS 530)", upgrade, true, 0, false},
		{"Int (TYPES §7.2; DECISIONS 530)", types.IntType, false, 0, false},
		{"Int(0..) (DECISIONS 530)", openInt, false, 0, false},
		{"where (DECISIONS 529)", evens, false, 0, false},
		{"ranged Duration (DECISIONS 529)", shortWait, false, 0, false},
		{"an empty intersection (DECISIONS 530)", empty, false, 0, false},
		{"a ref into a table: its entries, not in the signature (SPEC §9.4)", tierRef, false, 0, false},
		{"Float (DECISIONS 529)", types.FloatType, false, 0, false},
		{"a where-refined Bool stays finite (DECISIONS 529)", whereBool, false, 2, true},
		{"a where-refined enum stays finite (DECISIONS 529)", whereEnum, true, 3, true},
		{"a where inside an alias under a range (DECISIONS 529)", evenRange, false, 0, false},
		{"an optional (SPEC §9.4)", optBool, false, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, ok := types.DomainSize(tc.t, tc.method)
			if n != tc.n || ok != tc.ok {
				t.Errorf("DomainSize = %d, %v, want %d, %v", n, ok, tc.n, tc.ok)
			}
		})
	}
}

// TestIntDomain proves an integer parameter's domain; DECISIONS 530 (D-INTLOOKUP), TYPES §7.2, §7.4.
func TestIntDomain(t *testing.T) {
	cases := []struct {
		name   string
		t      types.Type
		lo, hi int64
		ok     bool
	}{
		{"Int(0..=20)", upgrade, 0, 20, true},
		{"Int(-5..5)", inclusive, -5, 4, true},
		{"UInt8(1..=10)", ranged, 1, 10, true},
		{"UInt8(-1000..=1000)", wideUInt8, 0, 255, true},
		{"Int8", types.Int8Type, -128, 127, true},
		{"UInt32", types.UInt32Type, 0, math.MaxUint32, true},
		{"UInt64", types.UInt64Type, 0, math.MaxInt64, true},
		{"Penya(0..=1000)", capped, 0, 1000, true},
		{"Int(min..=max)", fullInt, math.MinInt64, math.MaxInt64, true},
		{"Int", types.IntType, 0, 0, false},
		{"Int(0..)", openInt, 0, 0, false},
		{"Int(..=20)", &types.Refined{Of: types.IntType, Range: &types.Bound{HasHi: true, Hi: types.Limit{I: 20}, HiIncluded: true}}, 0, 0, false},
		{"Int8(..min): nothing below the least Int", &types.Refined{Of: types.Int8Type, Range: &types.Bound{HasHi: true, Hi: types.Limit{I: math.MinInt64}}}, 0, 0, false},
		{"Int(0..=5)(10..=20)", empty, 0, 0, false},
		{"where", evens, 0, 0, false},
		{"Even(0..=10): a where inside the alias's definition", evenRange, 0, 0, false},
		{"Duration", shortWait, 0, 0, false},
		{"Bool", types.BoolType, 0, 0, false},
		{"an enum", retiring, 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lo, hi, ok := types.IntDomain(tc.t)
			if lo != tc.lo || hi != tc.hi || ok != tc.ok {
				t.Errorf("IntDomain = %d, %d, %v, want %d, %d, %v", lo, hi, ok, tc.lo, tc.hi, tc.ok)
			}
		})
	}
}
