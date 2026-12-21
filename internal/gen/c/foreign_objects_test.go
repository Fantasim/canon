package cgen_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
)

// foreignBakedNames are the foreign fixture's baked packages: the owner and its two importers.
var foreignBakedNames = []string{foreignOwner, foreignBaked, foreignCoded}

// CODEGEN.md §8a.11 CT-09, §8a.8 CS-34, DECISIONS 754 (3): the foreign fixture's baked objects hold no data section, data relocation or allocation, and their undefined symbols are CS-34's and the stamp objects of the packages they import, in both header modes; the importers' drivers link with the owner's object.
func TestForeignNoAlloc(t *testing.T) {
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	for _, name := range foreignBakedNames {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			t.Run(name+headerNames[header], func(t *testing.T) {
				p := packageNamed(t, pkgs, name)
				e := *cEmit(p)
				e.CHeader = header
				files, err := cgen.Generate(p, &e)
				if err != nil {
					t.Fatal(err)
				}
				outputs := foreignOutputs(t)
				outputs[name] = files
				values, want := dumped(t, p, &e)
				src := newDumper(p, &e, layoutOf(t, p)).source(name+"/"+name+".gen.h", values)
				dir := writeTree(t, outputs, map[string]string{"dump.c": src})
				var others []string
				if name != foreignOwner {
					others = []string{foreignOwner + "/" + foreignOwner + ".gen.c"}
				}
				noAllocChecks(t, noAllocCase{p, files, dir, name + "/" + name + ".gen.c", others, want})
			})
		}
	}
}

// CODEGEN.md §8a.11 CT-16, DECISIONS 750 (1), 754 (3): the foreign fixture's out-of-line getters hold no loop and call nothing of another package.
func TestForeignGetterObjects(t *testing.T) {
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	for _, name := range foreignBakedNames {
		t.Run(name, func(t *testing.T) {
			p := packageNamed(t, pkgs, name)
			files := genWith(t, p, ir.CHeaderStable)
			outputs := foreignOutputs(t)
			outputs[name] = files
			getterObjectChecks(t, files, writeTree(t, outputs, nil), name+"/"+name+".gen.c")
		})
	}
}

// CODEGEN.md §8a.3 CS-04 rule 1: an owner's output never depends on its importers: fcore generated from a project without them is byte-identical.
func TestForeignOwnerAlone(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"project.canon", "fcore/fcore.canon"} {
		text, err := os.ReadFile(filepath.Join(foreignDir, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), text, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	alone := analyzed(t, dir, map[string]string{"out": t.TempDir()}, true)
	i := slices.IndexFunc(alone, func(p *ir.Package) bool { return p.Name == foreignOwner })
	if i < 0 {
		t.Fatal("no fcore alone")
	}
	got, want := generate(t, subject{alone[i], cEmit(alone[i])}), foreignOutputs(t)[foreignOwner]
	if len(got) != len(want) {
		t.Fatalf("%d files alone, %d with importers", len(got), len(want))
	}
	for j := range got {
		if got[j].Path != want[j].Path || string(got[j].Content) != string(want[j].Content) {
			t.Errorf("%s differs with and without importers", got[j].Path)
		}
	}
}
