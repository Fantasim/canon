package gogen_test

import (
	"context"
	"strings"
	"testing"
)

const (
	mathSrc    = "testdata/math/src"
	mathGolden = "testdata/math/golden"
	mathMod    = "example.com/math"
)

// DECISIONS 532, 537: every test block of the fixture passes under the evaluator, so the vectors come from calls that hold.
func TestMathFixtureTestsPass(t *testing.T) {
	res, err := openProject(t, mathSrc).Test(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tests) == 0 {
		t.Fatal("the fixture has no test block")
	}
	for _, c := range res.Tests {
		if !c.Passed {
			t.Errorf("test %q of %s fails: %+v", c.Name, c.Package, c.Failures)
		}
	}
}

// CONFORMANCE.md §3, STDLIB.md §2.2, §2.5: the translated math fns equal their goldens.
func TestMathGolden(t *testing.T) {
	files := projectFiles(t, mathSrc)
	checkGoldens(t, files, sortedPaths(files), mathGolden)
}

// STDLIB.md §2.2 (pow's steps, sqrt), §2.5 (bit functions, E4109), DECISIONS 532, 537, CONFORMANCE.md §3: sqrt, pow and the bit fns reach their rt helpers, three-argument bit fns nest left to right, a Float32 sqrt rounds the binary64 root once.
func TestMathShapes(t *testing.T) {
	src := string(projectFiles(t, mathSrc)["go/m/m.gen.go"])
	for _, want := range []string{
		"rt.SqrtFloat(x)", "float32(rt.SqrtFloat(float64(x)))", "rt.PowFloat(x, n)", "rt.PowFloat(x, 2)",
		"rt.BitAnd(rt.BitAnd(a, b), c)", "rt.BitOr(rt.BitOr(a, b), c)", "rt.BitXor(rt.BitXor(a, b), c)", "rt.BitNot(a)",
		"rt.ShiftLeft(a, n)", "rt.ShiftRight(a, n)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("m.gen.go lacks %q:\n%s", want, src)
		}
	}
}

// STDLIB.md §2.2, §2.5, CONFORMANCE.md §1, §3, §5: the generated module is gofmt- and vet-clean and `go test -race` runs every vector the evaluator computed (sqrt of -0.0 and of a negative, pow with y = 0, a negative y, |y| at the Int limits, a subnormal result, shift counts 0, 31, 32, 63, 64 and negative, bitNot of 0 and -1) and passes.
func TestMathConformanceRuns(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, mathSrc)
	files["go.mod"] = []byte("module " + mathMod + "\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
