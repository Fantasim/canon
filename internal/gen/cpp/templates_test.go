package cppgen_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	tmplHexLower = 'x'
	tmplHexUpper = 'X'
	tmplWidth    = 12
	tmplHexWidth = 8
	tmplTieShift = 50
	tmplMain     = "#include \"tmpl.gen.h\"\n#include <cstdio>\nint main() {\n    std::printf(\"failures: %d\\n\", demo::tmpl::conformance::RunTmplConformance());\n    return 0;\n}\n"
)

// tmplSpecs are the specs a Float may carry (STDLIB.md §9.5), each a function of the package; nil is the canonical text.
var tmplFloatSpecs = []*ir.FormatSpec{
	nil,
	{Decimals: 0}, {Decimals: 1}, {Decimals: 2}, {Decimals: 3}, {Decimals: 10}, {Decimals: 20},
	{Decimals: ir.NoDecimals, Plus: true}, {Decimals: ir.NoDecimals, Comma: true}, {Decimals: ir.NoDecimals, Width: tmplWidth}, {Decimals: ir.NoDecimals, Width: tmplWidth, Zero: true},
	{Decimals: 2, Plus: true, Comma: true, Width: tmplWidth}, {Decimals: 1, Plus: true, Width: tmplWidth, Zero: true},
}

// tmplIntSpecs are the specs an integer may carry, `x` and `X` included.
var tmplIntSpecs = []*ir.FormatSpec{
	nil,
	{Decimals: 2}, {Decimals: 0, Plus: true}, {Decimals: ir.NoDecimals, Comma: true}, {Decimals: ir.NoDecimals, Width: tmplWidth, Zero: true},
	{Decimals: 1, Plus: true, Comma: true, Width: tmplWidth},
	{Decimals: ir.NoDecimals, Hex: true}, {Decimals: ir.NoDecimals, Hex: true, Upper: true}, {Decimals: ir.NoDecimals, Hex: true, Plus: true, Width: tmplWidth, Zero: true},
	{Decimals: ir.NoDecimals, Hex: true, Plus: true}, {Decimals: ir.NoDecimals, Hex: true, Plus: true, Width: tmplHexWidth, Zero: true},
}

// tmplTieDecimals are the N whose exact ties k × 2^-(N+1), k odd, the differential adds with both signs; tmplTieOdds are those k.
var (
	tmplTieDecimals = []int{3, 10, 20}
	tmplTieOdds     = []float64{1, 3, 4097}
)

// tmplDoubles are the Float edges: ±0, subnormals, the 1e21 and 1e-7 boundaries, ties, 0.1+0.2 and the extremes (STDLIB.md §9.2, §9.5).
func tmplDoubles() []float64 {
	base := []float64{
		0, math.Copysign(0, -1), 0.1 + 0.2, 0.1, 0.125, 0.5, 1.5, 2.5, -2.5, 1.005, 1234567.891, -0.0004, 123456789.125,
		1e21, 1e-6, 1e-7, 5e-324, 2.2250738585072014e-308, math.MaxFloat64, 1e300, 1e20, 999999999999999900000,
		math.Ldexp(1, tmplTieShift) + 0.25,
	}
	out := base
	for _, n := range tmplTieDecimals {
		for _, k := range tmplTieOdds {
			x := math.Ldexp(k, -(n + 1))
			out = append(out, x, -x)
		}
	}
	for _, x := range []float64{1e21, 1e-7, 1e-6, 1} {
		out = append(out, math.Nextafter(x, 0), math.Nextafter(x, math.Inf(1)), -x)
	}
	return out
}

// tmplSingles are the Float32 edges as binary32 values widened (STDLIB.md §9.1).
func tmplSingles() []float64 {
	var out []float64
	for _, x := range []float32{0, float32(math.Copysign(0, -1)), 0.1, 0.2, 1.5, -2.5, 0.125, 123456.79, 2097152.25, 16777216, math.MaxFloat32, 1e-45, 1.17549435e-38, 1e21, 3.4e38} {
		out = append(out, float64(x))
	}
	return out
}

var tmplInts = []int64{0, 1, -1, 7, -7, 255, -255, 999, 1000, -1000, 1234567, -1234567, 86400000, math.MaxInt64, math.MinInt64, math.MinInt64 + 1}

// tmplDurations are the Duration forms of STDLIB.md §9.3: zero, units alone and mixed, negatives, the extremes.
var tmplDurations = []int64{0, 1, -1, 999, 1000, 1001, 60000, 61000, 3600000, 3601001, 86400000, 90061001, -250, -90000, types.DurationLimit, -types.DurationLimit}

func (tmplKind) syntax(f *ir.FormatSpec) syntax.FormatSpec {
	out := syntax.FormatSpec{Decimals: syntax.NoDecimals}
	if f == nil {
		return out
	}
	out.Plus, out.Comma, out.Zero, out.Width, out.Decimals = f.Plus, f.Comma, f.Zero, f.Width, f.Decimals
	switch {
	case f.Hex && f.Upper:
		out.Hex = tmplHexUpper
	case f.Hex:
		out.Hex = tmplHexLower
	}
	return out
}

// tmplKind is a template value's type and how the evaluator holds one.
type tmplKind struct {
	name string
	t    ir.TypeRef
	make func(float64, int64) value.Value
}

var (
	tmplF64 = tmplKind{"f", tFloat, func(x float64, _ int64) value.Value { return &value.Float{V: x, T: types.FloatType} }}
	tmplF32 = tmplKind{"s", tFloat32, func(x float64, _ int64) value.Value { return &value.Float{V: x, T: types.Float32Type} }}
	tmplInt = tmplKind{"i", tInt, func(_ float64, n int64) value.Value { return &value.Int{V: n, T: types.IntType} }}
	tmplDur = tmplKind{"d", tDuration, func(_ float64, n int64) value.Value { return &value.Dur{Ms: n} }}
)

