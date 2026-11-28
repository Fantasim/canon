package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// CODEGEN.md §3.4 (IR-ESCAPECLASH): a constant is a C++ verbatim position, escaped with `_` when the generated code writes its name unqualified as a type or a helper (the integer types, size_t, ToName, ToWire, IsRetired, IsKnown, ToCode) as it is when a keyword: `const size_t = 5` is no declaration of C++.
func TestCppConstNameEscapesWrittenIdentifiers(t *testing.T) {
	p, _ := shop(ir.TargetCpp)
	pl := ir.PlanCppNames(p, p.Emits[0])
	for _, name := range strings.Fields("size_t int8_t uint64_t double float bool ToName ToWire IsRetired IsKnown ToCode") {
		if got := pl.ConstName(&ir.Const{Name: name}); got != name+"_" {
			t.Errorf("ConstName(%s) = %s, want %s_", name, got, name)
		}
	}
	if got := pl.ConstName(&ir.Const{Name: "MAX"}); got != "MAX" {
		t.Errorf("ConstName(MAX) = %s", got)
	}
}

// CODEGEN.md §5.8, §5.10 (GO-LETPATHREF's C++ twin): a ref through a let path names a field of one instance, so it holds its key alone: it has no id enum, a package fn returning one is no constexpr, and no array holds it as an id.
func TestCppIDTableIgnoresLetPaths(t *testing.T) {
	p, item := shop(ir.TargetCpp)
	p.Emits[0].Mode = ir.ModeBaked
	pl := ir.PlanCppNames(p, p.Emits[0])
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	target := ir.RefTarget{Coll: types.CollLet, Pkg: "shop", Value: "items", Elem: item}
	plain := ir.TypeRef{Kind: types.Ref, Key: &intT, Ref: &target}
	viaPath := target
	viaPath.Path = []string{"next"}
	through := ir.TypeRef{Kind: types.Ref, Key: &intT, Ref: &viaPath}
	if pl.IDTable(plain) == nil {
		t.Fatal("a ref into a public table of a baked emit has no id enum")
	}
	if pl.IDTable(through) != nil {
		t.Error("IDTable: a ref through a let path has an id enum")
	}
	if pl.Constexpr(&ir.ExportFn{Name: "f", Kind: ir.FnPrecomputed, Result: through}) {
		t.Error("Constexpr: a fn returning a ref through a let path is constexpr")
	}
	if !pl.ArrayHeld(through) {
		t.Error("ArrayHeld: a ref through a let path holds its integer key, an array element")
	}
}
