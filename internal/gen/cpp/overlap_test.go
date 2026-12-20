package cppgen_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/value"
)

// cmpOf is the comparison x op y, a Bool.
func cmpOf(op ir.Op, x, y ir.PExpr) *ir.Binary { return bin(op, tBool, x, y) }

// pairSpec is a Bool fn of x (and y, a Bool, when two) whose body is cond.
func pairSpec(name string, t ir.TypeRef, cond ir.PExpr, vectors ...[]value.Value) fnSpec {
	ps := params(t, "x")
	if len(vectors) > 0 && len(vectors[0]) == 3 {
		ps = append(ps, &ir.Param{Name: "y", Type: tBool})
	}
	return fnSpec{name: name, params: ps, result: tBool, body: cond, vectors: vectors}
}

// overlapFns hold pairs of comparisons Clang misjudges (in a return, a ternary and an if) and neighbours it judges right.
func overlapFns() []*ir.ExportFn {
	x32, x64, y := param(0, tFloat32), param(0, tFloat), param(1, tBool)
	f32 := func(v float64) *ir.Lit { return lit(tFloat32, flt(v)) }
	f64 := func(v float64) *ir.Lit { return lit(tFloat, flt(v)) }
	below32 := float64(math.Nextafter32(-1, 0))
	and, or := ir.OpAnd, ir.OpOr
	specs := []fnSpec{
		pairSpec("andPair32", tFloat32, bin(and, tBool, cmpOf(ir.OpNe, f32(-1), x32), cmpOf(ir.OpLe, x32, f32(-1))),
			vals(flt(-2), boolean(true)), vals(flt(-1), boolean(false)), vals(flt(0), boolean(false))),
		pairSpec("orPair32", tFloat32, bin(or, tBool, cmpOf(ir.OpEq, x32, f32(-1)), cmpOf(ir.OpGt, x32, f32(-1))),
			vals(flt(-2), boolean(false)), vals(flt(-1), boolean(true)), vals(flt(5), boolean(true))),
		pairSpec("nextPair32", tFloat32, bin(and, tBool, cmpOf(ir.OpNe, x32, f32(-1)), cmpOf(ir.OpLt, x32, f32(below32))),
			vals(flt(-2), boolean(true)), vals(flt(-1), boolean(false)), vals(flt(below32), boolean(false))),
		pairSpec("orNext32", tFloat32, bin(or, tBool, cmpOf(ir.OpEq, x32, f32(-1)), cmpOf(ir.OpGe, x32, f32(below32))),
			vals(flt(-2), boolean(false)), vals(flt(-1), boolean(true)), vals(flt(below32), boolean(true))),
		pairSpec("andPair64", tFloat, bin(and, tBool, cmpOf(ir.OpNe, x64, f64(-1)), cmpOf(ir.OpGe, f64(-1), x64)),
			vals(flt(-2), boolean(true)), vals(flt(-1), boolean(false)), vals(flt(0), boolean(false))),
		pairSpec("orPair64", tFloat, bin(or, tBool, cmpOf(ir.OpLt, f64(-1), x64), cmpOf(ir.OpEq, f64(-1), x64)),
			vals(flt(-2), boolean(false)), vals(flt(-1), boolean(true)), vals(flt(5), boolean(true))),
		pairSpec("laterPair32", tFloat32, bin(and, tBool, bin(and, tBool, y, cmpOf(ir.OpNe, x32, f32(-1))), cmpOf(ir.OpLe, x32, f32(-1))),
			vals(flt(-2), boolean(true), boolean(true)), vals(flt(-1), boolean(true), boolean(false))),
		pairSpec("positive32", tFloat32, bin(and, tBool, cmpOf(ir.OpNe, x32, f32(1)), cmpOf(ir.OpLe, x32, f32(1))),
			vals(flt(0), boolean(true)), vals(flt(1), boolean(false))),
		pairSpec("strict64", tFloat, bin(and, tBool, cmpOf(ir.OpNe, x64, f64(-1)), cmpOf(ir.OpLt, x64, f64(-1))),
			vals(flt(-2), boolean(true)), vals(flt(-1), boolean(false))),
		pairSpec("negZero64", tFloat, bin(and, tBool, cmpOf(ir.OpNe, x64, f64(math.Copysign(0, -1))), cmpOf(ir.OpLe, x64, f64(math.Copysign(0, -1)))),
			vals(flt(-2), boolean(true)), vals(flt(0), boolean(false))),
		pairSpec("lowest32", tFloat32, bin(and, tBool, cmpOf(ir.OpNe, x32, f32(-math.MaxFloat32)), cmpOf(ir.OpLe, x32, f32(-math.MaxFloat32))),
			vals(flt(-math.MaxFloat32), boolean(false)), vals(flt(0), boolean(false))),
		{name: "ternary32", params: params(tFloat32, "x"), result: tInt,
			body: bin(ir.OpAdd, tInt, &ir.If{T: tInt, Cond: bin(and, tBool, cmpOf(ir.OpLe, x32, f32(-2.5)), cmpOf(ir.OpNe, x32, f32(-2.5))),
				Then: lit(tInt, num(1)), Else: lit(tInt, num(0))}, lit(tInt, num(10))),
			vectors: [][]value.Value{vals(flt(-3), num(11)), vals(flt(-2.5), num(10))}},
		{name: "branch64", params: params(tFloat, "x"), result: tInt,
			body: block(&ir.IfStmt{Cond: bin(or, tBool, cmpOf(ir.OpEq, x64, f64(-100.25)), cmpOf(ir.OpGt, x64, f64(-100.25))), Then: block(ret(lit(tInt, num(1))))},
				ret(lit(tInt, num(0)))),
			vectors: [][]value.Value{vals(flt(-101), num(0)), vals(flt(-100.25), num(1)), vals(flt(7), num(1))}},
	}
	out := make([]*ir.ExportFn, len(specs))
	for i, s := range specs {
		out[i] = s.build()
	}
	return out
}

