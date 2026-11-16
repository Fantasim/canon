package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// matchExpr is a `match` expression (CONFORMANCE.md §2.5): a Match, an If on a Bool.
func (t *translator) matchExpr(e syntax.Expr) PExpr {
	x := e.(*syntax.MatchExpr)
	scrut, kind, ok := t.scrutinee(x.Scrutinee)
	if !ok {
		t.refuse(x)
		t.scanChildren(x)
		return nil
	}
	arms, pats := make([]*MatchArm, len(x.Arms)), make([][]*syntax.Pattern, len(x.Arms))
	for i, a := range x.Arms {
		arms[i], pats[i] = &MatchArm{}, a.Patterns
		if !t.armPart(a.Patterns, func() { arms[i].X = t.expr(a.Body) }) {
			arms[i].X = nil
		}
	}
	live := t.coverArms(x, pats, arms)
	if !present(scrut) || slices.ContainsFunc(live, func(a *MatchArm) bool { return !present(a.X) }) {
		return nil
	}
	if kind != types.Bool {
		return &Match{T: t.typ(x), X: scrut, Arms: live}
	}
	then, els := t.boolArms(live)
	if then == nil || els == nil {
		return nil
	}
	return &If{T: t.typ(x), Cond: scrut, Then: then.X, Else: els.X}
}

// matchStmt is a `match` statement (CONFORMANCE.md §2.5): a MatchStmt, an IfStmt on a Bool.
func (t *translator) matchStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.MatchStmt)
	scrut, kind, ok := t.scrutinee(x.Scrutinee)
	if !ok {
		t.refuse(x)
		t.within(func() { t.scanStmt(x) })
		return nil
	}
	arms, pats := make([]*MatchArm, len(x.Arms)), make([][]*syntax.Pattern, len(x.Arms))
	for i, a := range x.Arms {
		arms[i], pats[i] = &MatchArm{}, a.Patterns
		if !t.armPart(a.Patterns, func() { arms[i].Body = t.armBlock(a) }) {
			arms[i].Body = refusedArm(arms[i].Body)
		}
	}
	live := t.coverArms(x, pats, arms)
	if kind != types.Bool {
		return &MatchStmt{X: scrut, Arms: live}
	}
	then, els := t.boolArms(live)
	if then == nil || els == nil {
		return nil
	}
	return &IfStmt{Cond: scrut, Then: then.Body, Else: els.Body}
}

// scrutinee is an enum, a Bool or a variant read of self (its case kind, as `is` reads it; DECISIONS 438), and its kind; false refuses the match.
func (t *translator) scrutinee(e syntax.Expr) (PExpr, types.Kind, bool) {
	switch k := t.kind(e); k {
	case types.Enum, types.Bool, types.VariantKind: // a Kind is refused at its `.kind`
		return t.expr(e), k, true
	case types.Variant:
		n, isRead := t.selfRead(syntax.Unparen(e), ctxIs)
		return n, k, isRead
	case types.Error:
		t.broken = true // the checker reported it
		return nil, k, true
	default:
		return nil, k, false
	}
}

// armPart runs f, translating an arm, inside the refusal of a pattern binding a name if any (decision 194); false when refused, the arm then left out of the IR (DECISIONS 578).
func (t *translator) armPart(ps []*syntax.Pattern, f func()) bool {
	i := slices.IndexFunc(ps, func(p *syntax.Pattern) bool { return p.Binder != nil && p.Binder.Name != syntax.Blank })
	if i < 0 {
		f()
		return true
	}
	t.refuse(ps[i])
	t.within(f)
	return false
}

// refusedArm stands in for a refused arm's body: no code, yet it never completes when the body did not, so what follows stays dropped (DECISIONS 578).
func refusedArm(b *Block) *Block {
	if !Terminates(b) {
		return nil
	}
	return &Block{T: b.T, Stmts: []Stmt{&ReturnStmt{}}}
}

// armBlock is a statement arm's block; an arm that is an expression is an expression statement,
// refused at its expression, which is still translated.
func (t *translator) armBlock(a *syntax.StmtArm) *Block {
	if a.Block != nil {
		return t.block(a.Block.Stmts)
	}
	t.refuse(a.X)
	t.within(func() { t.expr(a.X) })
	return nil
}

// coverArms gives each arm what MatchInfo.Covers says it covers, in pattern order, or Default for
// a live `_`, and drops an arm covering nothing (W3601), translated all the same. A match the
// checker left inexhaustive (E3601) breaks the fn.
func (t *translator) coverArms(n syntax.Node, pats [][]*syntax.Pattern, arms []*MatchArm) []*MatchArm {
	info := t.s.info.Matches[n]
	if info == nil || !info.Exhaustive || len(info.Covers) != len(arms) {
		t.broken = true
		return nil
	}
	var live []*MatchArm
	for i, a := range arms {
		// A `_` the checker reported unreachable (W3601) covers nothing: a dead `_` arm is no default.
		a.Default = slices.ContainsFunc(pats[i], wildcard) && !slices.Contains(info.Unreachable, i)
		if !a.Default {
			a.Members = info.Covers[i]
		}
		if a.Default || len(a.Members) > 0 {
			live = append(live, a)
		}
	}
	return live
}

func wildcard(p *syntax.Pattern) bool { return p.Keyword == syntax.TokUnderscore }

// boolArms are the arms covering true (1) and false (0), maybe one shared arm; nil, breaking the fn, when one is missing.
func (t *translator) boolArms(arms []*MatchArm) (then, els *MatchArm) {
	then, els = covering(arms, 1), covering(arms, 0)
	if then == nil || els == nil {
		t.broken = true
	}
	return then, els
}

// covering is the arm naming index, else the default arm.
func covering(arms []*MatchArm, index int) *MatchArm {
	if i := slices.IndexFunc(arms, func(a *MatchArm) bool { return slices.Contains(a.Members, index) }); i >= 0 {
		return arms[i]
	}
	if i := slices.IndexFunc(arms, func(a *MatchArm) bool { return a.Default }); i >= 0 {
		return arms[i]
	}
	return nil
}
