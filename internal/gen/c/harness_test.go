package cgen_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	fixtureDir   = "testdata/types"
	examplesDir  = "../../../examples"
	exampleReads = "_fixtures"
	goldenDir    = "testdata/golden"
	exampleOut   = "out/c/"
)

// readRoots are the roots the examples read, each on its fixture (examples/_fixtures/README.md).
var readRoots = []string{"resource", "client"}

// typesExamples are the examples C accepts (ADR-0030 §7.5) that hold no export fn, which types mode refuses (E8014), each generated under a types-mode emit c of its own (CODEGEN.md §8a.1).
var typesExamples = []string{"features.ids", "resource.vocab"}

var fixtureIR, exampleIR memo.Memo[[]*ir.Package]

// subject is a package and the emit c it is generated for.
type subject struct {
	p *ir.Package
	e *ir.Emit
}

// subjects are the fixture packages under their own emit c, then the types examples under a types emit.
func subjects(t *testing.T) []subject {
	t.Helper()
	var out []subject
	for _, p := range fixturePackages(t) {
		if e := cEmit(p); e != nil {
			out = append(out, subject{p, e})
		}
	}
	for _, p := range bakedPackages(t) {
		out = append(out, subject{p, cEmit(p)})
	}
	for _, p := range exampleIR.Get(t, "the examples' IR", func() []*ir.Package {
		dir := fixture.Project(t, examplesDir)
		return analyzed(t, dir, exampleRoots(t, dir), false)
	}) {
		if slices.Contains(typesExamples, p.Name) {
			e := &ir.Emit{Target: ir.TargetC, Mode: ir.ModeTypes, CPrefix: check.DefaultCPrefix(p.Name), Dir: exampleOut + p.Name}
			out = append(out, subject{p, e})
		}
	}
	if want := len(typesExamples) + len(fixtureNames) + len(bakedNames); len(out) != want {
		t.Fatalf("%d subjects, want %d", len(out), want)
	}
	return out
}

// fixtureNames are the packages of testdata/types.
var fixtureNames = []string{"consts", "defines", "enums", "ids"}

// bakedNames are the packages of testdata/baked, each under its baked emit c (CODEGEN.md §8a.5): §8a.10's sample is shop.
var bakedNames = []string{"basic", "cells", "defs", "dep", "rec", "shop"}

func fixturePackages(t *testing.T) []*ir.Package {
	t.Helper()
	return fixtureIR.Get(t, "the fixtures' IR", func() []*ir.Package {
		return analyzed(t, fixtureDir, map[string]string{"out": t.TempDir()}, true)
	})
}

func fixturePackage(t *testing.T, name string) *ir.Package {
	t.Helper()
	for _, p := range fixturePackages(t) {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no fixture package %s", name)
	return nil
}

// cEmit is p's emit c, nil without one.
func cEmit(p *ir.Package) *ir.Emit {
	for _, e := range p.Emits {
		if e.Target == ir.TargetC {
			return e
		}
	}
	return nil
}

// exampleRoots maps every root project.canon declares in dir, a copy of examples/, to its fixture there or an empty directory.
func exampleRoots(t *testing.T, dir string) map[string]string {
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
			out[r.Name] = filepath.Join(dir, exampleReads, r.Name)
		} else if err = os.MkdirAll(out[r.Name], 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// analyzed is stage E over the project at dir, a copy of it when dir is the package's own (fixture.Project); strict, it must check without error.
func analyzed(t *testing.T, dir string, roots map[string]string, strict bool) []*ir.Package {
	t.Helper()
	proj, err := build.Open(build.OS(), fixture.Project(t, dir), build.Options{Roots: roots})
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

// generate runs the generator twice: the same files, byte for byte (CODEGEN.md §2.7, §8a.2 CL-21).
func generate(t *testing.T, s subject) []ir.File {
	t.Helper()
	first, err := cgen.Generate(s.p, s.e)
	if err != nil {
		t.Fatalf("%s: %v", s.p.Name, err)
	}
	again, err := cgen.Generate(s.p, s.e)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(again) {
		t.Fatalf("%d files, then %d", len(first), len(again))
	}
	for i, f := range first {
		if f.Path != again[i].Path || !bytes.Equal(f.Content, again[i].Content) {
			t.Errorf("%s differs between two runs", f.Path)
		}
	}
	return first
}

// fileOf is the content of the generated file whose path ends in suffix.
func fileOf(t *testing.T, files []ir.File, suffix string) string {
	t.Helper()
	for _, f := range files {
		if strings.HasSuffix(f.Path, suffix) {
			return string(f.Content)
		}
	}
	t.Fatalf("no generated file ends in %s", suffix)
	return ""
}
