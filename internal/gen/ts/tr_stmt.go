package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// tr translates one body of the portable subset, one checked helper per operation, in the evaluator's order (CONFORMANCE.md §1, §3).
type tr struct {
	g      *gen
	fn     *ir.ExportFn
	label  string // the fn's Canon name as failures print it, without its package
	inputs []input
	unread map[ir.Stmt]bool // the lets and vars no read reaches: marked read (CODEGEN.md §5.10)
	lets   map[*ir.Let]bool // the Lets whose name no read reaches: marked read in statement position (DECISIONS 653)
	temps  int              // the `$<N>` temporaries taken so far
	labels int              // the loops labelled so far
	loops  []*loopCtx       // the loops around the statement being written, innermost last
	scopes [][]binding      // the locals each enclosing block binds, innermost last
}

// loopCtx is a loop being written: its label ("" when no jump names it), and the switches between the statement and it.
type loopCtx struct {
	label    string
	switches int
}

// binding is a local's Canon name, the TypeScript name it is written as, a let's bound (none for a var or a loop variable, CONFORMANCE.md §4), and whether it holds numbers in a @ts(bigint) fn (a loop variable over a number list).
type binding struct {
	canon, emitted string
	bound          bound
	number         bool
}

// local is a let or var as the statement writes it: an annotation (a var's), its value, and the written type whose store checks it.
type local struct {
	stmt  ir.Stmt
	name  string
	typ   string
	value ir.PExpr
	check *ir.TypeRef
}

// block is the fn's statements: a lone expression is its return, a Block its statements (CONFORMANCE.md §2.2).
func (t *tr) block() string {
	var b strings.Builder
	t.unread, t.lets = ir.Unread(t.fn.Body), ir.UnreadLets(t.fn.Body)
	t.stmts(t.fn.Body, &b, 1)
	return b.String()
}

// stmts translates n in statement position at depth levels of indentation: a Block's statements, a let, an if returning from each branch, or the returned value with its exit checks.
func (t *tr) stmts(n ir.PExpr, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	switch x := n.(type) {
	case *ir.Block:
		t.stmtList(x, b, depth)
	case *ir.Let:
		v := t.expr(x.Value)
		t.scopes = append(t.scopes, nil)
		name := t.declareLet(x.Name, x.Value)
		fmt.Fprintf(b, letFormat, pad, name, v)
		if t.lets[x] {
			fmt.Fprintf(b, voidFormat, pad, name)
		}
		t.stmts(x.Body, b, depth)
		t.scopes = t.scopes[:len(t.scopes)-1]
	case *ir.If:
		fmt.Fprintf(b, ifOpenFormat, pad, t.cond(x.Cond))
		t.stmts(x.Then, b, depth+1)
		b.WriteString(pad + rbrace + newline)
		t.stmts(x.Else, b, depth)
	default:
		fmt.Fprintf(b, returnFormat, pad, t.stored(t.fn.Result, t.fn.ResultRange, n))
	}
}

// stmtList emits a Block's statements in order: a let or var binds for the rest of the block, an if or match is a block per branch that falls through when it does not end, a return, break or continue ends the path.
func (t *tr) stmtList(x *ir.Block, b *strings.Builder, depth int) {
	t.scopes = append(t.scopes, nil)
	for _, st := range x.Stmts {
		t.stmt(st, b, depth)
	}
	t.scopes = t.scopes[:len(t.scopes)-1]
}

// stmt is one statement of a Block (CONFORMANCE.md §2.2, §2.5).
func (t *tr) stmt(st ir.Stmt, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	switch s := st.(type) {
	case *ir.LetStmt:
		t.local(local{stmt: s, name: s.Name, value: s.Value, check: s.Check}, b, depth)
	case *ir.VarStmt:
		t.local(local{stmt: s, name: s.Name, typ: t.typeOf(s.T), value: s.Value, check: s.Check}, b, depth)
	case *ir.AssignStmt:
		fmt.Fprintf(b, assignFormat, pad, t.localName(s.Name), t.stored(s.T, s.T.Range, s.Value))
	case *ir.IfStmt:
		t.ifStmt(s, b, depth)
	case *ir.MatchStmt:
		t.matchStmt(s, b, depth)
	case *ir.ForRange:
		t.forRange(s, b, depth)
	case *ir.ForList:
		t.forList(s, b, depth)
	case *ir.BreakStmt:
		t.breakStmt(b, pad)
	case *ir.ContinueStmt:
		fmt.Fprintf(b, continueLine, pad)
	case *ir.ReturnStmt:
		t.stmts(s.X, b, depth)
	default:
		t.g.failf(ErrMalformed, malformedExpr, st, t.g.at)
	}
}

// local writes a let (`const`) or a var (`let`, annotated: its initializer's type may be a literal's) with its store checks, then `void x;` when nothing reads it (DECISIONS 521).
func (t *tr) local(d local, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	var v string
	if d.check != nil {
		v = t.stored(*d.check, d.check.Range, d.value)
	} else {
		v = t.expr(d.value)
	}
	var name string
	if _, let := d.stmt.(*ir.LetStmt); let {
		name = t.declareLet(d.name, d.value)
	} else {
		name = t.declare(d.name)
	}
	if d.typ == "" {
		fmt.Fprintf(b, letFormat, pad, name, v)
	} else {
		fmt.Fprintf(b, varFormat, pad, name, d.typ, v)
	}
	if t.unread[d.stmt] {
		fmt.Fprintf(b, voidFormat, pad, name)
	}
}

// breakStmt is `break;`, or `break loop<N>;` when a switch lies between it and its loop (CONFORMANCE.md §2.5).
func (t *tr) breakStmt(b *strings.Builder, pad string) {
	if len(t.loops) == 0 {
		t.g.failf(ErrMalformed, malformedExpr, &ir.BreakStmt{}, t.g.at)
		return
	}
	loop := t.loops[len(t.loops)-1]
	if loop.switches > 0 && loop.label != "" {
		fmt.Fprintf(b, breakLabelLine, pad, loop.label)
		return
	}
	fmt.Fprintf(b, breakLine, pad)
}

// ifStmt is `if (c) { ... } else { ... }`; an else holding one if is `else if`.
func (t *tr) ifStmt(s *ir.IfStmt, b *strings.Builder, depth int) {
	pad := strings.Repeat(indent, depth)
	fmt.Fprintf(b, ifOpenFormat, pad, t.cond(s.Cond))
	t.branch(s.Then, b, depth)
	for s.Else != nil {
		if next := ir.SoleIf(s.Else); next != nil {
			fmt.Fprintf(b, elseIfFormat, pad, t.cond(next.Cond))
			t.branch(next.Then, b, depth)
			s = next
			continue
		}
		fmt.Fprintf(b, elseFormat, pad)
		t.stmtList(s.Else, b, depth+1)
		break
	}
	b.WriteString(pad + rbrace + newline)
}

// branch writes a branch's block one level deeper.
func (t *tr) branch(x *ir.Block, b *strings.Builder, depth int) {
	if x == nil {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return
	}
	t.stmtList(x, b, depth+1)
}
