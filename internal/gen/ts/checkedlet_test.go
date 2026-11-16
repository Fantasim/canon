package tsgen_test

import (
	"errors"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// DECISIONS 521: a `let` whose written type checks its value (LetStmt.Check) is ErrMalformed until TS-CONTROL writes its store checks, never a let without them; TS-CONTROL deletes this test with tr.go's guard.
func TestCheckedLetIsMalformed(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	int8T := ir.TypeRef{Kind: types.Int, Bits: 8, Signed: true}
	one := &value.Int{V: 1, T: types.IntType}
	for _, check := range []*ir.TypeRef{nil, &int8T} {
		fn := &ir.ExportFn{
			Name: "same", File: "a.canon", Kind: ir.FnTranslated, Result: intT,
			Params: []*ir.Param{{Name: "n", Type: intT}},
			Body: &ir.Block{T: intT, Stmts: []ir.Stmt{
				&ir.LetStmt{Name: "y", Value: &ir.ParamRef{T: intT}, Check: check},
				&ir.ReturnStmt{X: &ir.LocalRef{T: intT, Name: "y"}},
			}},
			Vectors: []*ir.Vector{{Args: []value.Value{one}, Want: one, TSWant: one}},
		}
		p := &ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}}
		_, err := tsgen.Generate(p, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
		if got, want := errors.Is(err, tsgen.ErrMalformed), check != nil; got != want {
			t.Errorf("check %v: Generate: %v, want ErrMalformed %v", check != nil, err, want)
		}
	}
}
