package cppgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// caseLabels are the labels of each arm: the members it names, in the arm's order, each written once (a member an earlier arm names is that arm's); a `_` arm has none and is the default (CONFORMANCE.md §2.5).
func (t *tr) caseLabels(scrutinee ir.TypeRef, arms []*ir.MatchArm) [][]string {
	seen := map[int]bool{}
	out := make([][]string, len(arms))
	for i, a := range arms {
		if a == nil {
			t.g.malformed(stmtNilText, t.g.at)
			continue
		}
		for _, m := range a.Members {
			if m != check.NoneIndex && !seen[m] && !a.Default {
				seen[m] = true
				out[i] = append(out[i], t.caseLabel(scrutinee, m))
			}
		}
	}
	return out
}

// caseLabel is the enumerator of member m of an enum, or of the kind enum of a variant's case.
func (t *tr) caseLabel(scrutinee ir.TypeRef, m int) string {
	switch scrutinee.Kind {
	case types.Enum:
		return t.g.memberLit(scrutinee, m)
	case types.Variant:
		return t.g.kindLit(scrutinee, m)
	default:
		t.g.malformed(noScrutineeText, t.g.at)
		return cppInvalid
	}
}

// armOpen are the lines opening an arm: a `case` per member, the last opening its braces, or `default`.
func armOpen(a *ir.MatchArm, labels []string) []string {
	if a.Default {
		return []string{defaultOpen}
	}
	out := make([]string, 0, len(labels))
	for i, l := range labels {
		format := caseLabelFormat
		if i == len(labels)-1 {
			format = caseOpenFormat
		}
		out = append(out, fmt.Sprintf(format, l))
	}
	return out
}

// noMember is the `default` of a match without `_`: it signals E8304 (CODEGEN.md §5.10).
func (t *tr) noMember(scrutinee ir.TypeRef) string {
	switch scrutinee.Named.(type) {
	case *ir.Enum, *ir.Variant:
	default:
		t.g.malformed(noScrutineeText, t.g.at)
	}
	code, message := ir.NoMemberFailure(ir.NoMemberTypeName(scrutinee), fmt.Sprintf(qualifiedFormat, t.g.p.Name, t.g.at))
	return fmt.Sprintf(evalErrorFormat, quote(code), quote(message))
}

// matchStmt is a `switch` on the scrutinee, evaluated once, each arm's body in braces and closed by `break;` when it can complete; a match without `_` ends with E8304's default (CODEGEN.md §5.10). On an optional, presence is tested first: absent, the arm naming `none`, else `_`, runs (CONFORMANCE.md §2.5).
func (t *tr) matchStmt(s *ir.MatchStmt, b *block) {
	if s.X == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	scrutinee := s.X.Type()
	if scrutinee.Kind != types.Optional {
		t.switchStmt(s, scrutinee, unparen(t.expr(s.X, b)), b)
		return
	}
	x := t.operand(s.X, b)
	b.add(ifOpenFormat, unparen(fmt.Sprintf(notFormat, x)))
	if a := noneArm(s.Arms); a != nil {
		t.nested(a.Body, b)
	}
	b.add(elseOpen)
	var inner block
	t.switchStmt(s, t.elemOf(scrutinee), unparen(fmt.Sprintf(derefFormat, x)), &inner)
	indent(inner.lines, b)
	b.add(closeBrace)
}

// switchStmt is a statement match's `switch` on x, of type scrutinee.
func (t *tr) switchStmt(s *ir.MatchStmt, scrutinee ir.TypeRef, x string, b *block) {
	b.add(switchFormat, x)
	labels := t.caseLabels(scrutinee, s.Arms)
	t.frame().switches++
	for i, a := range s.Arms {
		if a == nil || !a.Default && len(labels[i]) == 0 {
			continue
		}
		t.armStmt(a, labels[i], b)
	}
	if !ir.HasDefault(s.Arms) {
		t.noMemberArm(s, scrutinee, b)
	}
	t.frame().switches--
	b.add(closeBrace)
}

// noneArm is the arm an absent optional runs: the one naming `none`, else `_` (CONFORMANCE.md §2.5).
func noneArm(arms []*ir.MatchArm) *ir.MatchArm {
	for _, a := range arms {
		if a != nil && slices.Contains(a.Members, check.NoneIndex) {
			return a
		}
	}
	for _, a := range arms {
		if a != nil && a.Default {
			return a
		}
	}
	return nil
}

// armStmt is one arm of a statement match.
func (t *tr) armStmt(a *ir.MatchArm, labels []string, b *block) {
	for _, l := range armOpen(a, labels) {
		b.raw(l)
	}
	t.nested(a.Body, b)
	if !t.blockEnds(a.Body) {
		b.add(indentedFormat, breakStmt)
	}
	b.add(closeBrace)
}

