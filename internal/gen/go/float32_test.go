package gogen_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	float32Src    = "testdata/float32/src"
	float32Golden = "testdata/float32/golden"
	float32Root   = "@out/"
	float32Mod    = "example.com/f32"
)

// float32Files builds the Canon project of testdata/float32/src through the real pipeline, so the conformance vectors are the evaluator's, and returns the Go module the emits make (the root `out`, with its go.mod), twice, equal (CODEGEN.md §2.7).
func float32Files(t *testing.T) map[string][]byte {
	t.Helper()
	first, again := float32Build(t), float32Build(t)
	for _, path := range sortedPaths(first) {
		if !bytes.Equal(first[path], again[path]) {
			t.Errorf("%s differs between two builds", path)
		}
	}
	return first
}

func float32Build(t *testing.T) map[string][]byte {
	t.Helper()
	p := float32Open(t)
	res, err := p.Build(context.Background(), build.BuildOptions{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings.List {
		t.Errorf("%s %s", f.Code, f.Message)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		files[strings.TrimPrefix(o.Path, float32Root)] = o.Content
	}
	return files
}

// float32Open opens a copy of the fixture project.
func float32Open(t *testing.T) *build.Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(float32Src)); err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// DECISIONS 534-536: every test block of the fixture passes under the evaluator, so the vectors come from calls that hold.
func TestFloat32FixtureTestsPass(t *testing.T) {
	res, err := float32Open(t).Test(context.Background(), nil, nil)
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

// DECISIONS 534, 535, 536 (D-F32ARITH, D-F32BOUND, D-F32FIX), CONFORMANCE.md §3: the translated Float32 fns equal their goldens.
func TestFloat32Golden(t *testing.T) {
	files := float32Files(t)
	checkGoldens(t, files, sortedPaths(files), float32Golden)
}

// DECISIONS 534, 535, 536, CONFORMANCE.md §1, §3, §5, §7.2: the generated module is gofmt- and vet-clean, and `go test -race` runs every vector the evaluator computed for every Float32 shape (each operator on every width mix, the six comparisons, unary minus, abs, min, max, clamp, Float32 of an Int past 2^24 and 2^53, of a Float at the rounding halfway point and past the largest binary32, Float of a Float32, E3202 at a Float32 store and exit, typed and untyped lets, compound assignment, ??, if and match joins, calls across widths, refined stores and exits, subnormals, -0.0, the largest binary32, a loop accumulator) and passes.
func TestFloat32ConformanceRuns(t *testing.T) {
	files := float32Files(t)
	files["go.mod"] = []byte("module " + float32Mod + "\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// DECISIONS 534 (D-F32ARITH): every operation of the Float32 fns is a binary32 helper, no Float32 exit rounds again, and a Float32 reaches Go as a float32.
func TestFloat32Shapes(t *testing.T) {
	src := string(float32Files(t)["go/a/a.gen.go"])
	for _, want := range []string{
		"rt.AddF32(x, y)", "rt.SubF32(x, y)", "rt.MulF32(x, y)", "rt.DivF32(x, y)", "rt.NegF32(x)",
		"rt.CheckF32Arg(x)", "func Add(x float32, y float32) float32", "rt.Float32Of(f)", "float32(n)", "float64(x)",
		"rt.ToFloat32(f)", "rt.MinF32(", "rt.MaxF32(", "rt.AbsF32(", "rt.ClampF32(", "rt.CheckF32Range(",
		"x < y", "x <= y", "x > y", "x >= y", "x == y", "x != y",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("a.gen.go lacks %q", want)
		}
	}
	for _, bad := range []string{"float64(rt.ToFloat32", "rt.AddFloat(x, y)", "rt.MulFloat(x, y)"} {
		if strings.Contains(src, bad) {
			t.Errorf("a.gen.go has %q", bad)
		}
	}
}

// DECISIONS 534, CODEGEN.md §5.10: a fn whose only Float32 use is a read returned writes no rounding and imports no rt, as ir's import plan says.
func TestFloat32ExitWritesNoRT(t *testing.T) {
	files := float32Files(t)
	src := string(files["go/b/b.gen.go"])
	if strings.Contains(src, "rt.") || strings.Contains(src, `/rt"`) {
		t.Errorf("b.gen.go calls or imports rt:\n%s", src)
	}
	if want := "func levelPick(level float32, n int64) float32"; !strings.Contains(src, want) {
		t.Errorf("b.gen.go lacks %q:\n%s", want, src)
	}
}

// CONFORMANCE.md §3: the generated vectors name E3202, E3204 and E4104 where the evaluator does.
func TestFloat32VectorCodes(t *testing.T) {
	conf := string(float32Files(t)["go/a/a_conformance_test.go"])
	for _, code := range []diag.Code{eF32, eRange, eNotFinite} {
		if !strings.Contains(conf, `"`+string(code)+`"`) {
			t.Errorf("the conformance file has no %s vector", code)
		}
	}
	if !strings.Contains(conf, "math.Float32bits(got)") {
		t.Error("a Float32 result is not compared by its binary32 bits")
	}
}

// overflowArg is a project whose test passes a Float past the largest binary32 to a Float32 parameter: only's call of two holds 1e39 where two takes a Float32.
var overflowArg = [][2]string{
	{"project.canon", "project r {\n  canon: \"0.1\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"example.com/r\"\n  }\n}\n"},
	{"r/r.canon", "/// A Float past binary32 at a Float32 parameter.\npackage r\n\n/// a.\nexport fn two(a: Float32, b: Float) -> Float32 { return a }\n\n" +
		"/// two of f.\nexport fn only(f: Float) -> Float32 { return two(f, 0.0) }\n\n" +
		"test \"t\" { expect only(1.0e39) fails " + string(eF32) + " }\n\nemit go { out: \"@out/go/r\", package: \"r\" }\n"},
}

// DECISIONS 587, CONFORMANCE.md §6.1, §6.4: only(1.0e39) converts its argument to two's Float32 width at the argument, E3202 there; the call of two it still makes holds a value no binary32 holds, so it gives no vector and the build succeeds. two keeps its generated vectors, none at 1e39; only's first vector is its test call, with the code the evaluator reports; the module passes `go test`.
func TestFloat32ArgumentPastBinary32GivesNoVector(t *testing.T) {
	dir := t.TempDir()
	for _, file := range overflowArg {
		path := filepath.Join(dir, filepath.FromSlash(file[0]))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(file[1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings.List {
		t.Errorf("%s %s", f.Code, f.Message)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		files[strings.TrimPrefix(o.Path, float32Root)] = o.Content
	}
	conf := string(files["go/r/r_conformance_test.go"])
	if two := fnBlock(t, conf, "TestTwoConformance"); strings.Contains(two, "1e+39") {
		t.Errorf("two has a vector at 1e+39:\n%s", two)
	}
	only := fnBlock(t, conf, "TestOnlyConformance")
	if first := "}{\n\t\t{1e+39, 0.0, \"" + string(eF32) + "\"},\n"; !strings.Contains(only, first) {
		t.Errorf("only's vectors do not start with its test call %q:\n%s", first, only)
	}
	files["go.mod"] = []byte("module example.com/r\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// fnBlock is the conformance test function named name, up to its closing brace.
func fnBlock(t *testing.T, conf, name string) string {
	t.Helper()
	start := strings.Index(conf, "func "+name+"(t *testing.T) {")
	if start < 0 {
		t.Fatalf("the conformance file has no %s:\n%s", name, conf)
	}
	block, _, _ := strings.Cut(conf[start:], "\n}\n")
	return block
}

// DECISIONS 534, 587, CONFORMANCE.md §6.1, §6.4: the test call m.byCoalesce(2.0) with the reading absent reaches the `??` fallback, so Gauge.byCoalesce's vectors start with its two test calls in evaluation order (present, then absent: 2.0 fails only pair's refinement, E3204) and hold absent vectors on every outcome: y at the bound passes (1.0 + 1.0 * 1.0), a negative y passes (-0.5 + 0.25), and the largest y fails the refinement and overflows the second argument, which is evaluated before the callee's entry checks (E4104).
func TestFloat32CoalesceAbsentVectors(t *testing.T) {
	conf := string(float32Files(t)["go/a/a_conformance_test.go"])
	const head = "func TestGaugeByCoalesceConformance(t *testing.T) {"
	start := strings.Index(conf, head)
	if start < 0 {
		t.Fatal("the conformance file has no TestGaugeByCoalesceConformance")
	}
	block, _, _ := strings.Cut(conf[start:], "\n}\n")
	testCalls := "\t\t{0.5, true, 2.0, 4.5, \"\"},\n\t\t{0.0, false, 2.0, 0.0, \"" + string(eRange) + "\"},\n"
	if !strings.Contains(block, "}{\n"+testCalls) {
		t.Errorf("the vectors do not start with the two test calls:\n%s", block)
	}
	for _, row := range []string{
		`{0.0, false, 1.0, 2.0, ""}`,
		`{0.0, false, -0.5, -0.25, ""}`,
		`{0.0, false, 3.4028235e+38, 0.0, "` + string(eNotFinite) + `"}`,
	} {
		if !strings.Contains(block, "\t\t"+row+",\n") {
			t.Errorf("Gauge.byCoalesce has no vector %s", row)
		}
	}
}
