package progen_test

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fstmtProd writes one statement or more (a var a loop then assigns, the loop); false when it
// does not apply here (no var to assign, no loop to leave, no budget left).
type fstmtProd func(g *fgen, depth int) ([]fstmt, bool)

// The statements of a body, of a loop's body and of a match arm. init sets them: genFor and
// genMatchStmt write bodies, which read them.
var bodyStmts, loopStmts, armStmts []fstmtProd

func init() {
	bodyStmts = []fstmtProd{genLetStmt, genLetStmt, genVarStmt, genEarlyReturn, genAssign, genFor, genMatchStmt}
	loopStmts = []fstmtProd{genAssign, genAssign, genJump, genEarlyReturn, genFor, genMatchStmt}
	armStmts = []fstmtProd{genAssign, genAssign, genJump, genEarlyReturn}
}

// genStmt is the next statements of a block from prods; nil when none applies.
func (g *fgen) genStmt(prods []fstmtProd, depth int) []fstmt {
	for range stmtTries {
		if g.budget <= 0 {
			return nil
		}
		g.budget--
		if out, ok := progen.Pick(g.r, prods)(g, depth); ok {
			return out
		}
		g.budget++
	}
	return nil
}

// genBlock is a block of one to most statements from prods.
func (g *fgen) genBlock(prods []fstmtProd, most, depth int) []fstmt {
	var body []fstmt
	for range 1 + g.r.Intn(most) {
		body = append(body, g.genStmt(prods, depth)...)
	}
	return body
}

func genLetStmt(g *fgen, depth int) ([]fstmt, bool) {
	return []fstmt{g.genLet(depth)}, true
}

// genVarStmt declares a var, typed, or with its initializer's type, refinement included (TYPES.md §12.7).
func genVarStmt(g *fgen, depth int) ([]fstmt, bool) {
	return []fstmt{g.declVar(g.genType(), depth)}, true
}

// declVar declares a var of type t.
func (g *fgen) declVar(t ftype, depth int) fstmt {
	s := g.genLetOf(t, depth)
	s.isVar, s.bound.name = true, fmt.Sprintf("%s%d", formulaVar, g.varNum)
	g.varNum++
	s.tag = map[bool]string{true: tagVarTyped, false: tagVar}[s.typed]
	g.scope[len(g.scope)-1].name = s.bound.name
	g.vars = append(g.vars, *s.bound)
	return s
}

// genEarlyReturn is `if c { return e }`, in a body, a loop or an arm.
func genEarlyReturn(g *fgen, depth int) ([]fstmt, bool) {
	tag := tagEarlyReturn
	if g.loops > 0 {
		tag = tagLoopReturn
	}
	return []fstmt{{unit: g.unit(), tag: tag, cond: g.cond(depth), expr: g.storeExpr(g.fn.result, depth)}}, true
}

// cond is a statement condition, one in constCondOdds a constant shape (CODEGEN.md §6, DECISIONS 320).
func (g *fgen) cond(depth int) *fnode {
	if !g.r.OneIn(constCondOdds) {
		return g.anchor(g.expr(boolType, depth))
	}
	if g.r.OneIn(2) {
		return leaf(boolType, progen.Pick(g.r, constConds), true)
	}
	c := g.anchor(g.expr(boolType, depth))
	format := progen.Pick(g.r, []string{constCondOrTrue, constCondAndNot})
	return &fnode{unit: -1, ty: boolType, format: format, kids: []*fnode{c}, anchored: true}
}

// genJump is `if c { break }` or `if c { continue }` inside a loop.
func genJump(g *fgen, depth int) ([]fstmt, bool) {
	if g.loops == 0 {
		return nil, false
	}
	return g.jumpOf(progen.Pick(g.r, []string{tagBreak, tagContinue}), depth), true
}

func (g *fgen) jumpOf(jump string, depth int) []fstmt {
	return []fstmt{{unit: g.unit(), tag: jump, jump: jump, cond: g.cond(depth)}}
}

// genAssign assigns a var: `x = e`, `x = x` and `x = x or x` included (GEN-TAUTOLOGY: not written, or written as the store's check when it applies one), or `x op= e`.
func genAssign(g *fgen, depth int) ([]fstmt, bool) {
	if len(g.vars) == 0 {
		return nil, false
	}
	v := progen.Pick(g.r, g.vars)
	return []fstmt{g.assignOf(v, progen.Pick(g.r, assignOps[v.ty.kind]), depth)}, true
}

