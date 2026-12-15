package ir_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

var walkInt = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}

func wLit(n int64) ir.PExpr { return &ir.Lit{T: walkInt, V: &value.Int{V: n, T: types.IntType}} }

func wLocal(name string) ir.PExpr { return &ir.LocalRef{T: walkInt, Name: name} }

func wBlock(stmts ...ir.Stmt) *ir.Block { return &ir.Block{T: walkInt, Stmts: stmts} }

func wRet(x ir.PExpr) ir.Stmt { return &ir.ReturnStmt{X: x} }

func wMatch(arms ...*ir.MatchArm) *ir.MatchStmt {
	return &ir.MatchStmt{X: &ir.ParamRef{T: walkInt, Index: 0}, Arms: arms}
}

func wArm(body *ir.Block, members ...int) *ir.MatchArm {
	return &ir.MatchArm{Members: members, Body: body}
}

// CONFORMANCE.md §2.3 (DECISIONS 520-522): Bound names every let, var and loop variable a body binds, once each, in the order met, nested blocks and match arms included; `_` (Var "") binds none.
func TestBound(t *testing.T) {
	body := wBlock(
		&ir.LetStmt{Name: "a", Value: wLit(1)},
		&ir.VarStmt{Name: "b", T: walkInt, Value: wLit(2)},
		&ir.IfStmt{Cond: wLocal("a"), Then: wBlock(&ir.LetStmt{Name: "c", Value: wLit(3)}), Else: wBlock(&ir.VarStmt{Name: "a", T: walkInt, Value: wLit(4)})},
		wMatch(wArm(wBlock(&ir.LetStmt{Name: "d", Value: wLit(5)}), 0), &ir.MatchArm{Default: true, Body: wBlock()}),
		&ir.ForRange{Var: "i", Lo: wLit(0), Hi: wLit(3), Body: wBlock(&ir.LetStmt{Name: "e", Value: wLocal("i")})},
		&ir.ForRange{Lo: wLit(0), Hi: wLit(3), Body: wBlock()},
		&ir.ForList{Var: "x", List: &ir.ParamRef{T: walkInt, Index: 1}, Body: wBlock()},
		wRet(&ir.Let{T: walkInt, Name: "f", Value: wLit(6), Body: wLocal("f")}),
	)
	want := []string{"a", "b", "c", "d", "i", "e", "x", "f"}
	if got := ir.Bound(body); !slices.Equal(got, want) {
		t.Errorf("Bound = %v, want %v", got, want)
	}
	if got := ir.Bound(nil); len(got) != 0 {
		t.Errorf("Bound(nil) = %v, want none", got)
	}
}

