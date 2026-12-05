package ir

import "maps"

// renames maps a name an inlined arm declares to the fresh name it takes, for the uses that declaration scopes.
type renames map[string]string

// renameDecls gives each let or var of a name of the fn's declaration at b's top level a fresh name (bindName), rewriting every use it scopes: the statements after it, but no scope that declares the name again. b's statements then stand in the enclosing block, which may hold that name, and still mean what they did (CODEGEN.md §5.10; DECISIONS 653; TYPES.md §3.4's shadowing).
func (t *translator) renameDecls(b *Block) {
	if t.names == nil {
		t.names = t.fnNames()
	}
	r := renames{}
	for _, s := range b.Stmts {
		r.stmt(s)
		if name := declName(s); name != "" && t.names[name] {
			r[name] = t.bindName()
			setDeclName(s, r[name])
		}
	}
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
