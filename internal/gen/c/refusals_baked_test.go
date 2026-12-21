package cgen_test

import (
	"errors"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// CODEGEN.md §8a.4 CS-08, §8a.7 CS-24, CS-25, §8a.5 CS-11: a baked emit refuses what GEN-C-FNS owes: a package fn C writes as a function, a list or map constant, a finite method's ref or integer parameter.
func TestBakedRefusals(t *testing.T) {
	for _, name := range []string{"basic", "cells"} {
		control := freshBaked(t, bakedDir, name)
		if _, err := cgen.Generate(control, cEmit(control)); err != nil {
			t.Fatalf("the unedited %s: %v", name, err)
		}
	}
	for _, c := range []struct {
		name, pkg, what string
		edit            func(p *ir.Package)
	}{
		{"lookup", "basic", "cost", func(p *ir.Package) {
			p.Fns = append(p.Fns, &ir.ExportFn{Name: "cost", Kind: ir.FnLookup, Result: ir.TypeRef{Kind: types.Int}})
		}},
		{"list constant", "basic", "LIST_CONST", func(p *ir.Package) {
			p.Consts = append(p.Consts, &ir.Const{Name: "LIST_CONST", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Int}}})
		}},
		{"map constant", "basic", "MAP_CONST", func(p *ir.Package) {
			p.Consts = append(p.Consts, &ir.Const{Name: "MAP_CONST", Type: ir.TypeRef{Kind: types.Map, Key: &ir.TypeRef{Kind: types.String}, Elem: &ir.TypeRef{Kind: types.Int}}})
		}},
		{"ref parameter", "cells", "refParam", func(p *ir.Package) { finiteParam(t, p, "refParam", types.Ref) }},
		{"integer parameter", "cells", "intParam", func(p *ir.Package) { finiteParam(t, p, "intParam", types.Int) }},
	} {
		p := freshBaked(t, bakedDir, c.pkg)
		c.edit(p)
		if _, err := cgen.Generate(p, cEmit(p)); !errors.Is(err, cgen.ErrUnbuilt) || !strings.Contains(err.Error(), c.what) {
			t.Errorf("%s: %v, want ErrUnbuilt naming %s", c.name, err, c.what)
		}
	}
}

// finiteParam makes the first parameter of p's first finite method one of kind k named name.
func finiteParam(t *testing.T, p *ir.Package, name string, k types.Kind) {
	t.Helper()
	for _, ty := range p.Types {
		r, ok := ty.(*ir.Record)
		if !ok {
			continue
		}
		for _, fn := range r.Methods {
			if len(fn.Params) > 0 && fn.Kind != ir.FnTranslated {
				fn.Params[0].Name, fn.Params[0].Type = name, ir.TypeRef{Kind: k}
				return
			}
		}
	}
	t.Fatalf("%s has no finite method", p.Name)
}
