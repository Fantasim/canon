package ir

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

var (
	swOpt  = TypeRef{Kind: types.Optional, Elem: &lwAny}
	swBool = TypeRef{Kind: types.Bool}
	swRec  = TypeRef{Kind: types.Record}
	swList = TypeRef{Kind: types.List, Elem: &lwAny, Range: &types.Bound{Lo: types.Limit{I: 0}, Hi: types.Limit{I: 12}, HasLo: true, HasHi: true, HiIncluded: true}}
)

// swNodes is one of each node of structured values (DECISIONS 524-527), each holding a local it reads or a let it binds.
func swNodes() []PExpr {
	return []PExpr{
		&Wrap{T: swOpt, X: lwLocal("w")},
		&Unwrap{T: lwAny, X: &LocalRef{T: swOpt, Name: "u"}},
		&IsNone{T: swBool, X: &LocalRef{T: swOpt, Name: "n"}},
		&Index{T: lwAny, X: &LocalRef{T: swList, Name: "xs"}, I: lwLocal("i")},
		&Len{T: lwAny, X: &LocalRef{T: swList, Name: "ys"}},
		&RecordLit{T: swRec, Fields: []RecordField{{Index: 1, X: lwLocal("r1")}, {Index: 0, X: &Let{T: lwAny, Name: "bound", Value: lwLit(1), Body: lwLocal("bound")}}}},
		&NoneLit{T: swOpt},
	}
}

// CONFORMANCE.md §2.2 (DECISIONS 524-527): Inspect visits the operands of every node of structured values in evaluation order, a record literal's fields in the order written.
func TestInspectStructuredNodes(t *testing.T) {
	var seen []string
	for _, n := range swNodes() {
		Inspect(n, func(m PExpr) bool {
			switch x := m.(type) {
			case *LocalRef:
				seen = append(seen, x.Name)
			case *Lit:
				seen = append(seen, fmt.Sprint(x.V.(*value.Int).V))
			default:
				seen = append(seen, fmt.Sprintf("%T", m))
			}
			return true
		})
	}
	want := []string{
		"*ir.Wrap", "w", "*ir.Unwrap", "u", "*ir.IsNone", "n", "*ir.Index", "xs", "i", "*ir.Len", "ys",
		"*ir.RecordLit", "r1", "*ir.Let", "1", "bound", "*ir.NoneLit",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("Inspect visits %v, want %v", seen, want)
	}
}

// CODEGEN.md §5.10, CONFORMANCE.md §2.3 (DECISIONS 521, 524-527): a let read only inside a node of structured values is read, and Bound names a let inside one.
func TestUnreadAndBoundThroughStructuredNodes(t *testing.T) {
	names := []string{"w", "u", "n", "xs", "i", "ys", "r1"}
	var stmts []Stmt
	decls := map[string]Stmt{}
	for _, name := range names {
		decls[name] = &LetStmt{Name: name, Value: lwLit(0)}
		stmts = append(stmts, decls[name])
	}
	for _, n := range swNodes() {
		stmts = append(stmts, &LetStmt{Name: "_" + fmt.Sprintf("%T", n), Value: n})
	}
	unread := Unread(lwBlk(append(stmts, &ReturnStmt{X: lwLit(0)})...))
	for _, name := range names {
		if unread[decls[name]] {
			t.Errorf("let %s, read inside a node of structured values, is unread", name)
		}
	}
	if !slices.Contains(Bound(lwBlk(stmts...)), "bound") {
		t.Error("Bound misses the let inside a record literal's field")
	}
}

// CONFORMANCE.md §2.5 (DECISIONS 522 (D-CTLFOR), 526 (D-LISTPARAM)): `xs.len()` spans the list's element-count refinement, else 0 to int64's largest; an unwrapped or wrapped value spans its operand's, none spans no value; a call inside a node of structured values is work.
func TestStructuredNodeSpans(t *testing.T) {
	unrefined := TypeRef{Kind: types.List, Elem: &lwAny}
	call := &CallFn{T: lwAny, Fn: lwHeavy}
	for _, c := range []struct {
		name string
		body *Block
		want uint64
	}{
		{"len of a counted list", lwBlk(lwUpto(lwLit(0), &Len{T: lwAny, X: &ParamRef{T: swList}})), 12},
		{"len of an unbounded list", lwBlk(lwUpto(lwLit(0), &Len{T: lwAny, X: &ParamRef{T: unrefined}})), math.MaxInt64},
		{"unwrap spans its operand", lwBlk(lwUpto(lwLit(0), &Unwrap{T: lwAny, X: &ParamRef{T: TypeRef{Kind: types.Optional, Elem: &lwUpTo20}}})), 20},
		{"coalesce with none spans its left", lwBlk(lwUpto(lwLit(0), &Coalesce{T: lwAny, X: lwRefined, Y: &NoneLit{T: swOpt}})), 20},
		{"a call in a record field is work", lwBlk(&ReturnStmt{X: &RecordLit{T: swRec, Fields: []RecordField{{X: call}}}}), 600_000},
		{"a call in an index is work", lwBlk(&ReturnStmt{X: &Index{T: lwAny, X: &ParamRef{T: swList}, I: call}}), 600_000},
	} {
		w := &workWalk{callee: func(fn *ExportFn) uint64 {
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
