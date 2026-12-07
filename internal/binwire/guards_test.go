package binwire_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// refusalBuilders are the functions that build a refusal with no guard of their own, and the call a guard of their callers holds instead: refuseAt is the constructor, headSizeFailure's one caller guards with the variant it builds.
var refusalBuilders = map[string]string{"refuseAt": "", "headSizeFailure": "kept(d.headSizeVariant(h))"}

// ADR-0028 §9.6 Decision 4 (review finding 6): every refuse and refuseAt call in binwire's non-test files lies under a kept guard of its own variant, an if or case condition holding `kept(<variant>)` or an earlier one in its function holding `!kept(<variant>)`, so no check a future site adds escapes RemoveCheck; a builder's callers guard it instead.
func TestEveryRefusalHasAKeptGuard(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sites := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				sites += checkGuards(t, fset, src, fn)
			}
		}
	}
	if sites == 0 {
		t.Fatal("no refusal site found")
	}
}

// checkGuards checks each refusal call of fn and is their count.
func checkGuards(t *testing.T, fset *token.FileSet, src []byte, fn *ast.FuncDecl) int {
	t.Helper()
	text := func(n ast.Node) string {
		return string(src[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset])
	}
	var stack []ast.Node
	n := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, node)
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || id.Name != "refuse" && id.Name != "refuseAt" || len(call.Args) == 0 {
			if guard, builder := refusalBuilders[calleeName(call)]; builder && guard != "" && !guardedBy(stack, text, guard) {
				t.Errorf("%s: a call of %s without %s", fset.Position(call.Pos()), calleeName(call), guard)
			}
			return true
		}
		n++
		if _, builder := refusalBuilders[fn.Name.Name]; builder {
			return true
		}
		v := text(call.Args[0])
		if !guardedBy(stack, text, "kept("+v+")") && !returnsEarly(fn, call, text, "!kept("+v+")") {
			t.Errorf("%s: refusal of %s under no kept(%s)", fset.Position(call.Pos()), v, v)
		}
		return true
	})
	return n
}

// calleeName is a call's function or method name.
func calleeName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// guardedBy reports an enclosing if, whose body holds the call, or case, whose condition holds guard.
func guardedBy(stack []ast.Node, text func(ast.Node) string, guard string) bool {
	for i := len(stack) - 2; i >= 0; i-- {
		switch s := stack[i].(type) {
		case *ast.IfStmt:
			if stack[i+1] == s.Body && strings.Contains(text(s.Cond), guard) {
				return true
			}
		case *ast.CaseClause:
			if caseHolds(s, text, guard) {
				return true
			}
		}
	}
	return false
}

// caseHolds reports a case whose condition holds guard.
func caseHolds(s *ast.CaseClause, text func(ast.Node) string, guard string) bool {
	return slices.ContainsFunc(s.List, func(e ast.Expr) bool { return strings.Contains(text(e), guard) })
}

// returnsEarly reports an if or case of fn, before the call, whose condition holds guard: the early return that skips the refusal.
func returnsEarly(fn *ast.FuncDecl, call *ast.CallExpr, text func(ast.Node) string, guard string) bool {
	found := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch s := node.(type) {
		case *ast.IfStmt:
			found = found || s.Pos() < call.Pos() && strings.Contains(text(s.Cond), guard)
		case *ast.CaseClause:
			found = found || s.Pos() < call.Pos() && caseHolds(s, text, guard)
		}
		return !found
	})
	return found
}
