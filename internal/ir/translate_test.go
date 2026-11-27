package ir_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/types"
)

const bodiesFile = "bodies.txt"

// CONFORMANCE.md §2.2, §2.3, §7.2 (CODEGEN.md §2.5 T3): each case's translated fns get the portable body and the reads of self gen/go and gen/cpp translate, every export fn its source file and declaration rank; the findings follow (none but the case's own).
func TestTranslatedBodies(t *testing.T) {
	golden.Run(t, "testdata/translate/*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		w := newWorld(t)
		for _, f := range c.Archive.Files {
			if f.Name != bodiesFile {
				w.add(t, f.Name, f.Data)
			}
		}
		w.calls = w.fixtureCalls
		var b strings.Builder
		for _, p := range w.build(t) {
			dumpFns(&b, p)
			convertsChangeWidth(t, p)
			keyGetsClosed(t, p)
			coalescesShaped(t, p)
			unwrapsTyped(t, p, map[string][]string{})
		}
		b.WriteString(w.findings(t))
		return []byte(b.String())
	}, golden.Expected(bodiesFile))
}

// exportFns are p's export fns: each class's methods, then the package fns.
func exportFns(p *ir.Package) []*ir.ExportFn {
	var fns []*ir.ExportFn
	for _, ty := range p.Types {
		switch x := ty.(type) {
		case *ir.Record:
			fns = append(fns, x.Methods...)
		case *ir.Variant:
			for _, c := range x.Cases {
				fns = append(fns, c.Methods...)
			}
		}
	}
	return append(fns, p.Fns...)
}

// coalescesShaped is DECISIONS 320, 525 (D-OPTPARAM)'s Coalesce as every generator reads it: its fallback is optional exactly when the Coalesce is, never wrapped to an optional the Coalesce is not.
func coalescesShaped(t *testing.T, p *ir.Package) {
	t.Helper()
	for _, fn := range exportFns(p) {
		ir.Inspect(fn.Body, func(n ir.PExpr) bool {
			if c, ok := n.(*ir.Coalesce); ok {
				to, from := c.T, c.Y.Type()
				if (to.Kind == types.Optional) != (from.Kind == types.Optional) {
					t.Errorf("%s: Coalesce of %s has a fallback of %s", fn.Name, typeText(&to), typeText(&from))
				}
			}
			return true
		})
	}
}

// keyGetsClosed is DECISIONS 531 (D-KEYREAD)'s KeyGet: its optional never escapes as a value, so each one is the X of a Coalesce, or the Value of the Let binding such an X whose present value changes float width (If(IsNone(x), y, Convert(Unwrap(x)))).
func keyGetsClosed(t *testing.T, p *ir.Package) {
	t.Helper()
	for _, fn := range exportFns(p) {
		closed := map[ir.PExpr]bool{}
		ir.Inspect(fn.Body, func(n ir.PExpr) bool {
			switch x := n.(type) {
			case *ir.Coalesce:
				closed[x.X] = true
			case *ir.Let:
				if body, isIf := x.Body.(*ir.If); isIf {
					_, tested := body.Cond.(*ir.IsNone)
					closed[x.Value] = tested
				}
			}
			return true
		})
		ir.Inspect(fn.Body, func(n ir.PExpr) bool {
			if k, isKey := n.(*ir.KeyRead); isKey && k.Form == ir.KeyGet && !closed[n] {
				t.Errorf("%s: a key read by get stands outside the ?? closing it", fn.Name)
			}
			return true
		})
	}
}

// convertsChangeWidth is DECISIONS 534 (D-F32ARITH)'s Convert: every one changes a float's width, and neither side is optional.
func convertsChangeWidth(t *testing.T, p *ir.Package) {
	t.Helper()
	for _, fn := range exportFns(p) {
		ir.Inspect(fn.Body, func(n ir.PExpr) bool {
			if c, ok := n.(*ir.Convert); ok {
				to, from := c.T, c.X.Type()
				if to.Kind != types.Float || from.Kind != types.Float || to.Bits == from.Bits {
					t.Errorf("%s: Convert from %s to %s changes no float width", fn.Name, typeText(&from), typeText(&to))
				}
			}
			return true
		})
	}
}

// ownedFn is an export fn with the name messages give it.
type ownedFn struct {
	label string
	fn    *ir.ExportFn
}