// CONFORMANCE.md §2.5 (DECISIONS 520, 522): a block terminates when a statement of it returns, breaks or continues on every path: an if needs an else, a match every arm.
func TestTerminates(t *testing.T) {
	ret := func() *ir.Block { return wBlock(wRet(wLit(1))) }
	open := func() *ir.Block { return wBlock(&ir.LetStmt{Name: "a", Value: wLit(1)}) }
	for _, tc := range []struct {
		name string
		b    *ir.Block
		want bool
	}{
		{"nil", nil, false},
		{"empty", wBlock(), false},
		{"return", ret(), true},
		{"break", wBlock(&ir.BreakStmt{}), true},
		{"continue", wBlock(&ir.ContinueStmt{}), true},
		{"a let", open(), false},
		{"return then a let", wBlock(wRet(wLit(1)), &ir.LetStmt{Name: "a", Value: wLit(2)}), true},
		{"if without else", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: ret()}), false},
		{"if, both return", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: ret(), Else: ret()}), true},
		{"if, else falls through", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: ret(), Else: open()}), false},
		{"if, break and continue", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: wBlock(&ir.BreakStmt{}), Else: wBlock(&ir.ContinueStmt{})}), true},
		{"match, every arm returns", wBlock(wMatch(wArm(ret(), 0), wArm(ret(), 1))), true},
		{"match without default, every arm returns", wBlock(wMatch(wArm(ret(), 0))), true},
		{"match, one arm falls through", wBlock(wMatch(wArm(ret(), 0), wArm(open(), 1))), false},
		{"match, no arm", wBlock(wMatch()), false},
		{"loop whose body returns", wBlock(&ir.ForRange{Var: "i", Lo: wLit(0), Hi: wLit(1), Body: ret()}), false},
	} {
		if got := ir.Terminates(tc.b); got != tc.want {
			t.Errorf("%s: Terminates = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// CODEGEN.md §5.10, CONFORMANCE.md §2.5 (DECISIONS 522): a loop is labelled only when a break of its own lies inside a match statement; a break in an if, or one of an inner loop, needs no label.
func TestBreaksInMatch(t *testing.T) {
	brk := func() *ir.Block { return wBlock(&ir.BreakStmt{}) }
	inner := func(body *ir.Block) ir.Stmt {
		return &ir.ForRange{Var: "j", Lo: wLit(0), Hi: wLit(1), Body: body}
	}
	for _, tc := range []struct {
		name string
		body *ir.Block
		want bool
	}{
		{"nil", nil, false},
		{"plain break", brk(), false},
		{"break in an if", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: brk()}), false},
		{"break in an else", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: wBlock(), Else: brk()}), false},
		{"break in a match arm", wBlock(wMatch(wArm(brk(), 0))), true},
		{"break in an if in a match arm", wBlock(wMatch(wArm(wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: brk()}), 0))), true},
		{"break in a match in an if", wBlock(&ir.IfStmt{Cond: wLocal("c"), Then: wBlock(wMatch(&ir.MatchArm{Default: true, Body: brk()}))}), true},
		{"continue in a match arm", wBlock(wMatch(wArm(wBlock(&ir.ContinueStmt{}), 0))), false},
		{"break of an inner loop in a match", wBlock(inner(wBlock(wMatch(wArm(brk(), 0))))), false},
		{"inner loop in a match arm", wBlock(wMatch(wArm(wBlock(inner(brk())), 0))), false},
		{"inner list loop in a match arm", wBlock(wMatch(wArm(wBlock(&ir.ForList{Var: "x", List: wLocal("xs"), Body: brk()}), 0))), false},
	} {
		if got := ir.BreaksInMatch(tc.body); got != tc.want {
			t.Errorf("%s: BreaksInMatch = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// CODEGEN.md §5.10, §9 (DECISIONS 521): Unread are the lets and vars no LocalRef reads in their scope, a read resolved to the innermost binding of its name (a later let, a loop variable or an inner block shadows); an assignment is no read, its value's reads are.
func TestUnread(t *testing.T) {
	read := &ir.LetStmt{Name: "a", Value: wLit(1)}
	unread := &ir.LetStmt{Name: "b", Value: wLit(2)}
	selfRead := &ir.VarStmt{Name: "v", T: walkInt, Value: wLit(0)}
	written := &ir.VarStmt{Name: "w", T: walkInt, Value: wLit(0)}
	outer := &ir.LetStmt{Name: "s", Value: wLit(3)}
	inner := &ir.LetStmt{Name: "s", Value: wLocal("s")}
	shadowed := &ir.LetStmt{Name: "i", Value: wLit(4)}
	inArm := &ir.LetStmt{Name: "m", Value: wLit(5)}
	byLet := &ir.LetStmt{Name: "k", Value: wLit(6)}
	body := wBlock(
		read, unread, selfRead, written, outer, shadowed, byLet,
		&ir.AssignStmt{Name: "v", T: walkInt, Value: &ir.Binary{T: walkInt, Op: ir.OpAdd, X: wLocal("v"), Y: wLocal("a")}},
		&ir.AssignStmt{Name: "w", T: walkInt, Value: wLit(1)},
		&ir.IfStmt{Cond: wLocal("c"), Then: wBlock(inner, wRet(wLocal("s")))},
		&ir.ForRange{Var: "i", Lo: wLit(0), Hi: wLit(2), Body: wBlock(wRet(wLocal("i")))},
		wMatch(wArm(wBlock(inArm, wRet(wLocal("m"))), 0), &ir.MatchArm{Default: true, Body: wBlock(wRet(wLit(0)))}),
		wRet(&ir.Let{T: walkInt, Name: "k", Value: wLit(7), Body: wLocal("k")}),
	)
	got := ir.Unread(body)
	for _, tc := range []struct {
		name string
		s    ir.Stmt
		want bool
	}{
		{"read in an assignment's value", read, false},
		{"never read", unread, true},
		{"read in its own compound assignment", selfRead, false},
		{"only assigned", written, true},
		{"read by the initializer of the let shadowing it", outer, false},
		{"read after it, in an inner block", inner, false},
		{"shadowed by a loop variable", shadowed, true},
		{"read in its match arm", inArm, false},
		{"shadowed by an expression let", byLet, true},
	} {
		if got[tc.s] != tc.want {
			t.Errorf("%s: unread %v, want %v", tc.name, got[tc.s], tc.want)
		}
	}
	if n := len(got); n != 4 {
		t.Errorf("Unread has %d statements, want 4: %v", n, got)
	}
}

// CODEGEN.md §5.10 (DECISIONS 653): UnreadLets are the Lets in expression position whose name no LocalRef of their body reads, a read resolved to the innermost binding of its name (an inner Let or a let of a block shadows); a read in a Let's value is a read of the binding outside it. A scrutinee bound for its faults alone is one; Unread reports no Let, UnreadLets no statement.
func TestUnreadLets(t *testing.T) {
	read := &ir.Let{T: walkInt, Name: "a", Value: wLit(1), Body: wLocal("a")}
	unread := &ir.Let{T: walkInt, Name: "b", Value: wLit(2), Body: wLit(3)}
	inner := &ir.Let{T: walkInt, Name: "s", Value: wLit(4), Body: wLocal("s")}
	shadowed := &ir.Let{T: walkInt, Name: "s", Value: wLit(5), Body: inner}
	byValue := &ir.Let{T: walkInt, Name: "v", Value: wLocal("v"), Body: wLit(6)}
	inBlock := &ir.LetStmt{Name: "k", Value: wLit(7)}
	byBlock := &ir.Let{T: walkInt, Name: "k", Value: wLit(8), Body: wBlock(inBlock, wRet(wLocal("k")))}
	byLoop := &ir.Let{T: walkInt, Name: "i", Value: wLit(10), Body: wBlock(&ir.ForRange{Var: "i", Lo: wLit(0), Hi: wLit(2), Body: wBlock(wRet(wLocal("i")))}, wRet(wLit(11)))}
	stmt := &ir.LetStmt{Name: "v", Value: wLit(9)}
	sum := func(xs ...ir.PExpr) ir.PExpr {
		acc := xs[0]
		for _, x := range xs[1:] {
			acc = &ir.Binary{T: walkInt, Op: ir.OpAdd, X: acc, Y: x}
		}
		return acc
	}
	body := wBlock(stmt, wRet(sum(read, unread, shadowed, byValue, byBlock, byLoop)))
	got := ir.UnreadLets(body)
	for _, tc := range []struct {
		name string
		let  *ir.Let
		want bool
	}{
		{"read in its body", read, false},
		{"never read", unread, true},
		{"read by the inner let's body", inner, false},
		{"shadowed by an inner let", shadowed, true},
		{"its own name read in its value only", byValue, true},
		{"shadowed by a let of its block", byBlock, true},
		{"shadowed by a loop variable of its block", byLoop, true},
	} {
		if got[tc.let] != tc.want {
			t.Errorf("%s: unread %v, want %v", tc.name, got[tc.let], tc.want)
		}
	}
	if n := len(got); n != 5 {
		t.Errorf("UnreadLets has %d lets, want 5: %v", n, got)
	}
	if stmts := ir.Unread(body); len(stmts) != 0 {
		t.Errorf("Unread = %v, want none: the let statement is read by a Let's value, a Let is no statement", stmts)
	}
}

// CODEGEN.md §5.10 (DECISIONS 653): JoinedPresence finds the optional Bool whose presence test a condition joins to its value, the one node both read: `v` of Not(IsNone(v)) and Unwrap(v), of IsNone(v) or Unwrap(v); any other `and` or `or`, two nodes, or the halves swapped is none.
func TestJoinedPresence(t *testing.T) {
	boolT := ir.TypeRef{Kind: types.Bool}
	optT := ir.TypeRef{Kind: types.Optional, Elem: &boolT}
	v, w := &ir.ParamRef{T: optT}, &ir.ParamRef{T: optT, Index: 1}
	isNone := func(x ir.PExpr) ir.PExpr { return &ir.IsNone{T: boolT, X: x} }
	present := func(x ir.PExpr) ir.PExpr { return &ir.Unary{T: boolT, Op: ir.OpNot, X: isNone(x)} }
	value := func(x ir.PExpr) ir.PExpr { return &ir.Unwrap{T: boolT, X: x} }
	join := func(op ir.Op, x, y ir.PExpr) *ir.Binary { return &ir.Binary{T: boolT, Op: op, X: x, Y: y} }
	for _, tc := range []struct {
		name string
		b    *ir.Binary
		want ir.PExpr
	}{
		{"present and its value", join(ir.OpAnd, present(v), value(v)), v},
		{"absent or its value", join(ir.OpOr, isNone(v), value(v)), v},
		{"two optionals", join(ir.OpAnd, present(v), value(w)), nil},
		{"absent and its value", join(ir.OpAnd, isNone(v), value(v)), nil},
		{"present or its value", join(ir.OpOr, present(v), value(v)), nil},
		{"the value first", join(ir.OpAnd, value(v), present(v)), nil},
		{"another operator", join(ir.OpEq, isNone(v), value(v)), nil},
	} {
		got, ok := ir.JoinedPresence(tc.b)
		if got != tc.want || ok != (tc.want != nil) {
			t.Errorf("%s: JoinedPresence = %v, %v, want %v", tc.name, got, ok, tc.want)
		}
	}
}

// CONFORMANCE.md §2.2, §2.5: Inspect visits every node once, in evaluation order: a statement's expressions, then its blocks; a match's scrutinee, then its arms; f returning false skips a node's children.
func TestInspect(t *testing.T) {
	body := wBlock(
		&ir.VarStmt{Name: "v", T: walkInt, Value: wLit(1)},
		&ir.AssignStmt{Name: "v", T: walkInt, Value: wLit(2)},
		&ir.ForRange{Var: "i", Lo: wLit(3), Hi: wLit(4), Body: wBlock(&ir.BreakStmt{})},
		&ir.IfStmt{Cond: wLit(5), Then: wBlock(&ir.ContinueStmt{})},
		wRet(&ir.Match{T: walkInt, X: wLit(6), Arms: []*ir.MatchArm{{Members: []int{0}, X: wLit(7)}, {Default: true, X: &ir.Unary{T: walkInt, Op: ir.OpNeg, X: wLit(8)}}}}),
	)
	var seen []string
	ir.Inspect(body, func(n ir.PExpr) bool {
		switch x := n.(type) {
		case *ir.Lit:
			seen = append(seen, fmt.Sprint(x.V.(*value.Int).V))
		case *ir.Unary:
			seen = append(seen, "neg")
			return false
		default:
			seen = append(seen, fmt.Sprintf("%T", n))
		}
		return true
	})
	want := []string{"*ir.Block", "1", "2", "3", "4", "*ir.Block", "5", "*ir.Block", "*ir.Match", "6", "7", "neg"}
	if !slices.Equal(seen, want) {
		t.Errorf("Inspect visits %v, want %v", seen, want)
	}
	ir.Inspect(nil, func(ir.PExpr) bool { t.Error("Inspect(nil) visits a node"); return true })
	ir.Inspect((*ir.Block)(nil), func(ir.PExpr) bool { t.Error("Inspect of a nil Block visits a node"); return true })
}

// CONFORMANCE.md §2.2 (DECISIONS 531 (D-KEYREAD)): a key read's key is its operand: Inspect visits it, so a let used only as a key is read (Unread) and an enum key's package is imported.
func TestKeyReadWalksItsKey(t *testing.T) {
	key := &ir.LetStmt{Name: "k", Value: wLit(1)}
	read := &ir.KeyRead{T: walkInt, Value: &ir.Value{Name: "rates"}, Form: ir.KeyIndex, Key: wLocal("k")}
	body := wBlock(key, wRet(read))
	if ir.Unread(body)[key] {
		t.Errorf("the let read only as a key is reported unread")
	}
	var seen []string
	ir.Inspect(read, func(n ir.PExpr) bool {
		seen = append(seen, fmt.Sprintf("%T", n))
		return true
	})
	if want := []string{"*ir.KeyRead", "*ir.LocalRef"}; !slices.Equal(seen, want) {
		t.Errorf("Inspect visits %v, want %v", seen, want)
	}
}
