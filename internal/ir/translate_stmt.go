package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// stmtFn translates one kind of statement; nil when it is refused or broken.
type stmtFn func(t *translator, st syntax.Stmt) Stmt

// stmtTable dispatches on the statement kind, one without handler refused (DECISIONS 26); init fills it, as handlers recurse.
var stmtTable [syntax.NodeKindCount]stmtFn

func init() {
	stmtTable = [syntax.NodeKindCount]stmtFn{
		syntax.KindLetStmt: (*translator).letStmt, syntax.KindVarStmt: (*translator).varStmt,
		syntax.KindAssignStmt: (*translator).assignStmt, syntax.KindIfStmt: (*translator).ifStmt,
		syntax.KindMatchStmt: (*translator).matchStmt, syntax.KindReturnStmt: (*translator).returnStmt,
		syntax.KindWhileStmt: (*translator).whileStmt, syntax.KindBadStmt: (*translator).badStmt,
		syntax.KindForStmt: (*translator).forStmt, syntax.KindBreakStmt: (*translator).breakStmt,
		syntax.KindContinueStmt: (*translator).continueStmt,
	}
}

// stmt translates one statement; another (an expression statement) is refused, its children translated (decision 194).
func (t *translator) stmt(st syntax.Stmt) Stmt {
	if fn := stmtTable[st.Kind()]; fn != nil {
		return fn(t, st)
	}
	t.refuse(st)
	t.within(func() { t.scanStmt(st) })
	return nil
}

// letStmt is `let x [: T] = e` (CONFORMANCE.md §2.2).
func (t *translator) letStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.LetStmt)
	value, _, written := t.local(x, x.Name, x.Type, x.Value)
	return &LetStmt{Name: x.Name.Name, Value: value, Check: written}
}

// varStmt is `var x [: T] = e`: x has the written type, else e's, refined (TYPES.md §12.7).
func (t *translator) varStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.VarStmt)
	value, ty, written := t.local(x, x.Name, x.Type, x.Value)
	return &VarStmt{Name: x.Name.Name, T: ty, Value: value, Check: written}
}

// local is a declaration's value, type and written type when its store checks; a storing one (a var, a typed let) of an uncheckable refinement, an optional's value's included, or of a list whose elements a store would check, is refused (DECISIONS 575; CONFORMANCE.md §2.2: element checks are a list parameter's, on entry).
func (t *translator) local(decl syntax.Stmt, name *syntax.Ident, written syntax.Type, value syntax.Expr) (PExpr, TypeRef, *TypeRef) {
	t.letOf[syntax.Unparen(value)] = decl
	obj := t.s.info.Defs[name]
	if obj == nil || obj.Type() == nil {
		t.broken = true
		return t.expr(value), TypeRef{Kind: types.Error}, nil
	}
	ty := obj.Type()
	v := t.exprAs(value, t.s.ref(ty))
	_, isLet := decl.(*syntax.LetStmt)
	if (written != nil || !isLet) && uncheckedLocal(ty) {
		t.refuse(decl)
		v = nil // the value is inside the refused declaration (DECISIONS 578)
	}
	ref := t.s.ref(ty)
	if written == nil || !storeChecks(ty) {
		return v, ref, nil
	}
	return v, ref, &ref
}

// uncheckedLocal reports a local type whose store no translation checks: an uncheckable refinement or an asset, on the value or on an optional's value, or a list whose elements a store would check (CONFORMANCE.md §2.2).
func uncheckedLocal(ty types.Type) bool {
	inner, _ := unwrapOptional(ty)
	return uncheckable(ty) != nil || isAsset(ty) || uncheckable(inner) != nil || isAsset(inner) || checkedElements(inner)
}

// assignStmt is `x = e` or `x op= e`, stored at x's type; an element assignment is refused (CONFORMANCE.md §2.2).
func (t *translator) assignStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.AssignStmt)
	target, isName := syntax.Unparen(x.Target).(*syntax.IdentExpr)
	if !isName {
		t.refuse(x)
		t.within(func() { t.scanStmt(x) })
		return nil
	}
	o := t.s.info.Uses[target]
	if o == nil || o.Kind() != check.ObjLocal || o.Type() == nil {
		t.broken = true
		return nil
	}
	ty := t.s.ref(o.Type())
	var value PExpr
	if op, isCompound := compoundOps[x.Op]; isCompound {
		value = t.compound(x, target, op, ty)
	} else {
		value = t.exprAs(x.Value, ty)
	}
	if assignsItself(value, o.Name()) && !checksItself(o) {
		return nil // CODEGEN.md §5.10 (GEN-TAUTOLOGY)
	}
	return &AssignStmt{Name: o.Name(), T: ty, Value: value}
}

