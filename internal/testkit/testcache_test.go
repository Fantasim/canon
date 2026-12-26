package testkit

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag/catalog"
	"github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	errorsPath        = "../../spec/ERRORS.md"
	otherRuntimesPath = "testdata/other_runtimes.txt"
	chdirName         = "Chdir"
	cleanupName       = "Cleanup"
	osPackage         = "os"
	chdirAdvice       = "go test does not record the way back, so its cache resolves the files opened later wrongly and misses a change of them: return by os.Chdir in a t.Cleanup of the same function (as progen's inTempDir)"
)

// go test resolves each file a test opened from the directory the test's log says it is in, and T.Chdir comes back by
// File.Chdir, which the log leaves out.
func TestNoBareChdir(t *testing.T) {
	seen := 0
	eachSource(t, func(path string) error {
		src, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(src, []byte(chdirName)) {
			return err
		}
		bare, all, err := chdirs(path, src)
		seen += all
		for _, at := range bare {
			t.Errorf("%s: %s", at, chdirAdvice)
		}
		return err
	})
	if seen == 0 {
		t.Error("no Chdir found, not even inTempDir's: the guard reads nothing")
	}
}

// chdirs are the uses of a Chdir other than os.Chdir in src that no Cleanup of the same declaration undoes by os.Chdir,
// and how many there are in all.
func chdirs(path string, src []byte) (bare []string, all int, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, 0, err
	}
	for _, d := range file.Decls {
		var found []string
		back := false
		ast.Inspect(d, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				back = back || isSelector(n.Fun, cleanupName) && slices.ContainsFunc(n.Args, returnsByOS)
			case *ast.SelectorExpr:
				if n.Sel.Name == chdirName && !fromOS(n) {
					found = append(found, fset.Position(n.Sel.Pos()).String())
				}
			}
			return true
		})
		if all += len(found); !back {
			bare = append(bare, found...)
		}
	}
	return bare, all, nil
}

// returnsByOS reports whether e holds a call of os.Chdir.
func returnsByOS(e ast.Expr) bool {
	calls := false
	ast.Inspect(e, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		calls = calls || ok && sel.Sel.Name == chdirName && fromOS(sel)
		return true
	})
	return calls
}

func isSelector(e ast.Expr, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

func fromOS(sel *ast.SelectorExpr) bool {
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == osPackage
}

// The guard itself: what it refuses and what it lets through.
func TestChdirs(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		bare, all  int
	}{
		{"none", "os.Chdir(dir)", 0, 0},
		{"bare", "t.Chdir(dir)", 1, 1},
		{"a value", "go do(tb.Chdir)", 1, 1},
		{"a file's", "f.Chdir()", 1, 1},
		{"undone", "t.Cleanup(func() { os.Chdir(wd) }); t.Chdir(dir)", 0, 1},
		{"undone by another", "t.Cleanup(func() { f.Close() }); t.Chdir(dir)", 1, 1},
		{"undone the unrecorded way", "t.Cleanup(func() { f.Chdir() })", 1, 1},
	} {
		src := "package p\n\nfunc a() { " + tt.body + " }\n\nfunc b() { t.Cleanup(func() { os.Chdir(wd) }) }\n"
		bare, all, err := chdirs(tt.name, []byte(src))
		if err != nil || len(bare) != tt.bare || all != tt.all {
			t.Errorf("%s: %v of %d, %v, want %d of %d", tt.name, bare, all, err, tt.bare, tt.all)
		}
	}
}

// The Makefile gives the tests and the goldens' race run the sum of every tool they run outside the module.
func TestMakefilePassesSums(t *testing.T) {
	text, err := os.ReadFile(makefile)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{config.ShellsSumEnv: "$(shell ", config.TypeScriptSumEnv: "$(TYPESCRIPT_SUM)\n", config.CompilersSumEnv: "$(shell "} {
		if !strings.Contains(string(text), "\ntest goldens-check: export "+name+" = "+value) {
			t.Errorf("the test and goldens-check targets do not export %s as %s", name, value)
		}
	}
}

