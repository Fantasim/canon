package ir

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// translator turns one translated fn's body into IR: block translates each statement and expression once, dead ones included; refused marks a finding, broken what the checker reported, badRes a refused result, whose conversions are not judged.
type translator struct {
	s        *stage
	u        *unit
	site     *fnSite
	file     *syntax.File
	exprs    map[syntax.Expr]PExpr
	reads    map[string]*pendingRead
	order    []*pendingRead
	uses     []readUse
	refReads map[*ReadRef]*pendingRead // each use's read, by its ReadRef (readOf)
	pairs    int                       // the operand pairs chain folds checked, which bound their cost (TestSelfEvidentLongChain)
	reported map[source.Span]bool
	letOf    map[syntax.Expr]syntax.Stmt // the `let` or `var` a value initialises, which names its refused conversion
	loopAt   map[Stmt]source.Span        // each loop's head, where E9010 reports
	callAt   map[*CallFn]source.Span     // each call of an export fn outside a refused construct, where E9001 `recursion` reports
	open     map[*ForRange]bool          // the loops over an open range `a..`, whose count is unbounded
	names    map[string]bool             // the names a bound operand must not take (fnNames), filled at the first
	clashes  map[string]bool             // the names an inlined arm's declaration must not keep (clashNames), filled at the first inlined arm
	safeLits map[syntax.Expr]bool        // the unsafe Int literals a comparison exempts from E8101 (markCompared)
	pre      []Stmt                      // the LetStmts binding a statement's operands, which its block writes first (bindStmt)
	inside   int                         // > 0 while scanning inside a refused construct: no further E9001 (decision 194)
	loops    int                         // > 0 inside a loop's body, where `break` and `continue` belong
	binds    int                         // the bound operands named so far (bindName)
	badRes   bool
	refused  bool
	broken   bool

	refusedParams map[string]bool       // the parameters E9006 refuses: an expression rooted at one reports nothing more (rootedAtRefusedParam)
	refusedLoops  map[check.Object]bool // the `for` binders over an expression rooted at one, rooted at it too (refusedBinders)
}

// translation is a translated fn's translator and the body it built, kept until the whole package
// is translated: recursion and work are judged over the calls between bodies.
type translation struct {
	t                  *translator
	body               PExpr
	paramsOK, resultOK bool
	recursive          bool // the fn is in a cycle of translated calls (refuseRecursion)
}

// translateFns fills Body and Reads of u's translated fns, or refuses each one outside the portable subset (CONFORMANCE.md §2, DECISIONS 37, 204), recursion and a loop past the work cap included (§2.5, DECISIONS 522 (D-CTLFOR), 523 (D-CTLREC)).
func (s *stage) translateFns(u *unit) {
	var all []*translation
	for _, site := range s.ownFns(u) {
		if site.fn.Kind != FnTranslated || s.info.Broken[site.obj] || site.decl.Body == nil {
			continue
		}
		all = append(all, s.translateFn(u, site))
	}
	refuseRecursion(all)
	capWork(all)
	for _, tr := range all {
		tr.finish()
		tr.refusedOverCells()
	}
}

// translateFn translates one fn's signature and body.
func (s *stage) translateFn(u *unit, site *fnSite) *translation {
	refusedParams, paramsOK := s.checkTranslatedParams(u, site)
	resultOK := s.checkTranslatedResult(u, site)
	t := &translator{
		s: s, u: u, site: site, file: site.obj.File(), exprs: map[syntax.Expr]PExpr{},
		reads: map[string]*pendingRead{}, reported: map[source.Span]bool{}, letOf: map[syntax.Expr]syntax.Stmt{},
		loopAt: map[Stmt]source.Span{}, callAt: map[*CallFn]source.Span{}, open: map[*ForRange]bool{}, badRes: !resultOK,
		refusedParams: refusedParams,
	}
	t.refusedLoops = t.refusedBinders()
	body := t.body(site.decl.Body.Stmts)
	t.broken = t.broken || untypedNone(body) // a `none` no place typed: no target writes it (decision 196)
	return &translation{t: t, body: body, paramsOK: paramsOK, resultOK: resultOK}
}

