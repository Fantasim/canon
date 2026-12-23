package clayout_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	examplesRoot   = "../../../../examples"
	recursiveDir   = "testdata/recursive"
	dependentDir   = "testdata/dependent"
	viewlessDir    = "../testdata/viewless"
	exampleFixture = "_fixtures"
)

// readRoots are the roots the examples load from, each on its fixture (examples/_fixtures/README.md).
var readRoots = []string{"resource", "client"}

var examples memo.Memo[[]*ir.Package]

// exampleIR is stage E over a copy of examples/ (fixture.Project), read roots on their fixtures, every other root on an empty directory.
func exampleIR(t *testing.T) []*ir.Package {
	t.Helper()
	return examples.Get(t, "the examples' IR", func() []*ir.Package {
		dir := fixture.Project(t, examplesRoot)
		return analyzed(t, dir, rootsOf(t, dir), false)
	})
}

// rootsOf maps every root project.canon at dir declares to a fixture or to an empty directory.
func rootsOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, project.FileName))
	if err != nil {
		t.Fatal(err)
	}
	files := &source.FileSet{}
	f, err := files.Add(project.FileName, "/"+project.FileName, text)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := project.Load(f, diag.NewBag(files, ""))
	if err != nil {
		t.Fatal(err)
	}
	out, empty := map[string]string{}, t.TempDir()
	for _, r := range proj.Roots {
		out[r.Name] = filepath.Join(empty, r.Name)
		if slices.Contains(readRoots, r.Name) {
			out[r.Name], err = filepath.Abs(filepath.Join(dir, exampleFixture, r.Name))
		} else {
			err = os.MkdirAll(out[r.Name], 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// analyzed is the IR of the project at dir, which must check without error when strict: examples/ holds a
// package whose refusal is its point (features.legacycpp).
func analyzed(t testing.TB, dir string, roots map[string]string, strict bool) []*ir.Package {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := build.Open(build.OS(), filepath.ToSlash(abs), build.Options{Roots: roots})
	if err != nil {
		t.Fatal(err)
	}
	a, err := proj.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res := a.Result(); strict && res.Summary.Errors > 0 {
		var b strings.Builder
		_ = diag.Render(&b, res.Files, res.List, diag.RenderOptions{})
		t.Fatalf("%s does not check:\n%s", dir, b.String())
	}
	return a.IR()
}

// fixtureIR is the IR of a copy of a fixture project of this package (fixture.Project), its out root on an empty directory.
func fixtureIR(t testing.TB, dir string) []*ir.Package {
	t.Helper()
	return analyzed(t, fixture.Project(t, dir), map[string]string{"out": t.TempDir()}, true)
}
