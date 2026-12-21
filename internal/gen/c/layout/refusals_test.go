package clayout_test

import (
	"errors"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// cycleRecord is a record holding itself through a dependent type's branch, which the class graph does not follow.
func cycleRecord() *ir.Record {
	r := &ir.Record{Pkg: "demo", Name: "R"}
	d := &ir.Dependent{Pkg: "demo", Name: "D", ByMember: []int{0}, Branches: []*ir.Branch{{Name: "self", Type: ir.TypeRef{Kind: types.Record, Named: r}}}}
	r.Fields = []*ir.Field{{Name: "d", Type: ir.TypeRef{Kind: types.TypeApp, Named: d, Args: []*ir.Source{{From: types.ArgParam}}}}}
	return r
}

// CODEGEN.md §8a.2 CL-02, CL-03, CL-04: what Layout refuses instead of laying out a value the IR should never hold.
func TestLayoutRefusals(t *testing.T) {
	branch := &ir.Dependent{Pkg: "demo", Name: "D", ByMember: []int{0}, Branches: []*ir.Branch{{Name: "n", Type: ir.TypeRef{Kind: types.Int}}}}
	cases := []struct {
		name string
		v    *ir.Value
		want error
	}{
		{"a string where an Int stands", &ir.Value{Type: ir.TypeRef{Kind: types.Int}, V: &value.Str{V: "a"}}, clayout.ErrValue},
		{"a discriminant that reads nothing", &ir.Value{
			Type: ir.TypeRef{Kind: types.TypeApp, Named: branch, Args: []*ir.Source{{From: types.ArgParam}}},
			V:    &value.Int{V: 1},
		}, clayout.ErrBranch},
		{"a class holding itself outside the graph", &ir.Value{
			Type: ir.TypeRef{Kind: types.Record, Named: cycleRecord()},
			V:    &value.Record{},
		}, clayout.ErrCycle},
		{"a kind no value has", &ir.Value{Type: ir.TypeRef{Kind: types.Func}, V: &value.Int{}}, clayout.ErrKind},
	}
	for _, c := range cases {
		c.v.Name = "v"
		_, err := clayout.Layout(&ir.Package{Name: "demo", Values: []*ir.Value{c.v}}, clayout.LengthColumn)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}
