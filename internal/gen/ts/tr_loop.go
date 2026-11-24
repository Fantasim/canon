package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// forRange is `for (let i = lo; i < hi; i++)` over bounds evaluated once, `lo` first, in temporaries; `a..=b` is `b + 1`, exact because every Int a number function holds is a safe integer and a bound literal past ±(2^53 − 1) is refused (E8101 `literal`, DECISIONS 541); a `@ts(bigint)` fn's bounds are bigints and `b + 1` is `canonAddBig(b, 1n)`, E4101 as Go and C++ (CONFORMANCE.md §2.5, CODEGEN.md §5.10, DECISIONS 522 (D-CTLFOR), 540).
func (t *tr) forRange(s *ir.ForRange, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	t.temps++
	n := t.temps
	lo := t.bound(s.Lo, fmt.Sprintf(tempFormat, n, tempLow), false, b, pad)
	hi := t.bound(s.Hi, fmt.Sprintf(tempFormat, n, tempHigh), s.Inclusive, b, pad)
	name := fmt.Sprintf(tempFormat, n, tempIndex)
	t.scopes = append(t.scopes, nil)
	defer func() { t.scopes = t.scopes[:len(t.scopes)-1] }()
	if s.Var != "" {
		name = t.declare(s.Var)
	}
	loop := &loopCtx{label: t.loopLabel(s.Body)}
	t.loops = append(t.loops, loop)
	prefix := ""
	if loop.label != "" {
		prefix = loop.label + labelSep
	}
	fmt.Fprintf(b, forOpenFormat, pad, prefix, name, lo, name, hi, name)
	t.stmtList(s.Body, b, depth+1)
	t.loops = t.loops[:len(t.loops)-1]
	b.WriteString(pad + rbrace + newline)
}

// bound is a bound's text: a literal as written (`..=` adds one), else a `const` temporary holding it.
func (t *tr) bound(x ir.PExpr, temp string, inclusive bool, b *strings.Builder, pad string) string {
	if _, lit := x.(*ir.Lit); lit && !inclusive {
		return t.expr(x)
	}
	v := t.expr(x)
	switch {
	case inclusive && t.fn.BigInt:
		v = fmt.Sprintf(call2Format, t.g.helper(canonAddBigName), v, nextOneBig)
	case inclusive:
		v = t.operand(x) + nextOne
	}
	fmt.Fprintf(b, letFormat, pad, temp, v)
	return temp
}

// loopLabel is the label of a loop a `break` inside a match of its body jumps to, "" when none does (the labels count from 1 in the fn).
func (t *tr) loopLabel(body *ir.Block) string {
	if !ir.BreaksInMatch(body) {
		return ""
	}
	t.labels++
	return ir.LoopLabel(t.labels)
}
