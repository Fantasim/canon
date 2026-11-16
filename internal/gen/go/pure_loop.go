package gogen

import (
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
)

// loopFrame is a loop being written: its label when a break must name it, and the switches written inside it so far (a break inside one would leave the switch).
type loopFrame struct {
	label    string
	switches int
}

// loop is the innermost loop being written, nil outside any.
func (t *tr) loop() *loopFrame {
	if len(t.loops) == 0 {
		return nil
	}
	return t.loops[len(t.loops)-1]
}

// forRange is `for i := lo; i < hi; i++`, the bounds evaluated once before it, lo first (CONFORMANCE.md §2.5, DECISIONS 522); `..=` runs up to hi + 1, and rt.AddInt signals E4101 on the largest Int before the first iteration.
func (t *tr) forRange(s *ir.ForRange, b *lines) {
	lo := t.lower(s.Lo, b)
	hi := t.upper(s, b)
	v := t.loopVar(s.Var)
	frame := &loopFrame{}
	if ir.BreaksInMatch(s.Body) {
		t.labeled++
		frame.label = loopLabel + strconv.Itoa(t.labeled)
		b.add(labelFormat, frame.label)
	}
	b.add(forFormat, v, lo, hi)
	t.loops = append(t.loops, frame)
	t.branch(func(inner *lines) {
		if s.Var != "" {
			sc := t.scopes[len(t.scopes)-1]
			sc.lets = append(sc.lets, &binding{canon: s.Var, local: v, used: true})
		}
		t.block(s.Body, inner)
	}, b)
	t.loops = t.loops[:len(t.loops)-1]
	b.add(closeBrace)
}

// loopVar is the Go name of the loop variable, a fresh local for `_`.
func (t *tr) loopVar(name string) string {
	if local, ok := t.p.plan.Locals[name]; ok && name != "" {
		return local
	}
	return t.p.temp(t.g, tempLocal)
}

// lower is the first bound as `for` initializes with it: a literal typed int64, a name as it is, anything else in a local of its own.
func (t *tr) lower(x ir.PExpr, b *lines) string {
	v := t.expr(x, b)
	if _, isLit := x.(*ir.Lit); isLit {
		return goInt64 + lparen + v + rparen
	}
	if inert(v) {
		return v
	}
	return t.bind(x, v, b)
}

// upper is the bound `i <` tests, evaluated once: a literal of `..` as it is, `..=` one more, anything else in a local.
func (t *tr) upper(s *ir.ForRange, b *lines) string {
	v := t.expr(s.Hi, b)
	if s.Inclusive {
		tmp := t.p.temp(t.g, tempLocal)
		b.add(defineFormat, tmp, t.g.rtCall(opHelper[ir.OpAdd].int, v, intText(1)))
		return tmp
	}
	if _, isLit := s.Hi.(*ir.Lit); isLit {
		return v
	}
	return t.bind(s.Hi, v, b)
}

// breakStmt ends the innermost loop; a switch between it and the loop would take a bare break, so it names the loop's label.
func (t *tr) breakStmt(b *lines) {
	f := t.loop()
	switch {
	case f == nil:
		t.g.failf(ErrMalformed, outsideFormat, breakWord, t.g.at)
	case f.switches == 0:
		b.add(breakLine)
	case f.label == "":
		t.g.failf(ErrMalformed, unlabelledFormat, t.g.at)
	default:
		b.add(breakLabelFormat, f.label)
	}
}

// continueStmt starts the innermost loop's next iteration; a switch does not capture it.
func (t *tr) continueStmt(b *lines) {
	if t.loop() == nil {
		t.g.failf(ErrMalformed, outsideFormat, continueWord, t.g.at)
		return
	}
	b.add(continueLine)
}
