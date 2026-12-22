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
	EmbedFiles, TestEmbedFiles      []string
	XTestEmbedFiles                 []string
	Module                          struct{ GoMod string }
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

// see opens path: go test then hashes a file by its size and time, a directory by those of each of its entries.
func see(path string) error {
	f, err := os.Open(path)
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errSee, err)
	}
	return nil
}

// inputs are go.mod, go.sum and each directory of the module with a file that compiling pkg, or with tests its tests,
// reads or embeds: a directory shows a file edited, added or removed.
func inputs(ctx context.Context, pkg string, tests bool) ([]string, error) {
	module, err := listModule(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := module[pkg]
	if !ok {
		return nil, fmt.Errorf("%w: no package %s", errList, pkg)
	}
	names, embeds := append(p.Deps, pkg), []string(nil)
	if tests {
		for _, imp := range slices.Concat(p.TestImports, p.XTestImports) {
			names = append(append(names, imp), module[imp].Deps...)
		}
		embeds = p.embedDirs(p.TestEmbedFiles, p.XTestEmbedFiles)
	}
	paths := append(embeds, p.Module.GoMod, filepath.Join(filepath.Dir(p.Module.GoMod), goSumName))
	for _, name := range names {
		if dep, ok := module[name]; ok {
			paths = append(append(paths, dep.Dir), dep.embedDirs(dep.EmbedFiles)...)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

// embedDirs are the directories of files, which p embeds.
func (p listed) embedDirs(files ...[]string) []string {
	var dirs []string
	for _, f := range slices.Concat(files...) {
		dirs = append(dirs, filepath.Dir(filepath.Join(p.Dir, filepath.FromSlash(f))))
	}
	return dirs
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
