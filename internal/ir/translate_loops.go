package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// forStmt is a one-binder `for` over a range written in its header or over a list, any other refused at its head (CONFORMANCE.md §2.5, DECISIONS 522 (D-CTLFOR)).
func (t *translator) forStmt(st syntax.Stmt) Stmt {
	x := st.(*syntax.ForStmt)
	if t.rootedAtRefusedParam(x.Iter) { // a use of a refused parameter: its list and body judged as anywhere (DECISIONS 645)
		t.refused = true
		t.useOperands(x.Iter)
		t.loopBody(x)
		return nil
	}
	if len(x.Vars) != 1 {
		t.refuse(x)
		t.scanLoop(x)
		return nil
	}
	if r, isRange := syntax.Unparen(x.Iter).(*syntax.RangeExpr); isRange {
		return t.forRange(x, r)
	}
	switch k := t.kind(x.Iter); {
	case k == types.List && t.listSource(x.Iter):
		return t.forList(x)
	case k == types.Error: // the checker reported it
	default:
		t.refuse(x)
	}
	t.scanLoop(x)
	return nil
}

// listSource reports a list parameter or a read of self or of a structured parameter, the lists a loop iterates and `len()` and an index read (CONFORMANCE.md §2.2, §2.5; DECISIONS 524 (D-STRUCTPARAM), 526 (D-LISTPARAM)); a list local is not one.
func (t *translator) listSource(e syntax.Expr) bool {
	if id, isName := syntax.Unparen(e).(*syntax.IdentExpr); isName {
		if o := t.s.info.Uses[id]; o != nil && o.Kind() == check.ObjParam {
			return true
		}
	}
	return t.rooted(e)
}

// scanLoop translates the header and body of a loop left out, the body inside the loop (decision 194).
func (t *translator) scanLoop(x *syntax.ForStmt) {
	t.inLoop(func() { t.within(func() { t.scanStmt(x) }) })
}

// forRange runs its body from Lo up to Hi, each evaluated once, Lo first; an open range (`a..`)
// has no Hi, and its count is unbounded (E9010, capWork).
func (t *translator) forRange(x *syntax.ForStmt, r *syntax.RangeExpr) Stmt {
	if r.Lo == nil {
		t.broken = true // `..b` is E3025
		return nil
	}
	n := &ForRange{Var: loopVar(x), Lo: t.expr(r.Lo), Inclusive: r.Op == syntax.TokRangeIncl}
	if r.Hi != nil {
		n.Hi = t.expr(r.Hi)
	}
	n.Body = t.loopBody(x)
	if n.Lo == nil || r.Hi != nil && n.Hi == nil {
		return nil // a refused bound refuses the loop: its body counts for no rule (DECISIONS 578)
	}
	if r.Hi == nil {
		t.open[n] = true
	}
	t.loopAt[n] = t.headSpan(x)
	return n
}

// forList runs its body once per element of the list, evaluated once; a refused list refuses the loop, as a refused bound does.
func (t *translator) forList(x *syntax.ForStmt) Stmt {
	n := &ForList{Var: loopVar(x), List: t.expr(x.Iter)}
	n.Body = t.loopBody(x)
	if n.List == nil {
		return nil
	}
	t.loopAt[n] = t.headSpan(x)
	return n
}

// loopVar is the name a loop binds, "" for `_`.
func loopVar(x *syntax.ForStmt) string {
	if v := x.Vars[0]; v != nil && v.Name != syntax.Blank {
		return v.Name
	}
	return ""
}

// loopBody is a loop's body, translated inside it.
func (t *translator) loopBody(x *syntax.ForStmt) *Block {
	b := &Block{T: t.site.fn.Result}
	if x.Body == nil {
		t.broken = true
		return b
	}
	t.inLoop(func() { b = t.block(x.Body.Stmts) })
	return b
}

// inLoop runs f inside a loop's body, where `break` and `continue` belong.
func (t *translator) inLoop(f func()) {
	t.loops++
	f()
	t.loops--
}

func (t *translator) breakStmt(syntax.Stmt) Stmt { return t.jump(&BreakStmt{}) }

func (t *translator) continueStmt(syntax.Stmt) Stmt { return t.jump(&ContinueStmt{}) }

// jump is `break` or `continue`, which leave the innermost loop's iteration (CONFORMANCE.md §2.5); outside any loop it is E1134, the parser's.
func (t *translator) jump(s Stmt) Stmt {
	if t.loops == 0 {
		t.broken = true
		return nil
	}
	return s
}

// capWork is E9010 at each outermost loop whose work passes workCap, a fn the checker broke not judged (CONFORMANCE.md §2.5, DECISIONS 522 (D-CTLFOR)).
func capWork(all []*translation) {
	works := newFnWorks(all)
	for _, tr := range all {
		if tr.t.broken {
			continue
		}
		w := works.walker(tr)
		w.over = func(s Stmt, work uint64) {
			if work > workCap {
				tr.t.reportLoop(s)
			}
		}
		w.body(tr.body)
	}
}

// reportLoop is E9010 at the head of loop s, which refuses the fn.
func (t *translator) reportLoop(s Stmt) {
	if sp, at := t.loopAt[s]; at {
		t.report(sp, func(sp source.Span) *diag.Builder { return diag.E9010.At(sp, sp, workCap, t.site.label) })
	}
}

// fnWorks is each translated fn's whole work, memoised over the calls of the built bodies, which
// form a DAG once recursion is refused: a fn of a cycle, a broken one, and a lookup do none.
type fnWorks struct {
	of   map[*ExportFn]*translation
	memo map[*ExportFn]uint64
	busy map[*ExportFn]bool
}

func newFnWorks(all []*translation) *fnWorks {
	f := &fnWorks{of: map[*ExportFn]*translation{}, memo: map[*ExportFn]uint64{}, busy: map[*ExportFn]bool{}}
	for _, tr := range all {
		f.of[tr.t.site.fn] = tr
	}
	return f
}

// walker walks tr's body, a call adding its callee's whole work.
func (f *fnWorks) walker(tr *translation) *workWalk {
	return &workWalk{open: tr.t.open, callee: f.work}
}

func (f *fnWorks) work(fn *ExportFn) uint64 {
	tr := f.of[fn]
	if tr == nil || tr.recursive || tr.t.broken || f.busy[fn] {
		return 0
	}
	if n, done := f.memo[fn]; done {
		return n
	}
	f.busy[fn] = true
	n := f.walker(tr).body(tr.body)
	delete(f.busy, fn)
	f.memo[fn] = n
	return n
}