// fn is `"<{x:spec}>"` over the kind's value, its vectors the evaluator's text of each value (STDLIB.md §9.1-§9.3, §9.5).
func (k tmplKind) fn(i int, f *ir.FormatSpec, floats []float64, ints []int64) *ir.ExportFn {
	spec := &fnSpec{
		name: fmt.Sprintf("%s%d", k.name, i), params: params(k.t, "x"), result: tString,
		body: &ir.Template{T: tString, Parts: []ir.TemplatePart{{Text: "<", X: param(0, k.t), Spec: f}, {Text: ">"}}},
	}
	text := func(v value.Value) string {
		if k.t.Kind == types.Duration {
			return v.CanonText()
		}
		return std.Format(v, k.syntax(f))
	}
	if ints == nil {
		for _, x := range floats {
			spec.vectors = append(spec.vectors, vals(k.make(x, 0), str("<"+text(k.make(x, 0))+">")))
		}
	}
	for _, n := range ints {
		spec.vectors = append(spec.vectors, vals(k.make(0, n), str("<"+text(k.make(0, n))+">")))
	}
	return spec.build()
}

func tmplPackage() *ir.Package {
	var fns []*ir.ExportFn
	for i, f := range tmplFloatSpecs {
		fns = append(fns, tmplF64.fn(i, f, tmplDoubles(), nil), tmplF32.fn(i, f, tmplSingles(), nil))
	}
	for i, f := range tmplIntSpecs {
		fns = append(fns, tmplInt.fn(i, f, nil, tmplInts))
	}
	fns = append(fns, tmplDur.fn(0, nil, nil, tmplDurations))
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/tmpl", Mode: ir.ModeData, Namespace: "demo::tmpl"}
	return &ir.Package{Name: "demo.tmpl", Dir: "demo/tmpl", Fns: fns, Emits: []*ir.Emit{emit}}
}

// STDLIB.md §9.1-§9.3, §9.5, CONFORMANCE.md §2.2, §3, §5 (CNF-03), §7.2 (DECISIONS 539 (D-FPTEXT)): a Float, a Float32 by its static type, an integer and a Duration in a translated template, with every spec kind, write the evaluator's bytes on edge values (±0, subnormals, 1e21, ties, MinInt64) under every compiler and run set, warning-free.
func TestTemplateTextEqualsTheEvaluator(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, tmplPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(tmplMain), 0o644); err != nil {
		t.Fatal(err)
	}
	compilers, include := cxx.Toolchain(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, cc := range compilers {
		for i, set := range cxx.RunSets(cc) {
			b := build{cc: cc, include: include, bin: filepath.Join(dir, fmt.Sprintf("%s-%d", filepath.Base(cc), i)), dir: dir, mode: set, sources: []string{"tmpl.gen.cpp", "tmpl_conformance.gen.cpp", "main.cpp"}}
			wg.Go(func() {
				out, err := buildOne(b, nil)
				mu.Lock()
				defer mu.Unlock()
				if err != nil || out != "failures: 0\n" {
					t.Errorf("%s %s: %v\n%s", filepath.Base(cc), strings.Join(set, " "), err, out)
				}
			})
		}
	}
	wg.Wait()
}

// CONFORMANCE.md §2.2, §3 (D-FPTEXT): each template part is written through the runtime's text helper of its type, and `FormatSpec` only for `+`, `,` or a width.
func TestTemplateTextHelpers(t *testing.T) {
	t.Parallel()
	var src string
	for _, f := range generate(t, tmplPackage()) {
		if f.Path == "tmpl.gen.h" {
			src = string(f.Content)
		}
	}
	for _, want := range []string{
		"canon::FloatText(x)", "canon::FloatText(static_cast<float>(x))", "canon::FixedText(x, 2)", "canon::FixedText(static_cast<float>(x), 2)",
		"canon::IntText(x, 2)", "canon::HexText(x, true)", "canon::HexText(x, false)", "canon::DurationText(x)",
		"canon::FormatSpec(canon::FixedText(x, 2), true, true, false, 12)", "canon::FormatSpec(canon::FloatText(x), false, false, true, 12)",
		"canon::FormatSpec(std::to_string(x), false, true, false, 0)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("header lacks %q", want)
		}
	}
	if strings.Contains(src, "canon::FormatSpec(canon::FixedText(x, 2), false, false") {
		t.Error("a bare .N goes through FormatSpec")
	}
}

// CONFORMANCE.md §7.2: every conformance run calls the float-environment canary first, after its handler, and a fault is one failure.
func TestConformanceRunsTheCanaryFirst(t *testing.T) {
	t.Parallel()
	var src string
	for _, f := range generate(t, tmplPackage()) {
		if f.Path == "tmpl_conformance.gen.cpp" {
			src = string(f.Content)
		}
	}
	handler := strings.Index(src, "canon::SetEvalErrorHandler(&Capture)")
	canary := strings.Index(src, "canon::FloatEnvironmentFault()")
	first := strings.Index(src, "g_code != std::string_view(v.code)")
	if handler < 0 || canary < handler || first < canary {
		t.Errorf("handler at %d, canary at %d, first vector at %d", handler, canary, first)
	}
	if !strings.Contains(src, "demo.tmpl: float environment: %s\\n") {
		t.Error("the fault line lacks its package name")
	}
}
