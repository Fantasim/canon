package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// checkShell judges a bash or env emit from its plan (SHELL.md SH-04-SH-25): SH-13's refused parts at each declaration, outermost first, a dependent type at the first that reaches it; the names' problems; the values of every part with a form; and for bash the element count (W8032, once per emit, at its target word, whatever its copies).
func (s *stage) checkShell(u *unit, es *emitSite) {
	pl := PlanShellNames(u.p, es.e)
	reported := map[*Dependent]bool{}
	for i, d := range pl.Decls {
		for _, part := range pl.parts[i] {
			if freshPart(reported, part) {
				s.reportShellPart(u, es, d, part)
			}
		}
	}
	s.reportShellNames(u, es, pl)
	if n := s.checkShellValues(u, es, pl); es.e.Target == TargetBash && n > shellElementsWarn {
		u.report(diag.W8032.At(es.span(), int64(n)))
	}
}

// freshPart reports a part not reported yet for this emit: every part, but a dependent type once, at the first declaration that reaches it.
func freshPart(reported map[*Dependent]bool, part *shellPart) bool {
	if part.dep == nil {
		return true
	}
	seen := reported[part.dep]
	reported[part.dep] = true
	return !seen
}

// reportShellPart is, at the declaration, E8017 for a dependent type's branch (SH-09), E8151 shell naming the part and its type, or E8019 bash or env with the part's kind pair (SH-13).
func (s *stage) reportShellPart(u *unit, es *emitSite, d ShellDecl, part *shellPart) {
	span, typ := s.shellDeclSite(u, d)
	switch {
	case part.dep != nil:
		u.report(diag.E8017.At(span, part.branch.Name, part.dep.Name, s.branchTypes[part.branch]))
	case part.noForm:
		if at := shellPartType(typ, part.steps); at != nil {
			typ = at
		}
		u.report(diag.E8151.AtShell(span, part.origin, typ, targetWords[es.e.Target]))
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

// shellPartType is the type steps reach from t, the checked type of a declaration, optionals unwrapped; nil when a step finds no part.
func shellPartType(t types.Type, steps []shellStep) types.Type {
	for _, st := range steps {
		if t = shellTypeStep(shellNoOptional(t), st); t == nil {
			return nil
		}
	}
	return shellNoOptional(t)
}

// shellNoOptional is t without its optionals, as written otherwise.
func shellNoOptional(t types.Type) types.Type {
	for t != nil {
		o, ok := t.Base().(*types.OptionalType)
		if !ok {
			return t
		}
		t = o.Elem
	}
	return nil
}

// shellTypeStep is the part of t one step reaches: a record's field, or a collection's element (a map's value).
func shellTypeStep(t types.Type, st shellStep) types.Type {
	var fields []*types.Field
	switch x := t.Base().(type) {
	case *types.RecordType:
		fields = x.Fields
	case *types.AppliedRecord:
		fields = x.Rec.Fields
	case *types.ListType:
		return shellElemType(st, x.Elem)
	case *types.MapType:
		return shellElemType(st, x.Value)
	case *types.DepMapType:
		return shellElemType(st, x.Value)
	case *types.TableType:
		return shellElemType(st, x.Elem)
	}
	if st.elem || st.field >= len(fields) {
		return nil
	}
	return fields[st.field].Type
}

// shellElemType is elem for an element step, nil for a field step.
func shellElemType(st shellStep, elem types.Type) types.Type {
	if st.elem {
		return elem
	}
	return nil
}