// assignOf is an assignment of v by op.
func (g *fgen) assignOf(v fvar, op assignOp, depth int) fstmt {
	s := fstmt{unit: g.unit(), tag: op.tag, target: v.name, op: op.text}
	switch {
	case op.text == assignPlain:
		s.expr = g.storeExpr(v.ty, depth)
		if g.r.OneIn(selfCompareOneIn) {
			s.expr = g.selfAssigned(v)
		}
	case v.ty.kind == fkDur && op.scale:
		s.expr = g.expr(intType, depth)
	default:
		s.expr = g.expr(v.ty.base(), depth)
	}
	return s
}

// selfAssigned is v itself, or for a Bool `v or v` or `v and v`.
func (g *fgen) selfAssigned(v fvar) *fnode {
	x := leaf(v.ty, v.name, true)
	if v.ty.kind != fkBool || g.r.OneIn(2) {
		return x
	}
	op := progen.Pick(g.r, []string{tagAnd, tagOr})
	n := g.node(v.ty, op, "(%s "+op+" %s)", x, x)
	n.logic = op
	return n
}

// stmtText is one statement and its line break.
func (p *fpkg) stmtText(s fstmt, in string, keep []bool) string {
	switch {
	case s.loop != nil:
		return fmt.Sprintf("%sfor %s in %s {\n%s%s}\n", in, s.loop.binder, s.loop.head, p.blockText(s.loop.body, in+"  ", keep), in)
	case s.arms != nil:
		var b strings.Builder
		fmt.Fprintf(&b, "%smatch %s {\n", in, s.scrut)
		for _, a := range s.arms {
			fmt.Fprintf(&b, "%s  %s => {\n%s%s  }\n", in, a.pats, p.blockText(a.body, in+"    ", keep), in)
		}
		return b.String() + in + "}\n"
	case s.jump != "":
		return fmt.Sprintf("%sif %s {\n%s  %s\n%s}\n", in, s.cond.text(keep), in, s.jump, in)
	case s.target != "":
		return fmt.Sprintf("%s%s %s %s\n", in, s.target, s.op, s.expr.text(keep))
	case s.cond2 != nil:
		return fmt.Sprintf("%sif %s {\n%s  return %s\n%s} else if %s {\n%s  return %s\n%s} else {\n%s  return %s\n%s}\n", in, s.cond.text(keep), in, s.expr.text(keep), in, s.cond2.text(keep), in, s.expr2.text(keep), in, in, s.other.text(keep), in)
	case s.bound != nil:
		return p.bindText(s, in, keep)
	case s.cond != nil && s.other != nil:
		return fmt.Sprintf("%sif %s {\n%s  return %s\n%s} else {\n%s  return %s\n%s}\n", in, s.cond.text(keep), in, s.expr.text(keep), in, in, s.other.text(keep), in)
	case s.cond != nil:
		return fmt.Sprintf("%sif %s { return %s }\n", in, s.cond.text(keep), s.expr.text(keep))
	}
	return fmt.Sprintf("%sreturn %s\n", in, s.expr.text(keep))
}

// bindText is a let or a var, typed or not.
func (p *fpkg) bindText(s fstmt, in string, keep []bool) string {
	word := map[bool]string{true: "var", false: "let"}[s.isVar]
	if s.typed {
		return fmt.Sprintf("%s%s %s: %s = %s\n", in, word, s.bound.name, p.typeText(s.bound.ty), s.expr.text(keep))
	}
	return fmt.Sprintf("%s%s %s = %s\n", in, word, s.bound.name, s.expr.text(keep))
}

// blockText is the statements of body shrinking kept.
func (p *fpkg) blockText(body []fstmt, in string, keep []bool) string {
	var b strings.Builder
	for _, s := range body {
		if keep[s.unit] {
			b.WriteString(p.stmtText(s, in, keep))
		}
	}
	return b.String()
}

// nodes are a statement's own expressions.
func (s fstmt) nodes() []*fnode { return []*fnode{s.cond, s.expr, s.other, s.cond2, s.expr2} }

// eachStmt calls visit on every statement of body, nested blocks included, outer first.
func eachStmt(body []fstmt, visit func(fstmt)) {
	for _, s := range body {
		visit(s)
		if s.loop != nil {
			eachStmt(s.loop.body, visit)
		}
		for _, a := range s.arms {
			eachStmt(a.body, visit)
		}
	}
}

// stmtsOf are a fn's statements, its final return last.
func stmtsOf(f *ffn) []fstmt { return append(slices.Clone(f.body), f.last) }
