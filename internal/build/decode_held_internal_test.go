package build

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// refTo is a ref type to the let name of package pkg.
func refTo(pkg, name string) ir.TypeRef {
	return ir.TypeRef{Kind: types.Ref, Ref: &ir.RefTarget{Pkg: pkg, Value: name}}
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.3, orchestrator ruling on cost: only the tables a ref reachable from the value's type, or from the functions given, can name are held, so an unreachable table is never evaluated; a coded table's ref and a ref through a path name none.
func TestHeldWalkReachable(t *testing.T) {
	coded := refTo("b", "codes")
	coded.Coded = &ir.IDSet{}
	through := refTo("b", "paths")
	through.Ref.Path = []string{"field"}
	inner := &ir.Record{Pkg: "a", Name: "Inner", Fields: []*ir.Field{{Name: "spec", Type: refTo("c", "deep")}}}
	rec := &ir.Record{Pkg: "a", Name: "Use", Fields: []*ir.Field{
		{Name: "spec", Type: refTo("b", "specs")},
		{Name: "code", Type: coded},
		{Name: "path", Type: through},
		{Name: "list", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: inner}}},
		{Name: "self", Type: ir.TypeRef{Kind: types.Record, Named: &ir.Record{Pkg: "a", Name: "Use"}}},
	}}
	fn := &ir.ExportFn{Name: "f", Result: refTo("d", "fnTable")}
	w := &refWalk{seen: map[ir.Type]bool{}, targets: map[string]*ir.RefTarget{}}
	w.ref(&ir.TypeRef{Kind: types.Record, Named: rec})
	if len(w.targets) != 2 || w.targets["b.specs"] == nil || w.targets["c.deep"] == nil {
		t.Errorf("targets of the value: %v", w.targets)
	}
	w.fns([]*ir.ExportFn{fn})
	if len(w.targets) != 3 || w.targets["d.fnTable"] == nil || w.targets["b.unreached"] != nil {
		t.Errorf("targets with the functions: %v", w.targets)
	}
}
