package cppgen_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// f32Volatile is MulFloat's body in canon_runtime.h, the product stored before any use (ADR-0027 §3.2).
	f32Volatile = "    volatile double product = a * b;\n    return CheckFloat(product);\n"
	// f32Plain is MulFloat without the store, the shape GCC fuses (the scan's pin).
	f32Plain = "    return CheckFloat(a * b);\n"
	// f32RarityMain compares L-0148's rarity, translated, with the legacy C++ expression for n ≤ 100,000 over 11 rates.
	f32RarityMain = `#include "l.gen.h"
#include <cstdio>
// The legacy formula (Source/Client/UI/Core/Base/WndManager.cpp:4733): an int times a float, truncated.
static int Legacy(int n, float rate) { return static_cast<int>(static_cast<float>(n) * rate); }
int main() {
    const float rates[] = {0.8f, 0.85f, 0.9f, 0.95f, 1.05f, 1.1f, 1.15f, 1.2f, 1.25f, 1.3f, 1.5f};
    long differences = 0;
    for (const float rate : rates) {
        for (int n = 0; n <= 100000; ++n) {
            if (f32::l::Rarity(n, rate) != Legacy(n, rate)) ++differences;
        }
    }
    std::printf("differences: %ld\n", differences);
    return 0;
}
`
	f32NoDifference = "differences: 0\n"
)

// f32Fused finds a fused multiply-add instruction in x86 assembly (vfmadd231sd, vfnmsub132ss, ...).
var f32Fused = regexp.MustCompile(`vfmadd|vfmsub|vfnmadd|vfnmsub`)

// DECISIONS 534 (D-F32ARITH), CONFORMANCE.md §2.3, §3: every operation of the Float32 fns is a binary32 helper, a Float32 is a float in every signature and vector, a width changes only where the IR converts it, and no Float32 exit rounds again.
func TestFloat32Shapes(t *testing.T) {
	files := f32Files(t, f32Shared)
	src := string(files["a/a.gen.h"])
	for _, want := range []string{
		"inline float Add(float x, float y) {", "canon::AddF32(x, y)", "canon::SubF32(x, y)", "canon::MulF32(x, y)", "canon::DivF32(x, y)",
		"x = canon::CheckF32Arg(x);", "return static_cast<float>(canon::NegFloat(x));", "return canon::Float32Of(f);", "return static_cast<float>(n);",
		"return static_cast<double>(x);", "return canon::ToFloat32(f);", "static_cast<float>(canon::MinFloat(x, y))",
		"static_cast<float>(canon::MaxFloat(canon::MaxFloat(x, 0.5f), y))", "static_cast<float>(canon::AbsFloat(", "static_cast<float>(canon::ClampFloat(",
		"x = static_cast<float>(canon::CheckFloatRange(x, 0.0, 0.05000000074505806));", "x = static_cast<float>(canon::CheckFloatRange(x, 0.0, 0.6999999284744263));",
		"wide ? canon::ToFloat32(*wide) : 0.25f", "((x == 0.1f) && (x <= 0.2f)) && (0.3f >= x)", "Half(canon::ToFloat32(canon::DivFloat(y, 3.0)))",
		"return x < y;", "return x <= y;", "return x > y;", "return x >= y;", "return x == y;", "return x != y;",
		"float Scaled(float k) const { return detail::Gauge_scaled(level_, scale_, k); }",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("a.gen.h lacks %q", want)
		}
	}
	for _, bad := range []string{"canon::AddFloat(x, y)", "canon::MulFloat(x, y)", "ToFloat32(canon::AddF32", "ToFloat32(canon::MulF32", "static_cast<float>(detail::"} {
		if strings.Contains(src, bad) {
			t.Errorf("a.gen.h has %q", bad)
		}
	}
	if b := string(files["b/b.gen.h"]); !strings.Contains(b, "inline float Level_pick(float level, int64_t n) {") || !strings.Contains(b, "return 0.5f;") || strings.Contains(b, "ToFloat32") {
		t.Errorf("b.gen.h rounds a Float32 exit or reads no float:\n%s", b)
	}
	conf := string(files["a/a_conformance.gen.cpp"])
	for _, want := range []string{"const float got = ::f32::a::Add(v.x, v.y);", "std::memcmp(&got, &v.want, sizeof got)", "{-3.4028235e+38f, -3.4028234663852886e+38, \"\"},"} {
		if !strings.Contains(conf, want) {
			t.Errorf("a_conformance.gen.cpp lacks %q", want)
		}
	}
}

// f32Units are the conformance translation units the fusion scan compiles: every pure function is inline in its header and called there.
var f32Units = map[string][]string{f32Shared: {"a_conformance.gen.cpp", "l_conformance.gen.cpp"}, f32TS: {"a_conformance.gen.cpp"}}

