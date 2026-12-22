package ir_test

import (
	"fmt"
	"github.com/fantasim/canonlang/internal/diag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	keyInProject  = "testdata/e2e/keyin/project.txtar"
	keyInCppMain  = "conformance_main.cpp"
	keyInCppText  = "namespace %[1]s::conformance { int Run%[2]sConformance(); }\nint main() { return %[1]s::conformance::Run%[2]sConformance() == 0 ? 0 : 1; }\n"
	keyInTSFile   = ".ts"
	keyInTSTest   = ".conformance.test.ts"
	keyInJSTest   = ".conformance.test.js"
	keyInJSDir    = "js-"
	keyInTSRun    = "--test"
	keyInRootDir  = "--rootDir"
	keyInGoPass   = "--- PASS: Test"
	keyInConform  = "Conformance"
	keyInTSSuffix = " conformance"
	keyInGoFunc   = "func Test"
	keyInGoEnd    = "\n}\n"
)

// conformRun is a built package whose conformance file every target runs: its name (Go package, C++ namespace, TypeScript file) and the fns each of which has a conformance test, a method named `Owner.fn`.
type conformRun struct {
	pkg     string
	fns     []string
	signals []fnSignal
}

// e3201 is the storage-range code a checked store signals (TYPES.md §7.2).
var e3201 = string(diag.E3201.Def().Code)

// fnSignal is a fn one of whose conformance vectors expects code: its Go test holds it, and every target then signals it.
type fnSignal struct {
	fn   string
	code string
}

// keyInRun is keyInProject's package.
var keyInRun = conformRun{pkg: "k", fns: []string{"byIf", "byContains", "byChain", "byMatch", "byBool", "byDefault", "byNested", "byBound"}}

// TestKeyInConformanceRun is CONFORMANCE.md §2.2 (Key reads; DECISIONS 531 (D-KEYREAD)) built and run: `k in c` on a map with an `if`, an else-if chain, a `match` (on an enum, on a Bool, on an optional Bool bound once) or a `??` default holding an `if` as its key builds, as `c.contains(k)` with the same key does, and the conformance file of each target, Go, C++ and TypeScript, passes.
func TestKeyInConformanceRun(t *testing.T) {
	t.Parallel()
	keyInRun.check(t, keyInProject)
}

// check builds the project of the archive at path and runs the conformance file of each target, Go, C++ and TypeScript: each must pass.
func (r conformRun) check(t *testing.T, path string) {
	t.Helper()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, path)
	gen := filepath.Join(dir, e2eGenRoot)
	t.Run("go", func(t *testing.T) { r.goRun(t, gen) })
	t.Run("cpp", func(t *testing.T) { r.cppRun(t, dir) })
	t.Run("ts", func(t *testing.T) { r.tsRun(t, gen) })
}

// goRun vets the Go module under gen and runs its tests, requiring every fn's conformance test to pass.
func (r conformRun) goRun(t *testing.T, gen string) {
	t.Helper()
	writeGoMod(t, gen, e2eGoModule)
	runIn(t, gen, exec.Command(goRunBinary, goRunVet, goRunAll))
	out := strings.Join(refRunOutput(t, gen, "", exec.Command(goRunBinary, goRunTest, goRunNoCache, addressesVerbose, goRunAll)), "\n")
	for _, fn := range r.fns {
		if want := keyInGoPass + goTestStem(fn) + keyInConform; !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	r.signalled(t, gen)
}

// signalled requires each signal's code among its fn's Go conformance vectors.
func (r conformRun) signalled(t *testing.T, gen string) {
	t.Helper()
	if len(r.signals) == 0 {
		return
	}
	src, err := os.ReadFile(filepath.Join(gen, r.pkg, r.pkg+conformanceSuffix))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.signals {
		_, body, _ := strings.Cut(string(src), keyInGoFunc+goTestStem(s.fn)+keyInConform)
		body, _, _ = strings.Cut(body, keyInGoEnd)
		if !strings.Contains(body, strconv.Quote(s.code)) {
			t.Errorf("%s: no vector expects %s", s.fn, s.code)
		}
	}
}

// goTestStem is the stem of a fn's Go conformance test: its owner's name and its own, each capitalised (`Probe.level` is `ProbeLevel`).
func goTestStem(fn string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(fn, ".") {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

// cppRun links a main calling Run<P>Conformance with every .gen.cpp of the build, per compiler and mode, and runs it: a failed vector exits non-zero.
func (r conformRun) cppRun(t *testing.T, dir string) {
	t.Helper()
	main := fmt.Sprintf(keyInCppText, r.pkg, strings.ToUpper(r.pkg[:1])+r.pkg[1:])
	if err := os.WriteFile(filepath.Join(dir, keyInCppMain), []byte(main), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, cppRunCases), e2eDirMode); err != nil {
		t.Fatal(err)
	}
	sources := append([]string{keyInCppMain}, filesUnder(t, filepath.Join(dir, e2eGenRoot), e2eCppSuffix)...)
	for _, out := range cppRunSourcesOutputs(t, dir, sources, nil, nil) {
		if out != "" {
			t.Errorf("conformance printed:\n%s", out)
		}
	}
}

// tsRun compiles the package and its conformance test with each tsc found and runs the test with node --test.
func (r conformRun) tsRun(t *testing.T, gen string) {
	t.Helper()
	tc := tsc.Find(t)
	gen, err := filepath.EvalSymlinks(gen) // the file arguments are relative and tsc resolves them against the working directory, which the OS reports as the real path, so --rootDir must be that path too (macOS reaches its temp dir through a link, which --rootDir would keep)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range tc.Compilers {
		js := filepath.Join(gen, keyInJSDir+c.Name)
		args := append([]string{c.Script, rangeRunOutDirFlag, js, keyInRootDir, gen}, tsc.Args(tc.Typings, r.pkg+keyInTSFile, r.pkg+keyInTSTest)...)
		runIn(t, gen, exec.Command(tc.Node, args...))
		if err := os.WriteFile(filepath.Join(js, addressesTSPkg), []byte(addressesTSType), e2eFileMode); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(refRunOutput(t, js, "", exec.Command(tc.Node, keyInTSRun, r.pkg+keyInJSTest)), "\n")
		for _, fn := range r.fns {
			if !strings.Contains(out, fn+keyInTSSuffix) {
				t.Errorf("%s: no test %q in:\n%s", c.Name, fn+keyInTSSuffix, out)
			}
		}
	}
}
