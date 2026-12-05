package ir_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

const (
	jsonGenDir   = "../gen/json"
	goSourceExt  = ".go"
	goTestSuffix = "_test.go"
	irImportName = "ir"
	methodsPkg   = "m"
	methodsValue = "items"
	methodsFn    = "double"
	methodsCount = "count"
	methodsStale = "jsongen: export fn without its stored results: " + methodsFn
)

// TestDataMethodsMoved: gen/json reads its `$` keys and `$fns` from ir.DataMethods and ir.PackageFns (WIRE.md §5.11, §8.6), which own the method index binwire also reads; its files and its error texts are those it wrote before the move.
func TestDataMethodsMoved(t *testing.T) {
	calls := irCalls(t, jsonGenDir)
	for _, name := range []string{"DataMethods", "PackageFns"} {
		if !calls[name] {
			t.Errorf("gen/json does not call ir.%s", name)
		}
	}
	_, pkgs := teamboard(t)
	sameFiles(t, pkgs[len(pkgs)-1])
	sameFiles(t, methodsPackage())
	for _, c := range staleCases() {
		p := methodsPackage()
		c.spoil(p)
		files, err := jsongen.Generate(p, p.Emits[0])
		if files != nil || err == nil || err.Error() != c.want {
			t.Errorf("%s: got %d files, %v; want %q", c.name, len(files), err, c.want)
		}
	}
}

// staleCase spoils one stored result of methodsPackage and the error text Generate gives.
type staleCase struct {
	name, want string
	spoil      func(p *ir.Package)
}

// staleCases are a refusal of the index, one of a `$` key and one of `$fns`, each with gen/json's text.
func staleCases() []staleCase {
	return []staleCase{
		{"instance twice", methodsStale, func(p *ir.Package) {
			m := p.Types[0].(*ir.Record).Methods[0]
			m.Instances = append(m.Instances, m.Instances[0])
		}},
		{"receiver without instance", methodsValue + ": " + methodsStale, func(p *ir.Package) {
			m := p.Types[0].(*ir.Record).Methods[0]
			m.Instances = m.Instances[:1]
		}},
		{"fn without value", methodsValue + ": jsongen: export fn without its stored results: " + methodsCount, func(p *ir.Package) { p.Fns[0].Value = nil }},
	}
}

// sameFiles wants every file gen/json writes for p's json emit equal to the document ir.DataMethods and ir.PackageFns give, `$fns` in the first.
func sameFiles(t *testing.T, p *ir.Package) {
	t.Helper()
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetJSON })
	files, err := jsongen.Generate(p, p.Emits[i])
	if err != nil {
		t.Fatal(err)
	}
	methods, failed := ir.DataMethods(p)
	for k, v := range p.Values {
		var fns []*ir.ExportFn
		if k == 0 {
			fns = p.Fns
		}
		stored, err := ir.PackageFns(fns)
		if err != nil {
			t.Fatal(err)
		}
		schema, err := ir.Schema(p.Name, v.Name, &v.Type, fns)
		if err != nil {
			t.Fatal(err)
		}
		doc := wire.Document{Schema: schema, Kind: v.Type.Kind, V: v.V, Fns: stored, Methods: methods}
		want, err := doc.Encode()
		if err != nil || failed() != nil {
			t.Fatal(err, failed())
		}
		got, ok := fileNamed(files, v.Name+jsonExt)
		if !ok || !bytes.Equal(got, want) {
			t.Errorf("%s.%s: gen/json wrote\n%s\nwant\n%s", p.Name, v.Name, got, want)
		}
	}
}

// irCalls are the names of package ir the non-test Go files of dir call.
func irCalls(t *testing.T, dir string) map[string]bool {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*"+goSourceExt))
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]bool{}
	for _, name := range names {
		if strings.HasSuffix(name, goTestSuffix) {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && isIdent(sel.X, irImportName) {
					calls[sel.Sel.Name] = true
				}
			}
			return true
		})
	}
	return calls
}

func isIdent(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == name
}

// methodsPackage is package m: `record Item { n: Int }` with the precomputed method double, its value items of two receivers, and the precomputed package fn count, written by one json emit.
func methodsPackage() *ir.Package {
	intRef := ir.TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	rt := &types.RecordType{Pkg: methodsPkg, Name: "Item"}
	rt.Fields = []*types.Field{{Name: "n", Type: types.IntType, Wire: "n", WirePath: []string{"n"}}}
	item := &ir.Record{Pkg: methodsPkg, Name: rt.Name, Fields: []*ir.Field{{Name: "n", WirePath: []string{"n"}, Type: intRef}}}
	integer := func(n int64) *value.Int { return &value.Int{V: n, T: types.IntType} }
	recs := []*value.Record{{T: rt, Fields: []value.Value{integer(1)}}, {T: rt, Fields: []value.Value{integer(2)}}}
	double := &ir.ExportFn{Name: methodsFn, Kind: ir.FnPrecomputed, Result: intRef}
	for _, r := range recs {
		double.Instances = append(double.Instances, &ir.Instance{Recv: r, Result: integer(r.Fields[0].(*value.Int).V + r.Fields[0].(*value.Int).V)})
	}
	item.Methods = []*ir.ExportFn{double}
	items := &value.List{T: &types.ListType{Elem: rt}, Elems: []value.Value{recs[0], recs[1]}}
	itemRef := ir.TypeRef{Kind: types.Record, Named: item}
	return &ir.Package{
		Name:   methodsPkg,
		Types:  []ir.Type{item},
		Values: []*ir.Value{{Name: methodsValue, Type: ir.TypeRef{Kind: types.List, Elem: &itemRef}, V: items}},
		Fns:    []*ir.ExportFn{{Name: methodsCount, Kind: ir.FnPrecomputed, Result: intRef, Value: integer(int64(len(recs)))}},
		Emits:  []*ir.Emit{{Target: ir.TargetJSON, Out: methodsPkg, Dir: methodsPkg}},
	}
}
