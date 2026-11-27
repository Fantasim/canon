package cppgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const coalesceBits = 32

const coalesceMain = "#include \"coal.gen.h\"\n#include <cstdio>\nint main() {\n    std::printf(\"failures: %d\\n\", demo::coal::conformance::RunCoalConformance());\n    return 0;\n}\n"

// coalescePackage is demo.coal: a method writing `{x ?? k}` of an optional Float32 field and a Float32 fallback. Its vectors are written by hand from types.FloatText at 32 bits, STDLIB.md §9.1's text by the static type: the real evaluator still gives a present optional Float32 binary64 digits (a known defect, unit EVAL-F32OPT), so no evaluator vector can pin this yet; the C++ follows STDLIB.md §9.1 and DECISIONS 539.
func coalescePackage() *ir.Package {
	f32 := func(x float32) value.Value { return &value.Float{V: float64(x), T: types.Float32Type} }
	text := func(x float32) value.Value { return str("<" + types.FloatText(float64(x), coalesceBits) + ">") }
	box := &ir.Record{Pkg: "demo.coal", Name: "Box", Fields: []*ir.Field{field("x", "x", "", tFloat32)}}
	box.Fields[0].Optional = true
	none := &value.None{}
	box.Methods = []*ir.ExportFn{{
		Name: "shown", File: "box.canon", Kind: ir.FnTranslated, Result: tString, Params: []*ir.Param{{Name: "k", Type: tFloat32}},
		Reads: []*ir.Read{{Name: "x", Path: []string{"x"}, Type: tFloat32, Optional: true}},
		Body:  &ir.Template{T: tString, Parts: []ir.TemplatePart{{Text: "<", X: &ir.Coalesce{T: tFloat32, X: &ir.ReadRef{T: tFloat32, Index: 0}, Y: param(0, tFloat32)}}, {Text: ">"}}},
		Vectors: []*ir.Vector{
			vec([]value.Value{none}, []value.Value{f32(0.1)}, text(0.1), ""),
			vec([]value.Value{f32(0.2)}, []value.Value{f32(0.1)}, text(0.2), ""),
			vec([]value.Value{f32(16777216)}, []value.Value{f32(0.1)}, text(16777216), ""),
		},
	}}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/coal", Mode: ir.ModeTypes, Namespace: "demo::coal"}
	return &ir.Package{Name: "demo.coal", Dir: "demo/coal", Types: []ir.Type{box}, Emits: []*ir.Emit{emit}}
}

// CONFORMANCE.md §2.2, §3, STDLIB.md §9.1 (D-FPTEXT; the IR-TEMPLATES review's nit): a Float32 reached through `??` is written with binary32 digits (its static type), not binary64's, and the vectors pass in every compiler and run set.
func TestTemplateFloat32CoalesceText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := generate(t, coalescePackage())
	writeFiles(t, dir, files)
	for _, f := range files {
		if f.Path == "coal.gen.h" && !strings.Contains(string(f.Content), "canon::FloatText(static_cast<float>(") {
			t.Error("no binary32 text of the coalesced value")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(coalesceMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRun(t, dir, []string{"coal.gen.cpp", "coal_conformance.gen.cpp", "main.cpp"}) {
		if out != "failures: 0\n" {
			t.Errorf("driver output:\n%s", out)
		}
	}
}
