package tsgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	brandDriver  = "testdata/brand/brand.test.js"
	brandModules = "brand"
	barrelBoth   = "export * from \"./a.js\";\nexport * from \"./b.js\";\n"
	barrelNamed  = "export * from \"./a.js\";\nexport * from \"./b.js\";\nexport { CanonEvalError, type CanonTable } from \"./a.js\";\n"
	barrelCode   = "TS2308"
	barrelNames  = "CanonEvalError"
	barrelTable  = "CanonTable"
	barrelFile   = "barrel.ts"
)

// brandSource is a package named name whose translated fn divides by its second argument, emitted as brand/<name>.ts.
func brandSource(name, fn string) txtar.File {
	src := "/// A package that divides.\npackage " + name + "\n\n" +
		"/// Divides.\nexport fn " + fn + "(x: Int, y: Int) -> Int { return x / y }\n\n" +
		"emit ts { out: \"@features/" + brandModules + "/" + name + ".ts\" }\n"
	return txtar.File{Name: name + "/" + name + canonExt, Data: []byte(src)}
}

// brandPaths generates the two packages into one directory and returns their files.
func brandPaths(t *testing.T, src string) []string {
	t.Helper()
	var paths []string
	for _, p := range []struct{ name, fn string }{{"a", "divA"}, {"b", "divB"}} {
		w := buildWorld(t, []txtar.File{brandSource(p.name, p.fn)})
		paths = append(paths, writeOutputs(t, src, w.generate(t))...)
	}
	return paths
}

// CODEGEN.md §8.2, DECISIONS 547 (D-TSBRAND): an error thrown by a translated fn of one generated file is an instance of the CanonEvalError class of every other generated file; a forged named Error and a plain object are not.
func TestEvalErrorAcrossFiles(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := brandPaths(t, src)
	typecheck(t, tc, paths...)
	out := compile(t, tc, filepath.Join(src, "features"), paths...)
	body, err := os.ReadFile(brandDriver)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, filepath.Base(brandDriver)), body)
	runTests(t, tc, out)
}

// CODEGEN.md §8.2, DECISIONS 547 (D-TSBRAND): `export *` over two generated modules is TS2308 on every compiler; naming the shared names from one module compiles.
func TestBarrelReexport(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := brandPaths(t, src)
	barrel := filepath.Join(filepath.Dir(paths[0]), barrelFile)
	for _, c := range []struct {
		text    string
		wantErr bool
	}{{barrelBoth, true}, {barrelNamed, false}} {
		writeFile(t, barrel, []byte(c.text))
		for _, comp := range tc.Compilers {
			barrelVerdict(t, comp.Name, c.wantErr, func() (string, error) {
				return checkOne(tc, comp, append([]string{barrel}, paths...)...)
			})
		}
	}
}

// barrelVerdict runs check and requires TS2308 naming a shared name when wantErr, and a clean compile otherwise.
func barrelVerdict(t *testing.T, name string, wantErr bool, check func() (string, error)) {
	t.Helper()
	res, err := check()
	if !wantErr {
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, res)
		}
		return
	}
	if err == nil || !strings.Contains(res, barrelCode) || !(strings.Contains(res, barrelNames) || strings.Contains(res, barrelTable)) {
		t.Errorf("%s: want %s naming %s or %s: err %v\n%s", name, barrelCode, barrelNames, barrelTable, err, res)
	}
}

// checkOne type-checks files with one compiler, `--strict --noEmit`, and returns its output and error.
func checkOne(tc tsc.Toolchain, c tsc.Compiler, files ...string) (string, error) {
	return run(tc, append([]string{c.Script, "--noEmit"}, tsc.Args(tc.Typings, files...)...), "")
}