// dumpFns prints p's export fns in declaration order (Order), with each translated one's reads and body.
func dumpFns(b *strings.Builder, p *ir.Package) {
	var fns []ownedFn
	for _, ty := range p.Types {
		switch x := ty.(type) {
		case *ir.Record:
			fns = appendOwned(fns, x.Name+".", x.Methods)
		case *ir.Variant:
			for _, c := range x.Cases {
				fns = appendOwned(fns, x.Name+"."+c.Name+".", c.Methods)
			}
		}
	}
	fns = appendOwned(fns, "", p.Fns)
	slices.SortFunc(fns, func(a, b ownedFn) int { return cmp.Compare(a.fn.Order, b.fn.Order) })
	fmt.Fprintf(b, "package %s dir=%s\n", p.Name, p.Dir)
	for _, f := range fns {
		fmt.Fprintf(b, "fn %s file=%s order=%d kind=%s\n", f.label, f.fn.File, f.fn.Order, kindNames[f.fn.Kind])
		for i, r := range f.fn.Reads {
			fmt.Fprintf(b, "  read %d %s %v %s opt=%v%s\n", i, r.Name, r.Path, typeText(&r.Type), r.Optional, readRoot(r))
		}
		dumpParams(b, f.fn)
		dumpColumns(b, f.fn)
		if f.fn.Kind == ir.FnTranslated {
			fmt.Fprintf(b, "  body %s\n", pexprText(f.fn.Body, "  "))
		}
	}
}

// readRoot is a read's root when it is a structured parameter, and its presence mark (DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM)); "" for a value read of self, the line every earlier case holds.
func readRoot(r *ir.Read) string {
	out := ""
	if i, ok := r.Root(); ok {
		out += fmt.Sprintf(" param=%d", i)
	}
	if r.Presence {
		out += " presence"
	}
	return out
}

// dumpParams prints a translated fn's parameters that are no scalar, whose types its body may never show: optionals, lists and structured parameters (DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM)).
func dumpParams(b *strings.Builder, fn *ir.ExportFn) {
	if fn.Kind != ir.FnTranslated {
		return
	}
	for i, p := range fn.Params {
		switch p.Type.Kind {
		case types.Optional, types.List, types.Record, types.Variant:
			fmt.Fprintf(b, "  param %d %s %s\n", i, p.Name, typeText(&p.Type))
		}
	}
}

// dumpColumns prints the expected-value columns of a translated fn whose result is optional or a record, the one sequence plans, generators and conform walk (DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC)); a scalar result's one `want` column, the line every earlier case would hold, is not printed.
func dumpColumns(b *strings.Builder, fn *ir.ExportFn) {
	if fn.Kind != ir.FnTranslated || fn.Body == nil || fn.Result.Kind != types.Optional && fn.Result.Kind != types.Record {
		return
	}
	for _, c := range ir.ResultColumns(fn) {
		fmt.Fprintf(b, "  column %s %v %s presence=%v opt=%v\n", c.Name, c.Path, typeText(&c.Type), c.Presence, c.Optional)
	}
}

func appendOwned(out []ownedFn, owner string, fns []*ir.ExportFn) []ownedFn {
	for _, fn := range fns {
		out = append(out, ownedFn{label: owner + fn.Name, fn: fn})
	}
	return out
}

var (
	opNames      = []string{"+", "-", "*", "/", "%", "neg", "not", "and", "or", "==", "!=", "<", "<=", ">", ">="}
	builtinNames = []string{"Float", "Int", "min", "max", "abs", "clamp", "floor", "ceil", "round", "Float32", "sqrt", "pow", "bitAnd", "bitOr", "bitXor", "bitNot", "shiftLeft", "shiftRight"}
	keyFormNames = []string{ir.KeyIndex: "at", ir.KeyGet: "get", ir.KeyHas: "has"}
)

