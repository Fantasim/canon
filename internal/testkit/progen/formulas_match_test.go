package progen_test

import (
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// scrutinee is an enum parameter of the fn, else an enum variable of the scope (a let, a field of
// self), with its enum; false without one.
func (g *fgen) scrutinee() (fvar, bool) {
	var params, others []fvar
	for _, v := range g.scope {
		switch {
		case v.ty.kind != fkEnum:
		case isParam(g.fn, v.name):
			params = append(params, v)
		default:
			others = append(others, v)
		}
	}
	switch {
	case len(params) > 0:
		return progen.Pick(g.r, params), true
	case len(others) > 0:
		return progen.Pick(g.r, others), true
	}
	return fvar{}, false
}

// isParam tells a declared parameter of f.
func isParam(f *ffn, name string) bool {
	for _, p := range f.params {
		if p.name == name {
			return true
		}
	}
	return false
}

// arms partitions the members of enum e into the patterns of a match's arms, in a shuffled order,
// bare or qualified; when a member is left out, the last arm is `_`, which then covers something:
// a match is exhaustive, and a `_` covering nothing is a warning.
func (g *fgen) arms(e fenum, wild int) (pats []string, isWild bool) {
	order := g.perm(len(e.members))
	keep := len(order)
	if wild == wildYes || wild == wildMaybe && g.r.OneIn(wildOneIn) {
		keep = g.r.Intn(len(order))
	}
	for i := 0; i < keep; {
		n := min(keep-i, 1+g.r.Intn(maxArmPatterns))
		var group []string
		for _, k := range order[i : i+n] {
			m := e.members[k]
			if g.r.OneIn(2) {
				m = e.name + "." + m
			}
			group = append(group, m)
		}
		pats = append(pats, strings.Join(group, ", "))
		i += n
	}
	if keep < len(order) {
		pats, isWild = append(pats, blankBinder), true
	}
	return pats, isWild
}

// prodMatch is a match expression over an enum, whose arms meet t as an if's branches do.
func prodMatch(g *fgen, t ftype, depth int) *fnode {
	v, ok := g.scrutinee()
	if !ok {
		return nil
	}
	pats, wild := g.arms(g.p.enums[v.ty.enum], wildMaybe)
	kids, jt := g.joined(t, depth, len(pats), t.kind == fkF32)
	parts := make([]string, len(pats))
	for i, p := range pats {
		parts[i] = p + " => %s"
	}
	tag := tagMatchExpr
	if wild {
		tag = tagMatchWildExpr
	}
	scrut := leaf(v.ty, v.name, true)
	return join(g.node(t, tag, "(match %s { "+strings.Join(parts, ", ")+" })", append([]*fnode{scrut}, kids...)...), 1, jt)
}

// genMatchStmt is a match statement over an enum whose arms are blocks: assignments, early
// returns and, inside a loop, break and continue.
func genMatchStmt(g *fgen, depth int) ([]fstmt, bool) { return g.matchStmt(wildMaybe, depth) }

// matchStmt is genMatchStmt, its `_` arm as wild asks (wildNo, wildYes, wildMaybe).
func (g *fgen) matchStmt(wild, depth int) ([]fstmt, bool) {
	v, ok := g.scrutinee()
	if !ok {
		return nil, false
	}
	pats, isWild := g.arms(g.p.enums[v.ty.enum], wild)
	s := fstmt{tag: tagMatchStmt, scrut: v.name}
	if isWild {
		s.tag = tagMatchWildStmt
	}
	for _, p := range pats {
		s.arms = append(s.arms, farm{pats: p, body: g.genBlock(armStmts, maxArmStmts, depth)})
	}
	s.unit = g.unit()
	return []fstmt{s}, true
}
