package cppgen

import (
	"cmp"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// listOf is a list's std::vector of its getter element type (CONFORMANCE.md §2.3; DECISIONS 526 (D-LISTPARAM)).
func (g *gen) listOf(t ir.TypeRef) string {
	if t.Kind != types.List || t.Elem == nil {
		g.malformed(noElem, g.at)
		return cppInvalid
	}
	return fmt.Sprintf(vectorFormat, g.storage(*t.Elem))
}

// index is `xs[i]` through canon::At, E4002 unless -len <= i < len, a negative i counting from the end (CONFORMANCE.md §3; STDLIB.md §4.1), the element widened as a read is.
func (t *tr) index(x *ir.Index, b *block) string {
	if x.X == nil || x.I == nil || x.X.Type().Kind != types.List || x.X.Type().Elem == nil {
		t.g.fail(fmt.Errorf("%w: an index of something else than a list in %s", ErrMalformed, t.g.at))
		return cppInvalid
	}
	ops := t.operands([]ir.PExpr{x.X, x.I}, b)
	return widened(*x.X.Type().Elem, fmt.Sprintf(helper2Format, "canon::At", unparen(ops[0]), unparen(ops[1])))
}

// widened is an element e of a list of t at its pure type: a Duration's count, a sized integer as an int64_t.
func widened(t ir.TypeRef, e string) string {
	switch {
	case t.Kind == types.Duration:
		return e + countCall
	case t.Kind == types.Int && (t.Bits != bits64 || !t.Signed):
		return fmt.Sprintf(staticCastFormat, cppInt64, e)
	}
	return e
}

// forList is `for (const auto& x : xs)`, the list evaluated once, a Duration element read as its count; it starts only if no error was reported since the function began (CODEGEN.md §5.10; DECISIONS 586).
func (t *tr) forList(s *ir.ForList, b *block) {
	if s.Body == nil || s.List == nil || s.List.Type().Kind != types.List || s.List.Type().Elem == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	elem := *s.List.Type().Elem
	var head block
	list := t.operand(s.List, &head)
	t.scopes = append(t.scopes, map[string]string{})
	elemVar := ""
	if s.Var != "" {
		elemVar = t.declName(s.Var, nil)
	}
	name := elemVar
	if elem.Kind == types.Duration || elemVar == "" {
		name = t.temp()
	}
	f := t.enterLoop(s.Body)
	var inner block
	inner.add(forEachFormat, name, list)
	if elem.Kind == types.Duration && elemVar != "" {
		inner.add(indentedFormat, fmt.Sprintf(constLocalFormat, cppInt64, elemVar, name+countCall))
	}
	if elemVar == "" || !anyNode(s.Body, readsLocal(s.Var)) {
		inner.add(indentedFormat, fmt.Sprintf(unusedFormat, cmp.Or(elemVar, name)))
	}
	t.nested(s.Body, &inner)
	inner.add(closeBrace)
	t.leaveLoop()
	t.scopes = t.scopes[:len(t.scopes)-1]
	var loop block
	loop.add(guardOpenFormat, t.signals())
	indent(inner.lines, &loop)
	loop.add(closeBrace)
	t.close(head, loop, b)
	if f.used {
		b.add(labelLineFormat, f.label)
	}
}

// close writes a loop, in braces with the locals its head binds when it binds any.
func (t *tr) close(head, loop block, b *block) {
	if len(head.lines) == 0 {
		b.lines = append(b.lines, loop.lines...)
		return
	}
	b.add(openBrace)
	indent(append(head.lines, loop.lines...), b)
	b.add(closeBrace)
}

// readsLocal matches a read of the local name.
func readsLocal(name string) func(ir.PExpr) bool {
	return func(n ir.PExpr) bool {
		r, ok := n.(*ir.LocalRef)
		return ok && r.Name == name
	}
}
