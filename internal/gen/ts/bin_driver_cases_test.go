package tsgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// The projects binwire's own tests read, besides the vectors (ADR-0028 §9.8).
var driverDirs = []string{"../../binwire/testdata/fixtures", "../../binwire/testdata/members", "../../binwire/testdata/nonearg", "../../binwire/testdata/verdict"}

// driverExamples are the examples that hold a data-mode ts emit and an emit bin.
var driverExamples = []string{"features.ts", "features.refdep"}

// TestBinDriverFixtures is ADR-0028 §9.6 over binwire's fixture projects (recursive records, in-record dependent values, type functions, coded tables, package functions, wide integers): the driver of each package's module equals binwire.Verdict in TypeScript mode on the file gen/bin writes for each value a data emit can select, on its directed hostile set and on 64 mutants of it.
func TestBinDriverFixtures(t *testing.T) {
	tc := tsc.Find(t)
	for _, dir := range driverDirs {
		checkAll(t, dirSubjects(t, tc, dir, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }))
	}
}

// namedWorld is a built world and the name of the directory its modules are written in.
type namedWorld struct {
	name string
	w    *world
}

// worldSubjects builds the driver of every data emit of each world that holds a value gen/bin writes a file for, the modules of the worlds written under one directory and compiled once.
func worldSubjects(t *testing.T, tc tsc.Toolchain, worlds []namedWorld, plant ...driverPlant) []*driverSubject {
	t.Helper()
	src := t.TempDir()
	var plans []driverPlan
	var modules []string
	for _, nw := range worlds {
		more := driverWorldPlans(t, nw.w, nw.name)
		if len(more) > 0 {
			outs := nw.w.generate(t)
			for i := range outs {
				outs[i].Content = plantOf(plant).applyTo(t, outs[i].Content)
			}
			modules = append(modules, writeOutputs(t, filepath.Join(src, nw.name), outs)...)
			plans = append(plans, more...)
		}
	}
	if len(plans) == 0 {
		t.Fatal("no data-mode case")
	}
	for i := range plans {
		plans[i].plant = plantOf(plant)
	}
	return subjectsOf(t, tc, src, plans, modules...)
}

// TestBinDriverExamples is ADR-0028 §9.6 over the examples whose package has a data-mode ts emit and an emit bin: the driver of the emit's module equals binwire.Verdict in TypeScript mode on the file gen/bin writes, its hostile set and its mutants.
func TestBinDriverExamples(t *testing.T) {
	tc := tsc.Find(t)
	t.Logf("left out: %s", driverExcluded)
	checkAll(t, worldSubjects(t, tc, exampleWorlds(t)))
}

// driverExcluded names the example with a data-mode ts emit and an emit bin that is not driven here, and why: features.copies has two roots and imports features.copies.base, whose module sits at another root (CODEGEN.md §2.8), so its modules would need the cross-root paths of two projects; the held set and the import paths of a copy are driven by testdata/ts/foreign_data and coded_foreign (TestBinDriverCases).
const driverExcluded = "features.copies (two roots, an import at another root: driven through testdata/ts/foreign_data)"

// exampleWorlds are the worlds of driverExamples, each built from its one source.
func exampleWorlds(t *testing.T) []namedWorld {
	t.Helper()
	var worlds []namedWorld
	for _, name := range driverExamples {
		file := strings.ReplaceAll(name, ".", "/")
		data, err := os.ReadFile(filepath.Join(examplesDir, file, filepath.Base(file)+canonExt))
		if err != nil {
			t.Fatal(err)
		}
		worlds = append(worlds, namedWorld{name, buildWorld(t, []txtar.File{{Name: file + "/" + filepath.Base(file) + canonExt, Data: data}})})
	}
	return worlds
}

// TestBinDriverCases is ADR-0028 §9.6 over every case of testdata/ts and testdata/bindriver with a data-mode emit and an emit bin: the driver of each data emit's module, its copy of the package as ir.CopyOf narrows it and the held set of its copy, equals binwire.Verdict in TypeScript mode on each file gen/bin writes, its hostile set and its mutants.
func TestBinDriverCases(t *testing.T) {
	tc := tsc.Find(t)
	var worlds []namedWorld
	for _, glob := range []string{"testdata/ts/*.txtar", "testdata/bindriver/*.txtar"} {
		paths, err := filepath.Glob(glob)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range paths {
			loaded, err := golden.Load(f, golden.Expected(generatedTS))
			if err != nil {
				t.Fatal(err)
			}
			worlds = append(worlds, namedWorld{filepath.Base(f), buildWorld(t, loaded[0].Archive.Files)})
		}
	}
	checkAll(t, worldSubjects(t, tc, worlds))
}

// driverWorldPlans are the plans of every data emit of w that holds a value gen/bin writes a file for, its directory under the case's own.
func driverWorldPlans(t *testing.T, w *world, name string) []driverPlan {
	t.Helper()
	var plans []driverPlan
	for _, p := range w.pkgs {
		files := binFiles(t, w, p)
		for _, e := range p.Emits {
			if e.Target != ir.TargetTS || e.Mode != ir.ModeData || len(files) == 0 {
				continue
			}
			own := *e
			own.Dir = filepath.ToSlash(filepath.Join(name, e.Dir))
			plans = append(plans, driverPlan{cp: ir.CopyOf(w.proj, p, e), p: p, pkgs: w.pkgs, e: &own, files: files})
		}
	}
	return plans
}
