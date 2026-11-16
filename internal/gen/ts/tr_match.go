package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// matchStmt is a `switch` on the scrutinee, one `case` label per member or case an arm names, the `_` arm as `default`, a default signalling E8304 when no arm is `_` (CONFORMANCE.md §2.5, CODEGEN.md §5.10).
func (t *tr) matchStmt(s *ir.MatchStmt, b *strings.Builder, depth int) {
	armAt := depth + 1
	bodyAt := armAt + 1
	pad, arm, body := strings.Repeat(indent, depth), strings.Repeat(indent, armAt), strings.Repeat(indent, bodyAt)
	fmt.Fprintf(b, switchOpenFormat, pad, t.widened(s.X, false, true))
	if len(t.loops) > 0 {
		t.loops[len(t.loops)-1].switches++
	}
	for _, a := range s.Arms {
		t.armOpen(a, s.X.Type(), b, armAt)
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
	if !ir.HasDefault(s.Arms) {
		fmt.Fprintf(b, defaultOpen, arm)
		fmt.Fprintf(b, failLine, body, t.noMember(s.X.Type()))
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

// labelsOf are the labels of an arm's members: an enum member's wire, a variant case's wire (the kind the pure function receives).
func (t *tr) labelsOf(a *ir.MatchArm, typ ir.TypeRef) []string {
	out := make([]string, len(a.Members))
	for i, m := range a.Members {
		if typ.Kind == types.Variant {
			out[i] = quote(t.g.caseWire(typ.Named, m))
		} else {
			out[i] = quote(t.g.memberWire(typ.Named, m))
		}
	}
	if len(out) == 0 {
		t.g.failf(ErrMalformed, malformedExpr, a, t.g.at)
	}
	return out
}

// noMember is the call signalling E8304, with the code and message every target shares (ir.NoMemberFailure).
func (t *tr) noMember(typ ir.TypeRef) string {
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
	for _, a := range x.Arms {
		if a.X == nil {
			t.g.failf(ErrMalformed, malformedExpr, a, t.g.at)
			continue
		}
		arms.WriteString(t.armLabels(a, x.X.Type()) + inline(returnFormat, t.expr(a.X)) + caseSep)
	}
	if !ir.HasDefault(x.Arms) {
		arms.WriteString(switchDefault + caseSep + inline(returnFormat, t.noMember(x.X.Type())) + caseSep)
	}
	return fmt.Sprintf(iifeFormat, param, t.g.pureType(x.X.Type()), t.g.pureType(x.T), arms.String(), t.expr(x.X))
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
