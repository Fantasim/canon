//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// runGo is the Go conformance file's `go test`: compile and run in one measured step.
func runGo(ctx context.Context, t *testing.T, dir string) []step {
	t.Helper()
	return []step{runMeasured(t, stepGoTest, command(ctx, filepath.Join(dir, goOut), "go", "test", "-count=1", "."))}
}

// ADR-0027 §13.4(b): cxxFlags are cxx.Flags at -O2.
func cxxFlags() []string {
	flags := make([]string, 0, len(cxx.Flags))
	for _, f := range cxx.Flags {
		if f != optO1 {
			flags = append(flags, f)
		}
	}
	return append(flags, optO2)
}

// runCxx compiles and runs the C++ conformance of every compiler cxx finds (g++, clang++ and
// clang++ over libc++ where installed), each in a compile step and a run step.
func runCxx(ctx context.Context, t *testing.T, dir string) []step {
	t.Helper()
	cppDir := filepath.Join(dir, cppOut)
	if err := os.WriteFile(filepath.Join(cppDir, mainCpp), []byte(mainCppText), filePerm); err != nil {
		t.Fatal(err)
	}
	var steps []step
	for _, cc := range cxx.Compilers(t) {
		name := filepath.Base(cc)
		bin := filepath.Join(cppDir, name+binSuffix)
		args := append(cxxFlags(), "-I", cppDir, "-o", bin, mainCpp, genCpp, conformanceCpp)
		steps = append(steps, compileCxx(ctx, t, name+compileSuffix, command(ctx, cppDir, cc, args...)),
			runMeasured(t, name+runSuffix, command(ctx, cppDir, bin)))
	}
	return steps
}

// compileCxx runs one compile in a slot of the machine's C++ queue.
func compileCxx(ctx context.Context, t *testing.T, name string, cmd *exec.Cmd) step {
	t.Helper()
	defer cxx.Hold()()
	return runMeasured(t, name, cmd)
}

// runTS compiles the conformance file with the 5.0 floor and runs it under node.
func runTS(ctx context.Context, t *testing.T, dir string) []step {
	t.Helper()
	tc := tsc.Find(t)
	out := filepath.Join(dir, tsBuild)
	if err := os.MkdirAll(out, dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, packageJSON), []byte(packageJSONText), filePerm); err != nil {
		t.Fatal(err)
	}
	files := []string{filepath.Join(dir, probeTS), filepath.Join(dir, probeTSTest)}
	args := append([]string{tc.Compilers[0].Script, "--outDir", out, "--rootDir", filepath.Join(dir, probeDir)}, tsc.Args(tc.Typings, files...)...)
	compile := runMeasured(t, tsCompileName(tc), command(ctx, dir, tc.Node, args...))
	test := runMeasured(t, stepNode, command(ctx, out, tc.Node, nodeTestArgs(out)...))
	return []step{compile, test}
}

// tsCompileName names the TypeScript compile step after its compiler.
func tsCompileName(tc tsc.Toolchain) string {
	return strings.TrimSpace(tc.Compilers[0].Name) + compileSuffix
}

// nodeTestArgs are node's arguments to run the compiled conformance test.
func nodeTestArgs(out string) []string {
	return []string{"--test", filepath.Join(out, probeTSTestJS)}
}

// canonSteps are the three canon commands on the written probe, each from a cold cache: the
// project starts with none, and the state each command leaves is cleared before the next.
func canonSteps(ctx context.Context, t *testing.T, bin, dir string) []step {
	t.Helper()
	var steps []step
	for _, c := range [][]string{{"check", "-q"}, {"test"}, {"build"}} {
		steps = append(steps, runMeasured(t, "canon "+c[0], command(ctx, dir, bin, c...)))
		benchkit.ClearCache(t, dir, cacheDir)
	}
	return steps
}