func overlapPackage() *ir.Package {
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/overlap", Mode: ir.ModeData, Namespace: "demo::overlap"}
	return &ir.Package{Name: "demo.overlap", Dir: "demo/overlap", Fns: overlapFns(), Emits: []*ir.Emit{emit}}
}

// CODEGEN.md §5.10, §9 (DECISIONS 602, 701): a misjudged pair braces its second literal; every other pair keeps its text.
func TestMisjudgedPairText(t *testing.T) {
	t.Parallel()
	header := fileOf(t, generate(t, overlapPackage()), "overlap.gen.h")
	for _, want := range []string{
		"return (-1.0f != x) && (x <= float{-1.0f});", "return (x == -1.0f) || (x > float{-1.0f});",
		"return (x != -1.0f) && (x < float{-0.99999994f});", "return (x == -1.0f) || (x >= float{-0.99999994f});", "return (x != -1.0) && (double{-1.0} >= x);",
		"return (-1.0 < x) || (double{-1.0} == x);", "canon::AddInt(((x <= -2.5f) && (x != float{-2.5f})) ? 1 : 0, 10)",
		"if ((x == -100.25) || (x > double{-100.25})) {",
		"return (y && (x != -1.0f)) && (x <= -1.0f);", "return (x != 1.0f) && (x <= 1.0f);", "return (x != -1.0) && (x < -1.0);",
		"return (x != -0.0) && (x <= -0.0);", "return (x != -3.4028235e+38f) && (x <= -3.4028235e+38f);",
	} {
		if !strings.Contains(header, want) {
			t.Errorf("header lacks %q", want)
		}
	}
	if n := strings.Count(header, "{-"); n != 8 {
		t.Errorf("%d braced literals, want the 8 of the misjudged pairs", n)
	}
}

// overlapMain runs demo.overlap's conformance vectors.
const overlapMain = `#include "overlap.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::overlap::conformance::RunOverlapConformance());
    return 0;
}
`

// CODEGEN.md §9 (DECISIONS 701): the pairs compile with -Werror at cxx.Flags and cxx.RunSets with every compiler and pass.
func TestMisjudgedPairCompiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, overlapPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(overlapMain), 0o644); err != nil {
		t.Fatal(err)
	}
	compilers, include := cxx.Toolchain(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, cc := range compilers {
		for i, set := range append([][]string{nil}, cxx.RunSets(cc)...) {
			b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(fmt.Sprintf("%s-%d", filepath.Base(cc), i))), dir: dir, mode: set, sources: []string{"overlap.gen.cpp", "overlap_conformance.gen.cpp", "main.cpp"}}
			wg.Go(func() {
				out, err := buildOne(b, nil)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Error(err)
					return
				}
				if !strings.Contains(out, "failures: 0\n") {
					t.Errorf("%s %s: driver output:\n%s", filepath.Base(cc), strings.Join(set, " "), out)
				}
			})
		}
	}
	wg.Wait()
}
