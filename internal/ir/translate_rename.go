package ir

import (
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
)

// renames maps a name an inlined arm declares to the fresh name it takes, for the uses that declaration scopes.
type renames map[string]string

// renameDecls gives each let or var at b's top level whose name clashes once b's statements stand in the enclosing block (clashNames) a fresh name (bindName), rewriting every use it scopes: the statements after it, but no scope that declares the name again; every other name stays the Canon one (CODEGEN.md §3.3, §5.10; DECISIONS 653; TYPES.md §3.4's shadowing). A b declaring no such name is not walked.
func (t *translator) renameDecls(b *Block) {
	if t.clashes == nil {
		t.clashes = t.clashNames()
	}
	if !slices.ContainsFunc(b.Stmts, func(s Stmt) bool { return t.clashes[declName(s)] }) {
		return
	}
	r := renames{}
	for _, s := range b.Stmts {
		r.stmt(s)
		if name := declName(s); t.clashes[name] {
			r[name] = t.bindName()
			setDeclName(s, r[name])
		}
	}
}

// clashNames are the names an inlined declaration may meet in its enclosing block: a parameter's, and one the fn's source declares more than once (a let, a var, a loop variable or a parameter).
func (t *translator) clashNames() map[string]bool {
	seen, out := map[string]bool{}, map[string]bool{}
	add := func(id *syntax.Ident) {
		if id != nil {
			out[id.Name] = out[id.Name] || seen[id.Name]
			seen[id.Name] = true
		}
	}
	for _, p := range t.site.decl.Params {
		add(p.Name)
		add(p.Name)
	}
	syntax.Inspect(t.site.decl.Body, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.LetStmt:
			add(x.Name)
		case *syntax.VarStmt:
			add(x.Name)
		case *syntax.ForStmt:
			for _, v := range x.Vars {
				add(v)
			}
		}
		return true
	})
	return out
}

// declName is the name a let or var declares, "" for any other statement.
func declName(s Stmt) string {
	switch x := s.(type) {
	case *LetStmt:
		return x.Name
	case *VarStmt:
		return x.Name
	}
	return ""
}

// setDeclName renames the let or var s.
func setDeclName(s Stmt, name string) {
	switch x := s.(type) {
	case *LetStmt:
		x.Name = name
	case *VarStmt:
		x.Name = name
	}
}

// without is r but name, which a scope declares again.
func (r renames) without(name string) renames {
	if _, held := r[name]; !held {
		return r
	}
	out := maps.Clone(r)
	delete(out, name)
	return out
}

// stmt rewrites the uses in s: its expressions, and its blocks and a loop's body each in a scope of its own.
func (r renames) stmt(s Stmt) {
	switch x := s.(type) {
	case *AssignStmt:
		if to, held := r[x.Name]; held {
			x.Name = to
		}
		r.expr(x.Value)
	case *ForRange:
		r.expr(x.Lo)
		r.expr(x.Hi)
		r.without(x.Var).expr(x.Body)
	case *ForList:
		r.expr(x.List)
		r.without(x.Var).expr(x.Body)
	default:
		for _, n := range stmtChildren(s) {
			r.expr(n)
		}
	}
}

// expr rewrites the uses in n: a Let's body and a Block are scopes of their own.
func (r renames) expr(n PExpr) {
	switch x := n.(type) {
	case nil:
	case *LocalRef:
		if to, held := r[x.Name]; held {
			x.Name = to
		}
	case *Let:
		r.expr(x.Value)
		r.without(x.Name).expr(x.Body)
	case *Block:
		r.block(x)
	default:
		for _, c := range pexprChildren(n) {
			r.expr(c)
		}
	}
}

// block rewrites b's statements in order, a name b declares again no longer renamed after its declaration.
func (r renames) block(b *Block) {
	if b == nil {
		return
	}
	inner := r
	for _, s := range b.Stmts {
		inner.stmt(s)
		inner = inner.without(declName(s))
	}
}
