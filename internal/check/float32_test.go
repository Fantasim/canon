package check_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const float32Case = "testdata/accept/float32_types.txtar"

// float32Fact is what Info records for one expression of one let: its type and its conversion,
// written Kind or Kind/InnerKind, empty for none.
type float32Fact struct {
	let, expr, typ, conv string
}

// float32Facts are the widths of accept/float32_types.txtar (DECISIONS 534, 535).
var float32Facts = []float32Fact{
	{"add", "r.a + r.b", "Float32", ""},
	{"mixed", "r.a + f", "Float", ""},
	{"mixed", "r.a", "Float32", ""},
	{"neg", "-r.a", "Float32", ""},
	{"eqLit", "0.1", "Float32", ""},
	{"joinLit", "if c { r.a } else { 0.5 }", "Float32", ""},
	{"joinLit", "0.5", "Float32", ""},
	{"joinMixed", "if c { r.a } else { f }", "Float", ""},
	{"joinMixed", "r.a", "Float32", "FloatWiden"},
	{"minMixed", "min(r.a, f)", "Float", ""},
	{"minMixed", "r.a", "Float32", "FloatWiden"},
	{"minMixed", "f", "Float", ""},
	{"minLit", "min(r.a, 0.5)", "Float32", ""},
	{"minLit", "0.5", "Float32", ""},
	{"clamped", "clamp(r.a, 0.0, 1.0)", "Float32", ""},
	{"clamped", "1.0", "Float32", ""},
	{"conv32", "Float32(n)", "Float32", ""},
	{"conv32Lit", "Float32(0.1)", "Float32", ""},
	{"conv32Lit", "0.1", "Float32", ""},
	{"widen", "Float(r.a)", "Float", ""},
	{"widen", "r.a", "Float32", "FloatWiden"},
	{"lists", "[r.a] + [f]", "[Float]", ""},
	{"lists", "[r.a]", "[Float32]", "Elements/FloatWiden"},
	{"lists", "f", "Float", ""},
	{"litList", "[r.a] + [0.1]", "[Float32]", ""},
	{"litList", "0.1", "Float32", ""},
	{"eqLists", "f", "Float", ""},
	{"eqLists", "[f]", "[Float]", ""},
	{"eqListsRev", "r.a", "Float32", ""},
	{"eqListsRev", "[r.a]", "[Float32]", ""},
	{"eqMaps", "f", "Float", ""},
	{"eqMapsRev", "r.a", "Float32", ""},
	{"nestedEq", "[[f]]", "[[Float]]", ""},
	{"nestedEq", "f", "Float", ""},
	{"nestedEqRev", "[[r.a]]", "[[Float32]]", ""},
	{"nestedEqRev", "r.a", "Float32", ""},
	{"optional", "[f]", "[Float?]", ""},
	{"optional", "f", "Float", "Wrap"},
	{"enumKeyed", "{ x: f }", "{a.Letter: Float}", ""},
	{"enumKeyed", "f", "Float", ""},
	{"intKeyed", "{ 1: f }", "{Int: Float}", ""},
	{"intKeyed", "f", "Float", ""},
	{"parenKey", "{ (s): f }", "{String: Float}", ""},
	{"parenKey", "f", "Float", ""},
	{"refKeyed", "{ ruby: f }", "{ref a.gems: Float}", ""},
	{"refKeyed", "f", "Float", ""},
	{"mixedElems", "[r.a, f]", "[Float]", ""},
	{"mixedElems", "r.a", "Float32", "FloatWiden"},
	{"mixedElems", "f", "Float", ""},
	{"brIf", "if c { f } else { f }", "Float", ""},
	{"brIf", "f", "Float", ""},
	{"brIfRev", "f", "Float", ""},
	{"brCoalesce", "fo ?? f", "Float", ""},
	{"brCoalesce", "f", "Float", ""},
	{"brCoalesceRev", "f", "Float", ""},
	{"brMatch", "match c { true => f, false => f }", "Float", ""},
	{"brMatch", "f", "Float", ""},
	{"brMatchRev", "f", "Float", ""},
	{"brMixed", "if c { f } else { 0.5 }", "Float", ""},
	{"brMixed", "f", "Float", ""},
	{"brMixed", "0.5", "Float", ""},
	{"bindLit", "min(r.a, if c { f } else { 0.1 })", "Float", ""},
	{"bindLit", "if c { f } else { 0.1 }", "Float", ""},
	{"bindLit", "0.1", "Float", ""},
	{"bindLit", "r.a", "Float32", "FloatWiden"},
	{"bindLitRev", "min(if c { f } else { 0.1 }, r.a)", "Float", ""},
	{"bindLitRev", "0.1", "Float", ""},
	{"brSibling", "[r.a] + [if c { f } else { 0.1 }]", "[Float]", ""},
	{"brSibling", "0.1", "Float", ""},
	{"litSibling", "[r.a] + [0.1, f]", "[Float]", ""},
	{"litSibling", "0.1", "Float", ""},
	{"litSibling32", "0.1", "Float32", ""},
	{"litSibling32", "[0.1, r.a]", "[Float32]", ""},
	{"litSibling64", "0.1", "Float32", ""},
	{"litSibling64", "[0.1, r.a]", "[Float32]", ""},
	{"litNested", "[[0.1], [f]]", "[[Float]]", ""},
	{"litNested", "0.1", "Float", ""},
	{"bigMirror", "1e39", "Float", ""},
	{"bigBinding", "1e39", "Float", ""},
	{"bigBinding", "min(r.a, if c { f } else { 1e39 })", "Float", ""},
	{"fitNarrow", "1.00000001", "Float32", ""},
	{"arithSibling", "1.0 / 3.0", "Float", ""},
	{"arithSibling", "3.0", "Float", ""},
	{"arithSibling", "[r.a] + [1.0 / 3.0, f]", "[Float]", ""},
	{"arithAll", "1.0 / 3.0", "Float32", ""},
	{"arithAll", "[r.a] + [1.0 / 3.0]", "[Float32]", ""},
	{"arithBinding", "1.0 / 3.0", "Float", ""},
	{"arithBinding", "min(r.a, if c { f } else { 1.0 / 3.0 })", "Float", ""},
	{"arithBindingAll", "1.0 / 3.0", "Float32", ""},
	{"arithBindingAll", "min(r.a, if c { 0.5 } else { 1.0 / 3.0 })", "Float32", ""},
	{"noneLit", "none ?? 0.1", "Float32", ""},
	{"noneLit", "0.1", "Float32", ""},
	{"ctxNone32", "o ?? none", "Float32", "Wrap"},
	{"brMixedRev", "0.5", "Float", ""},
	{"brConcat", "[r.a] + [if c { f } else { f }]", "[Float]", ""},
	{"brConcat", "f", "Float", ""},
	{"brConcatRev", "[if c { f } else { f }] + [r.a]", "[Float]", ""},
	{"brNestedIf", "if c { f } else { f }", "Float", ""},
	{"brNestedIf", "f", "Float", ""},
	{"brNestedIfRev", "f", "Float", ""},
	{"brNestedCoalesce", "fo ?? f", "Float", ""},
	{"brNestedCoalesce", "f", "Float", ""},
	{"brNestedCoalesceRev", "f", "Float", ""},
	{"brLiteral", "if c { 0.1 } else { 0.2 }", "Float32", ""},
	{"brLiteral", "0.1", "Float32", ""},
	{"brLiteralRev", "0.1", "Float", ""},
	{"brInList", "if c { f } else { f }", "Float", ""},
	{"brInList", "f", "Float", ""},
	{"brInListRev", "f", "Float", ""},
	{"brInMap", "if c { f } else { f }", "Float", ""},
	{"brInMap", "f", "Float", ""},
	{"brInMapRev", "f", "Float", ""},
	{"minIf", "min(r.a, if c { f } else { 0.5 })", "Float", ""},
	{"minIf", "r.a", "Float32", "FloatWiden"},
	{"minIf", "f", "Float", ""},
	{"minIfLit", "min(f, if c { 0 } else { 1 })", "Float", ""},
	{"minIfLit32", "min(r.a, if c { 0.25 } else { 1 })", "Float32", ""},
	{"minIfLit32", "0.25", "Float32", ""},
	{"negJoin", "if c { r.b } else { -(0.5) }", "Float32", ""},
	{"negJoin", "-(0.5)", "Float32", ""},
	{"negJoin", "0.5", "Float32", ""},
	{"named32", "Float32(x: 1.5)", "Float32", ""},
	{"named32", "1.5", "Float32", ""},
	{"named64", "Float(x: 1.5)", "Float", ""},
	{"names", "xs + ys", "[Float]", ""},
	{"names", "xs", "[Float32]", "Elements/FloatWiden"},
	{"names", "ys", "[Float]", ""},
	{"has", "0.1", "Float32", ""},
	{"member", "f", "Float", "Wrap/FloatRound"},
	{"coalesced", "o ?? 0.5", "Float32", ""},
	{"coalesced", "0.5", "Float32", ""},
	{"divLit", "1.0 / 3.0", "Float32", ""},
	{"divLit", "3.0", "Float32", ""},
	{"nested", "r.a * (1.0 / 3.0)", "Float32", ""},
	{"nested", "1.0 / 3.0", "Float32", ""},
	{"constMul", "r.a * k", "Float", ""},
	{"constMul", "k", "Float", ""},
	{"intLit", "r.a * 3", "Float32", ""},
	{"intLit", "3", "Int", "IntLitToFloat"},
	{"copied", "r.a", "Float32", "FloatWiden"},
	{"rounded", "f", "Float", "FloatRound"},
	{"root", "sqrt(r.a)", "Float32", ""},
	{"rootInt", "sqrt(2)", "Float", ""},
	{"ints", "min(1, 2)", "Int", ""},
	{"total", "[r.a, r.b].sum()", "Float32", ""},
	{"magnitude", "abs(r.a)", "Float32", ""},
	{"power", "pow(r.a, 2.0)", "Float", ""},
	{"power", "r.a", "Float32", "FloatWiden"},
	{"floored", "r.a", "Float32", "FloatWiden"},
	{"bounded", "0.1", "Float32", ""},
	{"half", "0.05", "Float32", ""},
}

