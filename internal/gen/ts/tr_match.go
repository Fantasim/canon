package tsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// matchStmt is a `switch` on the scrutinee, one `case` label per member or case an arm names, the `_` arm as `default`, a default signalling E8304 when no arm is `_` (CONFORMANCE.md §2.5, CODEGEN.md §5.10); on an optional scrutinee presence is tested first, `if (x === null) { none or _ arm } else { switch (x as T) … }` (DECISIONS 525 (D-OPTPARAM)).
func (t *tr) matchStmt(s *ir.MatchStmt, b *strings.Builder, depth int) {
	typ := s.X.Type()
	if typ.Kind != types.Optional {
		t.switchOn(t.widened(s.X, false, true), s.Arms, typ, b, depth)
		return
	}
	pad := strings.Repeat(indent, depth)
	name := t.operand(s.X)
	if !identifier.MatchString(name) {
		t.temps++
		bound := fmt.Sprintf(tempFormat, t.temps, tempMatch)
		fmt.Fprintf(b, letFormat, pad, bound, name)
		name = bound
	}
	fmt.Fprintf(b, ifOpenFormat, pad, fmt.Sprintf(isNullFormat, name))
	if arm := noneArm(s.Arms); arm != nil && arm.Body != nil {
		t.stmtList(arm.Body, b, depth+1)
	} else {
		fmt.Fprintf(b, failLine, strings.Repeat(indent, depth+1), t.noMember(typ))
	}
	fmt.Fprintf(b, elseFormat, pad)
	t.switchOn(t.presentSubject(s.X, name), s.Arms, typ, b, depth+1)
	b.WriteString(pad + rbrace + newline)
}

// presentSubject is the switch subject once presence is tested: name as the element type, since TypeScript narrows a local to the member last assigned, unless TypeScript already types the scrutinee so (CODEGEN.md §5.10).
func (t *tr) presentSubject(x ir.PExpr, name string) string {
	if keepsType(x) {
		return name
	}
	return name + asKw + t.g.pureType(t.g.unoptional(x.Type()))
}

// noneArm is the arm that runs for a none scrutinee: the one naming it, else the `_` arm, nil when no arm covers it.
func noneArm(arms []*ir.MatchArm) *ir.MatchArm {
	for _, a := range arms {
		if slices.Contains(a.Members, noneMember) {
			return a
		}
	}
	for _, a := range arms {
		if a.Default {
			return a
		}
	}
	return nil
}

// switchOn is the `switch` over subject: an arm that names only `none` has no case here.
func (t *tr) switchOn(subject string, arms []*ir.MatchArm, typ ir.TypeRef, b *strings.Builder, depth int) {
	armAt := depth + 1
	bodyAt := armAt + 1
	pad, arm, body := strings.Repeat(indent, depth), strings.Repeat(indent, armAt), strings.Repeat(indent, bodyAt)
	fmt.Fprintf(b, switchOpenFormat, pad, subject)
	if len(t.loops) > 0 {
		t.loops[len(t.loops)-1].switches++
	}
	for _, a := range arms {
		if !a.Default && len(t.labelsOf(a, typ)) == 0 {
			continue
		}
		t.armOpen(a, typ, b, armAt)
		if a.Body == nil {
			t.g.failf(ErrMalformed, malformedExpr, a, t.g.at)
			continue
		}
		t.stmtList(a.Body, b, bodyAt)
		if !ir.Terminates(a.Body) {
			fmt.Fprintf(b, breakLine, body)
		}
		b.WriteString(arm + rbrace + newline)
	}
	if len(t.loops) > 0 {
		t.loops[len(t.loops)-1].switches--
	}
	if !ir.HasDefault(arms) {
		fmt.Fprintf(b, defaultOpen, arm)
		fmt.Fprintf(b, failLine, body, t.noMember(typ))
		b.WriteString(arm + rbrace + newline)
	}
	b.WriteString(pad + rbrace + newline)
}

// armOpen writes an arm's labels and opens its braced body: each member's `case` on a line, the last with the brace.
func (t *tr) armOpen(a *ir.MatchArm, typ ir.TypeRef, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	if a.Default {
		fmt.Fprintf(b, defaultOpen, pad)
		return
	}
	labels := t.labelsOf(a, typ)
	for i, l := range labels {
		format := caseLabelLine
		if i == len(labels)-1 {
			format = caseOpenFormat
		}
		fmt.Fprintf(b, format, pad, l)
	}
}