// fusedIn compiles unit of dir to assembly with cc at set and returns its fused multiply-adds.
func fusedIn(t *testing.T, cc, dir, unit string, set []string) []string {
	t.Helper()
	asm := filepath.Join(t.TempDir(), "unit.s")
	args := append(append(slices.Clone(cxx.Flags), set...), "-S", "-o", asm, unit)
	if out, err := compile(cc, args, dir); err != nil {
		t.Fatalf("%s %v %s: %v\n%s", filepath.Base(cc), set, unit, err, out)
	}
	text, err := os.ReadFile(asm)
	if err != nil {
		t.Fatal(err)
	}
	return f32Fused.FindAllString(string(text), -1)
}

// f32ScanSets are the sets that fuse most readily (ADR-0027 §3.2): -O2 and -O3 at -march=x86-64-v3, with each compiler's default contraction and at -ffp-contract=fast. Assembly runs nothing, so no FMA CPU is needed.
var f32ScanSets = [][]string{
	{"-O2", "-march=x86-64-v3"}, {"-O3", "-march=x86-64-v3"},
	{"-O2", "-march=x86-64-v3", "-ffp-contract=fast"}, {"-O3", "-march=x86-64-v3", "-ffp-contract=fast"},
}

// CONFORMANCE.md §5 (DECISIONS 517 (D-FPCONTRACT), 534), ADR-0027 §3.2, §8.4: the Float32 and Float formulas of both fixtures, compiled to assembly by g++ and clang++ at the fusing sets, hold no fused multiply-add. At these compiler versions it is MulFloat's stored product that matters (GCC fuses l.fused64 without it, TestFloat32NeverFusesCanFail); no fusion of l.fused32 was seen even with MulF32's store removed, which stays as a defence against a compiler that narrows the double product to a float one and fuses it (ADR-0027 §8.4).
func TestFloat32NeverFuses(t *testing.T) {
	t.Parallel()
	if runtime.GOARCH != "amd64" {
		t.Skip("the scan reads x86-64 assembly")
	}
	compilers, _ := cxx.Toolchain(t)
	for _, name := range []string{f32Shared, f32TS} {
		dir, _ := f32Flat(t, f32Files(t, name), f32Main[name])
		for _, cc := range compilers {
			for _, set := range f32ScanSets {
				t.Run(name+" "+filepath.Base(cc)+" "+strings.Join(set, " "), func(t *testing.T) {
					t.Parallel()
					checkUnfused(t, cc, dir, name, set)
				})
			}
		}
	}
}

// checkUnfused fails t when a conformance unit of the fixture name, compiled by cc at set, holds a fused multiply-add.
func checkUnfused(t *testing.T, cc, dir, name string, set []string) {
	t.Helper()
	for _, unit := range f32Units[name] {
		if found := fusedIn(t, cc, dir, unit, set); len(found) > 0 {
			t.Errorf("%s %s %v %s: %d fused instructions %v", name, filepath.Base(cc), set, unit, len(found), found)
		}
	}
}

// ADR-0027 §3.2: the scan above can fail. With MulFloat's product not stored (a scratch copy of the header), g++ -O2 -march=x86-64-v3 fuses l.fused64's product into its sum in the generated code.
func TestFloat32NeverFusesCanFail(t *testing.T) {
	t.Parallel()
	if runtime.GOARCH != "amd64" {
		t.Skip("the scan reads x86-64 assembly")
	}
	gcc := ""
	compilers, _ := cxx.Toolchain(t)
	if i := slices.IndexFunc(compilers, func(cc string) bool { return !cxx.IsClang(cc) }); i >= 0 {
		gcc = compilers[i]
	}
	if gcc == "" {
		t.Skip("no GCC row")
	}
	dir, _ := f32Flat(t, f32Files(t, f32Shared), f32Main[f32Shared])
	header := filepath.Join(dir, "canon_runtime.h")
	text, err := os.ReadFile(header)
	if err != nil || strings.Count(string(text), f32Volatile) != 1 {
		t.Fatalf("canon_runtime.h does not hold MulFloat's volatile body once (%v)", err)
	}
	if err := os.WriteFile(header, []byte(strings.Replace(string(text), f32Volatile, f32Plain, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if found := fusedIn(t, gcc, dir, "l_conformance.gen.cpp", f32ScanSets[0]); len(found) == 0 {
		t.Error("a plain product: no fused instruction found, so the scan proves nothing")
	}
}

// ADR-0027 §8 (gen/cpp tests), DECISIONS 534: L-0148's rarity Int(Float32(n) * rate), translated, equals the legacy C++ (int)(n * rate) for every n ≤ 100,000 over 11 rates, at every set the fixtures run at (binary64 differs on 13,263 of them, n = 20 at 1.05 first).
func TestFloat32LegacyRarity(t *testing.T) {
	t.Parallel()
	files := f32Files(t, f32Shared)
	only := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if strings.HasPrefix(p, "l/") {
			only[p] = files[p]
		}
	}
	dir, sources := f32Flat(t, only, f32RarityMain)
	sources = slices.DeleteFunc(sources, func(s string) bool { return s != "main.cpp" })
	outs := f32Run(t, dir, sources)
	for _, label := range slices.Sorted(maps.Keys(outs)) {
		if outs[label] != f32NoDifference {
			t.Errorf("%s: %s", label, outs[label])
		}
	}
}
