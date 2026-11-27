package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	litDecimals = 12
	litWide     = 20
)

// litPackage is demo.tmpl with `{Float32(0.1):.12}`, its negative, `.20`, the plain text and a binary64 0.1 + 0.2 literal, all constants.
func litPackage() *ir.Package {
	f32 := func(x float32) *ir.Lit { return lit(tFloat32, &value.Float{V: float64(x), T: types.Float32Type}) }
	sum := 0.1
	sum += 0.2
	f64 := lit(tFloat, &value.Float{V: sum, T: types.FloatType})
	at := func(n int) *ir.FormatSpec { return &ir.FormatSpec{Decimals: n} }
	none := &ir.FormatSpec{Decimals: ir.NoDecimals}
	parts := []ir.TemplatePart{
		{X: f32(0.1), Spec: at(litDecimals)}, {Text: "|", X: f32(-0.1), Spec: at(litDecimals)}, {Text: "|", X: f32(0.1), Spec: at(litWide)},
		{Text: "|", X: f32(0.1), Spec: none}, {Text: "|", X: f64, Spec: none}, {Text: "|", X: f64, Spec: at(litDecimals)}, {Text: "|", X: param(0, tInt)},
	}
	want := func(n int64) string {
		spec := func(d int) syntax.FormatSpec { return syntax.FormatSpec{Decimals: d} }
		a, b := &value.Float{V: float64(float32(0.1)), T: types.Float32Type}, &value.Float{V: sum, T: types.FloatType}
		return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%d", std.Format(a, spec(litDecimals)), std.Format(&value.Float{V: -a.V, T: types.Float32Type}, spec(litDecimals)),
			std.Format(a, spec(litWide)), a.CanonText(), b.CanonText(), std.Format(b, spec(litDecimals)), n)
	}
	fn := fnSpec{name: "lit32", params: params(tInt, "n"), result: tString, body: &ir.Template{T: tString, Parts: parts},
		vectors: [][]value.Value{vals(num(7), str(want(7)))}}.build()
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/tmpl", Mode: ir.ModeData, Namespace: "demo::tmpl"}
	return &ir.Package{Name: "demo.tmpl", Dir: "demo/tmpl", Fns: []*ir.ExportFn{fn}, Emits: []*ir.Emit{emit}}
}

// STDLIB.md §9.1, §9.5, CONFORMANCE.md §3 (D-FPTEXT; the GO-TEMPLATES review's critical): a Float32 literal under `.N` keeps its binary32 value (0.100000001490, never 0.100000000000), a negative one too, and a binary64 0.1 + 0.2 literal is 0.30000000000000004, under every compiler and run set.
func TestTemplateFloat32LiteralKeepsItsBinary32Value(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, litPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(tmplMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRun(t, dir, []string{"tmpl.gen.cpp", "tmpl_conformance.gen.cpp", "main.cpp"}) {
		if out != "failures: 0\n" {
			t.Errorf("driver output:\n%s", out)
		}
	}
}
