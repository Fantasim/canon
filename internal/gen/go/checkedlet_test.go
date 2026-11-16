package gogen_test

import (
	"errors"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// DECISIONS 521: a `let` whose written type checks its value (LetStmt.Check) is ErrMalformed until GO-CONTROL writes its store checks, never a let without them; GO-CONTROL deletes this test with pure.go's guard.
func TestCheckedLetIsMalformed(t *testing.T) {
	int8T := ir.TypeRef{Kind: types.Int, Bits: 8, Signed: true}
	for _, check := range []*ir.TypeRef{nil, &int8T} {
		fn := twice()
		fn.Body = &ir.Block{T: intT, Stmts: []ir.Stmt{
			&ir.LetStmt{Name: "y", Value: prm(0, intT), Check: check},
			&ir.ReturnStmt{X: lcl("y")},
		}}
		p := pkg()
		p.Fns = []*ir.ExportFn{fn}
		err := generateErr(p, nil)
		if got, want := errors.Is(err, gogen.ErrMalformed), check != nil; got != want {
			t.Errorf("check %v: Generate: %v, want ErrMalformed %v", check != nil, err, want)
		}
	}
}