// pexprText prints a body as an s-expression, each node with its type; `let` and `if` break lines.
func pexprText(n ir.PExpr, indent string) string {
	in := indent + "  "
	switch x := n.(type) {
	case nil:
		return "none"
	case *ir.Lit:
		return fmt.Sprintf("%s:%s", valueText(x.V), typeText(&x.T))
	case *ir.ParamRef:
		return fmt.Sprintf("param%d:%s", x.Index, typeText(&x.T))
	case *ir.ReadRef:
		return fmt.Sprintf("read%d:%s", x.Index, typeText(&x.T))
	case *ir.LocalRef:
		return fmt.Sprintf("%s:%s", x.Name, typeText(&x.T))
	case *ir.Unary:
		return fmt.Sprintf("(%s:%s %s)", opNames[x.Op], typeText(&x.T), pexprText(x.X, in))
	case *ir.Convert:
		return fmt.Sprintf("(convert:%s %s)", typeText(&x.T), pexprText(x.X, in))
	case *ir.Binary:
		return fmt.Sprintf("(%s:%s %s %s)", opNames[x.Op], typeText(&x.T), pexprText(x.X, in), pexprText(x.Y, in))
	case *ir.Call:
		return fmt.Sprintf("(%s:%s %s)", builtinNames[x.Fn], typeText(&x.T), listText(x.Args, in))
	case *ir.CallFn:
		return fmt.Sprintf("(call %s:%s %s)", x.Fn.Name, typeText(&x.T), listText(x.Args, in))
	case *ir.If:
		return fmt.Sprintf("(if:%s %s\n%sthen %s\n%selse %s)", typeText(&x.T), pexprText(x.Cond, in), in, pexprText(x.Then, in), in, pexprText(x.Else, in))
	case *ir.Let:
		return fmt.Sprintf("(let %s = %s\n%sin %s)", x.Name, pexprText(x.Value, in), in, pexprText(x.Body, in))
	case *ir.Template:
		return templateText(x, in)
	case *ir.Coalesce:
		return fmt.Sprintf("(??:%s %s %s)", typeText(&x.T), pexprText(x.X, in), pexprText(x.Y, in))
	case *ir.IsCase:
		return fmt.Sprintf("(is case%d %s)", x.Case, pexprText(x.X, in))
	case *ir.Match:
		return fmt.Sprintf("(match:%s %s%s)", typeText(&x.T), pexprText(x.X, in), armsText(x.Arms, in))
	case *ir.Block:
		return blockText(x, indent)
	}
	return structText(n, indent)
}

// templateText prints a template: each part's text, then its value and, after `:`, its format spec's fields as set (DECISIONS 539 (D-FPTEXT)).
func templateText(x *ir.Template, in string) string {
	parts := make([]string, 0, len(x.Parts))
	for _, p := range x.Parts {
		parts = append(parts, fmt.Sprintf("%q", p.Text))
		if p.X != nil {
			parts = append(parts, pexprText(p.X, in)+specText(p.Spec))
		}
	}
	return fmt.Sprintf("(template:%s %s)", typeText(&x.T), strings.Join(parts, " "))
}

// specText is a format spec's fields, each named when set, Decimals when not NoDecimals; "" without a spec.
func specText(s *ir.FormatSpec) string {
	if s == nil {
		return ""
	}
	var f []string
	for _, flag := range []struct {
		on   bool
		name string
	}{{s.Plus, "plus"}, {s.Comma, "comma"}, {s.Zero, "zero"}, {s.Hex, "hex"}, {s.Upper, "upper"}} {
		if flag.on {
			f = append(f, flag.name)
		}
	}
	if s.Width != 0 {
		f = append(f, fmt.Sprintf("width=%d", s.Width))
	}
	if s.Decimals != ir.NoDecimals {
		f = append(f, fmt.Sprintf("decimals=%d", s.Decimals))
	}
	return "{spec " + strings.Join(f, " ") + "}"
}

// structText prints the nodes of structured values (DECISIONS 524-527): optionals, lists and records; a record literal one field a line, `copy` marking a copy.
func structText(n ir.PExpr, indent string) string {
	in := indent + "  "
	switch x := n.(type) {
	case *ir.NoneLit:
		return fmt.Sprintf("none:%s", typeText(&x.T))
	case *ir.Wrap:
		return fmt.Sprintf("(wrap:%s %s)", typeText(&x.T), pexprText(x.X, in))
	case *ir.Unwrap:
		return fmt.Sprintf("(unwrap:%s %s)", typeText(&x.T), pexprText(x.X, in))
	case *ir.IsNone:
		return fmt.Sprintf("(isnone %s)", pexprText(x.X, in))
	case *ir.Index:
		return fmt.Sprintf("(index:%s %s %s)", typeText(&x.T), pexprText(x.X, in), pexprText(x.I, in))
	case *ir.Len:
		return fmt.Sprintf("(len:%s %s)", typeText(&x.T), pexprText(x.X, in))
	case *ir.KeyRead:
		return keyReadText(x, in)
	case *ir.RecordLit:
		head := "record"
		if x.Copy {
			head = "copy"
		}
		out := fmt.Sprintf("(%s:%s", head, typeText(&x.T))
		for _, f := range x.Fields {
			out += fmt.Sprintf("\n%sfield%d %s", in, f.Index, pexprText(f.X, in))
		}
		return out + ")"
	}
	return fmt.Sprintf("?%T", n)
}

