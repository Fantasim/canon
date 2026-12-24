package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/must"
)

// listed is what go list tells of a package of the module; Deps are all it imports, directly or not.
type listed struct {
	ImportPath, Dir                 string
	Deps, TestImports, XTestImports []string
	Module                          struct{ GoMod string }
	built
	tested
}

// built are the files compiling a package reads, one that a build constraint leaves out among them: it was read for that.
type built struct {
	GoFiles, IgnoredGoFiles, InvalidGoFiles, CgoFiles []string
	CFiles, HFiles, SFiles, SysoFiles                 []string
	IgnoredOtherFiles, EmbedFiles                     []string
}

func (b built) all() []string {
	return slices.Concat(b.GoFiles, b.IgnoredGoFiles, b.InvalidGoFiles, b.CgoFiles, b.CFiles, b.HFiles, b.SFiles,
		b.SysoFiles, b.IgnoredOtherFiles, b.EmbedFiles)
}

// tested are the files compiling its tests reads too.
type tested struct{ TestGoFiles, XTestGoFiles, TestEmbedFiles, XTestEmbedFiles []string }

func (s tested) all() []string {
	return slices.Concat(s.TestGoFiles, s.XTestGoFiles, s.TestEmbedFiles, s.XTestEmbedFiles)
}

// BuildInputs makes what a child go run or go build of the module's package pkg compiles an input of tb's cached
// result: go test records the files a test opens, never those a child process reads. What the child opens as it runs is
// not covered.
func BuildInputs(tb testing.TB, pkg string) {
	tb.Helper()
	seeAll(tb, pkg, false)
}

// TestInputs is BuildInputs for a child go test of pkg: its test files and what they import too.
func TestInputs(tb testing.TB, pkg string) {
	tb.Helper()
	seeAll(tb, pkg, true)
}

// FileInput is the absolute path of the module's file src, for a child process to read, made an input of tb's cached
// result as BuildInputs does.
func FileInput(tb testing.TB, src string) string {
	tb.Helper()
	must.NoError(tb, see(src))
	abs, err := filepath.Abs(src)
	must.NoError(tb, err)
	return abs
}

func seeAll(tb testing.TB, pkg string, tests bool) {
	tb.Helper()
	paths, err := inputs(tb.Context(), pkg, tests)
	must.NoError(tb, err)
	for _, p := range paths {
		must.NoError(tb, see(p))
	}
}

// see opens the file path, which go test then hashes by its size and time, or asks a directory for its own time, which
// a file added, removed or replaced in it changes: opened, it would be hashed by its entries, a test's or a subpackage's
// that no build reads among them.
func see(path string) error {
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		var f *os.File
		if f, err = os.Open(path); err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errSee, err)
	}
	return nil
}

// inputs are go.mod, go.sum and each file of the module that compiling pkg, or with tests its tests, reads or embeds,
// with its directory: the file shows an edit, the directory a file added or removed.
func inputs(ctx context.Context, pkg string, tests bool) ([]string, error) {
	module, err := listModule(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := module[pkg]
	if !ok {
		return nil, fmt.Errorf("%w: no package %s", errList, pkg)
	}
	paths := []string{p.Module.GoMod, filepath.Join(filepath.Dir(p.Module.GoMod), goSumName)}
	names := append(p.Deps, pkg)
	if tests {
		for _, imp := range slices.Concat(p.TestImports, p.XTestImports) {
			names = append(append(names, imp), module[imp].Deps...)
		}
		paths = append(paths, p.places(p.tested.all())...)
	}
	for _, name := range names {
		if dep, ok := module[name]; ok {
			paths = append(append(paths, dep.Dir), dep.places(dep.built.all())...)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

// places are files, which p holds, each with its directory.
func (p listed) places(files []string) []string {
	var paths []string
	for _, f := range files {
		path := filepath.Join(p.Dir, filepath.FromSlash(f))
		paths = append(paths, filepath.Dir(path), path)
	}
	return paths
}

// listModule is every package of the module by its import path; one that does not load is listed all the same.
func listModule(ctx context.Context) (map[string]listed, error) {
	out, err := exec.CommandContext(ctx, "go", listCommand, "-e", listFields, modulePackages).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = fmt.Errorf("%w: %s", err, exit.Stderr)
		}
		return nil, fmt.Errorf("%w: %w", errList, err)
	}
	module := map[string]listed{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return module, nil
		} else if err != nil {
			return nil, fmt.Errorf("%w: %w", errList, err)
		}
		module[p.ImportPath] = p
	}
}
