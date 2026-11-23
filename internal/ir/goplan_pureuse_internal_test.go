package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// CONFORMANCE.md §2.3, §3 (DECISIONS 534 (D-F32ARITH)): rt for a rounding Convert, Float32 of a Float and binary32 operations; none for a widening, Float32 of an Int, or a Float32 result or store, already rounded.
func TestFloat32ImportsRT(t *testing.T) {
	f64 := TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
	f32 := TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	i64 := TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	read32 := &ReadRef{T: f32}
	ranged := f32
	ranged.Range = &types.Bound{Hi: types.Limit{F: float64(float32(0.1))}, HasHi: true, HiIncluded: true}
	for _, c := range []struct {
		name string
		body PExpr
		res  TypeRef
		rt   bool
	}{
		{"read returned", read32, f32, false},
		{"round", &Convert{T: f32, X: &ReadRef{T: f64}}, f32, true},
		{"widen", &Convert{T: f64, X: read32}, f64, false},
		{"present round", &Coalesce{T: f32, X: &Convert{T: f32, X: &ReadRef{T: f64}}, Y: read32}, f32, true},
		{"present widen", &Coalesce{T: f64, X: &Convert{T: f64, X: read32}, Y: &ReadRef{T: f64}}, f64, false},
		{"Float32 of an Int", &Call{T: f32, Fn: BuiltinFloat32, Args: []PExpr{&ReadRef{T: i64}}}, f32, false},
		{"Float32 of a Float", &Call{T: f32, Fn: BuiltinFloat32, Args: []PExpr{&ReadRef{T: f64}}}, f32, true},
		{"binary32 product", &Binary{T: f32, Op: OpMul, X: read32, Y: read32}, f32, true},
		{"binary32 comparison", &Binary{T: TypeRef{Kind: types.Bool}, Op: OpLt, X: read32, Y: read32}, TypeRef{Kind: types.Bool}, false},
		{"Float32 store", &Block{T: f32, Stmts: []Stmt{&VarStmt{Name: "s", T: f32, Value: read32, Check: &f32}, &ReturnStmt{X: &LocalRef{T: f32, Name: "s"}}}}, f32, false},
		{"refined Float32 store", &Block{T: f32, Stmts: []Stmt{&LetStmt{Name: "s", Value: read32, Check: &ranged}, &ReturnStmt{X: read32}}}, f32, true},
	} {
		u := &goImportUse{std: map[string]bool{}, pkgs: map[string]bool{}}
		u.translated(&ExportFn{Name: c.name, Kind: FnTranslated, Result: c.res, Body: c.body}, false)
		if u.std[GoRT] != c.rt {
			t.Errorf("%s: rt imported = %v, want %v", c.name, u.std[GoRT], c.rt)
		}
	}
}
