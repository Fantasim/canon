package ir_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
)

// goPlanProjects are Canon projects whose data-mode emits hold each form a data reader reads, at each position (gen/go's differential), and its refs across files, own and another package's (gen/go's reader tests).
var goPlanProjects = []string{"../gen/go/testdata/bindata/diff/src", "../gen/go/testdata/binread/src"}

// TestGoNamePlanMatchesBuiltProjects is decisions 194 and 203 (CODEGEN.md §3.5; ADR-0028 §7) on whole projects, through the build's own IR: the plan of every go emit holds exactly the names gen/go writes, its imports with them.
func TestGoNamePlanMatchesBuiltProjects(t *testing.T) {
	for _, src := range goPlanProjects {
		if compareProject(t, src) == 0 {
			t.Errorf("%s holds no data-mode go emit", src)
		}
	}
}

// compareProject is compareModes over every go emit of the project in src; it is how many are data mode.
func compareProject(t *testing.T, src string) int {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	data := 0
	for _, p := range analyzed(t, dir) {
		for _, e := range p.Emits {
			if e.Target != ir.TargetGo {
				continue
			}
			compareModes(t, p, e)
			if e.Mode == ir.ModeData {
				data++
			}
		}
	}
	return data
}

// analyzed is the IR of the project in dir.
func analyzed(t *testing.T, dir string) []*ir.Package {
	t.Helper()
	pr, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	an, err := pr.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return an.IR()
}
