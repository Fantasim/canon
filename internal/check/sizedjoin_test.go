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
	"local let u8s: [UInt8] = [1, 2]\n\n"

// TYPES.md §6.4, §7.2 (DECISIONS 704): a later literal past the width joins to Int; context, contains and an if's wider value keep E3201.
func TestSizedJoinFindings(t *testing.T) {
	e3201 := diag.E3201.Def().Code
	for _, tc := range []struct {
		name, let string
		want      []diag.Code
	}{
		{"min", "local let x = min(b, -345)", nil},
		{"max, the literal first", "local let x = max(300, b)", nil},
		{"coalesce", "local let x = o ?? -345", nil},
		{"if", "local let x = if c { b } else { -345 }", nil},
		{"clamp of a clamp", "local let x = clamp(clamp(b, b, b), (f ?? -345), i)", nil},
		{"list literal", "local let x = [b, -345]", nil},
		{"map value", "local let x = { \"a\": b, \"b\": -345 }", nil},
		{"optional", "local let x = [o, -345]", nil},
		{"match", "local let x = match c { true => b, false => -345 }", nil},
		{"concatenation keeps 0.4.0's finding", "local let x = u8s + [300]", []diag.Code{e3201}},
		{"concatenation keeps 0.4.0's finding under an expected type", "local let x: [UInt8] = u8s + [300]", []diag.Code{e3201}},
		{"concatenation of a literal list keeps 0.4.0's finding", "local let x = [b] + [300]", []diag.Code{e3201}},
		{"concatenation in a fn body keeps 0.4.0's finding", "local fn cat(xs: [UInt8]) -> [UInt8] {\n  return xs + [300]\n}", []diag.Code{e3201}},
		{"a literal past 64 bits keeps its finding at the width", "local let x = [b, 99999999999999999999]", []diag.Code{e3201}},
		{"each literal outside the width keeps its finding beside one past 64 bits", "local let x = [b, 300, 99999999999999999999]", []diag.Code{e3201, e3201}},
		{"an expected type keeps if's static finding, the literal not evaluated", "local let x: UInt8 = if c { 300 } else { b }", []diag.Code{e3201}},
		{"an expected return keeps match's static finding, never called", "local fn pick(d: Bool, v: UInt8) -> UInt8 {\n  return match d {\n    true => v\n    false => 300\n  }\n}", []diag.Code{e3201}},
		{"an expected return keeps ??'s static finding, never called", "local fn orBig(p: UInt8?) -> UInt8 {\n  return p ?? 300\n}", []diag.Code{e3201}},
		// A numeric built-in binds Int even under an expected type, so no literal is judged statically; the value is judged where it is
		// stored or returned: a let and a fn's return when evaluated, a translated fn's return by the generated code in every target.
		{"a built-in under an expected type binds Int: no static finding, a stored value that fits", "local let x: UInt8 = min(b, 300)", nil},
		{"a built-in under an expected type binds Int: the stored value is checked when evaluated", "local let x: UInt8 = max(300, b)", []diag.Code{e3201}},
		{"a built-in under an expected return binds Int: no static finding, never called", "local fn top(v: UInt8) -> UInt8 {\n  return max(300, v)\n}", nil},
		{"a built-in under an expected return binds Int: the return is checked when evaluated", "local fn top(v: UInt8) -> UInt8 {\n  return max(300, v)\n}\n\nlocal let x = top(b)", []diag.Code{e3201}},
		{"a branching argument before the sized one", "local let x = min((if c { b } else { -345 }), b)", nil},
		{"first of a sized list, then ??", "local let x = u8s.first() ?? 300", nil},
		{"list, Int first", "local let x = [i, b]", nil},
		{"if, sized first, a wider value taken", "local let x = if c { b } else { i }", []diag.Code{e3201}},
		{"an expected type", "local let x: UInt8 = if c { b } else { -345 }", []diag.Code{e3201}},
		{"an expected type through a binding", "local let x: UInt8 = min(b, -345)", []diag.Code{e3201}},
		{"an element of a sized list keeps its width", "local let x = u8s.contains(300)", []diag.Code{e3201}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errorCodes(buildOne(t, sizedJoinHead+tc.let+"\n").List); !slices.Equal(got, tc.want) {
				t.Errorf("%s: a build reports %v, want %v", tc.let, got, tc.want)
			}
		})
	}
}

