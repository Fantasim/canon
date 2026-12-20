package cppruntime

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The probes of the float-exactness tests, and what the header prints or returns for each fault.
const (
	guardProbe   = "guard_probe.cpp"
	canaryMain   = "canary_main.cpp"
	fmaFloat     = "fma_float.cpp"
	fmaFloat32   = "fma_float32.cpp"
	syntaxOnly   = "-fsyntax-only"
	asmFlag      = "-S"
	asmFile      = "fixture.s"
	ieeeError    = "canon: generated code needs IEEE floating point"
	excessError  = "canon: generated code needs double arithmetic without excess precision"
	noFault      = "none"
	roundFault   = "rounding is not to nearest, ties to even"
	ftzFault     = "subnormal numbers are flushed to zero"
	fusedFault   = "a product is fused into a sum"
	modeFTZ      = "ftz"
	modeUpward   = "upward"
	volatileMul  = "    volatile double product = a * b;\n    return CheckFloat(product);\n"
	plainMul     = "    return CheckFloat(a * b);\n"
	noGCCRow     = "no GCC row: every compiler row is clang"
	contractFast = "-ffp-contract=fast"
	fusedPattern = `vfmadd|vfmsub|vfnmadd|vfnmsub`
)

// fused finds a fused multiply-add instruction in x86 assembly (vfmadd231sd, vfnmsub132ss, ...).
var fused = regexp.MustCompile(fusedPattern)

// guardCase is a flag set and the #error it gives, "" when the header must compile warning-free.
type guardCase struct {
	flags []string
	want  string
}

// macroGuards define each macro the #if tests alone, so every term of it has a case of its own; FLT_EVAL_METHOD is replaced through guard_probe.cpp's PROBE_FLT_EVAL_METHOD, since <cfloat> defines it.
var macroGuards = []guardCase{
	{[]string{"-D__FAST_MATH__"}, ieeeError}, {[]string{"-D__FINITE_MATH_ONLY__=1"}, ieeeError},
	{[]string{"-D__ASSOCIATIVE_MATH__"}, ieeeError}, {[]string{"-D__RECIPROCAL_MATH__"}, ieeeError},
	{[]string{"-D__NO_SIGNED_ZEROS__"}, ieeeError}, {[]string{"-D_M_FP_FAST"}, ieeeError},
	{[]string{"-D_M_IX86_FP=1"}, excessError}, {[]string{"-D_M_IX86_FP=2"}, ""},
	{[]string{"-DPROBE_FLT_EVAL_METHOD=-1"}, excessError}, {[]string{"-DPROBE_FLT_EVAL_METHOD=2"}, excessError},
	{[]string{"-DPROBE_FLT_EVAL_METHOD=0"}, ""}, {[]string{"-DPROBE_FLT_EVAL_METHOD=1"}, ""},
}

// guardCases are the flag sets the header refuses or keeps for one compiler: the macro cases, then the compiler's own flags (GCC announces each relaxation by a macro, Clang only -ffast-math's and -ffinite-math-only's); the -march and -mfpmath ones only on x86.
func guardCases(clang, x86 bool) []guardCase {
	cases := append(slices.Clone(macroGuards),
		guardCase{[]string{"-ffast-math"}, ieeeError}, guardCase{[]string{"-Ofast"}, ieeeError},
		guardCase{[]string{"-ffinite-math-only"}, ieeeError},
		guardCase{nil, ""}, guardCase{[]string{"-O2"}, ""}, guardCase{[]string{"-O2", contractFast}, ""},
		guardCase{[]string{"-O2", "-fno-math-errno"}, ""}, guardCase{[]string{"-O2", "-frounding-math"}, ""})
	if x86 {
		cases = append(cases, guardCase{[]string{"-O2", "-march=x86-64-v3"}, ""},
			guardCase{[]string{std20, "-O3", "-march=x86-64-v3"}, ""})
	}
	if clang {
		return cases
	}
	cases = append(cases,
		guardCase{[]string{"-funsafe-math-optimizations"}, ieeeError},
		guardCase{[]string{"-fassociative-math", "-fno-signed-zeros", "-fno-trapping-math"}, ieeeError},
		guardCase{[]string{"-freciprocal-math"}, ieeeError}, guardCase{[]string{"-fno-signed-zeros"}, ieeeError})
	if x86 {
		cases = append(cases, guardCase{[]string{"-mfpmath=387"}, excessError})
	}
	return cases
}

// checkGuard compiles the probe -fsyntax-only at g's flags: it must stop at g.want's #error, or compile warning-free when g.want is "".
func checkGuard(t *testing.T, dir, compiler string, g guardCase) {
	args := append([]string{std17, syntaxOnly}, g.flags...)
	if g.want == "" {
		args = append(args, strict...)
	}
	out, err := compile(dir, compiler, append(args, guardProbe)...)
	switch {
	case g.want == "" && err != nil:
		t.Errorf("%v does not compile: %v\n%s", g.flags, err, out)
	case g.want != "" && (err == nil || !strings.Contains(out, g.want)):
		t.Errorf("%v: want the #error %q, got %v\n%s", g.flags, g.want, err, out)
	}
}

