package cgen_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// The lines a header redeclares another package's stamp object with, and the ones it includes a header with.
var (
	redeclared = regexp.MustCompile(`(?m)^extern const unsigned char ([A-Za-z0-9_]+_d_[A-Za-z0-9_]+_L[0-9a-f]{16});$`)
	included   = regexp.MustCompile(`(?m)^#include "([^"]+\.gen\.h)"$`)
)

// copyOut is one emit c's output: its package, emit and CopyOf view, its files, and its directory from the project's.
type copyOut struct {
	p     *ir.Package
	e     *ir.Emit
	view  *ir.Package
	files []ir.File
	rel   string
}

// CODEGEN.md §2.1, §2.8, §8a.3 CS-04 rule 4, DECISIONS 754 (1): each copy of q under roots a and b, generated through its CopyOf view, redeclares exactly the stamp objects the headers of p's and r's copies under its own root declare, and links with their objects.
func TestForeignCopies(t *testing.T) {
	foreignChecks(t, copyOuts(t, "testdata/copies"), 2)
}

// CODEGEN.md §2.8, §8a.3 CS-04 rule 4, §8a.5 CS-16, DECISIONS 754 (1), (2): q names p's record, which names r's enums: every stamp q redeclares is in the header it includes, byte for byte; q's table of p's record is keyed by q's id; all link.
func TestForeignChain(t *testing.T) {
	outs := copyOuts(t, "testdata/chain")
	foreignChecks(t, outs, 1)
	q := outs[slices.IndexFunc(outs, func(o copyOut) bool { return o.p.Name == "q" })]
	h := fileOf(t, q.files, ".gen.h")
	for _, want := range []string{"typedef enum q_TintId {", "q_Tints_Get(const q_Tints *v, q_TintId id)", "q_TintId q_Tints_GetId("} {
		if !strings.Contains(h, want) {
			t.Errorf("q's table of p's Tint is not keyed by q's id: no %q", want)
		}
	}
}

// foreignChecks checks each output's redeclared stamps against the headers it includes and links each root's
// outputs, the importers having at least copies outputs with stamps to check.
func foreignChecks(t *testing.T, outs []copyOut, copies int) {
	t.Helper()
	checked := 0
	for _, o := range outs {
		n := redeclaredOK(t, o, outs)
		if n > 0 {
			checked++
		}
	}
	if checked < copies {
		t.Fatalf("%d outputs redeclare another package's stamp, want %d", checked, copies)
	}
	dir := t.TempDir()
	for _, o := range outs {
		writeOut(t, filepath.Join(dir, o.rel), o.files, nil)
	}
	for _, o := range outs {
		linkCopy(t, dir, o, outs)
	}
}

// redeclaredOK checks that every stamp object o's header redeclares is declared, by the same line, in a header o includes
// (transitively), and returns how many there were.
func redeclaredOK(t *testing.T, o copyOut, outs []copyOut) int {
	t.Helper()
	h := fileOf(t, o.files, ".gen.h")
	reached := includedHeaders(t, o, outs, map[string]bool{})
	n := 0
	for _, m := range redeclared.FindAllStringSubmatch(h, -1) {
		if strings.Contains(fileOf(t, o.files, ".gen.c"), m[1]+" = ") {
			continue // its own
		}
		n++
		if !slices.ContainsFunc(reached, func(other string) bool { return strings.Contains(other, m[0]+"\n") }) {
			t.Errorf("%s (%s) redeclares %s, which no header it includes declares", o.p.Name, o.rel, m[1])
		}
	}
	return n
}

// includedHeaders are the texts of the generated headers o's header includes, transitively.
func includedHeaders(t *testing.T, o copyOut, outs []copyOut, seen map[string]bool) []string {
	t.Helper()
	var out []string
	for _, m := range included.FindAllStringSubmatch(fileOf(t, o.files, ".gen.h"), -1) {
		at := path.Dir(path.Join(o.rel, m[1]))
		i := slices.IndexFunc(outs, func(x copyOut) bool { return x.rel == at })
		if i < 0 || seen[at] {
			continue
		}
		seen[at] = true
		out = append(append(out, fileOf(t, outs[i].files, ".gen.h")), includedHeaders(t, outs[i], outs, seen)...)
	}
	return out
}

// linkCopy links a program acquiring every value of o with o's object and those of the packages under its root.
func linkCopy(t *testing.T, dir string, o copyOut, outs []copyOut) {
	t.Helper()
	pl := ir.PlanCNames(o.view, o.e)
	last := o.p.Name[strings.LastIndex(o.p.Name, ".")+1:]
	var calls strings.Builder
	for _, v := range o.p.Values {
		fmt.Fprintf(&calls, "    (void)%s();\n", pl.Acquire(v))
	}
	main := fmt.Sprintf("#include \"%s.gen.h\"\n\nint main(void) {\n%s    return 0;\n}\n", last, calls.String())
	if err := os.WriteFile(filepath.Join(dir, o.rel, "main.c"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, row := range hostedC99(t) {
		objs := []string{cc.Object(t, dir, row, o.rel+"/main.c", "-O2")}
		for _, x := range outs {
			if path.Dir(x.rel) == path.Dir(o.rel) {
				xl := x.p.Name[strings.LastIndex(x.p.Name, ".")+1:]
				objs = append(objs, cc.Object(t, dir, row, x.rel+"/"+xl+".gen.c", "-O2"))
			}
		}
		if out, err := link(t, row, objs...); err != nil {
			t.Errorf("%s: %s (%s) does not link: %v\n%s", row.Name, o.p.Name, o.rel, err, out)
		}
	}
}

// writeOut writes files into dir.
func writeOut(t *testing.T, dir string, files []ir.File, _ map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// copyOuts generates every emit c of the project at dir through its CopyOf view, as build calls the generator.
func copyOuts(t *testing.T, dir string) []copyOut {
	t.Helper()
	dir = fixture.Project(t, dir)
	pkgs := analyzed(t, dir, nil, true)
	proj := loadProject(t, dir)
	var out []copyOut
	for _, p := range pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetC {
				out = append(out, copyOutOf(t, proj, dir, p, e))
			}
		}
	}
	return out
}

// copyOutOf is emit e of p generated through its CopyOf view, its directory taken from the project's at abs.
func copyOutOf(t *testing.T, proj *project.Project, abs string, p *ir.Package, e *ir.Emit) copyOut {
	t.Helper()
	view := ir.CopyOf(proj, p, e)
	files, err := cgen.Generate(view, e)
	if err != nil {
		t.Fatalf("%s (%s): %v", p.Name, e.Dir, err)
	}
	rel := e.Dir
	if filepath.IsAbs(rel) {
		if rel, err = filepath.Rel(abs, rel); err != nil {
			t.Fatal(err)
		}
	}
	return copyOut{p, e, view, files, filepath.ToSlash(rel)}
}

// loadProject is the project.canon of dir.
func loadProject(t *testing.T, dir string) *project.Project {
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
	return proj
}
