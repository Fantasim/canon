package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// checkShell judges a bash or env emit from its plan (SHELL.md SH-04-SH-25): SH-13's refused parts at each declaration, outermost first; the names' problems; the values of every part with a form; and for bash the element count (W8032, once per emit, at its target word, whatever its copies).
func (s *stage) checkShell(u *unit, es *emitSite) {
	pl := PlanShellNames(u.p, es.e)
	for i, d := range pl.Decls {
		for _, part := range pl.parts[i] {
			s.reportShellPart(u, es, d, part)
		}
	}
	s.reportShellNames(u, es, pl)
	if n := s.checkShellValues(u, es, pl); es.e.Target == TargetBash && n > shellElementsWarn {
		u.report(diag.W8032.At(es.span(), int64(n)))
	}
}

// reportShellPart is E8151 shell, or E8019 bash or env with the part's kind pair, at the declaration (SH-13).
func (s *stage) reportShellPart(u *unit, es *emitSite, d ShellDecl, part *shellPart) {
	span, typ := s.shellDeclSite(u, d)
	switch {
	case part.noForm:
		u.report(diag.E8151.AtShell(span, d.name(), typ, targetWords[es.e.Target]))
	case es.e.Target == TargetEnv:
		u.report(diag.E8019.AtEnv(span, part.what, part.way))
	default:
		u.report(diag.E8019.AtBash(span, part.what, part.way))
	}
}

// reportShellNames is E8005 shell for each collision, at the later declaration naming both origins, and E8011 for the first name problem of each declaration (SH-15-SH-17).
func (s *stage) reportShellNames(u *unit, es *emitSite, pl *ShellPlan) {
	target := targetWords[es.e.Target]
	named := map[any]bool{}
	for _, pr := range pl.Problems() {
		span := s.itemSpan(pr.Item, es.span())
		switch {
		case pr.Kind == ShellCollision:
			u.report(diag.E8005.AtShell(span, target, pr.Name, pr.First, pr.Origin))
		case !named[pr.Item]:
			named[pr.Item] = true
			u.report(shellNameFindings[pr.Kind](span, pr.Name, pr.Origin, target))
		}
	}
}

// shellDeclSite is where a finding about d is, its name, and its checked type.
func (s *stage) shellDeclSite(u *unit, d ShellDecl) (source.Span, types.Type) {
	for _, c := range u.consts {
		if d.Const != nil && c.c == d.Const {
			return c.span(), c.obj.Type()
		}
	}
	for _, v := range u.values {
		if d.Value != nil && v.v == d.Value {
			return v.span().span(), v.t
		}
	}
	return source.Span{}, nil
}
