package ir_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

const (
	nestedBranchesCpp  = "testdata/e2e/cpprun/nested_branches.txtar"
	nestedBranchesBin  = ".cbin"
	nestedBranchesPkg  = "loader"
	nestedBranchesIn   = "value.json"
	nestedBranchesOut  = "loader/out/value.cbin"
	nestedBranchesBase = "ok fire=count:3/5=count:2 w=place:x/20=place:y earth=none/5=none"
	// nestedBranchesSkip is what the data leg prints of a case with no .cbin: `load` refuses its value at build time, so the encoder writes no file of it.
	nestedBranchesSkip = "skip"
	// nestedBranchesLoader loads value.json as the RF of the package %s and writes the value `load` gives as a binary data file.
	nestedBranchesLoader = "package loader\n\nimport %s { RF }\n\n/// The value under test.\nlet value: RF = load(\"value.json\")\n\nemit bin { out: \"out/\" }\n"
)

// nestedBranchesCase is a file of rewards and the verdict both readers give it.
type nestedBranchesCase struct{ name, json, want string }

// nestedBranchesCases: a reward whose event is a ref whose list is keyed by a ref into a list keyed by an enum picks its param's branch by the enum (DECISIONS 350, 456); a Never arm selects no branch, a value of the other branch's type is refused otherwise.
var nestedBranchesCases = []nestedBranchesCase{
	{"good", `{"rewards": [{"ev": "fire", "param": 3, "num": 5, "byNum": 2}, {"ev": "w", "param": "x", "num": 20, "byNum": "y"}, {"ev": "earth", "param": 0, "num": 5, "byNum": 0}]}`, nestedBranchesBase},
	{"never_arm", `{"rewards": [{"ev": "earth", "param": 7, "num": 5, "byNum": 1}]}`, "error no branch"},
	{"wrong_type", `{"rewards": [{"ev": "fire", "param": "x", "num": 5, "byNum": 1}]}`, "error other"},
	{"int_wrong_type", `{"rewards": [{"ev": "fire", "param": 3, "num": 20, "byNum": 4}]}`, "error other"},
}

// TestCppNestedBranchesRun is CODEGEN.md §5.6 and DECISIONS 350, 456 compiled and run in the data and the types mode: a dependent type decided through a ref whose list is keyed by a ref into a list keyed by an enum has a branch table keyed by that enum, which the loader and the decoder read, so both give the verdict of the same file; a file `load` refuses has no binary form, and the data reader skips it.
func TestCppNestedBranchesRun(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, nestedBranchesCpp)
	files, want := nestedBranchesFiles(t, dir, "bd", nestedBranchesCases)
	args := cppRunWrite(t, dir, files)
	for _, got := range cppRunOutputs(t, dir, args) {
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

// nestedBranchesFiles is the case files of cases, each with the .cbin twin the build of a package loading it as pkg's RF writes, and what the probe prints for them: the types verdict, and the data one, `skip` where `load` refuses the file.
func nestedBranchesFiles(t *testing.T, dir, pkg string, cases []nestedBranchesCase) ([]cppRunFile, string) {
	t.Helper()
	var files []cppRunFile
	var want strings.Builder
	for _, c := range cases {
		name := c.name + nestedRefsExt
		files = append(files, cppRunFile{name: name, body: c.json + "\n"})
		bin := nestedBranchesLoad(t, dir, pkg, c)
		data := nestedBranchesSkip
		if bin != nil {
			files = append(files, cppRunFile{name: name + nestedBranchesBin, body: string(bin), quiet: true})
			data = c.want
		}
		if loads := strings.HasPrefix(c.want, "ok"); loads != (bin != nil) {
			t.Errorf("%s: load accepts it: %v, want %v", c.name, bin != nil, loads)
		}
		want.WriteString("types " + c.want + "\ndata " + data + "\n")
	}
	if !strings.Contains(want.String(), "data ok") {
		t.Error("the data leg read no .cbin")
	}
	return files, want.String()
}

// nestedBranchesLoad builds a package loading c's file as pkg's RF (WIRE.md §5) and returns the binary data file its bin emit writes, nil where the build refuses the file.
func nestedBranchesLoad(t *testing.T, dir, pkg string, c nestedBranchesCase) []byte {
	t.Helper()
	root := filepath.Join(dir, nestedBranchesPkg)
	if err := os.MkdirAll(root, e2eDirMode); err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(nestedBranchesLoader, "%s", pkg, 1)
	if err := os.WriteFile(filepath.Join(root, nestedBranchesPkg+canonExt), []byte(src), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, nestedBranchesIn), []byte(c.json), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{Packages: []string{nestedBranchesPkg}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors > 0 {
		return nil
	}
	bin, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(nestedBranchesOut)))
	if err != nil {
		t.Fatal(err)
	}
	return bin
}
