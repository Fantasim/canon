package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
)

// frame is the function or a loop being written: its label when a `break` crosses a switch to it, and the switches opened since it began.
type frame struct {
	label    string
	used     bool
	switches int
}

// frame is the innermost loop, else the function.
func (t *tr) frame() *frame { return t.frames[len(t.frames)-1] }

// inLoop reports a loop being written.
func (t *tr) inLoop() bool { return len(t.frames) > 1 }

// enterLoop opens a loop's frame; a body whose `break` sits inside a match gets the next label (CODEGEN.md §5.10).
func (t *tr) enterLoop(body *ir.Block) *frame {
	f := &frame{}
	if ir.BreaksInMatch(body) {
		t.labels++
		f.label = ir.LoopLabel(t.labels)
	}
	t.frames = append(t.frames, f)
	return f
}

// leaveLoop closes the innermost loop's frame.
func (t *tr) leaveLoop() { t.frames = t.frames[:len(t.frames)-1] }

// bound is a range bound of a `for`: a literal is written in the header, anything else is evaluated once into a const local, in order (CONFORMANCE.md §2.5).
func (t *tr) bound(x ir.PExpr, head *block) string {
	if x == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return cppInvalid
	}
	v := t.expr(x, head)
	if _, isLit := x.(*ir.Lit); isLit {
		return v
	}
	return t.snapshot(head, unparen(v))
}

// snapshot binds an Int to a fresh const local.
func (t *tr) snapshot(head *block, v string) string {
	tmp := t.temp()
	head.add(constLocalFormat, cppInt64, tmp, v)
	return tmp
}

// upper is the exclusive upper bound: `b`, or `canon::AddInt(b, 1)` for `..=`, which is E4101 before the first iteration when b is the largest Int.
func (t *tr) upper(s *ir.ForRange, head *block) string {
	if !s.Inclusive {
		return t.bound(s.Hi, head)
	}
	if s.Hi == nil {
		return t.bound(nil, head)
	}
	hi := unparen(t.expr(s.Hi, head))
	return t.snapshot(head, fmt.Sprintf(helper2Format, opHelper[ir.OpAdd]+intSuffix, hi, "1"))
}

// forRange is `for (int64_t i = lo; i < hi; ++i)`: lo, then hi, are evaluated once each in their own statements, so `for n in 0..n` reads the outer n and the bounds are in the order of the evaluator; bound locals are scoped in braces with the loop. The loop starts only if no error was reported since the function began (DECISIONS 586).
func (t *tr) forRange(s *ir.ForRange, b *block) {
	if s.Body == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return
	}
	var head block
	lo := t.bound(s.Lo, &head)
	hi := t.upper(s, &head)
	t.scopes = append(t.scopes, map[string]string{})
	var name string
	if s.Var != "" {
		name = t.declName(s.Var, nil)
	} else {
		name = t.temp()
	}
	f := t.enterLoop(s.Body)
	var loop block
	loop.add(guardOpenFormat, t.signals())
	var inner block
	inner.add(forOpenFormat, name, lo, name, hi, name)
	t.nested(s.Body, &inner)
	inner.add(closeBrace)
	indent(inner.lines, &loop)
	loop.add(closeBrace)
	t.leaveLoop()
	t.scopes = t.scopes[:len(t.scopes)-1]
	if len(head.lines) == 0 {
		b.lines = append(b.lines, loop.lines...)
	} else {
		b.add(openBrace)
		indent(append(head.lines, loop.lines...), b)
		b.add(closeBrace)
	}
	if f.used {
		b.add(labelLineFormat, f.label)
	}
}

// signals is the name of the local holding the error count at the function's start, made on the first loop.
func (t *tr) signals() string {
	if t.sig == "" {
		t.sig = t.temp()
	}
	return t.sig
}

// breakStmt is `break;`, or `goto loop<N>;` when a switch lies between it and its loop, which a `break` would end instead.
func (t *tr) breakStmt(b *block) {
	f := t.frame()
	switch {
	case !t.inLoop():
		t.g.malformed(outsideLoopText, t.g.at)
	case f.switches == 0:
		b.add(breakStmt)
	case f.label == "":
		t.g.malformed(unlabelledText, t.g.at)
	default:
		f.used = true
		b.add(gotoFormat, f.label)
	}
}

// continueStmt is `continue;`, which a switch does not capture.
func (t *tr) continueStmt(b *block) {
	if !t.inLoop() {
		t.g.malformed(outsideLoopText, t.g.at)
		return
	}
	b.add(continueStmt)
}
