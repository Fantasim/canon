package cgen_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	foreignDir      = "testdata/foreign"
	foreignExpected = "testdata/foreign/expected"
	foreignOwner    = "fcore"
	foreignTypes    = "fapp"
	foreignBaked    = "fbaked"
	foreignCoded    = "fcoded"
)

var foreignIR memo.Memo[[]*ir.Package]

// foreignOutputs are the files each package of testdata/foreign whose emit c is built writes, by package.
func foreignOutputs(t *testing.T) map[string][]ir.File {
	t.Helper()
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	out := map[string][]ir.File{}
	for _, p := range pkgs {
		if p.Name != foreignCoded {
			out[p.Name] = generate(t, subject{p, cEmit(p)})
		}
	}
	return out
}

// CODEGEN.md §8a.5 CS-16, CS-01, CS-08, CS-15, CS-20: another package's enum, @codes enum, record, variant, recursive record and coded id take the owner's names, its header included by relative path; goldens equal.
func TestForeignTypes(t *testing.T) {
	outputs := foreignOutputs(t)
	h := fileOf(t, outputs[foreignTypes], ".gen.h")
	wantLines(t, h,
		"#include \"canon_c.h\"", "#include \"../fcore/fcore.gen.h\"",
		"#define fapp_USUAL_TONE fcore_Tone_blue", "#define fapp_DOT_KIND fcore_ShapeKind_dot",
	)
	for _, member := range []string{
		"    fcore_PointView at;", "    fcore_ShapeView shape;", "    fcore_NodeView head_;", "    canon_list trail;",
		"    fcore_Tone tone;", "    fcore_Element element_;", "    fcore_BadgeId badge;",
	} {
		if !strings.Contains(h, member+"\n") {
			t.Errorf("the view of Pin holds no line %q:\n%s", member, h)
		}
	}
	if strings.Contains(fileOf(t, outputs[foreignOwner], ".gen.h"), "fapp") {
		t.Error("the owner's header names its importer")
	}
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		dir := filepath.Join(foreignExpected, name)
		if *update {
			rewrite(t, dir, outputs[name])
			continue
		}
		for _, f := range outputs[name] {
			golden, err := os.ReadFile(filepath.Join(dir, f.Path))
			if err != nil {
				t.Fatalf("%v (run with -update)", err)
			}
			if !bytes.Equal(f.Content, golden) {
				t.Errorf("%s/%s differs from its golden (run with -update and read the diff)", name, f.Path)
			}
		}
	}
}

// CODEGEN.md §8a.11 CT-07, §8a.5 CS-16: placed as their emits write them, both outputs compile on every row, and as C++.
func TestForeignCompiles(t *testing.T) {
	outputs := foreignOutputs(t)
	uses := map[string]string{}
	for _, name := range []string{foreignTypes, foreignBaked} {
		uses[name+"_use.cpp"] = driver(t, "header_use.cpp", name+"/"+name+".gen.h")
	}
	dir := writeTree(t, outputs, uses)
	for _, row := range slices.Concat(cc.Rows(t), cc.StandardRows(t)) {
		for _, name := range slices.Sorted(maps.Keys(outputs)) {
			cc.Object(t, dir, row, name+"/"+name+".gen.c", "-O2")
		}
	}
	for _, row := range cc.CXXRows(t) {
		for _, use := range slices.Sorted(maps.Keys(uses)) {
			cc.Object(t, dir, row, use)
		}
	}
}

// writeTree writes each package's files into its own directory, as their emits place them, and the named sources at the
// root, in a new directory.
func writeTree(t *testing.T, outputs map[string][]ir.File, sources map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range outputs[name] {
			if err := os.WriteFile(filepath.Join(dir, name, f.Path), f.Content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sources[name]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// CODEGEN.md §8a.2 CL-04, §8a.5 CS-15, CS-16: a ref into another package's coded table is held by entry position, whose code only that package's code table gives, which CS-16 lets no importer address and whose reader (CS-04's pfx_d_<Id>At) is not built (reported gap): ErrUnbuilt, naming it.
func TestForeignRefused(t *testing.T) {
	pkgs := foreignIR.Get(t, "the foreign fixtures' IR", func() []*ir.Package {
		return analyzed(t, foreignDir, map[string]string{"out": t.TempDir()}, true)
	})
	for _, c := range []struct{ name, want string }{{foreignCoded, "fcore.badges"}} {
		name, want := c.name, c.want
		i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == name })
		if i < 0 {
			t.Fatalf("no package %s", name)
		}
		_, err := cgen.Generate(pkgs[i], cEmit(pkgs[i]))
		if !errors.Is(err, cgen.ErrUnbuilt) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want ErrUnbuilt naming %s", name, err, want)
		}
	}
}
