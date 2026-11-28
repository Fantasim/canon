package cppgen_test

import (
	"errors"
	"slices"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// withMode is definesPackage whose only emit has the mode and, for a defines emit, no namespace (D-CPPDEFINESONLY).
func withMode(m ir.Mode) *ir.Package {
	p := definesPackage()
	p.Emits[0].Mode = m
	if m == ir.ModeDefines {
		p.Emits[0].Namespace = ""
	}
	return p
}

// CODEGEN.md §2.2, §7.9, DECISIONS 569 (D-CPPDEFINESONLY): a defines emit writes exactly the defines header, byte-equal to a baked emit's, and no runtime, .gen.h, .gen.cpp or conformance file.
func TestDefinesModeFiles(t *testing.T) {
	p := withMode(ir.ModeDefines)
	files, err := cppgen.Generate(p, p.Emits[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "defs.defines.gen.h" {
		t.Fatalf("files = %v, want only defs.defines.gen.h", files)
	}
	b := withMode(ir.ModeBaked)
	all, err := cppgen.Generate(b, b.Emits[0])
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(f ir.File) bool { return f.Path == files[0].Path })
	if i < 0 || string(all[i].Content) != string(files[0].Content) {
		t.Fatal("the defines header differs from the baked emit's")
	}
}

// CODEGEN.md §7.9, DECISIONS 569: a package with no define gives ErrMalformed (check's definesEmpty refuses it first).
func TestDefinesModeEmpty(t *testing.T) {
	p := withMode(ir.ModeDefines)
	p.Types, p.Consts = nil, nil
	if _, err := cppgen.Generate(p, p.Emits[0]); !errors.Is(err, cppgen.ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}

// CODEGEN.md §7.9, DECISIONS 569: a constant of a type no #define holds is malformed IR.
func TestDefinesModeBadConst(t *testing.T) {
	p := withMode(ir.ModeDefines)
	none := ""
	p.Consts = append(p.Consts, definesConst("RATIO", tFloat, &value.Float{V: 1.5}, &none, 20))
	if _, err := cppgen.Generate(p, p.Emits[0]); !errors.Is(err, cppgen.ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}
