package check_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const mathCase = "testdata/accept/math_types.txtar"

// mathCall is the callee Info records for one built-in call of one let: its name, its row
// (Callee.Overload) and its result type.
type mathCall struct {
	let, expr, name string
	overload        int
	result          string
}

// powCalls are pow's calls in accept/math_types.txtar, by position and by name, with the row
// each chooses: row 0 is pow(x: Float, y: Float), row 1 pow(x: Float, y: Int).
var powCalls = []mathCall{
	{"pFN", "pow(f, n)", "pow", 1, "Float"},
	{"pFL", "pow(f, 2)", "pow", 1, "Float"},
	{"pFNeg", "pow(f, -2)", "pow", 1, "Float"},
	{"pFF", "pow(f, f)", "pow", 0, "Float"},
	{"pFFL", "pow(f, 2.0)", "pow", 0, "Float"},
	{"pF32", "pow(f, r.a)", "pow", 0, "Float"},
	{"pFArithInt", "pow(f, 2 + 1)", "pow", 1, "Float"},
	{"pFArithFloat", "pow(f, 2 * 1.5)", "pow", 0, "Float"},
	{"pFIfVar", "pow(f, if c { 1 } else { n })", "pow", 1, "Float"},
	{"pFIfLits", "pow(f, if c { 1 } else { 2 })", "pow", 1, "Float"},
	{"pFIfMixedLits", "pow(f, if c { 1 } else { 2.5 })", "pow", 0, "Float"},
	{"pFIfFloat", "pow(f, if c { f } else { 2 })", "pow", 0, "Float"},
	{"pFI8", "pow(f, i8)", "pow", 1, "Float"},
	{"pFU64", "pow(f, u64)", "pow", 1, "Float"},
	{"pFCoalesce", "pow(f, o ?? 2)", "pow", 1, "Float"},
	{"pFRefined", "pow(f, span)", "pow", 1, "Float"},
	{"p32N", "pow(r.a, n)", "pow", 1, "Float"},
	{"p32L", "pow(r.a, 2)", "pow", 1, "Float"},
	{"p32F", "pow(r.a, 2.0)", "pow", 0, "Float"},
	{"p32W", "pow(r.a, r.w)", "pow", 0, "Float"},
	{"pLN", "pow(2, n)", "pow", 1, "Float"},
	{"pLL", "pow(2, 3)", "pow", 1, "Float"},
	{"pLF", "pow(2, 0.5)", "pow", 0, "Float"},
	{"pLNeg", "pow(2.0, -1)", "pow", 1, "Float"},
	{"pArithN", "pow(1.5 * 2, n)", "pow", 1, "Float"},
	{"pNamed", "pow(y: n, x: f)", "pow", 1, "Float"},
	{"pNamedF", "pow(y: 2.0, x: f)", "pow", 0, "Float"},
	{"pNamedL", "pow(y: 2, x: 2)", "pow", 1, "Float"},
}

// powArgs are the widths and conversions of pow's arguments: the exponent keeps its own type
// (an integer literal is an Int, never converted to Float), x takes Float (an integer literal
// through IntLitToFloat, a Float32 widened exactly).
var powArgs = []float32Fact{
	{"pFN", "n", "Int", ""},
	{"pFL", "2", "Int", ""},
	{"pFNeg", "-2", "Int", ""},
	{"pFFL", "2.0", "Float", ""},
	{"pF32", "r.a", "Float32", "FloatWiden"},
	{"pFArithInt", "2 + 1", "Int", ""},
	{"pFArithFloat", "2 * 1.5", "Float", ""},
	{"pFIfVar", "if c { 1 } else { n }", "Int", ""},
	{"pFIfLits", "if c { 1 } else { 2 }", "Int", ""},
	{"pFIfMixedLits", "if c { 1 } else { 2.5 }", "Float", ""},
	{"pFIfFloat", "if c { f } else { 2 }", "Float", ""},
	{"pFIfFloat", "2", "Int", "IntLitToFloat"},
	{"pFCoalesce", "o ?? 2", "Int", ""},
	{"p32N", "r.a", "Float32", "FloatWiden"},
	{"p32N", "n", "Int", ""},
	{"p32L", "2", "Int", ""},
	{"p32W", "r.w", "Float32", "FloatWiden"},
	{"pLN", "2", "Int", "IntLitToFloat"},
	{"pLL", "2", "Int", "IntLitToFloat"},
	{"pLL", "3", "Int", ""},
	{"pLNeg", "-1", "Int", ""},
	{"pArithN", "1.5 * 2", "Float", ""},
	{"pNamed", "n", "Int", ""},
	{"pNamedL", "2", "Int", ""},
}

