package cgen_test

import (
	"errors"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// CODEGEN.md §8a.5 CS-11, DECISIONS 529, 530: a method's integer parameter is never finite, so a finite method holding one is refused.
func TestBakedRefusals(t *testing.T) {
	control := freshBaked(t, bakedDir, "cells")
	if _, err := cgen.Generate(control, cEmit(control)); err != nil {
		t.Fatalf("the unedited cells: %v", err)
	}
	p := freshBaked(t, bakedDir, "cells")
	finiteParam(t, p, "intParam", types.Int)
	if _, err := cgen.Generate(p, cEmit(p)); !errors.Is(err, cgen.ErrUnbuilt) || !strings.Contains(err.Error(), "intParam") {
		t.Errorf("an integer method parameter: %v, want ErrUnbuilt naming intParam", err)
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