// finish gives the fn its Body and Reads, unless something refused or broke it.
func (tr *translation) finish() {
	t, site := tr.t, tr.t.site
	if t.broken && !t.refused && t.s.errorless() {
		site.fn.Err = fmt.Errorf(fmtUntranslated, ErrInternal, site.label)
	}
	if !tr.paramsOK || !tr.resultOK || t.refused || t.broken || !t.nameReads() {
		return
	}
	site.fn.Body = tr.body
	site.fn.Reads = t.finishReads()
}

// refusedOverCells is E9002 `translated` (`translatedHuge` past int64) beside the findings that refuse a fn whose finite parameters hold more than types.MaxLookupCells combinations, so its signature alone made it translated (SPEC §9.4, CONFORMANCE.md §8, DECISIONS 529); a fn the checker broke gets none.
func (tr *translation) refusedOverCells() {
	t := tr.t
	if t.site.fn.Body != nil || !t.refused && tr.paramsOK && tr.resultOK {
		return
	}
	c, finite := finiteCombinations(t.site)
	switch {
	case !finite || c.n <= types.MaxLookupCells:
	case c.huge:
		t.u.report(diag.E9002.AtTranslatedHuge(t.site.span(), t.site.label))
	default:
		t.u.report(diag.E9002.AtTranslated(t.site.span(), t.site.label, c.n))
	}
}

// finiteCombinations is the product of the value counts of a fn's parameters, when each one is finite (SPEC §9.4, DECISIONS 529, 530).
func finiteCombinations(site *fnSite) (cellCount, bool) {
	method, total := site.recv != nil, cellCount{n: 1}
	for _, p := range site.sig.Params {
		c, isInt := intCount(p, method)
		if !isInt {
			k, ok := types.DomainSize(p, method)
			if !ok {
				return cellCount{}, false
			}
			c = cellCount{n: k}
		}
		total = total.times(c)
	}
	return total, true
}

// errorless reports that no bag holds an error: a fn the checker left untranslatable then breaks an invariant (decision 196).
func (s *stage) errorless() bool {
	n := 0
	for _, bag := range s.in.Bags { //canon:unordered a sum
		n += bag.Summary().Errors
	}
	return n == 0
}

// scanStmt translates the expressions and nested statements of a refused statement.
func (t *translator) scanStmt(st syntax.Node) {
	for c := range syntax.Children(st) {
		switch x := c.(type) {
		case syntax.Expr:
			t.expr(x)
		case *syntax.Block:
			t.block(x.Stmts)
		case *syntax.StmtArm:
			t.scanStmt(x)
		}
	}
}

// within runs f inside a refused construct: what f finds reports every code but E9001.
func (t *translator) within(f func()) {
	t.inside++
	f()
	t.inside--
}

// storeChecks reports a type whose store checks the value: a sized integer, Float32, a Duration, or any written refinement, an optional's value's included (checked when present, EVALUATION.md §4.3); a `past` alone checks nothing (TYPES.md §8.4).
func storeChecks(ty types.Type) bool {
	if inner, optional := unwrapOptional(ty); optional {
		return storeChecks(inner)
	}
	if r, refined := ty.Underlying().(*types.Refined); refined {
		return r.Range != nil || r.Pattern != nil || r.Where != nil || r.Asset != nil || storeChecks(r.Of)
	}
	b, ok := ty.Base().(types.Basic)
	if !ok {
		return false
	}
	switch b.K {
	case types.Int:
		return b != types.IntType
	case types.Float:
		return b != types.FloatType
	default:
		return b.K == types.Duration
	}
}

// body is the fn's Body: the value of a lone `return`, else its statements as a Block.
func (t *translator) body(stmts []syntax.Stmt) PExpr {
	b := t.block(stmts)
	if len(stmts) == 1 && len(b.Stmts) == 1 {
		if r, ok := b.Stmts[0].(*ReturnStmt); ok {
			return r.X
		}
	}
	return b
}

// block is stmts as IR statements, one per source statement (after the LetStmts binding its operands, bindStmt), up to the first that never completes (Terminates): the IR stays linear in the source. Every statement is translated, dead ones included, so each finding is reported.
func (t *translator) block(stmts []syntax.Stmt) *Block {
	b := &Block{T: t.site.fn.Result}
	outer, done := t.pre, false
	for _, st := range stmts {
		t.pre = nil
		s := t.stmt(st)
		if s != nil && !done {
			b.Stmts = append(append(b.Stmts, t.pre...), s)
			done = terminates(s)
		}
	}
	t.pre = outer
	return b
}

