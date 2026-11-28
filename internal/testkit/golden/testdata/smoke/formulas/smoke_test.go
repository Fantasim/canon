// Package smoke is copied beside a temporary copy of examples/features/formulas/expected/formulas/out/go
// by `make goldens-vet` (DECISIONS 201): it never lives in expected/, which holds only compiler
// output. The generated conformance test calls the private, flattened form of a translated
// function that takes a record; this test calls the public wrapper a consumer calls
// (ADR-0027 §13.2, DECISIONS 539).
package smoke

import (
	"testing"

	formulas "example.com/features/formulas/out/go"
)

// TestAttackAfterWrapper: the public wrapper reads the instance's fields and gives the legacy's
// values, derived by hand in gear.canon's "hand-derived values" test.
func TestAttackAfterWrapper(t *testing.T) {
	tests := []struct {
		name string
		g    formulas.Instance
		base int64
		want int64
	}{
		// 20 * 1.05f is a binary32 tie that rounds to 21 (binary64 gives 20).
		{"ascension 1", formulas.Make_Instance(20, 30, formulas.SlotWeapon, 0, formulas.RarityCommon, 1, 0), 20, 21},
		// 100 * 1.2f = 120.0000076 in binary32, truncated to 120, plus floor(10^1.2) = 15.
		{"helmet +10", formulas.Make_Instance(20, 30, formulas.SlotHelmet, 10, formulas.RarityCommon, 0, 0), 100, 135},
		// An expired item multiplies by 0, so only the flat upgrade attack, floor(3^1.2) = 3, is left.
		{"expired", formulas.Make_Instance(20, 30, formulas.SlotWeapon, 3, formulas.RarityCommon, 0, 1), 100, 3},
		// A weapon without ascension takes its rarity rate: 100 * 1.1f = 110.00000238 -> 110.
		{"rarity fine", formulas.Make_Instance(20, 30, formulas.SlotWeapon, 0, formulas.RarityFine, 0, 0), 100, 110},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formulas.AttackAfter(&tt.g, tt.base); got != tt.want {
				t.Errorf("AttackAfter = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestOptionalAndTextWrappers: the optional parameter and result of requiredLevel are a value
// and a flag, and the Float32 template text of expText is the legacy's `%.2f`.
func TestOptionalAndTextWrappers(t *testing.T) {
	if got, ok := formulas.RequiredLevel(5, true, formulas.LevelCutMinus10); !ok || got != 0 {
		t.Errorf("RequiredLevel(5, minus10) = %d, %v; want 0, true", got, ok)
	}
	if got, ok := formulas.RequiredLevel(1005, true, formulas.LevelCutMinus5); !ok || got != 1005 {
		t.Errorf("RequiredLevel(1005, minus5) = %d, %v; want 1005, true", got, ok)
	}
	if _, ok := formulas.RequiredLevel(0, false, formulas.LevelCutWhole); ok {
		t.Error("RequiredLevel(none) is present, want none")
	}
	for _, c := range []struct {
		exp, max int64
		want     string
	}{{1, 3, "33.33%"}, {9998, 10000, "99.98%"}, {9999, 10000, "MAX"}} {
		if got := formulas.ExpText(c.exp, c.max); got != c.want {
			t.Errorf("ExpText(%d, %d) = %q, want %q", c.exp, c.max, got, c.want)
		}
	}
	if got := formulas.UpgradedPrice(45, 9); got != 252 {
		t.Errorf("UpgradedPrice(45, 9) = %d, want 252 (binary64 gives 251)", got)
	}
}