// keyReadText prints a key read (DECISIONS 531 (D-KEYREAD)): its form, value, path from the element, helper and key.
func keyReadText(x *ir.KeyRead, indent string) string {
	path := make([]string, len(x.Path))
	for i, f := range x.Path {
		path[i] = f.Name
	}
	return fmt.Sprintf("(key%s:%s %s%v helper=%s %s)", keyFormNames[x.Form], typeText(&x.T), x.Value.Name, path, ir.KeyHelperName(x), pexprText(x.Key, indent))
}

// blockText prints a Block one statement a line, a branch's block indented under its `if`.
func blockText(b *ir.Block, indent string) string {
	if b == nil {
		return "none"
	}
	in := indent + "  "
	out := fmt.Sprintf("{:%s", typeText(&b.T))
	for _, st := range b.Stmts {
		out += "\n" + in + stmtText(st, in)
	}
	return out + "\n" + indent + "}"
}

// stmtText prints one statement; a written type that checks the stored value follows the name.
func stmtText(st ir.Stmt, in string) string {
	switch x := st.(type) {
	case *ir.LetStmt:
		return fmt.Sprintf("let %s%s = %s", x.Name, checkText(x.Check), pexprText(x.Value, in))
	case *ir.VarStmt:
		return fmt.Sprintf("var %s:%s%s = %s", x.Name, typeText(&x.T), checkText(x.Check), pexprText(x.Value, in))
	case *ir.AssignStmt:
		return fmt.Sprintf("%s:%s := %s", x.Name, typeText(&x.T), pexprText(x.Value, in))
	case *ir.IfStmt:
		return fmt.Sprintf("if %s then %s else %s", pexprText(x.Cond, in), blockText(x.Then, in), blockText(x.Else, in))
	case *ir.MatchStmt:
		return fmt.Sprintf("match %s%s", pexprText(x.X, in), armsText(x.Arms, in))
	case *ir.ForRange:
		return fmt.Sprintf("for %s in %s..%s inclusive=%v %s", x.Var, pexprText(x.Lo, in), pexprText(x.Hi, in), x.Inclusive, blockText(x.Body, in))
	case *ir.ForList:
		return fmt.Sprintf("for %s in %s %s", x.Var, pexprText(x.List, in), blockText(x.Body, in))
	case *ir.BreakStmt:
		return "break"
	case *ir.ContinueStmt:
		return "continue"
	case *ir.ReturnStmt:
		return fmt.Sprintf("return %s", pexprText(x.X, in))
	}
	return fmt.Sprintf("?%T", st)
}

// checkText is a let's or var's written type when it checks the stored value, "" otherwise.
func checkText(t *ir.TypeRef) string {
	if t == nil {
		return ""
	}
	return " check " + typeText(t)
}

// armsText prints a match's arms one a line: `default`, or the member or case indexes it covers;
// a match without default ends with the E8304 one.
func armsText(arms []*ir.MatchArm, indent string) string {
	in := indent + "  "
	out := ""
	for _, a := range arms {
		label := fmt.Sprintf("case %v", a.Members)
		if a.Default {
			label = "default"
		}
		if a.Body != nil {
			out += fmt.Sprintf("\n%s%s %s", in, label, blockText(a.Body, in))
			continue
		}
		out += fmt.Sprintf("\n%s%s => %s", in, label, pexprText(a.X, in))
	}
	if !ir.HasDefault(arms) {
		out += "\n" + in + "default " + string(diag.E8304.Def().Code)
	}
	return out
}

func listText(ns []ir.PExpr, indent string) string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = pexprText(n, indent)
	}
	return strings.Join(out, " ")
}

