package ir_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	keyInProject  = "testdata/e2e/keyin/project.txtar"
	keyInCppMain  = "conformance_main.cpp"
	keyInCppText  = "namespace k::conformance { int RunKConformance(); }\nint main() { return k::conformance::RunKConformance() == 0 ? 0 : 1; }\n"
	keyInTSFile   = "k.ts"
	keyInTSTest   = "k.conformance.test.ts"
	keyInJSTest   = "k.conformance.test.js"
	keyInJSDir    = "js-"
	keyInTSRun    = "--test"
	keyInRootDir  = "--rootDir"
	keyInGoPass   = "--- PASS: Test"
	keyInConform  = "Conformance"
	keyInTSSuffix = " conformance"
)

// keyInFns are the fns of keyInProject, each of which has a conformance test in every target.
var keyInFns = []string{"byIf", "byContains", "byChain", "byMatch", "byBool", "byDefault", "byNested", "byBound"}

// TestKeyInConformanceRun is CONFORMANCE.md §2.2 (Key reads; DECISIONS 531 (D-KEYREAD)) built and run: `k in c` on a map with an `if`, an else-if chain, a `match` (on an enum, on a Bool, on an optional Bool bound once) or a `??` default holding an `if` as its key builds, as `c.contains(k)` with the same key does, and the conformance file of each target, Go, C++ and TypeScript, passes.
func TestKeyInConformanceRun(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, keyInProject)
	gen := filepath.Join(dir, e2eGenRoot)
	t.Run("go", func(t *testing.T) { keyInGo(t, gen) })
	t.Run("cpp", func(t *testing.T) { keyInCpp(t, dir) })
	t.Run("ts", func(t *testing.T) { keyInTS(t, gen) })
}

// keyInGo vets the Go module under gen and runs its tests, requiring every fn's conformance test to pass.
func keyInGo(t *testing.T, gen string) {
	t.Helper()
	writeGoMod(t, gen, e2eGoModule)
	runIn(t, gen, exec.Command(goRunBinary, goRunVet, goRunAll))
	out := strings.Join(refRunOutput(t, gen, "", exec.Command(goRunBinary, goRunTest, goRunNoCache, addressesVerbose, goRunAll)), "\n")
	for _, fn := range keyInFns {
		if want := keyInGoPass + strings.ToUpper(fn[:1]) + fn[1:] + keyInConform; !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// keyInCpp links a main calling RunKConformance with every .gen.cpp of the build, per compiler and mode, and runs it: a failed vector exits non-zero.
func keyInCpp(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, keyInCppMain), []byte(keyInCppText), e2eFileMode); err != nil {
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

// keyInTS compiles the package and its conformance test with each tsc found and runs the test with node --test.
func keyInTS(t *testing.T, gen string) {
	t.Helper()
	tc := tsc.Find(t)
	for _, c := range tc.Compilers {
		js := filepath.Join(gen, keyInJSDir+c.Name)
		args := append([]string{c.Script, rangeRunOutDirFlag, js, keyInRootDir, gen}, tsc.Args(tc.Typings, keyInTSFile, keyInTSTest)...)
		runIn(t, gen, exec.Command(tc.Node, args...))
		if err := os.WriteFile(filepath.Join(js, addressesTSPkg), []byte(addressesTSType), e2eFileMode); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(refRunOutput(t, js, "", exec.Command(tc.Node, keyInTSRun, keyInJSTest)), "\n")
		for _, fn := range keyInFns {
			if !strings.Contains(out, fn+keyInTSSuffix) {
				t.Errorf("%s: no test %q in:\n%s", c.Name, fn+keyInTSSuffix, out)
			}
		}
	}
}
