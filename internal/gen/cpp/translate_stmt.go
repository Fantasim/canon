package cppgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// stmts translates a body in statement position: `let` binds a const, `if` returns early.
func (t *tr) stmts(n ir.PExpr, b *block) {
	switch x := n.(type) {
	case *ir.Block:
		t.block(x, b)
	case *ir.Let:
		name := verbatim(x.Name)
		t.local(b, x.Value.Type(), name, unparen(t.expr(x.Value, b)))
		t.markLet(x, name, b)
		t.stmts(x.Body, b)
	case *ir.If:
		if x.Else == nil {
			t.g.fail(fmt.Errorf("%w: if without else in %s", ErrMalformed, t.g.at))
			return
		}
		c := t.expr(x.Cond, b)
		var then block
		t.stmts(x.Then, &then)
		b.add(ifOpenFormat, unparen(c))
		for _, l := range then.lines {
			b.add(indentedFormat, l)
		}
		b.add(closeBrace)
		t.stmts(x.Else, b)
	default:
		t.g.sameWidth(t.fn.Result, n)
		v := unparen(t.expr(n, b))
		if t.fn.Result.Kind == types.String && !ownsString(n) {
			v = fmt.Sprintf(stringOfFormat, v)
		}
		b.add(returnFormat, unparen(t.store(t.fn.Result, t.fn.ResultRange, n, v, b)))
	}
}

// block emits a Block's statements in order, each by its kind (CONFORMANCE.md §2.2, §2.5).
func (t *tr) block(x *ir.Block, b *block) {
	if x == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	t.scopes = append(t.scopes, map[string]string{})
	for _, st := range x.Stmts {
		t.stmt(st, b)
	}
	t.scopes = t.scopes[:len(t.scopes)-1]
}

// refName is the C++ name of the local name denotes here: the innermost declaration's.
func (t *tr) refName(name string) string {
	for _, sc := range slices.Backward(t.scopes) {
		if n, ok := sc[name]; ok {
			return n
		}
	}
	return t.g.fnParam(name)
}

// declName is the C++ name of a local declared with init: its own, unless init reads a name it shadows (`let n = n + 1`, whose C++ form would read the new variable) or the name is one the body writes bare or the file declares, then a fresh temporary (CODEGEN.md §3.4).
func (t *tr) declName(name string, init ir.PExpr) string {
	out := verbatim(name)
	if t.probing || t.mentions(init, name) || t.written[out] || t.g.takenNames()[out] || t.spelledByParam(out, name) {
		out = t.temp()
	}
	if len(t.scopes) > 0 {
		t.scopes[len(t.scopes)-1][name] = out
	}
	return out
}

// spelledByParam reports a parameter or read of another Canon name that C++ spells out: an escaped one (`int` is `int_`) is no name the body writes bare, so a local `int_` would redeclare it.
func (t *tr) spelledByParam(out, name string) bool {
	same := func(canon string) bool { return canon != name && t.g.fnParam(canon) == out }
	return slices.ContainsFunc(t.fn.Params, func(p *ir.Param) bool { return same(p.Name) }) ||
		slices.ContainsFunc(t.fn.Reads, func(r *ir.Read) bool { return same(r.Name) })
}

// mentions reports a read of name, a local, a parameter or a read of self, in n.
func (t *tr) mentions(n ir.PExpr, name string) bool {
	return anyNode(n, func(x ir.PExpr) bool {
		switch r := x.(type) {
		case *ir.LocalRef:
			return r.Name == name
		case *ir.ParamRef:
			return r.Index >= 0 && r.Index < len(t.fn.Params) && t.fn.Params[r.Index].Name == name
		case *ir.ReadRef:
			return r.Index >= 0 && r.Index < len(t.fn.Reads) && t.fn.Reads[r.Index].Name == name
		}
		return false
	})
}

// stmt emits one statement: a declaration, a store, an `if`, a return, or control flow.
func (t *tr) stmt(st ir.Stmt, b *block) {
	switch s := st.(type) {
	case *ir.LetStmt:
		t.letStmt(s, b)
	case *ir.VarStmt:
		t.varStmt(s, b)
	case *ir.AssignStmt:
		t.assignStmt(s, b)
	case *ir.IfStmt:
		t.ifStmt(s, b)
	case *ir.ReturnStmt:
		t.stmts(s.X, b)
	default:
		t.control(st, b)
	}
}

