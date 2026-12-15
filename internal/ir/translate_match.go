package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// matchExpr is a `match` expression (CONFORMANCE.md §2.5): a Match, on a Bool or Bool? its lowering (boolLowerExpr).
func (t *translator) matchExpr(e syntax.Expr) PExpr {
	x := e.(*syntax.MatchExpr)
	scrut, kind, ok := t.scrutinee(x.Scrutinee)
	if !ok {
		t.refuse(x)
		t.scanChildren(x)
		return nil
	}
	ty := t.typ(x)
	arms, pats := make([]*MatchArm, len(x.Arms)), make([][]*syntax.Pattern, len(x.Arms))
	for i, a := range x.Arms {
		arms[i], pats[i] = &MatchArm{}, a.Patterns
		if !t.armPart(a.Patterns, func() { arms[i].X = t.exprAs(a.Body, ty) }) {
			arms[i].X = nil
		}
	}
	live := t.coverArms(x, pats, arms)
	if !present(scrut) || slices.ContainsFunc(live, func(a *MatchArm) bool { return !present(a.X) }) {
		return nil
	}
	for _, a := range live {
		a.X = t.typedNone(a.X, ty)
	}
	if kind != types.Bool {
		return &Match{T: ty, X: scrut, Arms: live}
	}
	then, els := t.boolArms(live)
	if then == nil || els == nil {
		return nil
	}
	absent, ok := t.absentArm(x.Scrutinee, live)
	if !ok {
		return nil
	}
	return t.boolLowerExpr(scrut, ty, then, els, absent)
}

// matchStmt is a `match` statement (CONFORMANCE.md §2.5): a MatchStmt, on a Bool or Bool? its lowering (boolLower).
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
	absent, ok := t.absentArm(x.Scrutinee, live)
	if !ok {
		return nil
	}
	return t.boolLower(scrut, then, els, absent)
}

// absentArm is the arm covering none when the scrutinee e is optional, nil on a Bool; false, breaking the fn, when no arm covers none.
func (t *translator) absentArm(e syntax.Expr, arms []*MatchArm) (*MatchArm, bool) {
	if !optionalType(t.s.info.Types[syntax.Unparen(e)]) {
		return nil, true
	}
	absent := covering(arms, check.NoneIndex)
	if absent == nil {
		t.broken = true
	}
	return absent, absent != nil
}

// boolLowerExpr is a match expression of type ty on the Bool or Bool? v, each arm's value written once (CODEGEN.md §5.10; DECISIONS 653): absent is the arm covering none, nil on a Bool; v, but a leaf, is bound once, before any arm (bindOnce), also where an arm covering every value reads it nowhere, for its faults, the bound name then unread (UnreadLets).
func (t *translator) boolLowerExpr(v PExpr, ty TypeRef, then, els, absent *MatchArm) PExpr {
	if absent == nil && then != els {
		return &If{T: ty, Cond: v, Then: then.X, Else: els.X}
	}
	return t.bindOnce(v, func(v PExpr) PExpr {
		if distinct(then, els, absent) {
			return &If{T: ty, Cond: t.isNone(v), Then: absent.X, Else: &If{T: ty, Cond: presentValue(v), Then: then.X, Else: els.X}}
		}
		cond, yes, no := t.boolTest(v, then, els, absent)
		if cond == nil {
			return yes.X
		}
		return &If{T: ty, Cond: cond, Then: yes.X, Else: no.X}
	})
}

// boolLower is a match statement on the Bool or Bool? v, each arm's block written once (CODEGEN.md §5.10; DECISIONS 653), as boolLowerExpr: an arm covering every value is its statements in place, a name it declares that would clash renamed (inline); a refused v is no statement.
func (t *translator) boolLower(v PExpr, then, els, absent *MatchArm) Stmt {
	whole := then == els && (absent == nil || absent == then)
	if absent == nil && !whole {
		return &IfStmt{Cond: v, Then: then.Body, Else: els.Body}
	}
	if v == nil {
		return nil // refused or broken, already noted
	}
	v = t.bindStmt(v)
	if distinct(then, els, absent) {
		inner := &IfStmt{Cond: presentValue(v), Then: then.Body, Else: els.Body}
		return &IfStmt{Cond: t.isNone(v), Then: absent.Body, Else: &Block{T: t.site.fn.Result, Stmts: []Stmt{inner}}}
	}
	cond, yes, no := t.boolTest(v, then, els, absent)
	if cond == nil {
		return t.inline(yes.Body)
	}
	return &IfStmt{Cond: cond, Then: yes.Body, Else: no.Body}
}

// boolTest is the one test over v of a Bool or Bool? match whose arms are not an optional's three distinct ones, and the arms it selects (CODEGEN.md §5.10; DECISIONS 653): none when one arm covers every value; v on a Bool; on an optional, the presence test joined to the value by `and` when none shares the arm of false, by `or` when it shares the arm of true, so the value is read only when present, and the presence test alone when true and false share an arm.
func (t *translator) boolTest(v PExpr, then, els, absent *MatchArm) (cond PExpr, yes, no *MatchArm) {
	switch {
	case then == els && (absent == nil || absent == then):
		return nil, then, nil
	case absent == nil:
		return v, then, els
	case then == els:
		return t.isNone(v), absent, then
	case absent == els:
		present := &Unary{T: t.s.ref(types.BoolType), Op: OpNot, X: t.isNone(v)}
		return &Binary{T: present.T, Op: OpAnd, X: present, Y: presentValue(v)}, then, els
	}
	return &Binary{T: t.s.ref(types.BoolType), Op: OpOr, X: t.isNone(v), Y: presentValue(v)}, then, els
}

// distinct reports an optional's three arms, none shared.
func distinct(then, els, absent *MatchArm) bool {
	return absent != nil && absent != then && absent != els && then != els
}

// inline writes the statements of b where the statement that holds it stands, a name b declares that would clash there renamed (renameDecls): all but the last before it, as a bound operand is (bindStmt), and the last as that statement; nil for none.
func (t *translator) inline(b *Block) Stmt {
	if b != nil {
		t.renameDecls(b)
		t.pre = append(t.pre, b.Stmts...)
	}
	if len(t.pre) == 0 {
		return nil
	}
	last := t.pre[len(t.pre)-1]
	t.pre = t.pre[:len(t.pre)-1]
	return last
}

// scrutinee is an enum, a Bool, an optional of these, or a variant read of self or of a structured parameter (its case kind, as `is` reads it; DECISIONS 438, 520 (D-CTLMATCH)), and its kind, an optional's value's; false refuses the match. An optional Bool, tested then read, is bound once unless a leaf (bindOnce, bindStmt; DECISIONS 525 (D-OPTPARAM)).
func (t *translator) scrutinee(e syntax.Expr) (PExpr, types.Kind, bool) {
	k := t.kind(e)
	if k == types.Optional {
		inner, _ := unwrapOptional(t.checked(e))
		if k = inner.Base().Kind(); k != types.Enum && k != types.Bool {
			return nil, k, false
		}
		return t.expr(e), k, true
	}
	switch k {
	case types.Enum, types.Bool, types.VariantKind: // a Kind is refused at its `.kind`
		return t.expr(e), k, true
	case types.Variant:
		n, isRead := t.rootRead(syntax.Unparen(e), ctxIs)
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
