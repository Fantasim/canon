package cppgen_test

import (
	"errors"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// DECISIONS 521: a `let` whose written type checks its value (LetStmt.Check) is ErrMalformed until CPP-CONTROL writes its store checks, never a let without them; CPP-CONTROL deletes this test with translate.go's guard.
func TestCheckedLetIsMalformed(t *testing.T) {
	int8T := ir.TypeRef{Kind: types.Int, Bits: 8, Signed: true}
	for _, check := range []*ir.TypeRef{nil, &int8T} {
		p := pipeline()
		fn := p.Types[0].(*ir.Record).Methods[1]
		fn.Body = &ir.Block{T: tInt, Stmts: []ir.Stmt{
			&ir.LetStmt{Name: "y", Value: &ir.ParamRef{T: tInt}, Check: check},
			&ir.ReturnStmt{X: &ir.LocalRef{T: tInt, Name: "y"}},
		}}
		_, err := cppgen.Generate(p, p.Emits[1])
		if got, want := errors.Is(err, cppgen.ErrMalformed), check != nil; got != want {
			t.Errorf("check %v: Generate: %v, want ErrMalformed %v", check != nil, err, want)
		}
	}
}
