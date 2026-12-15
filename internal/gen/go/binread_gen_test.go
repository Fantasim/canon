package gogen_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The generated text the binary reader's text tests read (ADR-0028 §7 tests 3, 13, 17).
const (
	binPrefix     = "bin"
	areaCall      = "Area"
	refuseCall    = "Refuse"
	areaLocal     = "area"
	wideMembers   = 300
	hugeTableRows = 10000
	wideRecord    = "W"
	wideValue     = "ws"
	widePkg       = "wd"
)

// wideData is a data-mode package whose keyed list ws holds a record of n members cycling through Int, Int?, Bool and Bool?, then its key, then an optional record of its own type, so its data can nest past level 512 and its reader enters each level with Push (BINARY.md §7), and, with rows, a table of rows entries of it.
func wideData(n, rows int) *ir.Package {
	optInt := func(name string) *ir.Field { return opt(wired(name, name, "", intT)) }
	optBool := func(name string) *ir.Field { return opt(wired(name, name, "", boolT)) }
	makers := []func(string) *ir.Field{
		func(name string) *ir.Field { return wired(name, name, "", intT) }, optInt,
		func(name string) *ir.Field { return wired(name, name, "", boolT) }, optBool,
	}
	rec := &ir.Record{Pkg: widePkg, Name: wideRecord}
	for i := range n {
		rec.Fields = append(rec.Fields, makers[i%len(makers)]("f"+strconv.Itoa(i)))
	}
	elem := typed(rec, types.Record)
	rec.Fields = append(rec.Fields, wired("k", "k", "", strT), opt(wired("deeper", "deeper", "", elem)))
	p := &ir.Package{Name: widePkg, Dir: widePkg, Types: []ir.Type{rec}, Emits: []*ir.Emit{goData(widePkg, widePkg)}}
	p.Values = append(p.Values, &ir.Value{Name: wideValue, Schema: "wd.W@00000001", Type: ir.TypeRef{
		Kind: types.List, Elem: &elem, KeyedBy: &ir.KeyField{Name: "k", WirePath: []string{"k"}},
	}})
	if rows > 0 {
		ids := make([]string, rows)
		for i := range ids {
			ids[i] = "e" + strconv.Itoa(i)
		}
		p.Values = append(p.Values, &ir.Value{Name: "tbl", Schema: "wd.W@00000001", IDs: ids, Type: ir.TypeRef{Kind: types.Table, Elem: &elem}})
	}
	return p
}

// areaReads are the bit area's arguments in a class reader and its parts, in source order: Area's bit count and pairs, then every bit of area read, as its index.
type areaReads struct {
	bits  int
	pairs []int
	reads []int
}

// readsOf parses src and gathers, per class reader bin<T> (its parts' with it), what it reads of the bit area.
func readsOf(t *testing.T, src []byte) map[string]*areaReads {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*areaReads{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, binPrefix) || strings.HasPrefix(fn.Name.Name, binPrefix+"_") {
			continue
		}
		owner, _, _ := strings.Cut(fn.Name.Name, "_")
		if out[owner] == nil {
			out[owner] = &areaReads{}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool { collectArea(t, n, out[owner]); return true })
	}
	return out
}

// collectArea notes an Area call's arguments and an `area[i]&(1<<j)` read.
func collectArea(t *testing.T, n ast.Node, r *areaReads) {
	switch x := n.(type) {
	case *ast.CallExpr:
		collectCall(t, x, r)
	case *ast.BinaryExpr:
		collectBit(t, x, r)
	}
}

// collectCall notes an Area call's bit count and pairs.
func collectCall(t *testing.T, x *ast.CallExpr, r *areaReads) {
	sel, ok := x.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != areaCall || len(x.Args) != 2 {
		return
	}
	r.bits = intOf(t, x.Args[0])
	c, ok := x.Args[1].(*ast.CompositeLit)
	if !ok {
		return
	}
	for _, e := range c.Elts {
		r.pairs = append(r.pairs, intOf(t, e))
	}
}

// collectBit notes an `area[i]&(1<<j)` read, as its bit index.
func collectBit(t *testing.T, x *ast.BinaryExpr, r *areaReads) {
	idx, ok := x.X.(*ast.IndexExpr)
	if x.Op != token.AND || !ok || !isIdent(idx.X, areaLocal) {
		return
	}
	shift, ok := ast.Unparen(x.Y).(*ast.BinaryExpr)
	if ok && shift.Op == token.SHL {
		r.reads = append(r.reads, intOf(t, idx.Index)*8+intOf(t, shift.Y))
	}
}

// intOf is an integer literal's value.
func intOf(t *testing.T, e ast.Expr) int {
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		t.Fatalf("not an integer literal: %T", e)
	}
	n, err := strconv.Atoi(lit.Value)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// planReads is what a reader reads of the bit area by binwire's plan: its bits, each optional Bool's presence and value bit, then each slot's presence bit then value bit, in slot order (BINARY.md §4.5).
