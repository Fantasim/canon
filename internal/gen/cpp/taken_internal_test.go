package cppgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/ir"
)

var (
	identToken = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	quoted     = regexp.MustCompile(`"(\\.|[^"\\])*"`)
)

// bodyBlock reports the const blocks whose formats write a translated function's body.
func bodyBlock(doc string) bool {
	return strings.HasPrefix(doc, "Translated functions") || strings.HasPrefix(doc, "Control flow")
}

// bodyFormat is a string constant of the emitter that writes a translated body.
type bodyFormat struct{ name, text string }

// formatConsts are the string constants of the emitter that write a translated body: a name ending in Format, Open or Stmt, in the const blocks bodyBlock names.
func formatConsts(t *testing.T) []bodyFormat {
	t.Helper()
	var out []bodyFormat
	for _, file := range []string{"constants.go", "errors.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST && g.Doc != nil && bodyBlock(g.Doc.Text()) {
				out = append(out, blockFormats(g)...)
			}
		}
	}
	return out
}

// blockFormats are the formats of one const block, with the text of their string literals joined.
func blockFormats(g *ast.GenDecl) []bodyFormat {
	var out []bodyFormat
	for _, sp := range g.Specs {
		vs := sp.(*ast.ValueSpec)
		for i, n := range vs.Names {
			if i < len(vs.Values) && formatName(n.Name) {
				out = append(out, bodyFormat{n.Name, literalText(vs.Values[i])})
			}
		}
	}
	return out
}

// literalText joins the string literals of an expression.
func literalText(e ast.Expr) string {
	var text string
	ast.Inspect(e, func(x ast.Node) bool {
		if lit, isLit := x.(*ast.BasicLit); isLit && lit.Kind == token.STRING {
			s, _ := strconv.Unquote(lit.Value)
			text += s
		}
		return true
	})
	return text
}

func formatName(n string) bool {
	return strings.HasSuffix(n, "Format") || strings.HasSuffix(n, "Open") || strings.HasSuffix(n, "Stmt")
}

// unqualified are the identifiers a format writes bare: not after `::`, `.`, `->` or `%`, not before `%` or `::`, not in a string literal.
func unqualified(format string) []string {
	s := quoted.ReplaceAllString(format, "")
	var out []string
	for _, loc := range identToken.FindAllStringIndex(s, -1) {
		before, after := s[:loc[0]], s[loc[1]:]
		if strings.HasSuffix(before, "::") || strings.HasSuffix(before, ".") || strings.HasSuffix(before, "->") ||
			strings.HasSuffix(before, "%") || strings.HasPrefix(after, "%") || strings.HasPrefix(after, "::") {
			continue
		}
		out = append(out, s[loc[0]:loc[1]])
	}
	return out
}

// CODEGEN.md §3.4, §5.10 (DECISIONS 521): every identifier a format of the emitter writes bare is a keyword or in ir.CppWrittenIdents, so a local of that name is renamed; a format that writes a new one fails here.
func TestFixedIdentsCoverTheEmitter(t *testing.T) {
	for _, f := range formatConsts(t) {
		for _, id := range unqualified(f.text) {
			if !check.IsCppKeyword(id) && !slices.Contains(ir.CppWrittenIdents(), id) {
				t.Errorf("%s writes %q bare: add it to ir.cppWrittenIdents", f.name, id)
			}
		}
	}
}
