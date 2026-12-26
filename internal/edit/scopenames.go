package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
)

// scopeNames are the names n brings into scope for what it holds (TYPES.md 3.3, steps 2 and 3), by the text alone: every binder
// of GRAMMAR.md 5.3 to 5.11, a node's own or one of its children's.
func scopeNames(n syntax.Node) []*syntax.Ident {
	switch x := n.(type) {
	case *syntax.LambdaExpr:
		return x.Params
	case *syntax.ForStmt:
		return x.Vars
	case *syntax.DepMapType:
		return []*syntax.Ident{x.Var}
	case *syntax.BraceLit:
		return clauseNames(x.Clauses)
	case *syntax.ListComp:
		return clauseNames(x.Clauses)
	case *syntax.RecordDecl, *syntax.RecordBody, *syntax.VariantDecl, *syntax.TypeDecl, *syntax.FnDecl, *syntax.WidgetDecl,
		*syntax.Block, *syntax.MatchArm, *syntax.StmtArm, *syntax.TypeArm:
		return childNames(x)
	}
	return nil
}

// namesFields reports n's bare words may name a field no node around them declares: a view's target's, one of what a translated
// text is the text of, or an element's in a @files template (VIEWMODEL.md 3.4, I18N.md T2, API.md N1).
func namesFields(n syntax.Node) bool {
	switch n.(type) {
	case *syntax.ViewDecl, *syntax.TranslationEntry, *syntax.Annotation:
		return true
	}
	return false
}

// clauseNames are the variables of a comprehension's for and let clauses.
func clauseNames(clauses []*syntax.CompClause) []*syntax.Ident {
	var out []*syntax.Ident
	for _, c := range clauses {
		out = append(out, c.Vars...)
	}
	return out
}

// childNames are the names n's children bind in it: a parameter, a field, a method, a let or var of a block, a pattern's binder.
func childNames(n syntax.Node) []*syntax.Ident {
	var out []*syntax.Ident
	for c := range syntax.Children(n) {
		switch x := c.(type) {
		case *syntax.Param:
			out = append(out, x.Name)
		case *syntax.FieldDecl:
			out = append(out, x.Name)
		case *syntax.FnDecl:
			out = append(out, x.Name)
		case *syntax.LetStmt:
			out = append(out, x.Name)
		case *syntax.VarStmt:
			out = append(out, x.Name)
		case *syntax.Pattern:
			if x.Binder != nil {
				out = append(out, x.Binder)
			}
		}
	}
	return out
}

// bindsName reports a name word n brings into scope.
func bindsName(n syntax.Node, word string) bool {
	return slices.ContainsFunc(scopeNames(n), func(id *syntax.Ident) bool { return id.Name == word })
}
