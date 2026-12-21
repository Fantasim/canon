package cgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// The stamps CT-17's cross-package cases follow: fcore's Tone type stamp object, fbaked's home value stamp object and its
// container-less favourite's stamped getter.
var (
	toneStamp      = regexp.MustCompile(`fcore_d_Tone_L[0-9a-f]{16}`)
	homeStamp      = regexp.MustCompile(`fbaked_d_Home_L[0-9a-f]{16}`)
	favouriteStamp = regexp.MustCompile(`fbaked_d_GetFavourite_L[0-9a-f]{16}`)
)

// CODEGEN.md §8a.11 CT-01, §8a.5 CS-16, CS-15: fbaked's values, holding fcore's record, enum, @codes enum, variant and a ref into fcore's baked table, read through the getters, Read and the cursors, are DumpValue's, in both header modes.
func TestForeignValuesRead(t *testing.T) {
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	p := packageNamed(t, pkgs, foreignBaked)
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		t.Run(strings.TrimPrefix(headerNames[header], "/"), func(t *testing.T) {
			e := *cEmit(p)
			e.CHeader = header
			files, err := cgen.Generate(p, &e)
			if err != nil {
				t.Fatal(err)
			}
			outputs := foreignOutputs(t)
			outputs[foreignBaked] = files
			values, want := dumped(t, p, &e)
			src := newDumper(p, &e, layoutOf(t, p)).source(foreignBaked+"/"+foreignBaked+".gen.h", values)
			dir := writeTree(t, outputs, map[string]string{"dump.c": src})
			for _, row := range hostedC99(t) {
				if got := run(t, dir, row, "dump.c", foreignBaked+"/"+foreignBaked+".gen.c", foreignOwner+"/"+foreignOwner+".gen.c"); got != want {
					t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
				}
			}
		})
	}
}

// CODEGEN.md §8a.11 CT-17, §8a.3 CS-04 rules 2 and 4: fcore's Tone reordered, a consumer built against the older fbaked and fcore headers fails to link against a rebuilt fcore (fbaked's Get<V>() and its container-less getters read Tone's stamp object) and against a rebuilt fbaked (its stamps hash Tone's block); built against the new headers it links; at -O2 its object still references Tone's stamp object.
func TestForeignStampLinks(t *testing.T) {
	old := foreignOutputs(t)
	rebuilt := reorderedOutputs(t)
	oldTone, newTone := toneStamp.FindString(fileOf(t, old[foreignOwner], ".gen.h")), toneStamp.FindString(fileOf(t, rebuilt[foreignOwner], ".gen.h"))
	oldHome, oldFavourite := homeStamp.FindString(fileOf(t, old[foreignBaked], ".gen.h")), favouriteStamp.FindString(fileOf(t, old[foreignBaked], ".gen.h"))
	if oldTone == newTone || oldHome == homeStamp.FindString(fileOf(t, rebuilt[foreignBaked], ".gen.h")) || oldFavourite == favouriteStamp.FindString(fileOf(t, rebuilt[foreignBaked], ".gen.h")) {
		t.Fatalf("reordering Tone moved no stamp: Tone %s, home %s, favourite %s", oldTone, oldHome, oldFavourite)
	}
	consumer := map[string]string{"consumer.c": driver(t, "foreign_consumer.c", foreignBaked+"/"+foreignBaked+".gen.h")}
	oldDir, newDir := writeTree(t, old, consumer), writeTree(t, rebuilt, consumer)
	for _, row := range hostedC99(t) {
		objs := func(dir string) (string, string, string) {
			return cc.Object(t, dir, row, "consumer.c", "-O2"), cc.Object(t, dir, row, foreignBaked+"/"+foreignBaked+".gen.c", "-O2"),
				cc.Object(t, dir, row, foreignOwner+"/"+foreignOwner+".gen.c", "-O2")
		}
		use, q, p := objs(oldDir)
		newUse, newQ, newP := objs(newDir)
		undefined := cc.UndefinedSymbols(t, use)
		for _, want := range []string{oldTone, oldFavourite} {
			if !slices.Contains(undefined, want) {
				t.Errorf("%s: the -O2 consumer does not reference %s: %v", row.Name, want, undefined)
			}
		}
		for _, c := range []struct {
			name, missing string
			objs          []string
		}{
			{"the old headers and objects", "", []string{use, q, p}},
			{"the new headers and objects", "", []string{newUse, newQ, newP}},
			{"the old headers against a rebuilt fcore", oldTone, []string{use, q, newP}},
			{"the old headers against a rebuilt fbaked and fcore", oldFavourite, []string{use, newQ, newP}},
		} {
			out, err := link(t, row, c.objs...)
			switch {
			case c.missing == "" && err != nil:
				t.Errorf("%s: %s fail to link: %v\n%s", row.Name, c.name, err, out)
			case c.missing != "" && (err == nil || !strings.Contains(out, c.missing)):
				t.Errorf("%s: %s link (%v) without naming %s:\n%s", row.Name, c.name, err, c.missing, out)
			}
		}
	}
}

// reorderedOutputs are the foreign fixture's outputs with fcore's Tone members reordered.
func reorderedOutputs(t *testing.T) map[string][]ir.File {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"project.canon", "fcore/fcore.canon", "fapp/fapp.canon", "fbaked/fbaked.canon", "fref/fref.canon", "fcoded/fcoded.canon"} {
		text, err := os.ReadFile(filepath.Join(foreignDir, f))
		if err != nil {
			t.Fatal(err)
		}
		text = []byte(strings.Replace(string(text), "enum Tone { red, blue }", "enum Tone { blue, red }", 1))
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), text, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := map[string][]ir.File{}
	for _, p := range analyzed(t, dir, map[string]string{"out": t.TempDir()}, true) {
		if p.Name == foreignOwner || p.Name == foreignBaked {
			out[p.Name] = generate(t, subject{p, cEmit(p)})
		}
	}
	return out
}

// packageNamed is the package of pkgs named name.
func packageNamed(t *testing.T, pkgs []*ir.Package, name string) *ir.Package {
	t.Helper()
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("no package %s", name)
	}
	return pkgs[i]
}
