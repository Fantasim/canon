package ir_test

import (
	"bytes"
	"context"
	"fmt"
	"go/version"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	e2eProject   = "testdata/e2e/dependent.txtar"
	e2eGenRoot   = "gen"
	e2eGoModule  = "example.com/gen"
	e2eCppSuffix = ".gen.cpp"
	e2eDirMode   = 0o750
	e2eFileMode  = 0o600
)

// TestDependentTypesBuild is CODEGEN.md §5.6 and §2.8 end to end (EVALUATION.md §1, decision 37): a project whose dependent types stage E passes builds through internal/build with no finding, its Go outputs (data and baked) vet and its C++ data-mode outputs compile, so no generator refuses what stage E let through.
func TestDependentTypesBuild(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	dir := t.TempDir()
	writeProject(t, dir, e2eProject)
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors > 0 {
		var buf bytes.Buffer
		if err := diag.Render(&buf, res.Files, res.List, diag.RenderOptions{Summary: res.Summary, Golden: true}); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("build findings:\n%s", buf.String())
	}
	gen := filepath.Join(dir, e2eGenRoot)
	mod := "module " + e2eGoModule + "\n\ngo " + strings.TrimPrefix(version.Lang(runtime.Version()), "go") + "\n"
	if err := os.WriteFile(filepath.Join(gen, "go.mod"), []byte(mod), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	runIn(t, gen, exec.Command("go", "vet", "./..."))
	compileCpp(t, gen)
}

// writeProject writes the files of the archive at path under dir.
func writeProject(t *testing.T, dir, path string) {
	t.Helper()
	cases, err := golden.Load(path)
	if err != nil || len(cases) != 1 {
		t.Fatalf("load %s: %v", path, err)
	}
	for _, f := range cases[0].Archive.Files {
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), e2eDirMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, f.Data, e2eFileMode); err != nil {
			t.Fatal(err)
		}
	}
}

// compileCpp checks every generated .gen.cpp under root with each compiler found, with the flags every compile uses.
func compileCpp(t *testing.T, root string) {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	var sources []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, e2eCppSuffix) {
			sources = append(sources, path)
		}
		return err
	})
	if err != nil || len(sources) == 0 {
		t.Fatalf("no C++ sources under %s: %v", root, err)
	}
	slices.Sort(sources)
	errs := make([]error, len(compilers)*len(sources))
	var wg sync.WaitGroup
	for i, cc := range compilers {
		for j, src := range sources {
			args := append(slices.Clone(cxx.Flags), "-fsyntax-only", "-I", include, src)
			wg.Go(func() { errs[i*len(sources)+j] = compileIn(root, cc, args) })
		}
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// compileIn runs the C++ compiler cc in dir once cxx has a slot free; the error of a failure holds its output.
func compileIn(dir, cc string, args []string) error {
	cmd := exec.Command(cc, args...)
	cmd.Dir = dir
	if out, err := cxx.Compile(cmd); err != nil {
		return fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, out)
	}
	return nil
}

// runIn runs cmd in dir once cxx has a slot free, failing the test with its output on error.
func runIn(t *testing.T, dir string, cmd *exec.Cmd) {
	t.Helper()
	cmd.Dir = dir
	if out, err := cxx.Combined(cmd); err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(cmd.Args, " "), err, out)
	}
}