// control emits `match`, `for`, `break` and `continue`.
func (t *tr) control(st ir.Stmt, b *block) {
	switch s := st.(type) {
	case *ir.MatchStmt:
		t.matchStmt(s, b)
	case *ir.ForRange:
		t.forRange(s, b)
	case *ir.BreakStmt:
		t.breakStmt(b)
	case *ir.ContinueStmt:
		t.continueStmt(b)
	case *ir.ForList:
		t.forList(s, b)
	default:
		t.g.fail(fmt.Errorf("%w: statement %T in %s", ErrMalformed, st, t.g.at))
	}
}

// letStmt is `const T x = v;`; a written type stores the value through its checks (DECISIONS 521).
func (t *tr) letStmt(s *ir.LetStmt, b *block) {
	if s.Value == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	ty, v := s.Value.Type(), unparen(t.expr(s.Value, b))
	if s.Check != nil {
		t.g.sameWidth(*s.Check, s.Value)
		ty = *s.Check
	}
	switch {
	case s.Check != nil:
		v = unparen(t.store(ty, ty.Range, s.Value, v, b))
	case ty.Kind == types.Optional:
		v = t.owned(ty, s.Value, v)
	}
	name := t.declName(s.Name, s.Value)
	t.local(b, ty, name, v)
	t.markRead(s, name, b)
}

// varStmt is `T x = v;`: the initializer is stored through the written type's checks, if any (CONFORMANCE.md §2.2).
func (t *tr) varStmt(s *ir.VarStmt, b *block) {
	if s.Value == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	t.g.sameWidth(s.T, s.Value)
	v := unparen(t.expr(s.Value, b))
	switch {
	case s.Check != nil:
		v = unparen(t.store(*s.Check, s.Check.Range, s.Value, v, b))
	case s.T.Kind == types.Optional:
		v = t.owned(s.T, s.Value, v)
	}
	name := t.declName(s.Name, s.Value)
	t.variable(b, s.T, name, v)
	t.markRead(s, name, b)
}

// assignStmt is `x = v;` through the var's type's checks; `x op= e` arrives as `x = x op e` and is never written `op=`, which would skip the checks.
func (t *tr) assignStmt(s *ir.AssignStmt, b *block) {
	if s.Value == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	t.g.sameWidth(s.T, s.Value)
	v := unparen(t.expr(s.Value, b))
	if s.T.Kind == types.String && !ownsString(s.Value) {
		v = fmt.Sprintf(stringOfFormat, v)
	}
	b.add(assignFormat, t.refName(s.Name), unparen(t.store(s.T, s.T.Range, s.Value, v, b)))
}

// markRead writes `static_cast<void>(x);` after a local nothing reads (CODEGEN.md §5.10).
func (t *tr) markRead(s ir.Stmt, name string, b *block) {
	if t.unread[s] {
		b.add(unusedFormat, name)
	}
}

// markLet writes `static_cast<void>(x);` after the local of a Let whose name nothing reads, a scrutinee bound for its faults alone (CODEGEN.md §5.10; DECISIONS 653).
func (t *tr) markLet(x *ir.Let, name string, b *block) {
	if t.lets[x] {
		b.add(unusedFormat, name)
	}
}

// ifStmt is `if (c) { … } else { … }`, each branch in braces.
func (t *tr) ifStmt(s *ir.IfStmt, b *block) {
	if s.Then == nil {
		t.g.fail(fmt.Errorf("%w: if without then in %s", ErrMalformed, t.g.at))
		return
	}
	b.add(ifOpenFormat, unparen(t.expr(s.Cond, b)))
	t.nested(s.Then, b)
	if s.Else != nil {
		b.add(elseOpen)
		t.nested(s.Else, b)
	}
	b.add(closeBrace)
}

// nested emits a branch's Block, indented inside its braces.
func (t *tr) nested(x *ir.Block, b *block) {
	var inner block
	t.block(x, &inner)
	indent(inner.lines, b)
}

// indent adds lines one level in.
func indent(lines []string, b *block) {
	for _, l := range lines {
		b.add(indentedFormat, l)
	}
}
