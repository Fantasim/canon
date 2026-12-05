package ir_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	irPackageType = "Package" // ir.Package, as the package's own sources write it
	irUnitType    = "unit"    // stage E's unit, whose field p is the package unnarrowed
	unitField     = "p"
	unitVar       = "u" // the name every stage rule gives its unit, a range variable included
)

// ownerFlow is what the audit knows of package ir: each function that passes a *Package parameter on to ownerEmit, directly or through another such function or a plan built on it, with that parameter's index; and each type whose methods pass their field p on, so that building one on a package passes that package on.
type ownerFlow struct {
	readers map[string]int
	types   map[string]bool
}

// CODEGEN.md §2.1, §2.8, DECISIONS 612: a rule that reads an imported package's emit reads the copy §2.8 resolves for the judged copy (s.view, CopyOf), never the import's first emit: no function of package ir hands a unit's unnarrowed package, u.p, to ownerEmit, to a function that passes it on to ownerEmit, or to a plan whose methods do (an audit of call sites).
func TestNoStageRuleOwnerEmitUnnarrowed(t *testing.T) {
	fset := token.NewFileSet()
	decls := irFuncs(t, fset)
	fl := ownerFlow{readers: map[string]int{"ownerEmit": 0}, types: map[string]bool{}}
	for fl.grow(decls) {
	}
	for _, name := range []string{"definesOwner", "noIDEnum", "ownerHooks", "PlanCppNames", "PlanGoNames", "readsOpenEnum"} {
		if _, ok := fl.readers[name]; !ok {
			t.Errorf("the audit does not see %s pass its package on to ownerEmit: it would miss its callers", name)
		}
	}
	var bad []string
	for _, fd := range decls {
		bad = append(bad, fl.unnarrowed(fset, fd)...)
	}
	if len(bad) > 0 {
		t.Errorf("stage rules read an import's emit through the unnarrowed package, not s.view(u, es):\n%s", strings.Join(bad, "\n"))
	}
}

// irFuncs are the functions and methods of package ir's non-test sources.
func irFuncs(t *testing.T, fset *token.FileSet) []*ast.FuncDecl {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []*ast.FuncDecl
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				out = append(out, fd)
			}
		}
	}
	return out
}

// grow adds the readers and types decls show, and reports whether it added one.
func (fl *ownerFlow) grow(decls []*ast.FuncDecl) bool {
	grew := false
	for _, fd := range decls {
		grew = fl.growFunc(fd) || grew
	}
	return grew
}

// growFunc adds fd as a reader when it passes a *Package parameter on, and its receiver's type when a method passes its field p on.
func (fl *ownerFlow) growFunc(fd *ast.FuncDecl) bool {
	params := paramsOf(fd, irPackageType)
	recv, recvType := receiverOf(fd)
	grew := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		arg, ok := fl.flowArg(n)
		if !ok {
			return true
		}
		if i, isParam := params[identName(arg)]; isParam && fd.Recv == nil {
			grew = fl.addReader(fd.Name.Name, i) || grew
		}
		if x, field := fieldOf(arg); field && recv != "" && x == recv && !fl.types[recvType] {
			fl.types[recvType], grew = true, true
		}
		return true
	})
	return grew
}

// identName is e's name when e is an identifier, else "".
func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// addReader records name as a reader through its parameter i, once.
func (fl *ownerFlow) addReader(name string, i int) bool {
	if _, seen := fl.readers[name]; seen {
		return false
	}
	fl.readers[name] = i
	return true
}

// flowArg is the argument n passes on to ownerEmit: a reader's argument at its index, or the field p of a reading type's literal.
func (fl *ownerFlow) flowArg(n ast.Node) (ast.Expr, bool) {
	switch x := n.(type) {
	case *ast.CallExpr:
		return fl.callArg(x)
	case *ast.CompositeLit:
		return fl.litArg(x)
	}
	return nil, false
}

// callArg is the argument call passes to a reader at its index.
func (fl *ownerFlow) callArg(call *ast.CallExpr) (ast.Expr, bool) {
	i, reads := fl.readers[identName(call.Fun)]
	if !reads || i >= len(call.Args) {
		return nil, false
	}
	return call.Args[i], true
}

// litArg is the field p of a reading type's literal.
func (fl *ownerFlow) litArg(lit *ast.CompositeLit) (ast.Expr, bool) {
	if !fl.types[identName(lit.Type)] {
		return nil, false
	}
	for _, el := range lit.Elts {
		if kv, isKV := el.(*ast.KeyValueExpr); isKV && isIdentNamed(kv.Key, unitField) {
			return kv.Value, true
		}
	}
	return nil, false
}

// unnarrowed are the sites of fd that pass a unit's field p on to ownerEmit.
func (fl *ownerFlow) unnarrowed(fset *token.FileSet, fd *ast.FuncDecl) []string {
	units := paramsOf(fd, irUnitType)
	units[unitVar] = 0
	if recv, recvType := receiverOf(fd); recvType == irUnitType {
		units[recv] = 0
	}
	var out []string
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		arg, ok := fl.flowArg(n)
		if !ok {
			return true
		}
		if x, field := fieldOf(arg); field {
			if _, isUnit := units[x]; isUnit {
				out = append(out, fmt.Sprintf("%s: %s passes %s.%s on", fset.Position(n.Pos()), fd.Name.Name, x, unitField))
			}
		}
		return true
	})
	return out
}

// paramsOf are fd's parameters of type *typ, by name, with their index.
func paramsOf(fd *ast.FuncDecl, typ string) map[string]int {
	out := map[string]int{}
	i := 0
	for _, f := range fd.Type.Params.List {
		for _, name := range f.Names {
			if star, ok := f.Type.(*ast.StarExpr); ok && isIdentNamed(star.X, typ) {
				out[name.Name] = i
			}
			i++
		}
		if len(f.Names) == 0 {
			i++
		}
	}
	return out
}

// receiverOf is fd's receiver name and type name, "" for a function.
func receiverOf(fd *ast.FuncDecl) (string, string) {
	if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
		return "", ""
	}
	r := fd.Recv.List[0]
	t := r.Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	id, _ := t.(*ast.Ident)
	if id == nil {
		return "", ""
	}
	return r.Names[0].Name, id.Name
}

// fieldOf is x's name when e is x.p.
func fieldOf(e ast.Expr) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != unitField {
		return "", false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	return x.Name, true
}

func isIdentNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}