// CONFORMANCE.md §5 (DECISIONS 517 (D-FPCONTRACT)): canon_runtime.h stops the compile with its #error on each macro its guards name, alone, and under every relaxation a compiler announces, excess precision included, and compiles warning-free otherwise (FLT_EVAL_METHOD 0 or 1, _M_IX86_FP 2, contraction forced on, -march=x86-64-v3).
func TestFloatGuards(t *testing.T) {
	t.Parallel()
	dir := scratch(t, Header, guardProbe)
	for _, c := range compilers(t) {
		for _, g := range guardCases(cxx.IsClang(c), onAMD64()) {
			t.Run(name(c)+strings.Join(g.flags, ""), func(t *testing.T) {
				t.Parallel()
				checkGuard(t, dir, c, g)
			})
		}
	}
}

// canaryModes are canary_main.cpp's ways to break the environment, and the fault the canary must name for each.
var canaryModes = []struct{ mode, want string }{{"", noFault}, {modeFTZ, ftzFault}, {modeUpward, roundFault}}

// checkCanary builds canary_main.cpp at flags and runs it in every mode of canaryModes.
func checkCanary(t *testing.T, dir, compiler string, flags []string) {
	exe := build(t, dir, compiler, canaryMain, append(append([]string{std17}, flags...), strict...)...)
	for _, m := range canaryModes {
		if got := strings.TrimSpace(execute(t, exe, "", m.mode)); got != m.want {
			t.Errorf("%s %v, mode %q: canary says %q, want %q", name(compiler), flags, m.mode, got, m.want)
		}
	}
}

// CONFORMANCE.md §5, §7.2 (DECISIONS 517 (D-FPCONTRACT)): canon::FloatEnvironmentFault() reports rounding other than to nearest, then flushed subnormals (MXCSR |= 0x8040), and nothing in a sound environment, at -O2 and, on a CPU with FMA, at the flags that fuse most readily.
func TestFloatEnvironmentFault(t *testing.T) {
	t.Parallel()
	onX86(t)
	dir := scratch(t, Header, canaryMain)
	for _, c := range compilers(t) {
		checkCanary(t, dir, c, []string{optFlag})
		if cxx.V3Host() {
			checkCanary(t, dir, c, exactness())
		}
	}
}

// CONFORMANCE.md §5 (DECISIONS 517 (D-FPCONTRACT)): with MulFloat's product not stored in its volatile local (a scratch copy of the header), GCC (the first row cxx.IsClang denies) at -O2 -march=x86-64-v3 -ffp-contract=fast fuses it and the canary reports "a product is fused into a sum".
func TestFloatEnvironmentFaultSeesAFusedProduct(t *testing.T) {
	t.Parallel()
	onX86(t)
	if !cxx.V3Host() {
		t.Skip("the CPU lacks the x86-64-v3 flags (avx, avx2, bmi1, bmi2, f16c, fma, abm, movbe)")
	}
	gcc := gccRow(t)
	if strings.Count(Header, volatileMul) != 1 {
		t.Fatalf("canon_runtime.h does not hold MulFloat's volatile body %q once", volatileMul)
	}
	dir := scratch(t, strings.Replace(Header, volatileMul, plainMul, 1), canaryMain)
	flags := append([]string{std17}, exactness()...)
	if got := strings.TrimSpace(execute(t, build(t, dir, gcc, canaryMain, flags...), "")); got != fusedFault {
		t.Errorf("a plain product under %v: canary says %q, want %q", flags, got, fusedFault)
	}
}

// gccRow is the first compiler row that is not clang, whatever its file name (Apple's g++ is clang, MinGW's is g++.exe); none ends t as gateRow does.
func gccRow(t *testing.T) string {
	t.Helper()
	for _, c := range compilers(t) {
		if !cxx.IsClang(c) {
			return c
		}
	}
	gateRow(t, noGCCRow)
	return ""
}

// fusedIn compiles src to assembly with args and returns the fused multiply-adds it holds.
func fusedIn(t *testing.T, dir, compiler, src string, args []string) []string {
	asm := filepath.Join(t.TempDir(), asmFile)
	if out, err := compile(dir, compiler, append(append(slices.Clone(args), strict...), outFlag, asm, src)...); err != nil {
		t.Fatalf("%s %v %s: %v\n%s", name(compiler), args, src, err, out)
	}
	text, err := os.ReadFile(asm)
	if err != nil {
		t.Fatal(err)
	}
	return fused.FindAllString(string(text), -1)
}

// CONFORMANCE.md §5 (CNF-03, DECISIONS 517 (D-FPCONTRACT)): the Float, Float32 and pow formulas of the fixtures, compiled to assembly by GCC and Clang at -march=x86-64-v3 -ffp-contract=fast, at -O2 and -O3, hold no fused multiply-add; nothing runs, so no FMA CPU is needed.
func TestFloatHelpersNeverFuse(t *testing.T) {
	t.Parallel()
	onX86(t)
	dir := scratch(t, Header, fmaFloat, fmaFloat32)
	for _, c := range compilers(t) {
		for _, opt := range []string{"-O2", "-O3"} {
			for _, src := range []string{fmaFloat, fmaFloat32} {
				checkUnfused(t, dir, c, src, append(append([]string{std17, asmFlag}, exactness()...), opt))
			}
		}
	}
}

// checkUnfused fails t when src, compiled to assembly with args, holds a fused multiply-add.
func checkUnfused(t *testing.T, dir, compiler, src string, args []string) {
	if found := fusedIn(t, dir, compiler, src, args); len(found) > 0 {
		t.Errorf("%s %v %s: %d fused instructions, %v", name(compiler), args, src, len(found), found)
	}
}