// checksItself reports a var whose self-assignment applies a check, so it is written as that check: the var has no written type its value was checked against when stored, and its type carries one, an optional's value's included (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func checksItself(o check.Object) bool {
	d, isVar := o.Decl().(*syntax.VarStmt)
	return isVar && d.Type == nil && assignChecks(o.Type())
}

// assignChecks reports a type whose store checks a value of that type (CONFORMANCE.md §2.3, EVALUATION.md §4.3): a sized integer's or a Duration's range (E3201), a range refinement (E3204), an optional's value's; a Float32 value is stored as it is.
func assignChecks(ty types.Type) bool {
	inner, _ := unwrapOptional(ty)
	if refinement(inner, func(r *types.Refined) bool { return r.Range != nil && checkedRanges[r.Of.Base().Kind()] }) != nil {
		return true
	}
	b, isBasic := inner.Base().(types.Basic)
	return isBasic && (b.K == types.Duration || b.K == types.Int && b != types.IntType)
}

// assignsItself reports a value that is the local name itself, an optional one narrowed and wrapped included: a self-assignment, written only when it checks (checksItself).
func assignsItself(value PExpr, name string) bool {
	for {
		switch x := value.(type) {
		case *Wrap:
			value = x.X
		case *Unwrap:
			value = x.X
		case *LocalRef:
			return x.Name == name
		default:
			return false
		}
	}
}

// compound is `x op e`, x read first (EVALUATION.md §4.1), typed from both operands, converted once to the var's width (DECISIONS 534); an operator the subset lacks there (a String `+=`) is refused.
func (t *translator) compound(x *syntax.AssignStmt, target *syntax.IdentExpr, op Op, store TypeRef) PExpr {
	if !t.operandsFit(op, target, x.Value) {
		t.refuseScan(x, x.Value)
		return nil
	}
	old, v := t.expr(target), t.expr(x.Value)
	if !present(old, v) {
		return nil
	}
	old, v = t.widened(old, v)
	ty := t.computed(t.typ(target))
	if ty.Kind == types.Float {
		ty = t.computed(old.Type())
	}
	return t.toWidth(&Binary{T: ty, Op: op, X: old, Y: v}, store)
}

func (t *translator) ifStmt(st syntax.Stmt) Stmt {
	return t.ifElse(st.(*syntax.IfStmt))
}

// ifElse is an `if` statement; an `else if` is an Else block holding the next IfStmt.
func (t *translator) ifElse(x *syntax.IfStmt) *IfStmt {
	out := &IfStmt{Cond: t.expr(x.Cond), Then: &Block{T: t.site.fn.Result}}
	if x.Then != nil {
		out.Then = t.block(x.Then.Stmts)
	}
	switch {
	case x.ElseIf != nil:
		out.Else = &Block{T: t.site.fn.Result, Stmts: []Stmt{t.ifElse(x.ElseIf)}}
	case x.Else != nil:
		out.Else = t.block(x.Else.Stmts)
	}
	return out
}

func (t *translator) returnStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.ReturnStmt)
	if x.Value == nil {
		t.broken = true // E3019
		return nil
	}
	res := t.site.fn.Result
	switch inner, _ := unwrapOptional(t.site.sig.Result); {
	case t.badRes && t.valueOperand(x.Value): // a value of the refused result type (E9004) is not judged
		var n PExpr
		t.within(func() { n = t.expr(x.Value) })
		return &ReturnStmt{X: n}
	case structuredRecord(inner) != nil: // a record result is built (CONFORMANCE.md §2.6)
		return &ReturnStmt{X: t.typedNone(t.recordValue(x.Value, true), res)}
	}
	return &ReturnStmt{X: t.exprAs(x.Value, res)}
}

// whileStmt is refused, naming `for`: a translated loop ends by construction (CONFORMANCE.md §2.5).
func (t *translator) whileStmt(st syntax.Stmt) Stmt {
	t.refuseAs(st, diag.E9001.AtWhile)
	t.inLoop(func() { t.within(func() { t.scanStmt(st) }) })
	return nil
}

func (t *translator) badStmt(syntax.Stmt) Stmt {
	t.broken = true
	return nil
}
