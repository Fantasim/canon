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
		{"concatenation", "local let x = u8s + [300]", nil},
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
		{"concatPast", "u8s + [300]", "[Int]"},
		{"clamped", "clamp(b, b, b)", "UInt8"},
		{"clamped", "clamp(clamp(b, b, b), (f ?? -345), i)", "Int"},
		{"firstOr", "u8s.first() ?? 300", "Int"},
		{"listsOne", "if c { u8s } else { u8t }", "[UInt8]"},
		{"listsLit", "[u8s, u8t]", "[[UInt8]]"},
		{"mapped", "u8s.map(v => v)", "[UInt8]"},
		{"concatOne", "u8s + u8t", "[UInt8]"},
		{"concatMixed", "u8t + ints", "[UInt8]"},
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
