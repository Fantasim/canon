package tsgen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// driverHeapMB is the heap the alloc mode's run is allowed, in megabytes.
const driverHeapMB = 256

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
			modules = append(modules, writeOutputs(t, filepath.Join(src, nw.name), nw.w.generate(t))...)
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
	checkAll(t, worldSubjects(t, tc, exampleWorlds(t)))
}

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

// TestBinDriverModes is ADR-0028 §9.6 Decision 1's two other modes, each run once: `walk` reads every row of a file and prints nothing, and `alloc` opens the first file as a warm-up, prints its heap after its `OK`, then each file's status, here the verdict binwire gives (ADR-0028 §9.5).
func TestBinDriverModes(t *testing.T) {
	tc := tsc.Find(t)
	var vec *driverSubject
	for _, s := range dirSubjects(t, tc, binVectorsDir, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }) {
		if s.p.Name == "vec" {
			vec = s
		}
	}
	good := []driverFile{{"statuses.good", valueNamed(vec, "statuses"), vec.files["statuses"]}, {"cells.good", valueNamed(vec, "cells"), vec.files["cells"]}}
	_, reqs, want := vec.write(t, good)
	cmd := vec.command(driverWalk)
	var in, out bytes.Buffer
	for _, r := range reqs {
		in.WriteString(r.Value + " " + r.Path + "\n")
	}
	cmd.Stdin, cmd.Stdout = &in, &out
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("walk: %v, printed %q", err, out.String())
	}
	got, err := bindiff.Run(vec.command(driverAlloc, "--max-old-space-size="+strconv.Itoa(driverHeapMB)), reqs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got[0].Dump, "heap ") || got[1].Text() != "OK\n" || got[0].OK != want[0].OK {
		t.Fatalf("alloc: %q then %q, want a heap line after the first OK and the second's status", got[0].Text(), got[1].Text())
	}
}

// valueNamed is the value of s's package named name.
func valueNamed(s *driverSubject, name string) *ir.Value {
	for _, v := range s.p.Values {
		if v.Name == name {
			return v
		}
	}
	return nil
}
