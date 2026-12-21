package cppgen_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	canonbuild "github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	// bkExamples is examples/, relative to this package.
	bkExamples = "../../../examples"
	// bkFixtureDir is the directory of examples/ holding the read roots' fixtures (examples/_fixtures/README.md).
	bkFixtureDir = "_fixtures"
)

// bkReadRoots are the roots the examples read, each on its fixture; every other root is an empty directory.
var bkReadRoots = []string{"resource", "client"}

// bkExampleIR is stage E over examples/, built once per process.
var bkExampleIR memo.Memo[[]*ir.Package]

// bkExamplePackages is stage E over every package of examples/, its read roots on their fixtures and every other root on an empty directory: nothing is written.
func bkExamplePackages(t *testing.T) []*ir.Package {
	t.Helper()
	return bkExampleIR.Get(t, "the examples' IR", func() []*ir.Package {
		abs, err := filepath.Abs(bkExamples)
		if err != nil {
			t.Fatal(err)
		}
		proj, err := canonbuild.Open(canonbuild.OS(), filepath.ToSlash(abs), canonbuild.Options{Roots: bkRoots(t)})
		if err != nil {
			t.Fatal(err)
		}
		an, err := proj.Analyze(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return an.IR()
	})
}

// bkRoots maps every root examples/project.canon declares to its fixture, or to an empty directory under objectDir, which lives until the process ends.
func bkRoots(t *testing.T) map[string]string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(bkExamples, project.FileName))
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
	empty, err := os.MkdirTemp(objectDir, "bk-roots-")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range proj.Roots {
		if slices.Contains(bkReadRoots, r.Name) {
			out[r.Name], err = filepath.Abs(filepath.Join(bkExamples, bkFixtureDir, r.Name))
		} else {
			out[r.Name] = filepath.Join(empty, r.Name)
			err = os.MkdirAll(out[r.Name], 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}