// bitCalls are the six bit rows of STDLIB.md §2.5 in accept/math_types.txtar.
var bitCalls = []mathCall{
	{"bAnd", "bitAnd(n, 255)", "bitAnd", 0, "Int"},
	{"bOr3", "bitOr(n, i8, u64)", "bitOr", 0, "Int"},
	{"bXor", "bitXor(1, 2)", "bitXor", 0, "Int"},
	{"bNot", "bitNot(i8)", "bitNot", 0, "Int"},
	{"bNotNeg", "bitNot(-1)", "bitNot", 0, "Int"},
	{"sLeft", "shiftLeft(1, 63)", "shiftLeft", 0, "Int"},
	{"sRight", "shiftRight(n, span)", "shiftRight", 0, "Int"},
	{"sZero", "shiftRight(-1, 0)", "shiftRight", 0, "Int"},
	{"sVar", "shiftLeft(n, n)", "shiftLeft", 0, "Int"},
	{"sParen", "shiftLeft(1, (63))", "shiftLeft", 0, "Int"},
	{"sNegNeg", "shiftLeft(1, -(-3))", "shiftLeft", 0, "Int"},
	{"sNamed", "shiftLeft(n: 3, x: 1)", "shiftLeft", 0, "Int"},
	{"stored", "bitAnd(n, 255)", "bitAnd", 0, "Int"},
	{"nested", "bitOr(shiftLeft(bitAnd(n, 15), 4), bitNot(0))", "bitOr", 0, "Int"},
}

// bitArgs: every integer type is Int in expressions (TYPES.md §7.2), so a sized argument needs no conversion.
var bitArgs = []float32Fact{
	{"bOr3", "i8", "Int8", ""},
	{"bOr3", "u64", "UInt64", ""},
	{"bNot", "i8", "Int8", ""},
	{"sRight", "span", "Int(0..=63)", ""},
}

// TYPES.md §12.2, STDLIB.md §2.2: pow's row is the static type of y's, an integer type or literal the Int row, a float the Float row, never row 0 by default for pow(f, 2) (DECISIONS 532).
func TestPowRowChoice(t *testing.T) {
	f, info := checkMathCase(t)
	checkCalls(t, f, info, powCalls)
	checkFacts(t, f, info, powArgs)
}

// powXs are pow's x arguments of the matrix: a Float, a Float32, an Int variable (E3311 whatever
// the row), an integer literal and literal arithmetic.
var powXs = []struct {
	text    string
	finding diag.Code
}{
	{"f", ""}, {"r.a", ""}, {"n", diag.E3311.Def().Code}, {"2", ""}, {"2 * 1.5", ""},
}

// powYs are pow's y arguments of the matrix with the row each chooses (-1: no row, its finding).
var powYs = []struct {
	text     string
	overload int
	finding  diag.Code
}{
	{"n", 1, ""}, {"i8", 1, ""}, {"2", 1, ""}, {"-2", 1, ""}, {"(3)", 1, ""}, {"2 + 1", 1, ""},
	{"if c { 1 } else { 2 }", 1, ""}, {"if c { n } else { 2 }", 1, ""}, {"o ?? 2", 1, ""},
	{"f", 0, ""}, {"2.0", 0, ""}, {"-0.5", 0, ""}, {"r.a", 0, ""}, {"2 * 1.5", 0, ""},
	{"if c { 1 } else { 2.5 }", 0, ""}, {"if c { f } else { 2 }", 0, ""}, {"if c { r.a } else { f }", 0, ""},
	{"if c { n } else { 2.5 }", 0, diag.E3308.Def().Code}, {"o", 1, diag.E3403.Def().Code},
	{"s", 0, diag.E3002.Def().Code}, {"none", 0, diag.E3403.Def().Code},
}

// STDLIB.md §2.2, TYPES.md §12.2: each x of powXs with each y of powYs takes y's row and reports only its arguments' own findings (DECISIONS 532).
func TestPowMatrix(t *testing.T) {
	var src strings.Builder
	src.WriteString(powMatrixHead)
	for i, x := range powXs {
		for j, y := range powYs {
			fmt.Fprintf(&src, "\nlocal let m%d_%d = pow(%s, %s)\n", i, j, x.text, y.text)
		}
	}
	f, info, found := checkMathSource(t, src.String())
	for i, x := range powXs {
		for j, y := range powYs {
			name := fmt.Sprintf("m%d_%d", i, j)
			call, _ := exprIn(f, name, fmt.Sprintf("pow(%s, %s)", x.text, y.text)).(*syntax.CallExpr)
			c := info.Calls[call]
			if c == nil || c.Overload != y.overload || info.Types[call] == nil || info.Types[call].String() != "Float" {
				t.Errorf("pow(%s, %s): callee %+v type %v, want row %d Float", x.text, y.text, c, info.Types[call], y.overload)
			}
			want := slices.DeleteFunc([]diag.Code{x.finding, y.finding}, func(c diag.Code) bool { return c == "" })
			if got := found[name]; !slices.Equal(got, want) {
				t.Errorf("pow(%s, %s): findings %v, want %v", x.text, y.text, got, want)
			}
		}
	}
}

