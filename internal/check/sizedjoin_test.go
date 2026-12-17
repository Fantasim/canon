package check_test

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const sizedJoinCase = "testdata/accept/sized_join.txtar"

// sizedJoinHead declares the operands of TestSizedJoinFindings' lets.
const sizedJoinHead = "package a\n\nlocal let b: UInt8 = 200\n\nlocal let i: Int = 300\n\nlocal let c: Bool = false\n\nlocal let o: UInt8? = none\n\nlocal let f: Int? = none\n\n" +
	"local let u8s: [UInt8] = [1, 2]\n\nlocal let m1: {UInt8: Int} = { 1: 1 }\n\nlocal let m2: {Int: Int} = { 300: 2 }\n\n"

// TYPES.md §6.4, §7.2, STDLIB.md §1.1 (DECISIONS 702): a join, `??` or binding without context drops a width; an expected type keeps E3201.
func TestSizedJoinFindings(t *testing.T) {
	e3201 := diag.E3201.Def().Code
	for _, tc := range []struct {
		name, let string
		want      []diag.Code
	}{
		{"min", "local let x = min(b, -345)", nil},
		{"coalesce", "local let x = o ?? -345", nil},
		{"if", "local let x = if c { b } else { -345 }", nil},
		{"clamp of a clamp", "local let x = clamp(clamp(b, b, b), (f ?? -345), i)", nil},
		{"list literal", "local let x = [b, -345]", nil},
		{"map value", "local let x = { \"a\": b, \"b\": -345 }", nil},
		{"optional", "local let x = [o, -345]", nil},
		{"match", "local let x = match c { true => b, false => -345 }", nil},
		{"list, sized first", "local let x = [b, i]", nil},
		{"list, Int first", "local let x = [i, b]", nil},
		{"if, sized first", "local let x = if c { b } else { i }", nil},
		{"if, Int first", "local let x = if c { i } else { b }", nil},
		{"max, sized first", "local let x = max(b, i)", nil},
		{"max, Int first", "local let x = max(i, b)", nil},
		{"coalesce of a wider value", "local let x = o ?? i", nil},
		{"map value, sized first", "local let x = { \"a\": b, \"b\": i }", nil},
		{"an expected type", "local let x: UInt8 = if c { b } else { -345 }", []diag.Code{e3201}},
		{"an expected type through a binding", "local let x: UInt8 = min(b, -345)", []diag.Code{e3201}},
		{"maps by if, mixed keys", "local let x = if c { m1 } else { m2 }", nil},
		{"maps in a list, sized keys first", "local let x = [m1, m2]", nil},
		{"maps in a list, Int keys first", "local let x = [m2, m1]", nil},
		{"a branching argument before the sized one", "local let x = min((if c { b } else { -345 }), b)", nil},
		{"first of a sized list, then ??", "local let x = u8s.first() ?? 300", nil},
		{"an element of a sized list keeps its width", "local let x = u8s.contains(300)", []diag.Code{e3201}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errorCodes(buildOne(t, sizedJoinHead+tc.let+"\n").List); !slices.Equal(got, tc.want) {
				t.Errorf("%s: a build reports %v, want %v", tc.let, got, tc.want)
			}
		})
	}
}

// TYPES.md §6.4, §7.2, §7.3 (DECISIONS 702): a sized integer joined or bound without context is Int at any depth; Float32 keeps its width.
func TestSizedJoinTypes(t *testing.T) {
	f, info := checkAcceptCase(t, sizedJoinCase)
	for _, want := range []struct{ let, expr, typ string }{
		{"ifMixed", "if c { b } else { i }", "Int"},
		{"ifMixedRev", "if c { i } else { b }", "Int"},
		{"ifOne", "if c { b } else { b }", "Int"},
		{"ifLit", "if c { b } else { -345 }", "Int"},
		{"listMixed", "[b, i]", "[Int]"},
		{"listMixedRev", "[i, b]", "[Int]"},
		{"listLit", "[b, -345]", "[Int]"},
		{"listOpt", "[o, -345]", "[Int?]"},
		{"mapMixed", "{ \"a\": b, \"b\": i }", "{String: Int}"},
		{"matchMixed", "match c { true => b, false => i }", "Int"},
		{"coalMixed", "o ?? i", "Int"},
		{"coalLit", "o ?? -345", "Int"},
		{"minLit", "min(b, -345)", "Int"},
		{"maxMixed", "max(b, i)", "Int"},
		{"maxMixedRev", "max(i, b)", "Int"},
		{"clamped", "clamp(b, b, b)", "Int"},
		{"clamped", "clamp(clamp(b, b, b), (f ?? -345), i)", "Int"},
		{"floatOne", "if c { g } else { g }", "Float32"},
		{"floatMixed", "if c { g } else { h }", "Float"},
		{"floatList", "[g, g]", "[Float32]"},
		{"listsOne", "if c { u8s } else { u8t }", "[UInt8]"},
		{"listsLit", "[u8s, u8t]", "[[UInt8]]"},
		{"mapIf", "if c { m1 } else { m2 }", "{Int: Int}"},
		{"mapIfRev", "if c { m2 } else { m1 }", "{Int: Int}"},
		{"mapList", "[m1, m2]", "[{Int: Int}]"},
		{"mapListRev", "[m2, m1]", "[{Int: Int}]"},
		{"mapped", "u8s.map(v => v)", "[UInt8]"},
		{"summed", "[b, b2].sum()", "Int"},
		{"firstOr", "u8s.first()", "UInt8?"},
		{"firstOr", "u8s.first() ?? 300", "Int"},
		{"keysOf", "m1.keys()", "[UInt8]"},
		{"minIf", "min((if c { b } else { -345 }), b)", "Int"},
		{"concatOne", "u8s + u8t", "[UInt8]"},
		{"concatMixed", "u8t + ints", "[Int]"},
	} {
		e := exprIn(f, want.let, want.expr)
		if e == nil {
			t.Errorf("%s: no expression %q", want.let, want.expr)
			continue
		}
		typ := "<nil>"
		if ty := info.Types[e]; ty != nil {
			typ = ty.String()
		}
		if typ != want.typ {
			t.Errorf("%s: %s is %s, want %s", want.let, want.expr, typ, want.typ)
		}
	}
}

// EVALUATION.md §4.1, TYPES.md §7.2 (DECISIONS 702): every joined value is held, and a var a join typed stores past the narrower width.
func TestSizedJoinValues(t *testing.T) {
	cases, err := golden.Load(sizedJoinCase)
	if err != nil || len(cases) != 1 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	fsys := shopFS{
		shopDir + "/" + projectFile: {Data: []byte(shopProject)},
		shopDir + "/" + builtFile:   &fstest.MapFile{Data: cases[0].Archive.Files[0].Data},
	}
	p, err := build.Open(fsys, "/"+shopDir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Test(context.Background(), []string{builtPackage}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := errorCodes(res.Static.List); len(got) != 0 {
		t.Fatalf("static errors %v, want none", got)
	}
	if len(res.Tests) != 1 {
		t.Fatalf("%d tests ran, want 1", len(res.Tests))
	}
	for _, f := range res.Tests[0].Failures {
		t.Errorf("%s: got %s, findings %v", f.Expect, f.Got, codesOf(f.Findings))
	}
}
