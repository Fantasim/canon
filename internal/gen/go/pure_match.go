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
func (t *tr) matchExpr(x *ir.Match, b *lines) string {
	tmp := t.p.temp(t.g, tempLocal)
	b.add(varFormat, tmp, t.g.pureType(x.T))
	t.switchOver(x.X, x.Arms, b, func(a *ir.MatchArm, inner *lines) { t.assign(tmp, a.X, inner) })
	return tmp
}

// switchOver writes `switch x {`, one clause per arm in order with body for its statements, and the E8304 default when no arm is `_`; x is evaluated once, as the tag, after the statements it needs.
func (t *tr) switchOver(x ir.PExpr, arms []*ir.MatchArm, b *lines, body func(*ir.MatchArm, *lines)) {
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
	name := qname(typ.Named)
	if typ.Kind != types.Enum {
		name = kindOf(name)
	}
	code, msg := ir.NoMemberFailure(name, t.g.p.Name+dot+t.p.label)
	b.add(inputDefaultOpen)
	b.add(noMemberFormat, t.g.rt(), code, msg)
}

// caseHead is a clause's `case` line.
func caseHead(labels string) string { return fmt.Sprintf(caseFormat, labels) }

// kindOf is the name E8304 gives a variant's case kind.
func kindOf(variant string) string { return fmt.Sprintf(kindOfFormat, variant) }
