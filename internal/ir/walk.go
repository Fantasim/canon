package ir

import (
	"slices"
	"strconv"
)

// Inspect walks n depth first in evaluation order, f(n) then, if true, its operands or its statements' expressions and blocks.
func Inspect(n PExpr, f func(PExpr) bool) {
	walkAll(nodes(n), f, func(Stmt) {})
}

// walk is Inspect calling stmt on each statement of a Block before its expressions and blocks.
func walk(n PExpr, expr func(PExpr) bool, stmt func(Stmt)) {
	if !expr(n) {
		return
	}
	b, isBlock := n.(*Block)
	if !isBlock {
		walkAll(pexprChildren(n), expr, stmt)
		return
	}
	for _, s := range b.Stmts {
		stmt(s)
		walkAll(stmtChildren(s), expr, stmt)
	}
}

func walkAll(ns []PExpr, expr func(PExpr) bool, stmt func(Stmt)) {
	for _, n := range ns {
		walk(n, expr, stmt)
	}
}

// nodes are ns but a nil node and a nil Block.
func nodes(ns ...PExpr) []PExpr {
	out := make([]PExpr, 0, len(ns))
	for _, n := range ns {
		if b, isBlock := n.(*Block); n == nil || isBlock && b == nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

// pexprChildren are a node's operands, in evaluation order; a Block's are its statements'
// expressions and blocks.
func pexprChildren(n PExpr) []PExpr {
	switch x := n.(type) {
	case *Unary:
		return nodes(x.X)
	case *Convert:
		return nodes(x.X)
	case *Binary:
		return nodes(x.X, x.Y)
	case *Call:
		return nodes(x.Args...)
	case *CallFn:
		return nodes(x.Args...)
	case *If:
		return nodes(x.Cond, x.Then, x.Else)
	case *Let:
		return nodes(x.Value, x.Body)
	case *Coalesce:
		return nodes(x.X, x.Y)
	case *IsCase:
		return nodes(x.X)
	case *Template:
		return templateChildren(x)
	case *Match:
		return append(nodes(x.X), armChildren(x.Arms)...)
	case *Block:
		return blockChildren(x)
	}
	return structChildren(n)
}

// structChildren are the operands of the nodes of structured values (DECISIONS 524-527): optionals, lists and records, and a key read's key (531 (D-KEYREAD)); nil for a leaf.
func structChildren(n PExpr) []PExpr {
	switch x := n.(type) {
	case *Wrap:
		return nodes(x.X)
	case *Unwrap:
		return nodes(x.X)
	case *IsNone:
		return nodes(x.X)
	case *Index:
		return nodes(x.X, x.I)
	case *Len:
		return nodes(x.X)
	case *KeyRead:
		return nodes(x.Key)
	case *RecordLit:
		out := make([]PExpr, 0, len(x.Fields))
		for _, f := range x.Fields {
			out = append(out, nodes(f.X)...)
		}
		return out
	}
	return nil
}

func templateChildren(x *Template) []PExpr {
	out := make([]PExpr, 0, len(x.Parts))
	for _, p := range x.Parts {
		out = append(out, nodes(p.X)...)
	}
	return out
}

// armChildren are each arm's value or body, in order.
func armChildren(arms []*MatchArm) []PExpr {
	var out []PExpr
	for _, a := range arms {
		out = append(out, nodes(a.X, a.Body)...)
	}
	return out
}

func blockChildren(b *Block) []PExpr {
	if b == nil {
		return nil
	}
	var out []PExpr
	for _, s := range b.Stmts {
		out = append(out, stmtChildren(s)...)
	}
	return out
}

// stmtChildren are a statement's expressions and blocks, in evaluation order.
func stmtChildren(s Stmt) []PExpr {
	switch x := s.(type) {
	case *LetStmt:
		return nodes(x.Value)
	case *VarStmt:
		return nodes(x.Value)
	case *AssignStmt:
		return nodes(x.Value)
	case *ReturnStmt:
		return nodes(x.X)
	case *IfStmt:
		return nodes(x.Cond, x.Then, x.Else)
	case *MatchStmt:
		return append(nodes(x.X), armChildren(x.Arms)...)
	case *ForRange:
		return nodes(x.Lo, x.Hi, x.Body)
	case *ForList:
		return nodes(x.List, x.Body)
	}
	return nil
}

// Bound are the names body binds, once each in the order met: lets, vars, loop variables (CONFORMANCE.md §2.3).
func Bound(body PExpr) []string {
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	walkAll(nodes(body), func(n PExpr) bool {
		if l, isLet := n.(*Let); isLet {
			add(l.Name)
		}
		return true
	}, func(s Stmt) { add(boundName(s)) })
	return out
}

// boundName is the name a statement binds, "" for none.
func boundName(s Stmt) string {
	switch x := s.(type) {
	case *LetStmt:
		return x.Name
	case *VarStmt:
		return x.Name
	case *ForRange:
		return x.Var
	case *ForList:
		return x.Var
	}
	return ""
}

// Terminates reports a Block a statement of which returns, breaks or continues on every path (CONFORMANCE.md §2.5).
func Terminates(b *Block) bool {
	return b != nil && slices.ContainsFunc(b.Stmts, terminates)
}

// terminates reports a statement that never completes normally: `return`, `break`, `continue`, an
// `if` with an `else` whose branches both terminate, a `match` whose arms all do (it is
// exhaustive, and a value no arm names signals E8304).
func terminates(s Stmt) bool {
	switch x := s.(type) {
	case *ReturnStmt, *BreakStmt, *ContinueStmt:
		return true
	case *IfStmt:
		return x.Else != nil && Terminates(x.Then) && Terminates(x.Else)
	case *MatchStmt:
		return len(x.Arms) > 0 && !slices.ContainsFunc(x.Arms, func(a *MatchArm) bool { return !Terminates(a.Body) })
	}
	return false
}

// BreaksInMatch reports a break of the loop body is, not an inner loop's, inside a match: a switch would catch it (CODEGEN.md §5.10).
func BreaksInMatch(body *Block) bool {
	return breaksIn(body, false)
}

// LoopLabel is the label of the n-th labelled loop of a function, counting from 1: `loop<n>`, the name Go and TypeScript `break` and C++ `goto` (CODEGEN.md §5.10).
func LoopLabel(n int) string {
	return loopLabelPrefix + strconv.Itoa(n)
}

func breaksIn(b *Block, inMatch bool) bool {
	if b == nil {
		return false
	}
	return slices.ContainsFunc(b.Stmts, func(s Stmt) bool { return stmtBreaks(s, inMatch) })
}

// stmtBreaks reports a break s is or holds outside any inner loop, inside a match when inMatch.
func stmtBreaks(s Stmt, inMatch bool) bool {
	switch x := s.(type) {
	case *BreakStmt:
		return inMatch
	case *IfStmt:
		return breaksIn(x.Then, inMatch) || breaksIn(x.Else, inMatch)
	case *MatchStmt:
		return slices.ContainsFunc(x.Arms, func(a *MatchArm) bool { return breaksIn(a.Body, true) })
	}
	return false
}

// Unread are the lets and vars no LocalRef reads in their scope, which a target marks read (CODEGEN.md §5.10).
func Unread(body PExpr) map[Stmt]bool { return unreadOf[Stmt](body) }

// UnreadLets are the Lets in expression position whose name no LocalRef of their body reads, which a target marks read (CODEGEN.md §5.10): a scrutinee bound for its faults alone, before an arm covering every value (DECISIONS 653).
func UnreadLets(body PExpr) map[*Let]bool { return unreadOf[*Let](body) }

// unreadOf are the bindings of kind K, a Stmt or a *Let, no LocalRef reads in their scope.
func unreadOf[K comparable](body PExpr) map[K]bool {
	u := &unreadWalk{read: map[any]bool{}}
	u.exprs(nodes(body))
	out := map[K]bool{}
	for _, d := range u.decls {
		if k, isK := d.(K); isK && !u.read[d] {
			out[k] = true
		}
	}
	return out
}

// unreadWalk resolves each LocalRef to its binding: scopes hold, innermost last, the node binding
// each name, a let or var statement or a Let, nil for a loop variable, which nothing reports.
type unreadWalk struct {
	scopes []map[string]any
	decls  []any
	read   map[any]bool
}

func (u *unreadWalk) exprs(ns []PExpr) {
	for _, n := range ns {
		u.expr(n)
	}
}

func (u *unreadWalk) expr(n PExpr) {
	switch x := n.(type) {
	case *LocalRef:
		u.use(x.Name)
	case *Let:
		u.exprs(nodes(x.Value))
		u.decls = append(u.decls, x)
		u.scoped(x.Name, x, nodes(x.Body))
	case *Block:
		u.scopes = append(u.scopes, map[string]any{})
		for _, s := range x.Stmts {
			u.stmt(s)
		}
		u.scopes = u.scopes[:len(u.scopes)-1]
	default:
		u.exprs(pexprChildren(n))
	}
}

// stmt reads a statement's expressions, then binds the name of a let or var for the rest of its
// block; a loop binds its variable in its body only.
func (u *unreadWalk) stmt(s Stmt) {
	switch x := s.(type) {
	case *ForRange:
		u.exprs(nodes(x.Lo, x.Hi))
		u.scoped(x.Var, nil, nodes(x.Body))
	case *ForList:
		u.exprs(nodes(x.List))
		u.scoped(x.Var, nil, nodes(x.Body))
	default:
		u.exprs(stmtChildren(s))
		if name := boundName(s); name != "" {
			u.scopes[len(u.scopes)-1][name] = s
			u.decls = append(u.decls, s)
		}
	}
}

// scoped reads ns in a scope binding name to by, a Let, or nil for a loop variable.
func (u *unreadWalk) scoped(name string, by any, ns []PExpr) {
	u.scopes = append(u.scopes, map[string]any{name: by})
	u.exprs(ns)
	u.scopes = u.scopes[:len(u.scopes)-1]
}

// use marks the binding a read of name resolves to.
func (u *unreadWalk) use(name string) {
	for _, sc := range slices.Backward(u.scopes) {
		s, bound := sc[name]
		if !bound {
			continue
		}
		if s != nil {
			u.read[s] = true
		}
		return
	}
}

// JoinedPresence is the optional Bool whose presence test b joins to its value, the condition of a match on it whose none shares an arm (CODEGEN.md §5.10; DECISIONS 653): `and` of Not(IsNone(v)) and Unwrap(v), `or` of IsNone(v) and Unwrap(v), one node v; false for any other b.
func JoinedPresence(b *Binary) (PExpr, bool) {
	tested := b.X
	if b.Op == OpAnd {
		not, isNot := tested.(*Unary)
		if !isNot || not.Op != OpNot {
			return nil, false
		}
		tested = not.X
	}
	none, isNone := tested.(*IsNone)
	value, isValue := b.Y.(*Unwrap)
	if (b.Op != OpAnd && b.Op != OpOr) || !isNone || !isValue || none.X != value.X {
		return nil, false
	}
	return none.X, true
}