// labelsOf are the labels of an arm's members: an enum member's wire, a variant case's wire (the kind the pure function receives), none (check.NoneIndex) has none: an optional scrutinee's presence is tested before the switch.
func (t *tr) labelsOf(a *ir.MatchArm, typ ir.TypeRef) []string {
	var out []string
	typ = t.g.unoptional(typ)
	for _, m := range a.Members {
		switch {
		case m == noneMember:
		case typ.Kind == types.Variant:
			out = append(out, quote(t.g.caseWire(typ.Named, m)))
		default:
			out = append(out, quote(t.g.memberWire(typ.Named, m)))
		}
	}
	if len(a.Members) == 0 {
		t.g.failf(ErrMalformed, malformedExpr, a, t.g.at)
	}
	return out
}

// noMember is the call signalling E8304, with the code and message every target shares (ir.NoMemberFailure).
func (t *tr) noMember(typ ir.TypeRef) string {
	typ = t.g.unoptional(typ)
	switch typ.Named.(type) {
	case *ir.Enum, *ir.Variant:
	default:
		t.g.failf(ErrMalformed, malformedDecl, t.g.at)
	}
	code, msg := ir.NoMemberFailure(ir.NoMemberTypeName(typ), fmt.Sprintf(fnQNameFormat, t.g.p.Name, t.label))
	return fmt.Sprintf(failFormat, t.g.helper(canonFailName), quote(code), quote(msg))
}

// matchExpr is an immediately called arrow function over the scrutinee, so it is evaluated once: `(($1m: T): R => { switch ($1m) { case "a": return x; default: return canonFail(...); } })(scrutinee)` (CODEGEN.md §5.10).
func (t *tr) matchExpr(x *ir.Match) string {
	t.temps++
	param := fmt.Sprintf(tempFormat, t.temps, tempMatch)
	var arms strings.Builder
	typ := x.X.Type()
	for _, a := range x.Arms {
		if a.X == nil {
			t.g.failf(ErrMalformed, malformedExpr, a, t.g.at)
			continue
		}
		if !a.Default && len(t.labelsOf(a, typ)) == 0 {
			continue
		}
		arms.WriteString(t.armLabels(a, x.X.Type()) + inline(returnFormat, t.expr(a.X)) + caseSep)
	}
	if !ir.HasDefault(x.Arms) {
		arms.WriteString(switchDefault + caseSep + inline(returnFormat, t.noMember(x.X.Type())) + caseSep)
	}
	if typ.Kind != types.Optional {
		return fmt.Sprintf(iifeFormat, param, t.g.pureType(typ), t.g.pureType(x.T), arms.String(), t.expr(x.X))
	}
	return fmt.Sprintf(iifeOptFormat, param, t.g.pureType(typ), t.g.pureType(x.T), arms.String(), t.expr(x.X), t.noneResult(x))
}

// unoptional is t without its optional: the type a match's members name.
func (g *gen) unoptional(t ir.TypeRef) ir.TypeRef {
	if t.Kind == types.Optional {
		return g.elem(t)
	}
	return t
}

// noneResult is what a match expression gives a none scrutinee: its `none` arm, else its `_` arm, else the E8304 failure.
func (t *tr) noneResult(x *ir.Match) string {
	if arm := noneArm(x.Arms); arm != nil && arm.X != nil {
		return t.expr(arm.X)
	}
	return t.noMember(x.X.Type())
}

// armLabels are an arm's labels on one line, each followed by a space.
func (t *tr) armLabels(a *ir.MatchArm, typ ir.TypeRef) string {
	if a.Default {
		return switchDefault + caseSep
	}
	var out strings.Builder
	for _, l := range t.labelsOf(a, typ) {
		out.WriteString(inline(caseLabelLine, l) + caseSep)
	}
	return out.String()
}

// inline is a statement format written on one line: no indent, no line end.
func inline(format, arg string) string {
	return strings.TrimSuffix(fmt.Sprintf(format, "", arg), newline)
}