// TYPES.md §5.3, §6.2, §6.4, §7.1, §7.3; STDLIB.md §1.1, §2.1, §2.2: Info holds widths and width conversions (DECISIONS 534, 572).
func TestFloat32Widths(t *testing.T) {
	f, info := checkFloat32Case(t)
	for _, want := range float32Facts {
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

// STDLIB.md §1, §2.1: Float32(x) is a conversion callee, its Int row for an Int, its Float row for a float, by position or by name (DECISIONS 534).
func TestFloat32Callee(t *testing.T) {
	f, info := checkFloat32Case(t)
	for _, tc := range []struct {
		let, expr, name string
		overload        int
	}{
		{"conv32", "Float32(n)", "Float32", 0},
		{"conv32Lit", "Float32(0.1)", "Float32", 1},
		{"named32", "Float32(x: 1.5)", "Float32", 1},
		{"named64", "Float(x: 1.5)", "Float", 1},
	} {
		call, _ := exprIn(f, tc.let, tc.expr).(*syntax.CallExpr)
		c := info.Calls[call]
		if c == nil || c.Kind != check.CalleeConvert || c.Builtin != tc.name || c.Overload != tc.overload {
			t.Errorf("%s: callee %+v, want Convert %s#%d", tc.expr, c, tc.name, tc.overload)
		}
	}
}

// TYPES.md §7.4: a Float32 refinement's bounds are binary32 constants whose text keeps the binary32 digits written (DECISIONS 535).
func TestFloat32BoundText(t *testing.T) {
	f, info := checkFloat32Case(t)
	want := map[string]string{"bounded": "Float32(..=0.1)", "half": "Float32(0..=0.05)", "unit": "a.Unit(..=0.1)"}
	for _, d := range f.Decls {
		l, ok := d.(*syntax.LetDecl)
		if !ok || want[l.Name.Name] == "" {
			continue
		}
		if got := info.TypeExprs[l.Type]; got == nil || got.String() != want[l.Name.Name] {
			t.Errorf("%s: type text %v, want %s", l.Name.Name, got, want[l.Name.Name])
		}
		delete(want, l.Name.Name)
	}
	if len(want) > 0 {
		t.Errorf("lets not found: %v", want)
	}
}

// checkFloat32Case checks the accept case and returns its file and Info.
func checkFloat32Case(t *testing.T) (*syntax.File, *check.Info) {
	t.Helper()
	cases, err := golden.Load(float32Case, golden.Expected(findingsFile))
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

// exprIn is the first expression, in source order, of the value of let name written text.
func exprIn(f *syntax.File, name, text string) syntax.Expr {
	var found syntax.Expr
	for _, d := range f.Decls {
		l, ok := d.(*syntax.LetDecl)
		if !ok || l.Name.Name != name {
			continue
		}
		syntax.Inspect(l.Value, func(n syntax.Node) bool {
			e, isExpr := n.(syntax.Expr)
			if found == nil && isExpr && strings.TrimSpace(writtenText(f, n)) == text {
				found = syntax.Unparen(e)
			}
			return found == nil
		})
	}
	return found
}

func writtenText(f *syntax.File, n syntax.Node) string {
	s := f.Span(n)
	return string(f.Src.Content[s.Start:s.End])
}

// convKinds is a conversion's kind, then its inner one's.
func convKinds(c *check.Conversion) string {
	if c == nil {
		return ""
	}
	if c.Inner != nil {
		return c.Kind.String() + "/" + c.Inner.Kind.String()
	}
	return c.Kind.String()
}
