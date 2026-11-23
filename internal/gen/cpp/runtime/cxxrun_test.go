package cppruntime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The C++ sources of the runtime's own compile tests, under testdata, and what they need.
const (
	headerFile = "canon_runtime.h"
	sourceDir  = "testdata"
	cppSuffix  = ".cpp"
	amd64      = "amd64"
	cpuinfo    = "/proc/cpuinfo"
	clangMark  = "clang"
	filePerm   = 0o644
	outFlag    = "-o"
	std17      = "-std=c++17"
	std20      = "-std=c++20"
	optFlag    = "-O2"
)

// strict are the warning flags every runtime compile passes (CODEGEN.md §9).
var strict = []string{"-Wall", "-Wextra", "-Wpedantic", "-Werror"}

// v3CPU are the /proc/cpuinfo flags a CPU needs to run -march=x86-64-v3 code that uses FMA.
var v3CPU = []string{"fma", "avx2"}

// scratch is a new directory holding header as canon_runtime.h beside the named testdata sources.
func scratch(t *testing.T, header string, sources ...string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, headerFile), []byte(header), filePerm); err != nil {
		t.Fatal(err)
	}
	for _, s := range sources {
		data, err := os.ReadFile(filepath.Join(sourceDir, s))
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, s), data, filePerm)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// compile runs compiler with args in dir, once a C++ slot is free, and returns what it printed.
func compile(dir, compiler string, args ...string) (string, error) {
	cmd := exec.Command(compiler, args...)
	cmd.Dir = dir
	out, err := cxx.Compile(cmd)
	return string(out), err
}

// build compiles source of dir with flags into an executable of its own directory, failing t on any diagnostic.
func build(t *testing.T, dir, compiler, source string, flags ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), strings.TrimSuffix(source, cppSuffix))
	args := append(slices.Clone(flags), outFlag, path, source)
	if out, err := compile(dir, compiler, args...); err != nil {
		t.Fatalf("%s %s: %v\n%s", compiler, strings.Join(args, " "), err, out)
	}
	return path
}

// execute runs exe with stdin and args and returns its standard output, failing t when it fails.
func execute(t *testing.T, exe, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cxx.Output(cmd)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		t.Fatalf("%s %s: %v\n%s", exe, strings.Join(args, " "), err, exit.Stderr)
	}
	if err != nil {
		t.Fatalf("%s %s: %v", exe, strings.Join(args, " "), err)
	}
	return string(out)
}

// probeCase is one input line of a driver (with its line break) and the line it must print.
type probeCase struct{ line, want string }

// compareOutput feeds every case's line to exe and compares its output line by line, showing at most maxReported mismatches.
func compareOutput(t *testing.T, label, exe string, cases []probeCase) {
	t.Helper()
	var in strings.Builder
	for _, c := range cases {
		in.WriteString(c.line)
	}
	got := strings.Split(strings.TrimSuffix(execute(t, exe, in.String()), newline), newline)
	if len(got) != len(cases) {
		t.Fatalf("%s: %d lines for %d cases", label, len(got), len(cases))
	}
	bad := 0
	for i, c := range cases {
		if got[i] == c.want {
			continue
		}
		if bad++; bad <= maxReported {
			t.Errorf("%s: %q gives %q, want %q", label, strings.TrimSpace(c.line), got[i], c.want)
		}
	}
	if bad > maxReported {
		t.Errorf("%s: %d mismatches of %d cases", label, bad, len(cases))
	}
}

// isClang reports a clang++ row of cxx.Compilers, its libc++ row included.
func isClang(compiler string) bool { return strings.Contains(filepath.Base(compiler), clangMark) }

// exactness are the flags under which a compiler most readily fuses a product into a sum, named explicitly for both compilers (GCC's C++ default is the same contraction): -O2 -march=x86-64-v3 -ffp-contract=fast.
func exactness() []string { return []string{"-O2", "-march=x86-64-v3", "-ffp-contract=fast"} }

// onX86 skips t off amd64, whose -march, -mfpmath and MXCSR names the tests use.
func onX86(t *testing.T) {
	t.Helper()
	if !onAMD64() {
		t.Skip("x86-64 flags and registers only")
	}
}

// onAMD64 reports an x86-64 host.
func onAMD64() bool { return runtime.GOARCH == amd64 }

// fmaCPU reports a CPU that runs -march=x86-64-v3 code.
func fmaCPU() bool {
	data, err := os.ReadFile(cpuinfo)
	if err != nil {
		return false
	}
	fields := strings.Fields(string(data))
	for _, f := range v3CPU {
		if !slices.Contains(fields, f) {
			return false
		}
	}
	return true
}

// compilers are cxx.Compilers' rows (g++, clang++, clang++ with libc++ where installed), or t is gated.
func compilers(t *testing.T) []string { return cxx.Compilers(t) }

// name is a compiler row's subtest name: its file name.
func name(compiler string) string { return filepath.Base(compiler) }
