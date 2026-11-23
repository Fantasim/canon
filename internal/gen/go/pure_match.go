package gogen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// matchStmt is a `switch` whose clauses run the arms' blocks (CODEGEN.md §5.10, DECISIONS 520); a break in an arm leaves the switch, so the loop frame counts it.
func (t *tr) matchStmt(s *ir.MatchStmt, b *lines) {
	if f := t.loop(); f != nil {
		f.switches++
		defer func() { f.switches-- }()
	}
	t.switchOver(s.X, s.Arms, b, func(a *ir.MatchArm, inner *lines) { t.block(a.Body, inner) })
}

// matchExpr is the same `switch`, each clause assigning a local declared before it.
func (t *tr) matchExpr(x *ir.Match, b *lines) optVal {
	dst := t.newVar(x.T, b)
	t.switchOver(x.X, x.Arms, b, func(a *ir.MatchArm, inner *lines) { t.assignVal(dst, a.X, inner) })
	return dst
}

// switchOver writes `switch x {`, one clause per arm in order with body for its statements, and the E8304 default when no arm is `_`; x is evaluated once, as the tag, after the statements it needs.
func (t *tr) switchOver(x ir.PExpr, arms []*ir.MatchArm, b *lines, body func(*ir.MatchArm, *lines)) {
	if x.Type().Kind == types.Optional {
		t.switchOptional(x, arms, b, body)
		return
	}
	tag := t.expr(x, b)
	switch k := x.Type().Kind; k {
	case types.Enum, types.Variant, types.VariantKind:
	default:
		t.g.failf(ErrMalformed, matchOnFormat, kindText(k), t.g.at)
		return
	}
	b.add(switchTagFormat, tag)
	named, hasDefault := map[int]bool{}, false
	for _, a := range arms {
		head := t.clause(x.Type(), a, named, &hasDefault)
		if head == "" {
			return
		}
		b.put(head)
		t.branch(func(inner *lines) { body(a, inner) }, b)
	}
	if !hasDefault {
		t.noMember(x.Type(), b)
	}
	b.add(closeBrace)
}

// clause is an arm's `case A, B:` or `default:`. ir drops what no value can select (a second `_`, an arm after `_`, a member an earlier arm names: E3602, W3601), so each is ErrMalformed here, and "" is returned.
func (t *tr) clause(typ ir.TypeRef, a *ir.MatchArm, named map[int]bool, hasDefault *bool) string {
	switch {
	case *hasDefault:
		t.g.failf(ErrMalformed, afterDefaultFormat, t.g.at)
		return ""
	case a.Default:
		*hasDefault = true
		return inputDefaultOpen
	case len(a.Members) == 0:
		t.g.failf(ErrMalformed, noClauseFormat, t.g.at)
		return ""
	}
	labels := make([]string, len(a.Members))
	for i, m := range a.Members {
		if named[m] {
			t.g.failf(ErrMalformed, repeatedFormat, m, t.g.at)
			return ""
		}
		named[m] = true
		labels[i] = t.label(typ, m)
	}
	return caseHead(strings.Join(labels, listSep))
}

// label is the Go name of member m of the type a match is over: an enum's member, a variant's case kind.
func (t *tr) label(typ ir.TypeRef, m int) string {
	if typ.Kind == types.Enum {
		return t.g.memberLit(typ, m)
	}
	return t.g.kindLit(typ.Named, m)
}

// noMember is the `default` of a match without `_`: it signals E8304, which only a value made outside Canon reaches (CODEGEN.md §5.10).
func (t *tr) noMember(typ ir.TypeRef, b *lines) {
	code, msg := ir.NoMemberFailure(ir.NoMemberTypeName(typ), t.g.p.Name+dot+t.p.label)
	b.add(inputDefaultOpen)
	b.add(noMemberFormat, t.g.rt(), code, msg)
}

// caseHead is a clause's `case` line.
func caseHead(labels string) string { return fmt.Sprintf(caseFormat, labels) }

// switchOptional is a match on an optional enum: one tagless switch whose clauses test presence first, a `none` arm (or `_`) taking the absent value (CONFORMANCE.md §2.5; DECISIONS 520 (D-CTLMATCH), 525 (D-OPTPARAM)).
func (t *tr) switchOptional(x ir.PExpr, arms []*ir.MatchArm, b *lines, body func(*ir.MatchArm, *lines)) {
	if !pairOptional(x.Type()) || x.Type().Elem.Kind != types.Enum {
		t.g.failf(ErrMalformed, matchOnFormat, kindText(types.Optional), t.g.at)
		return
	}
	elem := *x.Type().Elem
	var tag optVal
	if namesValue(arms) {
		tag = t.optional(x, b)
	} else {
		tag.ok = t.presence(x, b)
	}
	b.add(switchBareFormat)
	named, hasDefault := map[int]bool{}, false
	for _, a := range arms {
		head := t.optionalClause(elem, tag, a, named, &hasDefault)
		if head == "" {
			return
		}
		b.put(head)
		t.branch(func(inner *lines) { body(a, inner) }, b)
	}
	if !hasDefault {
		t.noMember(elem, b)
	}
	b.add(closeBrace)
}

// optionalClause is an arm's `case cond:` of a tagless switch over an optional enum, or `default:`; "" after a malformed arm, as clause.
func (t *tr) optionalClause(typ ir.TypeRef, tag optVal, a *ir.MatchArm, named map[int]bool, hasDefault *bool) string {
	switch {
	case *hasDefault:
		t.g.failf(ErrMalformed, afterDefaultFormat, t.g.at)
		return ""
	case a.Default:
		*hasDefault = true
		return inputDefaultOpen
	case len(a.Members) == 0:
		t.g.failf(ErrMalformed, noClauseFormat, t.g.at)
		return ""
	}
	var present []string
	none := false
	for _, m := range a.Members {
		if named[m] {
			t.g.failf(ErrMalformed, repeatedFormat, m, t.g.at)
			return ""
		}
		named[m] = true
		if m == noneArm {
			none = true
			continue
		}
		present = append(present, tag.v+space+opText[ir.OpEq]+space+t.label(typ, m))
	}
	return caseHead(optionalCond(tag.ok, present, none))
}

// optionalCond is the condition of an arm naming the members whose tests are present, and `none` when none: absent, or present and one of them.
func optionalCond(ok string, present []string, none bool) string {
	cond := lparen + strings.Join(present, orSep) + rparen
	switch {
	case none && len(present) == 0:
		return not + ok
	case none:
		return not + ok + orSep + cond
	}
	return ok + andSep + cond
}

// namesValue reports an arm that names a present member: only then is the value of the scrutinee read.
func namesValue(arms []*ir.MatchArm) bool {
	for _, a := range arms {
		for _, m := range a.Members {
			if m != noneArm {
				return true
			}
		}
	}
	return false
}
