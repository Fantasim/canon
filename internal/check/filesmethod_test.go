package check_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// filesMethodTpl is a `@files` let naming a method of its record, and one whose method reads a
// let (E1119 filesRead), checked again on a body edit of the first let's file.
var filesMethodTpl = map[string]string{
	"f/f.canon": "package f\n\nlocal let tag: String = \"t\"\n\nlocal record Row {\n  name: String\n\n" +
		"  fn folder(self) -> String {\n    return name.lower()\n  }\n\n" +
		"  fn leaky(self) -> String {\n    return tag\n  }\n}\n\n" +
		"@files(\"l/{leaky}/{id}.canon\")\nlocal let leaks: table Row = {}\n",
	"f/rows.canon": "package f\n\n@files(\"{folder}/{id}.canon\")\nlocal let rows: table Row = {\n  a { name: \"x\" }\n}\n",
}

// templateIdent is the `{name}` interpolation of path's `@files` template.
func templateIdent(t *testing.T, files []*syntax.File, path, name string) *syntax.IdentExpr {
	t.Helper()
	for _, f := range files {
		if f.Src.Path != path {
			continue
		}
		for _, x := range nodesOf[*syntax.IdentExpr](f) {
			if x.Name == name {
				return x
			}
		}
	}
	t.Fatalf("no {%s} in %s", name, path)
	return nil
}

// wantFilesMethod: Uses records {folder} as the method, Occurrences lists it (API.md E33).
func wantFilesMethod(t *testing.T, prog *check.Program, files []*syntax.File) {
	t.Helper()
	m := declNamed(t, prog, files, declAt{"f/f.canon", "folder", 1})
	if m.Kind() != check.ObjMethod {
		t.Fatalf("folder is a %v, want a method", m.Kind())
	}
	if got := prog.Info.Uses[templateIdent(t, files, "f/rows.canon", "folder")]; got != m {
		t.Errorf("Uses[{folder}] = %v, want the method", got)
	}
	want := []string{"f/f.canon:8:6 decl code folder", "f/rows.canon:3:10 files-var code folder"}
	if got := occText(prog.Occurrences(m)); !slices.Equal(got, want) {
		t.Errorf("Occurrences(folder) =\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// wantLeakyRefused fails unless the bags hold E1119 for {leaky} and the let is broken.
func wantLeakyRefused(t *testing.T, prog *check.Program, files []*syntax.File, bags check.Bags) {
	t.Helper()
	code := diag.E1119.Def().Code
	if !slices.ContainsFunc(bags["f"].Findings(), func(f diag.Finding) bool { return f.Code == code }) {
		t.Errorf("want %s for {leaky}, got %v", code, bags["f"].Findings())
	}
	if leaks := declNamed(t, prog, files, declAt{"f/f.canon", "leaks", 1}); !prog.Info.Broken[leaks] {
		t.Error("the let whose template method reads a let is not broken")
	}
	if rows := declNamed(t, prog, files, declAt{"f/rows.canon", "rows", 1}); prog.Info.Broken[rows] {
		t.Error("the let whose template method reads only its entry is broken")
	}
}

// GRAMMAR.md §8.4, IMPLEMENTATION-PLAN §4.7, DECISIONS 570: `{m}` in Uses, Check and Recheck.
func TestFilesMethodOccurrence(t *testing.T) {
	w := newWorld(t, filesMethodTpl)
	prog, s, bags := w.session()
	wantFilesMethod(t, prog, w.list())
	wantLeakyRefused(t, prog, w.list(), bags)
	nf := w.edit("f/rows.canon", `name: "x"`, `name: "y"`)
	prog, _, bags, ok := w.recheck(s, nf)
	if !ok {
		t.Fatal("a body edit of the let's file is refused by Recheck")
	}
	wantFilesMethod(t, prog, w.list())
	wantLeakyRefused(t, prog, w.list(), bags)
}