// Each function that looks up or starts a shell, node or a compiler for the tests reads that tool's sum, or a new tool
// would leave their results cached.
func TestHarnessesReadSums(t *testing.T) {
	for _, tt := range []struct{ file, fn, sum string }{
		{"cc/cc.go", "tool", "Compilers"},
		{"cxx/cxx.go", "candidateRows", "Compilers"},
		{"cxx/slots.go", "Compile", "Compilers"},
		{"cxx/slots.go", "CompileFresh", "Compilers"},
		{"shell/tools.go", "locate", "Shells"},
		{"shell/exec.go", "executeWithin", "Shells"},
		{"tsc/tsc.go", "Find", "TypeScript"},
		{"cmd/datagen/toolchain_test.go", "linkCxx", "Compilers"},
		{"../gen/cpp/reader_fuzz_test.go", "libFuzzerClang", "Compilers"},
		{"../gen/cpp/reader_diff_test.go", "fuzzToolchain", "Compilers"},
		{"cxx/libcxx_test.go", "TestShellQuote", "Shells"},
		{"cxx/crash_linux_test.go", "TestTrapSkipsTheCrashHandler", "Compilers"},
		{"progen/regress_test.go", "TestCounterexamples", "Shells"},
		{"progen/regress_test.go", "TestCounterexamples", "TypeScript"},
		{"progen/regress_test.go", "TestCounterexamples", "Compilers"},
		{"benchkit/measure_linux_test.go", "TestMeasuredSignal", "Shells"},
		{"benchkit/process_linux_test.go", "TestMeasuredCancelKillsTree", "Shells"},
		{"benchkit/process_linux_test.go", "TestMeasuredCommandIsClean", "Shells"},
		{"install_test.go", "TestMakeRefusesInjectedVersion", "Shells"},
		{"fixture/make.go", "AskMake", "Shells"},
		{"fmtcheck_test.go", "TestMakeFmtCheck", "Shells"},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), tt.file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		reads := slices.ContainsFunc(file.Decls, func(d ast.Decl) bool {
			fn, ok := d.(*ast.FuncDecl)
			return ok && fn.Name.Name == tt.fn && calls(fn, tt.sum)
		})
		if !reads {
			t.Errorf("%s: %s does not read %s", tt.file, tt.fn, tt.sum)
		}
	}
}

// calls reports whether fn calls a selector called name.
func calls(fn *ast.FuncDecl, name string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		found = found || ok && isSelector(call.Fun, name)
		return !found
	})
	return found
}

// An empty number of jobs is the default, never an empty -j, which starts every job at once.
func TestMakefileJobs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Makefile asks a POSIX shell")
	}
	for _, tt := range []struct{ expr, name, use string }{
		{"$(CHECK_AT_ONCE)", "CHECK_JOBS", "@jobs=$(CHECK_AT_ONCE);"},
		{"$(PROGEN_AT_ONCE)", "PROGEN_JOBS", " -j$(PROGEN_AT_ONCE) "},
	} {
		for given, want := range map[string]string{"": "[1-9][0-9]*", " ": "[1-9][0-9]*", "3": "3"} {
			got := fixture.AskMake(t, makefile, filepath.Dir(makefile), tt.expr, tt.name+"="+given)
			if !regexp.MustCompile("^" + want + "$").MatchString(got) {
				t.Errorf("%s=%q: %q jobs at once, want %s", tt.name, given, got, want)
			}
		}
		if text, err := os.ReadFile(makefile); err != nil || !strings.Contains(string(text), tt.use) {
			t.Errorf("no recipe takes %s: %v", tt.use, err)
		}
	}
}

// ERRORS.md §1.6: gen/go's TestBinRuntimeVerdicts reads this file, not the catalogue, whose every change would run it again.
func TestOtherRuntimes(t *testing.T) {
	spec, err := os.ReadFile(errorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Parse(spec, readPlan(t))
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(otherRuntimesPath)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Concat(cat.BinTSOnly, cat.BinCOnly)
	if got := strings.Fields(string(text)); len(cat.BinTSOnly) == 0 || !slices.Equal(got, want) {
		t.Errorf("%s holds %v, ERRORS.md §1.6 gives %v", otherRuntimesPath, got, want)
	}
}