func planReads(p *binwire.Plan) *areaReads {
	r := &areaReads{bits: p.Bits}
	for _, s := range p.Slots {
		if s.Presence >= 0 && s.Value >= 0 {
			r.pairs = append(r.pairs, s.Presence, s.Value)
		}
		for _, b := range []int{s.Presence, s.Value} {
			if b >= 0 {
				r.reads = append(r.reads, b)
			}
		}
	}
	return r
}

// checkPlan requires a reader of each record of p, every one held by a value, in src, reading the bit area binwire.PlanOf allocates, and no other.
func checkPlan(t *testing.T, p *ir.Package, src []byte) {
	t.Helper()
	got := readsOf(t, src)
	for _, typ := range p.Types {
		rec, ok := typ.(*ir.Record)
		if !ok {
			continue
		}
		g, ok := got[binPrefix+rec.Name]
		if !ok {
			t.Errorf("%s.%s: no reader bin%s, though a value holds it", p.Name, rec.Name, rec.Name)
			continue
		}
		want := planReads(binwire.PlanOf(rec.Fields, rec.Methods))
		if g.bits != want.bits || !slices.Equal(g.pairs, want.pairs) || !slices.Equal(g.reads, want.reads) {
			t.Errorf("%s.%s: the reader reads the bit area as %+v, binwire's plan says %+v", p.Name, rec.Name, *g, *want)
		}
	}
}

// D-GOBINAGREE, adjudication A19 (ADR-0028 §7 test 3): the bit indices the generator writes, Area's and every bit read, equal binwire.PlanOf's for every record of the binread project and for a record of 300 members of every optional and Bool mix, cut into parts.
func TestBinUsesPlan(t *testing.T) {
	wide := wideData(wideMembers, 0)
	files, err := gogen.Generate(wide, wide.Emits[0])
	if err != nil {
		t.Fatal(err)
	}
	checkPlan(t, wide, []byte(mainSource(files)))
	b := newBinRead(t)
	checkPlan(t, b.values["recs"].p, b.files["go/br/br.gen.go"])
}

// CODEGEN.md §2.11, DECISIONS 435 (ADR-0028 §7 test 13): the 300-member record's bin<T> is cut into parts of at most 1,000 lines holding whole fields, and a 10,000-row table writes no function past 1,000 lines.
func TestBinIsCut(t *testing.T) {
	wide := wideData(wideMembers, hugeTableRows)
	files, err := gogen.Generate(wide, wide.Emits[0])
	if err != nil {
		t.Fatal(err)
	}
	funcs := partFuncs(t, []byte(mainSource(files)))
	if parts := partsOf(funcs, binPrefix+wideRecord); len(parts) < 2 {
		t.Errorf("bin%s has %d parts, want at least 2", wideRecord, len(parts))
	}
	for _, name := range slices.Sorted(slices.Values(funcNames(funcs))) {
		if !fits(funcs[name], ir.PartLines) {
			t.Errorf("%s has %d lines", name, funcs[name].Body)
		}
	}
}

// D-BINTEXTS, CODEGEN.md §5.9 (ADR-0028 §7 test 17): every template a generated reader passes to Refuse, over every Go golden, is the Template of an E8154 variant whose arguments hold a site.
func TestBinTemplatesAreE8154(t *testing.T) {
	sited := map[string]bool{}
	for _, v := range diag.E8154.Def().Variants {
		if slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg }) {
			sited[v.Template] = true
		}
	}
	seen := 0
	for _, root := range []string{examplesRoot, goldensRoot} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".gen.go") {
				return err
			}
			seen += checkTemplates(t, path, readText(t, path), sited)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen == 0 {
		t.Error("no golden passes a template to Refuse")
	}
}

// checkTemplates checks each Refuse call's template of src and is how many it met.
func checkTemplates(t *testing.T, path string, src []byte, sited map[string]bool) int {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return 0 // a golden of another emit's syntax: not Go a reader holds
	}
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		sel, isSel := callSelector(call, ok)
		if !isSel || sel.Sel.Name != refuseCall || len(call.Args) < 2 {
			return true
		}
		lit, ok := call.Args[1].(*ast.BasicLit)
		text, err := strconv.Unquote(litValue(lit, ok))
		if err != nil || !sited[text] {
			t.Errorf("%s: Refuse is passed %s, no template of a site-holding variant of %s", path, litValue(lit, ok), diag.E8154.Def().Code)
		}
		n++
		return true
	})
	return n
}

// callSelector is a call's selector, false for any other call or node.
func callSelector(call *ast.CallExpr, ok bool) (*ast.SelectorExpr, bool) {
	if !ok {
		return nil, false
	}
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	return sel, isSel
}

// litValue is a basic literal's text, "" for none.
func litValue(lit *ast.BasicLit, ok bool) string {
	if !ok {
		return ""
	}
	return lit.Value
}

// funcNames are the names measured.
func funcNames[F any](funcs map[string]F) []string {
	names := make([]string, 0, len(funcs))
	for name := range funcs { //canon:unordered sorted by the caller
		names = append(names, name)
	}
	return names
}