const powMatrixHead = `package a

local record R {
  a: Float32
}

local let r: R = { a: 0.5 }

local let f: Float = 1.5

local let n: Int = 3

local let i8: Int8 = 3

local let o: Int? = 3

local let s: String = "x"

local let c: Bool = true
`

// checkMathSource checks one file of package a and returns it, its Info, and the codes reported in
// each top-level let, in source order.
func checkMathSource(t *testing.T, text string) (*syntax.File, *check.Info, map[string][]diag.Code) {
	t.Helper()
	fs := &source.FileSet{}
	parse := diag.NewBag(fs, "")
	src, err := fs.Add("a/a.canon", "/a/a.canon", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	f := syntax.Parse(src, syntax.FileSource, parse)
	bags := check.Bags{}
	prog := check.Check(context.Background(), exampleProject(), []*syntax.File{f}, bags, literalFolder{})
	var all []diag.Finding
	for _, b := range bags {
		all = append(all, b.Findings()...)
	}
	found := map[string][]diag.Code{}
	for _, d := range f.Decls {
		if l, ok := d.(*syntax.LetDecl); ok {
			found[l.Name.Name] = codesIn(all, f.Span(l))
		}
	}
	return f, prog.Info, found
}

// codesIn are the codes of the findings that start inside s, in their order.
func codesIn(all []diag.Finding, s source.Span) []diag.Code {
	var out []diag.Code
	for _, fd := range all {
		if fd.Span.File == s.File && s.Start <= fd.Span.Start && fd.Span.Start < s.End {
			out = append(out, fd.Code)
		}
	}
	return out
}

// STDLIB.md §2.5: the six bit functions take Int arguments of any width and return an Int (DECISIONS 537).
func TestBitTyping(t *testing.T) {
	f, info := checkMathCase(t)
	checkCalls(t, f, info, bitCalls)
	checkFacts(t, f, info, bitArgs)
}

// checkCalls compares each call's Callee and result type with want.
func checkCalls(t *testing.T, f *syntax.File, info *check.Info, want []mathCall) {
	t.Helper()
	for _, tc := range want {
		call, _ := exprIn(f, tc.let, tc.expr).(*syntax.CallExpr)
		if call == nil {
			t.Errorf("%s: no call %q", tc.let, tc.expr)
			continue
		}
		c := info.Calls[call]
		if c == nil || c.Kind != check.CalleeBuiltin || c.Builtin != tc.name || c.Overload != tc.overload {
			t.Errorf("%s: callee %+v, want Builtin %s#%d", tc.expr, c, tc.name, tc.overload)
		}
		if ty := info.Types[call]; ty == nil || ty.String() != tc.result {
			t.Errorf("%s: type %v, want %s", tc.expr, ty, tc.result)
		}
	}
}

// checkFacts compares each expression's type and conversion with want.
func checkFacts(t *testing.T, f *syntax.File, info *check.Info, want []float32Fact) {
	t.Helper()
	for _, w := range want {
		e := exprIn(f, w.let, w.expr)
		if e == nil {
			t.Errorf("%s: no expression %q", w.let, w.expr)
			continue
		}
		typ, conv := "<nil>", convKinds(info.Conv[e])
		if ty := info.Types[e]; ty != nil {
			typ = ty.String()
		}
		if typ != w.typ || conv != w.conv {
			t.Errorf("%s: %s is %s %s, want %s %s", w.let, w.expr, typ, conv, w.typ, w.conv)
		}
	}
}

// checkMathCase checks the accept case and returns its file and Info.
func checkMathCase(t *testing.T) (*syntax.File, *check.Info) {
	t.Helper()
	cases, err := golden.Load(mathCase)
	if err != nil {
		t.Fatal(err)
	}
	fs := &source.FileSet{}
	parse := diag.NewBag(fs, "")
	data := cases[0].Archive.Files[0]
	src, err := fs.Add(data.Name, "/"+data.Name, data.Data)
	if err != nil {
		t.Fatal(err)
	}
	f := syntax.Parse(src, syntax.FileSource, parse)
	prog := check.Check(context.Background(), exampleProject(), []*syntax.File{f}, check.Bags{}, literalFolder{})
	return f, prog.Info
}