// TYPES.md §6.4, §7.2, STDLIB.md §1.1 (DECISIONS 704): every join is typed as canon 0.4.0 typed it, Int past the width for a later literal.
func TestSizedJoinTypes(t *testing.T) {
	f, info := checkAcceptCase(t, sizedJoinCase)
	for _, want := range []struct{ let, expr, typ string }{
		{"steps", "levels.sortBy(l => l.index ?? 0).map(l => l.exp ?? 0)", "[UInt32]"},
		{"steps", "l.exp ?? 0", "UInt32"},
		{"buys", "items.map(x => x.buy ?? 0)", "[Int32]"},
		{"ifOne", "if c { b } else { b2 }", "UInt8"},
		{"ifLit", "if c { b } else { 5 }", "UInt8"},
		{"matchOne", "match c { true => b, false => b2 }", "UInt8"},
		{"minLit", "min(b, 5)", "UInt8"},
		{"coalLit", "o ?? 5", "UInt8"},
		{"listLit", "[b, 5]", "[UInt8]"},
		{"mapLit", "{ \"k\": b, \"j\": 5 }", "{String: UInt8}"},
		{"ifMixed", "if c { b } else { i }", "UInt8"},
		{"ifWider", "if c { s } else { b }", "UInt16"},
		{"matchMixed", "match c { true => b, false => i }", "UInt8"},
		{"listMixed", "[b, s]", "[UInt8]"},
		{"listMixedInt", "[b, i]", "[UInt8]"},
		{"listIntFirst", "[i, b]", "[Int]"},
		{"mapMixed", "{ \"a\": b, \"b\": i }", "{String: UInt8}"},
		{"coalMixed", "o ?? i", "UInt8"},
		{"minWider", "min(s, b)", "UInt16"},
		{"ifLead", "if c { 5 } else { b }", "Int"},
		{"listLead", "[5, b]", "[Int]"},
		{"minLead", "min(5, b)", "UInt8"},
		{"nested", "[[b], [s]]", "[[UInt8]]"},
		{"nestedRev", "[[s], [b]]", "[[UInt16]]"},
		{"minPast", "min(b, -345)", "Int"},
		{"coalPast", "o ?? -345", "Int"},
		{"listPast", "[b, 300]", "[Int]"},
		{"listOptPast", "[o, -345]", "[Int?]"},
		{"maxPast", "max(300, b)", "Int"},
		{"minIfPast", "min(b, if c { 300 } else { 1 })", "Int"},
		{"clamped", "clamp(b, b, b)", "UInt8"},
		{"clamped", "clamp(clamp(b, b, b), (f ?? -345), i)", "Int"},
		{"firstOr", "u8s.first() ?? 300", "Int"},
		{"listsOne", "if c { u8s } else { u8t }", "[UInt8]"},
		{"listsLit", "[u8s, u8t]", "[[UInt8]]"},
		{"mapped", "u8s.map(v => v)", "[UInt8]"},
		{"concatOne", "u8s + u8t", "[UInt8]"},
		{"concatMixed", "u8t + ints", "[UInt8]"},
		{"atMax", "[b, 255]", "[UInt8]"},
		{"pastMax", "[b, 256]", "[Int]"},
		{"atMin", "[n8, -128]", "[Int8]"},
		{"pastMin", "[n8, -129]", "[Int]"},
		{"atZero", "[b, 0]", "[UInt8]"},
		{"pastZero", "[b, -1]", "[Int]"},
		{"atMax64", "[u64, 9223372036854775807]", "[UInt64]"},
		{"floatOne", "if c { g } else { g }", "Float32"},
		{"floatMixed", "if c { g } else { h }", "Float"},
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

// EVALUATION.md §4.1, TYPES.md §7.2 (DECISIONS 704): every joined value is held, a literal past the width included.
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