// refuse reports n as outside the portable subset (E9001), once per construct.
func (t *translator) refuse(n syntax.Node) {
	t.refuseAs(n, diag.E9001.AtConstruct)
}

// refuseAs reports n as E9001 in the variant at builds, naming n by its head, unless inside a refused construct (decision 194) or rooted at a parameter E9006 refuses (DECISIONS 645).
func (t *translator) refuseAs(n syntax.Node, at func(span, construct source.Span, fn string) *diag.Builder) {
	if t.inside > 0 || t.rootedAtRefusedParam(n) {
		t.refused = true
		return
	}
	t.report(t.headSpan(n), func(sp source.Span) *diag.Builder { return at(sp, sp, t.site.label) })
}

// report reports one finding at sp unless one was already, and refuses the fn.
func (t *translator) report(sp source.Span, b func(source.Span) *diag.Builder) {
	t.refused = true
	if t.reported[sp] {
		return
	}
	t.reported[sp] = true
	t.u.report(b(sp))
}

// headSpan names a construct in a message: a block construct by its head (`for x in xs`,
// `while c`, `match x`), anything else whole.
func (t *translator) headSpan(n syntax.Node) source.Span {
	var tail syntax.Node
	switch x := n.(type) {
	case *syntax.ForStmt:
		tail = x.Iter
	case *syntax.WhileStmt:
		tail = x.Cond
	case *syntax.MatchStmt:
		tail = x.Scrutinee
	case *syntax.MatchExpr:
		tail = x.Scrutinee
	}
	sp := t.file.Span(n)
	if tail != nil {
		sp.End = t.file.Span(tail).End
	}
	return sp
}

// rootedAtRefusedParam reports n as an expression rooted at a parameter E9006 refuses: its selectors, indexes, call receivers and `?.` lead down to that parameter's name, which then reports nothing more, its E9006 being the fn's finding (CONFORMANCE.md §2.1, DECISIONS 645). A local that shadows the parameter's name is not the parameter.
func (t *translator) rootedAtRefusedParam(n syntax.Node) bool {
	e, isExpr := n.(syntax.Expr)
	for isExpr && e != nil && len(t.refusedParams) > 0 {
		switch x := syntax.Unparen(e).(type) {
		case *syntax.SelectorExpr:
			e = x.X
		case *syntax.IndexExpr:
			e = x.X
		case *syntax.CallExpr:
			e = x.Fun
		case *syntax.IdentExpr:
			return t.refusedParam(x)
		default:
			return false
		}
	}
	return false
}

// refusedParam reports x as naming a declared parameter of the fn that E9006 refuses, or the binder of a `for` over an expression rooted at one (refusedBinders).
func (t *translator) refusedParam(x *syntax.IdentExpr) bool {
	o := t.s.info.Uses[x]
	if o == nil || t.refusedLoops[o] {
		return o != nil
	}
	if o.Kind() != check.ObjParam {
		return false
	}
	i := t.paramIndex(o)
	return i >= 0 && t.refusedParams[t.site.fn.Params[i].Name]
}

// refusedBinders are the binders of the body's `for` loops whose list is rooted at a parameter E9006 refuses, an outer such binder included: their uses are that parameter's (DECISIONS 645). Each is the checker's object, so a local of the same name elsewhere is still judged.
func (t *translator) refusedBinders() map[check.Object]bool {
	out := map[check.Object]bool{}
	if len(t.refusedParams) == 0 {
		return out
	}
	t.refusedLoops = out // an outer loop's binders are known before an inner loop's list is judged
	syntax.Inspect(t.site.decl.Body, func(n syntax.Node) bool {
		if x, isFor := n.(*syntax.ForStmt); isFor && x.Iter != nil && t.rootedAtRefusedParam(x.Iter) {
			for _, v := range x.Vars {
				if o := t.s.info.Defs[v]; v != nil && o != nil {
					out[o] = true
				}
			}
		}
		return true
	})
	return out
}
