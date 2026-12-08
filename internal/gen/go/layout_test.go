package gogen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

const (
	layoutProject   = "testdata/layout/project.txtar"
	layoutProbe     = "testdata/layout/probe.txt"
	layoutRows      = "testdata/layout/rows_%s.txt"
	layoutProbeFile = "layout_probe_test.go"
	layoutRowsFile  = "layout_rows_test.go"
	layoutPackage   = "package probe\n"
	layoutBakedLit  = "present_bits: [2]uint8{"
	layoutBaked     = "bk"
)

// layoutPackages are the fixture's packages: baked, data and types.
var layoutPackages = []string{layoutBaked, "dt", "ty"}

// DECISIONS 628 (ADR-0028 §7 test 12; CODEGEN.md §6.1): record Mix, every field kind required and optional plus stored functions, built in baked, data and types mode: in each, its members are in alignment groups 8, 4, 2, 1, declaration order inside a group, its size at most its members' sizes rounded once (reflect's Size, which is unsafe.Sizeof), no presence flag left and present_bits ⌈slots/8⌉ bytes; slot k is bit k of present_bits, fields then results, as the baked literals, the data loader and the types decoder write it and every getter reads it.
func TestGoLayout(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	archive, err := txtar.ParseFile(layoutProject)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range archive.Files {
		files[f.Name] = f.Data
	}
	_, gen := letPathBuildFiles(t, files)
	probe := readLayout(t, layoutProbe)
	for _, pkg := range layoutPackages {
		dir := filepath.Join(gen, pkg)
		letPathWrite(t, filepath.Join(dir, layoutProbeFile), []byte(asPackage(probe, pkg)))
		letPathWrite(t, filepath.Join(dir, layoutRowsFile), []byte(asPackage(readLayout(t, strings.Replace(layoutRows, "%s", pkg, 1)), pkg)))
	}
	src := readLayout(t, filepath.Join(gen, layoutBaked, layoutBaked+".gen.go"))
	if !strings.Contains(src, layoutBakedLit) {
		t.Errorf("the baked mixes write no %q", layoutBakedLit)
	}
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	if out := run(t, gen, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
	args := []string{"test", "-count=1"}
	for _, pkg := range layoutPackages {
		args = append(args, "./"+pkg)
	}
	run(t, gen, exec.Command("go", args...))
}

func readLayout(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// asPackage is a probe source in package pkg.
func asPackage(src, pkg string) string {
	return strings.Replace(src, layoutPackage, "package "+pkg+"\n", 1)
}
