package cgen_test

import (
	"errors"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// CODEGEN.md §8a.7 CS-24, CS-25, §8a.5 CS-10: a baked emit refuses a fn C writes as a function and an optional value.
func TestBakedRefusals(t *testing.T) {
	control := freshBasic(t)
	if _, err := cgen.Generate(control, cEmit(control)); err != nil {
		t.Fatalf("the unedited package: %v", err)
	}
	for _, c := range []struct {
		name, what string
		edit       func(p *ir.Package)
	}{
		{"lookup", "cost", func(p *ir.Package) {
			p.Fns = append(p.Fns, &ir.ExportFn{Name: "cost", Kind: ir.FnLookup, Result: ir.TypeRef{Kind: types.Int}})
		}},
		{"optional value", "maybe", func(p *ir.Package) {
			p.Values = append(p.Values, &ir.Value{Name: "maybe", Type: ir.TypeRef{Kind: types.Optional, Elem: &ir.TypeRef{Kind: types.Int}}, V: &value.None{}})
		}},
	} {
		p := freshBasic(t)
		c.edit(p)
		if _, err := cgen.Generate(p, cEmit(p)); !errors.Is(err, cgen.ErrUnbuilt) || !strings.Contains(err.Error(), c.what) {
			t.Errorf("%s: %v, want ErrUnbuilt naming %s", c.name, err, c.what)
		}
	}
}
