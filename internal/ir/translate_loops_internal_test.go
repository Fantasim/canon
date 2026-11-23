package ir

import (
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

func lwIntRef(bits int, signed bool, r *types.Bound) TypeRef {
	return TypeRef{Kind: types.Int, Bits: bits, Signed: signed, Range: r}
}

var (
	lwAny     = lwIntRef(64, true, nil)
	lwUpTo20  = lwIntRef(64, true, &types.Bound{Lo: types.Limit{I: 0}, Hi: types.Limit{I: 20}, HasLo: true, HasHi: true, HiIncluded: true})
	lwByte    = lwIntRef(8, false, nil)
	lwHuge    = lwIntRef(64, true, &types.Bound{Lo: types.Limit{I: 0}, Hi: types.Limit{I: 1 << 62}, HasLo: true, HasHi: true, HiIncluded: true})
	lwRefined = &ParamRef{T: lwUpTo20}
	lwUnbound = &ParamRef{T: lwAny, Index: 1}
	lwByteArg = &ParamRef{T: lwByte, Index: 2}
	lwHugeArg = &ParamRef{T: lwHuge, Index: 3}
	lwCond    = &ParamRef{T: TypeRef{Kind: types.Bool}, Index: 4}
	lwHeavy   = &ExportFn{Name: "heavy", Kind: FnTranslated}
	lwF32     = TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits} // a Convert's call is work too (DECISIONS 534 (D-F32ARITH))
	lwF64     = TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
)

func lwLit(n int64) PExpr { return &Lit{T: lwAny, V: &value.Int{V: n, T: types.IntType}} }

func lwLocal(name string) PExpr { return &LocalRef{T: lwAny, Name: name} }

func lwBin(op Op, x, y PExpr) PExpr { return &Binary{T: lwAny, Op: op, X: x, Y: y} }

func lwCall(fn Builtin, args ...PExpr) PExpr { return &Call{T: lwAny, Fn: fn, Args: args} }

func lwBlk(stmts ...Stmt) *Block { return &Block{T: lwAny, Stmts: stmts} }

func lwUpto(lo, hi PExpr, body ...Stmt) *ForRange {
	return &ForRange{Var: "i", Lo: lo, Hi: hi, Body: lwBlk(body...)}
}

func lwIncl(lo, hi PExpr, body ...Stmt) *ForRange {
	return &ForRange{Var: "i", Lo: lo, Hi: hi, Inclusive: true, Body: lwBlk(body...)}
}

func lwInner(lo, hi PExpr) Stmt { return &ForRange{Var: "j", Lo: lo, Hi: hi, Body: lwBlk()} }

