package cppgen_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/value"
)

var (
	codeShift = diag.E4109.Def().Code
)

func callOf(t ir.TypeRef, fn ir.Builtin, args ...ir.PExpr) *ir.Call {
	return &ir.Call{T: t, Fn: fn, Args: args}
}

// mathFns are IR-MATH's built-ins, with the edge values of STDLIB.md §2.2 and §2.5 (ADR-0027 §7, §9).
func mathFns() []*ir.ExportFn {
	a, b, c := param(0, tInt), param(1, tInt), param(2, tInt)
	x, y := param(0, tFloat), param(0, tFloat32)
	negZero, minInt := math.Copysign(0, -1), int64(math.MinInt64)
	specs := []fnSpec{
		{
			name: "root", params: params(tFloat, "x"), result: tFloat, body: callOf(tFloat, ir.BuiltinSqrt, x),
			vectors: [][]value.Value{vals(flt(4), flt(2)), vals(flt(negZero), flt(negZero)), vals(flt(-1), nil), vals(flt(2), flt(math.Sqrt2))},
			codes:   []diag.Code{"", "", codeNotFinite},
		},
		{
			name: "root32", params: params(tFloat32, "x"), result: tFloat32, body: callOf(tFloat32, ir.BuiltinSqrt, y),
			vectors: [][]value.Value{vals(flt(2), flt(float64(float32(math.Sqrt2)))), vals(flt(-4), nil)},
			codes:   []diag.Code{"", codeNotFinite},
		},
		{
			name: "power", params: []*ir.Param{{Name: "x", Type: tFloat}, {Name: "n", Type: tInt}}, result: tFloat,
			body: callOf(tFloat, ir.BuiltinPow, x, param(1, tInt)),
			vectors: [][]value.Value{
				vals(flt(2), num(10), flt(1024)), vals(flt(2), num(0), flt(1)), vals(flt(2), num(-2), flt(0.25)),
				vals(flt(0.5), num(1074), flt(math.SmallestNonzeroFloat64)), vals(flt(1), num(minInt), flt(1)),
				vals(flt(10), num(400), nil), vals(flt(0), num(-1), nil),
			},
			codes: []diag.Code{"", "", "", "", "", codeNotFinite, codeNotFinite},
		},
		{
			name: "mask", params: params(tInt, "a", "b", "c"), result: tInt, body: callOf(tInt, ir.BuiltinBitAnd, a, b, c),
			vectors: [][]value.Value{vals(num(15), num(12), num(6), num(4)), vals(num(-1), num(minInt), num(minInt), num(minInt))},
		},
		{
			name: "union", params: params(tInt, "a", "b", "c"), result: tInt, body: callOf(tInt, ir.BuiltinBitOr, a, b, c),
			vectors: [][]value.Value{vals(num(1), num(2), num(4), num(7)), vals(num(minInt), num(1), num(0), num(minInt+1))},
		},
		{
			name: "flip", params: params(tInt, "a", "b", "c"), result: tInt, body: callOf(tInt, ir.BuiltinBitXor, a, b, c),
			vectors: [][]value.Value{vals(num(5), num(3), num(1), num(7)), vals(num(-1), num(-1), num(-1), num(-1))},
		},
		{
			name: "invert", params: params(tInt, "a"), result: tInt, body: callOf(tInt, ir.BuiltinBitNot, a),
			vectors: [][]value.Value{vals(num(0), num(-1)), vals(num(-1), num(0)), vals(num(minInt), num(math.MaxInt64))},
		},
		{
			name: "shl", params: params(tInt, "a", "n"), result: tInt, body: callOf(tInt, ir.BuiltinShiftLeft, a, b),
			vectors: [][]value.Value{
				vals(num(1), num(0), num(1)), vals(num(1), num(31), num(1<<31)), vals(num(1), num(32), num(1<<32)),
				vals(num(1), num(63), num(minInt)), vals(num(3), num(63), num(minInt)), vals(num(1), num(64), nil), vals(num(1), num(-1), nil),
			},
			codes: []diag.Code{"", "", "", "", "", codeShift, codeShift},
		},
		{
			name: "shr", params: params(tInt, "a", "n"), result: tInt, body: callOf(tInt, ir.BuiltinShiftRight, a, b),
			vectors: [][]value.Value{
				vals(num(-8), num(1), num(-4)), vals(num(minInt), num(63), num(-1)), vals(num(math.MaxInt64), num(63), num(0)),
				vals(num(-1), num(0), num(-1)), vals(num(5), num(64), nil), vals(num(5), num(-1), nil),
			},
			codes: []diag.Code{"", "", "", "", codeShift, codeShift},
		},
		{
			name: "both", params: params(tInt, "a", "n"), result: tInt,
			body:    bin(ir.OpAdd, tInt, callOf(tInt, ir.BuiltinShiftLeft, a, b), callOf(tInt, ir.BuiltinShiftRight, a, b)),
			vectors: [][]value.Value{vals(num(3), num(1), num(7)), vals(num(3), num(64), nil)},
			codes:   []diag.Code{"", codeShift},
		},
		{
			name: "rootPlus", params: []*ir.Param{{Name: "x", Type: tFloat}, {Name: "n", Type: tInt}}, result: tFloat,
			body:    bin(ir.OpAdd, tFloat, callOf(tFloat, ir.BuiltinSqrt, x), callOf(tFloat, ir.BuiltinPow, x, param(1, tInt))),
			vectors: [][]value.Value{vals(flt(4), num(2), flt(18)), vals(flt(-10), num(400), nil)},
			codes:   []diag.Code{"", codeNotFinite},
		},
	}
	out := make([]*ir.ExportFn, len(specs))
	for i, s := range specs {
		out[i] = s.build()
	}
	return out
}

