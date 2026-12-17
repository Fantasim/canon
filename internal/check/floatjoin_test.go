package check_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const floatJoinCase = "testdata/accept/float_join_refined.txtar"

// floatJoinFacts are the types of accept/float_join_refined.txtar: each join is its branches'
// type without the refinement, and each literal takes the joined float's width.
var floatJoinFacts = []float32Fact{
	{"joinIf32", "if c { r.h } else { 5.0 }", "Float32", ""},
	{"joinIf32", "5.0", "Float32", ""},
	{"joinIf32", "r.h", "Float32(0..=1)", ""},
	{"joinIf32Rev", "if c { 5.0 } else { r.h }", "Float32", ""},
	{"joinIf32Rev", "5.0", "Float32", ""},
	{"joinIf32Int", "if c { r.h } else { 5 }", "Float32", ""},
	{"joinIf32Int", "5", "Int", "IntLitToFloat"},
	{"joinIf64", "if c { r.w } else { 5.0 }", "Float", ""},
	{"joinIf64", "5.0", "Float", ""},
	{"joinIf64Rev", "if c { 5.0 } else { r.w }", "Float", ""},
	{"joinIfInt", "if c { r.i } else { 5 }", "Int", ""},
	{"joinNested32", "if c { r.h } else { if c { 5.0 } else { 6.0 } }", "Float", ""},
	{"joinMatch32", "match c { true => r.h, false => 5.0 }", "Float32", ""},
	{"joinMatch32", "5.0", "Float32", ""},
	{"joinMatch64", "match c { false => 5.0, true => r.w }", "Float", ""},
	{"joinList32", "[r.h, 5.0]", "[Float32]", ""},
	{"joinList32", "5.0", "Float32", ""},
	{"joinList32Rev", "[5.0, 6.0, r.h]", "[Float32]", ""},
	{"joinList32Rev", "6.0", "Float32", ""},
	{"joinList64", "[r.w, 5.0]", "[Float]", ""},
	{"joinMap32", "{ \"a\": r.h, \"b\": 5.0 }", "{String: Float32}", ""},
	{"joinMap32", "5.0", "Float32", ""},
	{"joinMap64", "{ \"a\": 5.0, \"b\": r.w }", "{String: Float}", ""},
	{"coal32", "o ?? 5.0", "Float32", ""},
	{"coal32", "5.0", "Float32", ""},
	{"coal32Int", "o ?? 5", "Float32", ""},
	{"coal32Int", "5", "Int", "IntLitToFloat"},
	{"coal64", "ow ?? 5.0", "Float", ""},
	{"coalInt", "oi ?? 5", "Int", ""},
	{"coalPat", "os ?? \"ABC\"", "String", ""},
	{"coalLen", "ol ?? \"ABCDEF\"", "String", ""},
	{"coalWhere", "op ?? 0", "Int", ""},
	{"coalDur", "od ?? 50s", "Duration", ""},
	{"minDur", "min(d0, if c { d0 } else { 50s })", "Duration", ""},
	{"minIf", "min(r.h, if c { r.h } else { 5.0 })", "Float32", ""},
	{"minIf", "if c { r.h } else { 5.0 }", "Float32", ""},
	{"minIf", "5.0", "Float32", ""},
	{"minLit", "min(r.h, 5.0)", "Float32", ""},
	{"maxMatch64", "max(r.w, match c { true => r.w, false => 5.0 })", "Float", ""},
	{"minIfInt", "min(r.i, if c { r.i } else { 5 })", "Int", ""},
}

// TYPES.md §5.1, §5.3, §6.4 (row 1, literal rows); STDLIB.md §1.1 ("Refinements are dropped when binding", the min and max facts): a literal joined with a refined float takes the unrefined join.
func TestFloatJoinUnrefined(t *testing.T) {
	f, info := checkAcceptCase(t, floatJoinCase)
	for _, want := range floatJoinFacts {
		e := exprIn(f, want.let, want.expr)
		if e == nil {
			t.Errorf("%s: no expression %q", want.let, want.expr)
			continue
		}
		typ, conv := "<nil>", convKinds(info.Conv[e])
		if ty := info.Types[e]; ty != nil {
			typ = ty.String()
		}
		if typ != want.typ || conv != want.conv {
			t.Errorf("%s: %s is %s %s, want %s %s", want.let, want.expr, typ, conv, want.typ, want.conv)
		}
	}
}

// TYPES.md §6.4 (row 1), §7.4: with an expected type, `a ?? b` is held to T's `where` (E3206); with none it is a join and the literal is accepted.
func TestCoalesceWhere(t *testing.T) {
	e3206 := diag.E3206.Def().Code
	const head = "package a\n\nlocal type Pos = Int where it > 0\n\nlocal let op: Pos? = none\n\n"
	for _, tc := range []struct {
		name, text string
		want       []diag.Code
	}{
		{"an expected type", head + "local let want: Pos = op ?? 0\n", []diag.Code{e3206}},
		{"no expected type", head + "local let free = op ?? 0\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errorCodes(buildOne(t, tc.text).List); !slices.Equal(got, tc.want) {
				t.Errorf("a build reports %v, want %v", got, tc.want)
			}
		})
	}
}