// CONFORMANCE.md §2.5 (DECISIONS 522 (D-CTLFOR)): a loop's count from its bounds' static spans, times one plus its body's work; overflow spans int64, work saturates.
func TestLoopWork(t *testing.T) {
	open := &ForRange{Var: "i", Lo: lwLit(0), Body: lwBlk()}
	list := &ParamRef{T: TypeRef{Kind: types.List, Elem: &lwAny}}
	arms := []*MatchArm{{Members: []int{0}, Body: lwBlk(lwInner(lwLit(0), lwLit(2)))}, {Default: true, Body: lwBlk(lwInner(lwLit(0), lwLit(6)))}}
	for _, c := range []struct {
		name string
		body *Block
		want uint64
	}{
		{"literal", lwBlk(lwUpto(lwLit(0), lwLit(10))), 10},
		{"refined parameter", lwBlk(lwUpto(lwLit(0), lwRefined)), 20},
		{"refined, inclusive", lwBlk(lwIncl(lwLit(0), lwRefined)), 21},
		{"UInt8", lwBlk(lwUpto(lwLit(0), lwByteArg)), 255},
		{"negated start", lwBlk(lwUpto(&Unary{T: lwAny, Op: OpNeg, X: lwRefined}, lwLit(0))), 20},
		{"difference", lwBlk(lwUpto(lwLit(0), lwBin(OpSub, lwLit(30), lwRefined))), 30},
		{"min", lwBlk(lwUpto(lwLit(0), lwCall(BuiltinMin, lwRefined, lwLit(5)))), 5},
		{"max", lwBlk(lwUpto(lwLit(0), lwCall(BuiltinMax, lwRefined, lwLit(30)))), 30},
		{"clamp", lwBlk(lwUpto(lwLit(0), lwCall(BuiltinClamp, lwUnbound, lwLit(2), lwLit(7)))), 7},
		{"if joins its branches", lwBlk(lwUpto(lwLit(0), &If{T: lwAny, Cond: lwCond, Then: lwLit(3), Else: lwLit(8)})), 8},
		{"let spans its value", lwBlk(&LetStmt{Name: "k", Value: lwBin(OpAdd, lwRefined, lwLit(2))}, lwUpto(lwLit(0), lwLocal("k"))), 22},
		{"let within its written type", lwBlk(&LetStmt{Name: "k", Value: lwBin(OpMul, lwRefined, lwLit(100)), Check: &lwByte}, lwUpto(lwLit(0), lwLocal("k"))), 255},
		{"typed var spans its type", lwBlk(&VarStmt{Name: "k", T: lwUpTo20, Value: lwUnbound, Check: &lwUpTo20}, lwUpto(lwLit(0), lwLocal("k"))), 20},
		{"untyped var joins its initializer", lwBlk(&VarStmt{Name: "k", T: lwUpTo20, Value: lwBin(OpAdd, lwRefined, lwLit(30))}, lwUpto(lwLit(0), lwLocal("k"))), 50},
		{"untyped var unchecked initializer", lwBlk(&VarStmt{Name: "k", T: lwUpTo20, Value: &Coalesce{T: lwUpTo20, X: lwRefined, Y: lwUnbound}}, lwUpto(lwLit(0), lwLocal("k"))), math.MaxInt64},
		{"bounds' own work", lwBlk(lwUpto(lwLit(0), &Binary{T: lwAny, Op: OpAdd, X: lwLit(3), Y: &CallFn{T: lwUpTo20, Fn: lwHeavy}})), 600_000 + 23},
		{"loop variable", lwBlk(lwUpto(lwLit(0), lwLit(10), lwInner(lwLit(0), lwLocal("i")))), 10 * (1 + 9)},
		{"inclusive loop variable", lwBlk(lwIncl(lwLit(1), lwLit(10), lwInner(lwLit(0), lwLocal("i")))), 10 * (1 + 10)},
		{"overflow spans int64", lwBlk(lwUpto(lwLit(0), lwBin(OpMul, lwHugeArg, lwHugeArg))), math.MaxInt64},
		{"unrefined Int to Int", lwBlk(lwUpto(lwUnbound, lwUnbound)), math.MaxUint64},
		{"saturating nest", lwBlk(lwUpto(lwLit(0), lwUnbound, lwInner(lwLit(0), lwUnbound))), math.MaxUint64},
		{"empty", lwBlk(lwUpto(lwLit(5), lwLit(3))), 0},
		{"exclusive, equal", lwBlk(lwUpto(lwLit(3), lwLit(3))), 0},
		{"inclusive, equal", lwBlk(lwIncl(lwLit(3), lwLit(3))), 1},
		{"open range", lwBlk(open), math.MaxUint64},
		{"translated call", lwBlk(lwUpto(lwLit(0), lwLit(2), &AssignStmt{Name: "t", T: lwAny, Value: &CallFn{T: lwAny, Fn: lwHeavy}})), 2 * (1 + 600_000)},
		{"translated call under a Convert", lwBlk(lwUpto(lwLit(0), lwLit(2), &AssignStmt{Name: "t", T: lwF32, Value: &Convert{T: lwF32, X: &CallFn{T: lwF64, Fn: lwHeavy}}})), 2 * (1 + 600_000)},
		{"if takes its larger branch", lwBlk(lwUpto(lwLit(0), lwLit(4), &IfStmt{Cond: lwCond, Then: lwBlk(lwInner(lwLit(0), lwLit(3))), Else: lwBlk(lwInner(lwLit(0), lwLit(7)))})), 4 * (1 + 7)},
		{"match takes its larger arm", lwBlk(lwUpto(lwLit(0), lwLit(4), &MatchStmt{X: lwCond, Arms: arms})), 4 * (1 + 6)},
		{"list counts one", lwBlk(&ForList{Var: "x", List: list, Body: lwBlk(lwInner(lwLit(0), lwLit(9)))}), 1 + 9},
		{"refused list runs none", lwBlk(&ForList{Var: "x", Body: lwBlk(lwInner(lwLit(0), lwLocal("x")))}), 0},
	} {
		w := &workWalk{open: map[*ForRange]bool{open: true}, callee: func(fn *ExportFn) uint64 {
			if fn == lwHeavy {
				return 600_000
			}
			return 0
		}}
		if got := w.body(c.body); got != c.want {
			t.Errorf("%s: work %d, want %d", c.name, got, c.want)
		}
	}
}

// CONFORMANCE.md §2.5 (DECISIONS 522 (D-CTLFOR)): only a loop no other loop encloses is judged, with its nested loops' work.
func TestOnlyOutermostLoopsAreJudged(t *testing.T) {
	outer := lwUpto(lwLit(0), lwLit(1001), lwInner(lwLit(0), lwLit(1001)))
	second := lwUpto(lwLit(0), lwLit(3))
	judged := map[Stmt]uint64{}
	w := &workWalk{over: func(s Stmt, n uint64) { judged[s] = n }}
	w.body(lwBlk(outer, second))
	if len(judged) != 2 || judged[outer] != 1001*(1+1001) || judged[second] != 3 {
		t.Errorf("judged %v, want the outer loop at %d and the second at 3", judged, 1001*(1+1001))
	}
}

// CONFORMANCE.md §2.5 (DECISIONS 522 (D-CTLFOR), 578): a loop is judged with its bounds' own work, a call in a bound adding the callee's.
func TestJudgedWorkIncludesBounds(t *testing.T) {
	loop := lwUpto(lwLit(0), &CallFn{T: lwIntRef(64, true, &types.Bound{Hi: types.Limit{I: 200}, HasHi: true, HiIncluded: true}), Fn: lwHeavy}, lwInner(lwLit(0), lwLit(1000)))
	var judged uint64
	w := &workWalk{callee: func(*ExportFn) uint64 { return 900_000 }, over: func(_ Stmt, n uint64) { judged = n }}
	w.body(lwBlk(loop))
	if want := uint64(900_000 + 200*(1+1000)); judged != want {
		t.Errorf("judged %d, want %d", judged, want)
	}
}