// CONFORMANCE.md §2.3: a refinement of a refined alias keeps both ranges, so Param.Range and ResultRange are their intersection, integer, Float or Duration (ms); of two equal upper ends the exclusive one holds.
func TestNestedRangesIntersect(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(`package a

/// A level.
type Level = Int(1..=150)

/// A ratio.
type Ratio = Float(0.0..=1.0)

/// A wait.
type Wait = Duration(0s..=10s)

/// The level, scaled.
export fn scaled(level: Level(10..=200), r: Ratio(..0.5), top: Level(..150), w: Wait(2s..)) -> Level(..100) { return level }

emit go { out: "@features/a", package: "a" }
`))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("findings:\n%s", out)
	}
	fn := pkgs[0].Fns[0]
	cases := []struct {
		name      string
		got, want *types.Bound
	}{
		{"level", fn.Params[0].Range, &types.Bound{Lo: types.Limit{I: 10}, Hi: types.Limit{I: 150}, HasLo: true, HasHi: true, HiIncluded: true}},
		{"r", fn.Params[1].Range, &types.Bound{Lo: types.Limit{F: 0}, Hi: types.Limit{F: 0.5}, HasLo: true, HasHi: true}},
		{"result", fn.ResultRange, &types.Bound{Lo: types.Limit{I: 1}, Hi: types.Limit{I: 100}, HasLo: true, HasHi: true}},
		{"equal ends", fn.Params[2].Range, &types.Bound{Lo: types.Limit{I: 1}, Hi: types.Limit{I: 150}, HasLo: true, HasHi: true}},
		{"duration", fn.Params[3].Range, &types.Bound{Lo: types.Limit{I: 2000}, Hi: types.Limit{I: 10000}, HasLo: true, HasHi: true, HiIncluded: true}},
	}
	for _, c := range cases {
		if c.got == nil || *c.got != *c.want {
			t.Errorf("%s: range %+v, want %+v", c.name, c.got, c.want)
		}
	}
}

// guards is a body of n `if` statements whose branch returns only sometimes, each falling through to the next.
func guards(n int) string {
	var b strings.Builder
	b.WriteString("package a\n\n/// Guarded.\nexport fn guarded(x: Int, y: Int) -> Int {\n")
	for i := range n {
		fmt.Fprintf(&b, "  if x == %d {\n    let z = y * %d\n    if z > %d { return z }\n  }\n", i, i+1, i)
	}
	b.WriteString("  return 0\n}\n\nemit go { out: \"@features/a\", package: \"a\" }\n")
	return b.String()
}

// nodes counts the nodes of a body, walking it as a tree: a shared subtree counts each time it is met.
func nodes(n ir.PExpr) int {
	switch x := n.(type) {
	case *ir.Block:
		count := 1
		for _, st := range x.Stmts {
			count += stmtNodes(st)
		}
		return count
	case *ir.Binary:
		return 1 + nodes(x.X) + nodes(x.Y)
	case nil:
		return 0
	}
	return 1
}

func stmtNodes(st ir.Stmt) int {
	switch s := st.(type) {
	case *ir.LetStmt:
		return 1 + nodes(s.Value)
	case *ir.IfStmt:
		n := 1 + nodes(s.Cond) + nodes(s.Then)
		if s.Else != nil {
			n += nodes(s.Else)
		}
		return n
	case *ir.ReturnStmt:
		return 1 + nodes(s.X)
	}
	return 1
}

// CONFORMANCE.md §2.2: 22 guards whose branches fall through give a body linear in the source, even walked as a tree.
func TestGuardsStayLinear(t *testing.T) {
	const n, perGuard = 22, 20
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(guards(n)))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("findings:\n%s", out)
	}
	body := pkgs[0].Fns[0].Body
	if got := nodes(body); body == nil || got > n*perGuard {
		t.Errorf("the body has %d nodes walked as a tree, want at most %d", got, n*perGuard)
	}
}

// decision 196: a translated fn stage E cannot translate while no bag holds an error (here: no folder for its literals) is a visible ErrInternal, never a silent missing body.
func TestUntranslatedWithoutErrorIsInternal(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte("package a\n\n/// Plus one.\nexport fn inc(n: Int) -> Int { return n + 1 }\n\nemit go { out: \"@features/a\", package: \"a\" }\n"))
	w.check(t)
	pkgs := ir.Build(context.Background(), ir.Input{Program: w.prog, Project: w.proj, Bags: w.bags, Host: w})
	fn := pkgs[0].Fns[0]
	if fn.Body != nil || !errors.Is(fn.Err, ir.ErrInternal) {
		t.Errorf("body %v, err %v: want no body and ir.ErrInternal", fn.Body, fn.Err)
	}
}
