package check_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// float32Head declares the constants and types the folded Float32 defaults read.
const float32Head = "package shop\n\nconst K = 0.3\n\nconst K32 = Float32(0.3)\n\nconst L32 = [Float32(0.3)]\n\n" +
	"local type F = Float32(..=0.1)\n\nlocal type G = Float32(0..)\n\nlocal record R {\n  %s\n}\n"

// TYPES.md §7.3, §7.4, STDLIB.md §9.1, §9.2, DECISIONS 534, 535: a default the evaluator folds prints the value stored at the field's type: shortest binary32 digits at a Float32, binary64 digits at a Float.
func TestFoldedFloat32DefaultText(t *testing.T) {
	for _, tc := range []struct{ name, field, text string }{
		{"a Float32 conversion", "b: Float32(..=0.1) = Float32(0.3)", "0.3"},
		{"a Float32 const", "b: Float32(..=0.1) = K32", "0.3"},
		{"a Float const rounded at storage", "b: Float32(..=0.1) = K", "0.3"},
		{"a Float32 sum", "b: Float32(..=0.1) = Float32(0.1) + Float32(0.2)", "0.3"},
		{"a named refined type", "f: F = Float32(0.3)", "0.3"},
		{"a refinement on a named type", "g: G(..=0.1) = Float32(0.3)", "0.3"},
		{"an optional", "h: Float32(..=0.1)? = Float32(0.3)", "0.3"},
		{"a map value", "m: {String: Float32(..=0.1)} = { \"a\": Float32(0.3) }", "0.3"},
		{"a list element", "l: [Float32(..=0.1)] = L32", "0.3"},
		{"a Float32 widened to a Float", "w: Float(..=0.1) = Float32(0.3)", "0.30000001192092896"},
		{"a Float", "w: Float(..=0.1) = K", "0.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, out := checkShopEval(t, strings.Replace(float32Head, "%s", tc.field, 1))
			if got := strings.Count(out, "["+string(diag.E3204.Def().Code)+"]"); got != 1 {
				t.Fatalf("%d range findings, want 1:\n%s", got, out)
			}
			if want := "\n  " + tc.text + " is outside ..=0.1\n"; !strings.Contains(out, want) {
				t.Errorf("the finding does not print %s:\n%s", tc.text, out)
			}
		})
	}
}

// TYPES.md §7.3, §7.4: two defaults folding a constant past binary32 at a Float32 give its storage E3202 once and no E3204, the second fold's E3202 merged with the first.
func TestFoldedFloat32OverflowIsNotRanged(t *testing.T) {
	_, out := checkShopEval(t, "package shop\n\nlocal const BIG = 1e39\n\nlocal record R {\n  b: Float32(..=0.1) = BIG\n}\n\nlocal record S {\n  c: Float32(..=0.2) = BIG\n}\n")
	if got := renderedErrorCodes(out); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
		t.Errorf("errors %v, want exactly [%s]:\n%s", got, diag.E3202.Def().Code, out)
	}
}
