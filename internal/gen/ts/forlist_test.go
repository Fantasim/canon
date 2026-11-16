package tsgen_test

import (
	"errors"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// CONFORMANCE.md §2.5: a `for` over a list needs the list inputs of ADR-0027 §5 (IR-BODY, TS-STRUCT), which no translated fn has yet; until then the generator refuses it loudly (ErrMalformed), as it refuses a `break` outside a loop, never writing a loop it cannot check.
func TestUnreachableLoopsAreMalformed(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	one := &value.Int{V: 1, T: types.IntType}
	for _, c := range []struct {
		name string
		body []ir.Stmt
	}{
		{"for over a list", []ir.Stmt{&ir.ForList{Var: "x", List: &ir.ParamRef{T: intT}, Body: &ir.Block{T: intT}}}},
		{"break outside a loop", []ir.Stmt{&ir.BreakStmt{}}},
		{"a statement of no kind", []ir.Stmt{nil}},
	} {
		fn := &ir.ExportFn{
			Name: "f", File: "a.canon", Kind: ir.FnTranslated, Result: intT,
			Params:  []*ir.Param{{Name: "n", Type: intT}},
			Body:    &ir.Block{T: intT, Stmts: append(c.body, &ir.ReturnStmt{X: &ir.ParamRef{T: intT}})},
			Vectors: []*ir.Vector{{Args: []value.Value{one}, Want: one, TSWant: one}},
		}
		p := &ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}}
		_, err := tsgen.Generate(p, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
		if !errors.Is(err, tsgen.ErrMalformed) {
			t.Errorf("%s: Generate: %v, want ErrMalformed", c.name, err)
		}
	}
}
