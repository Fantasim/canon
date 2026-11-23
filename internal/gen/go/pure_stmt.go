package gogen

import "github.com/fantasim/canonlang/internal/ir"

// stmt translates one statement of a Block (CONFORMANCE.md §2.2, §2.5).
func (t *tr) stmt(st ir.Stmt, b *lines) {
	switch s := st.(type) {
	case *ir.LetStmt:
		t.let(s.Name, s.Value, s.Check, b)
	case *ir.VarStmt:
		t.let(s.Name, s.Value, s.Check, b)
	case *ir.AssignStmt:
		t.assignStmt(s, b)
	case *ir.IfStmt:
		t.ifStmt(s, b)
	case *ir.MatchStmt:
		t.matchStmt(s, b)
	case *ir.ForRange:
		t.forRange(s, b)
	case *ir.ForList:
		t.forList(s, b)
	case *ir.BreakStmt:
		t.breakStmt(b)
	case *ir.ContinueStmt:
		t.continueStmt(b)
	case *ir.ReturnStmt:
		t.stmts(s.X, b)
	default:
		t.g.failf(ErrMalformed, "statement %T in %s", st, t.g.at)
	}
}

// assignStmt stores the value, converted to the var's type, into the var (EVALUATION.md §4.1, §4.3); the store is not a read of the var.
func (t *tr) assignStmt(s *ir.AssignStmt, b *lines) {
	target := t.binding(s.Name)
	if target == nil {
		t.g.failf(ErrMalformed, noLocalFormat, s.Name, t.g.at)
		return
	}
	if pairOptional(s.T) && target.okLocal != "" {
		t.assignOptional(s, target, b)
		return
	}
	v := t.g.storeChecks(s.T, t.expr(s.Value, b))
	if v == target.local {
		b.add(discardFormat, v) // `x = x` is a vet error; `_ = x` keeps the read
		return
	}
	b.add(assignLineFormat, target.local, v)
}