// noMemberArm is the default of a statement match without `_`: after the handler returns, `return {};` when the switch is outside every loop and each arm ends the function, else `break;` (DECISIONS 19).
func (t *tr) noMemberArm(s *ir.MatchStmt, scrutinee ir.TypeRef, b *block) {
	b.add(defaultOpen)
	b.add(indentedFormat, t.noMember(scrutinee))
	ends := !t.inLoop() && !slices.ContainsFunc(s.Arms, func(a *ir.MatchArm) bool { return a != nil && !t.blockEnds(a.Body) })
	if ends {
		b.add(indentedFormat, returnZeroStmt)
	} else {
		b.add(indentedFormat, breakStmt)
	}
	b.add(closeBrace)
}

// matchExpr is `[&]() -> T { switch (x) { case A: { return <a>; } … } }()`: the scrutinee is evaluated once, each arm returns its value, and a match without `_` returns after E8304's handler does (CODEGEN.md §5.10); on an optional, `if (!x) { return <none arm>; }` comes first (CONFORMANCE.md §2.5).
func (t *tr) matchExpr(x *ir.Match, b *block) string {
	if x.X == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return cppInvalid
	}
	scrutinee := x.X.Type()
	var parts []string
	var v string
	if scrutinee.Kind == types.Optional {
		v = t.operand(x.X, b)
		parts = append(parts, fmt.Sprintf(ifOpenFormat, unparen(fmt.Sprintf(notFormat, v))), t.noneValue(x), closeBrace)
		scrutinee, v = t.elemOf(scrutinee), unparen(fmt.Sprintf(derefFormat, v))
	} else {
		v = unparen(t.expr(x.X, b))
	}
	parts = append(parts, fmt.Sprintf(switchFormat, v))
	labels := t.caseLabels(scrutinee, x.Arms)
	for i, a := range x.Arms {
		if a == nil || !a.Default && len(labels[i]) == 0 {
			continue
		}
		parts = append(parts, strings.Join(armOpen(a, labels[i]), space)+space+t.armValue(x.T, a)+space+closeBrace)
	}
	if !ir.HasDefault(x.Arms) {
		parts = append(parts, fmt.Sprintf(lambdaDefaultFormat, t.noMember(scrutinee), t.zeroReturn(x.T)))
	}
	parts = append(parts, closeBrace)
	return fmt.Sprintf(matchLambdaFormat, t.localType(x.T), strings.Join(parts, space))
}

// zeroReturn is the return a match lambda makes once E8304's handler has returned: `return {};` for a value, and for a list, whose lambda returns `const std::vector<T>&` so the arms copy nothing, a reference to a function-local `static const` empty vector, never to a temporary (CODEGEN.md §5.10; -Wreturn-local-addr).
func (t *tr) zeroReturn(result ir.TypeRef) string {
	if result.Kind != types.List {
		return returnZeroStmt
	}
	name := t.temp()
	return fmt.Sprintf(openMemberFormat, t.g.listOf(result), name) + space + fmt.Sprintf(returnFormat, name)
}

// noneValue is what a match expression on an absent optional returns: its `none` arm's, else its `_` arm's.
func (t *tr) noneValue(x *ir.Match) string {
	a := noneArm(x.Arms)
	if a == nil {
		t.g.malformed(noScrutineeText, t.g.at)
		return cppInvalid
	}
	return t.armValue(x.T, a)
}

// armValue is an expression arm's statements and `return v;`; a String arm returns an owned string.
func (t *tr) armValue(result ir.TypeRef, a *ir.MatchArm) string {
	if a.X == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return cppInvalid
	}
	t.g.sameWidth(result, a.X)
	var inner block
	v := unparen(t.expr(a.X, &inner))
	if result.Kind == types.String && !ownsString(a.X) {
		v = fmt.Sprintf(stringOfFormat, v)
	}
	v = t.owned(result, a.X, v)
	return strings.Join(append(inner.lines, fmt.Sprintf(returnFormat, v)), space)
}

// blockEnds reports a Block whose C++ never completes: a statement of it ends on every path in a `return`, `continue` or `goto`. It is judged on the code written, not by ir.Terminates: a match without `_` in a loop ends in `break;` and completes (CODEGEN.md §5.10).
func (t *tr) blockEnds(b *ir.Block) bool {
	return b != nil && slices.ContainsFunc(b.Stmts, t.stmtEnds)
}

// stmtEnds reports a statement whose C++ ends on every path.
func (t *tr) stmtEnds(s ir.Stmt) bool {
	switch x := s.(type) {
	case *ir.ReturnStmt, *ir.ContinueStmt, *ir.BreakStmt:
		return true // a `break` inside a match is a `goto`; outside one it is the loop's own, which ends the block as well
	case *ir.IfStmt:
		return x.Else != nil && t.blockEnds(x.Then) && t.blockEnds(x.Else)
	case *ir.MatchStmt:
		return !slices.ContainsFunc(x.Arms, func(a *ir.MatchArm) bool { return a != nil && !t.blockEnds(a.Body) }) &&
			(ir.HasDefault(x.Arms) || !t.inLoop())
	}
	return false
}
