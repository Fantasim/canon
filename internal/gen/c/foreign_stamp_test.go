package cgen_test

import (
	"io/fs"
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

// CODEGEN.md §8a.11 CT-01, §8a.5 CS-15, CS-16, DECISIONS 753 (1): fbaked's values (fcore's record, enum, @codes enum, variant, recursive record, a ref into its baked table) and fcoded's (refs into its coded table, held as codes), read through the getters, Read and the cursors, are DumpValue's, in both header modes.
func TestForeignValuesRead(t *testing.T) {
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	for _, name := range []string{foreignBaked, foreignCoded} {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			t.Run(name+headerNames[header], func(t *testing.T) { foreignRead(t, packageNamed(t, pkgs, name), header) })
		}
	}
}

// CODEGEN.md §8a.2 CL-04, §8a.5 CS-16, §8a.8 CS-34, DECISIONS 754 (2), (3): fbaked holds fcore's @codes Element by its code, its getter casting the code with no read of fcore's arrays, and its table of fcore's Point is keyed by fbaked's own id.
func TestForeignHeldCodes(t *testing.T) {
	h := fileOf(t, foreignOutputs(t)[foreignBaked], ".gen.h")
	for _, bad := range []string{"fcore_Element_Member(", "fcore_Element_ToPosition(", "fcore_PointId"} {
		if strings.Contains(h, bad) {
			t.Errorf("fbaked's header holds %q", bad)
		}
	}
	for _, want := range []string{"typedef enum fbaked_PointId {", "fbaked_Spots_Get(const fbaked_Spots *v, fbaked_PointId id)", "*out = (fcore_Element)(uint8_t)("} {
		if !strings.Contains(h, want) {
			t.Errorf("fbaked's header lacks %q", want)
		}
	}
}

// foreignRead compiles a driver dumping p's values, generated under header, with p's and fcore's .gen.c, and compares its
// output with DumpValue's.
func foreignRead(t *testing.T, p *ir.Package, header ir.CHeader) {
	t.Helper()
	e := *cEmit(p)
	e.CHeader = header
	files, err := cgen.Generate(p, &e)
	if err != nil {
		t.Fatal(err)
	}
	outputs := foreignOutputs(t)
	outputs[p.Name] = files
	values, want := dumped(t, p, &e)
	src := newDumper(p, &e, layoutOf(t, p)).source(p.Name+"/"+p.Name+".gen.h", values)
	dir := writeTree(t, outputs, map[string]string{"dump.c": src})
	for _, row := range hostedC99(t) {
		if got := run(t, dir, row, "dump.c", p.Name+"/"+p.Name+".gen.c", foreignOwner+"/"+foreignOwner+".gen.c"); got != want {
			t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
		}
	}
}

// CODEGEN.md §8a.11 CT-17, §8a.3 CS-04 rules 2 and 4: fcore's Tone reordered, a consumer built against the older fbaked and fcore headers fails to link against a rebuilt fcore (fbaked's Get<V>() and its container-less getters read Tone's stamp object) and against a rebuilt fbaked (its stamps hash Tone's block); built against the new headers it links; at -O2 its object still references Tone's stamp object.
func TestForeignStampLinks(t *testing.T) {
	old := foreignOutputs(t)
	rebuilt := editedOutputs(t, "fcore/fcore.canon", "enum Tone { red, blue }", "enum Tone { blue, red }")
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

// CODEGEN.md §8a.3 CS-04, §8a.11 CT-10, DECISIONS 753 (2): a consumer at -O2 whose getters read only header constants of an own-package value still references the value's stamp object, and fails to link against a .gen.c rebuilt after that value's data changed; built against the new header it links.
func TestOwnStampLinksO2(t *testing.T) {
	old := foreignOutputs(t)
	rebuilt := editedOutputs(t, "fbaked/fbaked.canon", "at: Point { x: 1, y: 2 }", "at: Point { x: 1, y: 3 }")
	oldHome := homeStamp.FindString(fileOf(t, old[foreignBaked], ".gen.h"))
	if oldHome == homeStamp.FindString(fileOf(t, rebuilt[foreignBaked], ".gen.h")) {
		t.Fatalf("home's edit kept its stamp %s", oldHome)
	}
	consumer := map[string]string{"constant.c": driver(t, "constant_consumer.c", foreignBaked+"/"+foreignBaked+".gen.h")}
	oldDir, newDir := writeTree(t, old, consumer), writeTree(t, rebuilt, consumer)
	for _, row := range hostedC99(t) {
		use := cc.Object(t, oldDir, row, "constant.c", "-O2")
		if undefined := cc.UndefinedSymbols(t, use); !slices.Contains(undefined, oldHome) {
			t.Errorf("%s: the -O2 consumer does not reference %s: %v", row.Name, oldHome, undefined)
		}
		p := cc.Object(t, oldDir, row, foreignOwner+"/"+foreignOwner+".gen.c", "-O2")
		newQ := cc.Object(t, newDir, row, foreignBaked+"/"+foreignBaked+".gen.c", "-O2")
		if out, err := link(t, row, use, newQ, p); err == nil || !strings.Contains(out, oldHome) {
			t.Errorf("%s: the old header against a rebuilt fbaked links (%v) without naming %s:\n%s", row.Name, err, oldHome, out)
		}
		if out, err := link(t, row, cc.Object(t, newDir, row, "constant.c", "-O2"), newQ, p); err != nil {
			t.Errorf("%s: the new header against the rebuilt fbaked: %v\n%s", row.Name, err, out)
		}
	}
}

// editedOutputs are the foreign fixture's outputs with old replaced by edit in the file at path.
func editedOutputs(t *testing.T, path, old, edit string) map[string][]ir.File {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir(foreignDir, func(src string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() || filepath.Ext(src) != ".canon" {
			return err
		}
		f, err := filepath.Rel(foreignDir, src)
		if err != nil {
			return err
		}
		text, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if filepath.ToSlash(f) == path {
			text = []byte(strings.Replace(string(text), old, edit, 1))
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, f), text, 0o644)
	})
	if err != nil {
		t.Fatal(err)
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