func mathPackage() *ir.Package {
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/math", Mode: ir.ModeData, Namespace: "demo::math"}
	return &ir.Package{Name: "demo.math", Dir: "demo/math", Fns: mathFns(), Emits: []*ir.Emit{emit}}
}

// mathMain runs the conformance vectors, then calls the helpers under a handler that records and returns (CONFORMANCE.md §2.4).
const mathMain = `#include "math.gen.h"
#include <cstdio>
#include <string>
namespace {
std::string g_codes;
void Record(std::string_view code, std::string_view) { g_codes += std::string(code) + " "; }
}  // namespace
int main() {
    std::printf("failures: %d\n", demo::math::conformance::RunMathConformance());
    canon::SetEvalErrorHandler(&Record);
    long long shifted = demo::math::Shl(5, 64);
    long long shifted2 = demo::math::Shr(-5, -1);
    double root = demo::math::Root(-1.0);
    double power = demo::math::Power(10.0, 400);
    std::printf("shl=%lld shr=%lld root=%g power=%g codes=%s\n", shifted, shifted2, root, power, g_codes.c_str());
    return 0;
}
`

// STDLIB.md §2.2 (sqrt, pow), §2.5 (bit operations), CONFORMANCE.md §2.4 (ADR-0027 §7, §9): the built-ins call the runtime helpers, compile warning-free and pass their vectors, with every compiler and run set; a returning handler leaves 0 (E4104, E4109).
func TestMathBuiltinsCompileAndRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, mathPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(mathMain), 0o644); err != nil {
		t.Fatal(err)
	}
	compilers, include := cxx.Toolchain(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	signalled := fmt.Sprintf("shl=0 shr=0 root=0 power=0 codes=%[1]s %[1]s %[2]s %[2]s \n", codeShift, codeNotFinite)
	for _, cc := range compilers {
		for i, set := range cxx.RunSets(cc) {
			b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(fmt.Sprintf("%s-%d", filepath.Base(cc), i))), dir: dir, mode: set, sources: []string{"math.gen.cpp", "math_conformance.gen.cpp", "main.cpp"}}
			wg.Go(func() {
				out, err := buildOne(b, nil)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Error(err)
					return
				}
				for _, want := range []string{"failures: 0\n", signalled} {
					if !strings.Contains(out, want) {
						t.Errorf("%s %s: driver output lacks %q:\n%s", filepath.Base(cc), strings.Join(set, " "), want, out)
					}
				}
			})
		}
	}
	wg.Wait()
}

// IMPLEMENTATION-PLAN.md §4.5, CONFORMANCE.md §2.3, STDLIB.md §2.2 (ADR-0027 §9): the bit built-ins nest left to right with no operand-kind suffix; sqrt and pow are the runtime helpers, and two operands that signal are bound to temporaries.
func TestMathBuiltinsText(t *testing.T) {
	t.Parallel()
	var src string
	for _, f := range generate(t, mathPackage()) {
		if f.Path == "math.gen.h" {
			src = string(f.Content)
		}
	}
	for _, want := range []string{
		"canon::BitAnd(canon::BitAnd(a, b), c)", "canon::BitOr(canon::BitOr(a, b), c)", "canon::BitXor(canon::BitXor(a, b), c)",
		"canon::SqrtFloat(x)", "const double t1 = canon::SqrtFloat(x);", "const double t2 = canon::PowFloat(x, n);", "canon::AddInt(", "= canon::ShiftLeft(a, n);", "canon::PowFloat(x, n)", "canon::BitNot(a)", "canon::ShiftLeft(a, n)", "canon::ShiftRight(a, n)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("header lacks %q", want)
		}
	}
}
