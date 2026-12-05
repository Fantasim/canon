package render_test

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/views/control"
	"github.com/fantasim/canonlang/internal/views/render"
)

const (
	lawRoot   = "/law"
	defPkg    = "a"
	defLet    = "ids"
	projectIn = "project demo {\n  canon: \"0.2\"\n}\n"
	sourceIn  = "package a\n\nlet ids = load.defines(\"defs.h\")\n\nview ids {\n  title \"T {id}\"\n}\n"
	headerIn  = "#define ONE 1\n#define TWO 2\n"
	manyDecls = 500
	growth    = 4
	maxGrowth = 2
)

// absFS is an in-memory project whose names are absolute.
type absFS struct{ fstest.MapFS }

func (f absFS) rel(n string) string {
	if n == "/" {
		return "."
	}
	return strings.TrimPrefix(path.Clean(n), "/")
}

func (f absFS) ReadFile(n string) ([]byte, error)       { return f.MapFS.ReadFile(f.rel(n)) }
func (f absFS) Stat(n string) (fs.FileInfo, error)      { return f.MapFS.Stat(f.rel(n)) }
func (f absFS) ReadDir(n string) ([]fs.DirEntry, error) { return f.MapFS.ReadDir(f.rel(n)) }

// fake is a declaration the program never resolved: only its kind and name are real.
type fake struct {
	check.Object
	kind  check.ObjKind
	name  string
	calls *int
}

func (f fake) Kind() check.ObjKind { return f.kind }

func (f fake) Name() string {
	if f.calls != nil {
		*f.calls++
	}
	return f.name
}

// defineProgram analyzes the one-define project and returns its program and the define's entry.
func defineProgram(t *testing.T) (*check.Program, *value.Record) {
	t.Helper()
	fsys := absFS{fstest.MapFS{
		"law/project.canon": {Data: []byte(projectIn)},
		"law/a/a.canon":     {Data: []byte(sourceIn)},
		"law/a/defs.h":      {Data: []byte(headerIn)},
	}}
	p, err := build.Open(fsys, lawRoot, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	coll := &types.Collection{Kind: types.CollDefines, Pkg: defPkg, Name: defLet, Elem: types.DefineType}
	return a.Program(), &value.Record{T: types.DefineType, Ident: &value.Identity{Coll: coll}}
}

// head is the title view's package and prefix of the define entry e, via Head.
func head(prog *check.Program, e *value.Record) (render.Described, bool) {
	r := render.New(context.Background(), render.Input{Program: prog, Index: control.NewIndex(prog, "")})
	return r.Head(e, syntax.KindViewTitle)
}

// VIEWMODEL.md G7: a non-let and a view-less let of the name, either side of the let with a view, are passed over.
func TestDefineViewIndex(t *testing.T) {
	prog, e := defineProgram(t)
	want, ok := head(prog, e)
	if !ok || len(want.Prefix) != 1 || want.Prefix[0] != defLet || want.View.Pkg != defPkg {
		t.Fatalf("baseline Head = %+v, %v; want the view of let %s", want, ok, defLet)
	}
	pkg := prog.Packages[0]
	for _, p := range prog.Packages {
		if p.Path == defPkg {
			pkg = p
		}
	}
	pkg.Decls = append([]check.Object{
		fake{kind: check.ObjConst, name: defLet},
		fake{kind: check.ObjLet, name: defLet},
	}, pkg.Decls...)
	pkg.Decls = append(pkg.Decls, fake{kind: check.ObjLet, name: defLet})
	got, ok := head(prog, e)
	if !ok || got.View.Decl != want.View.Decl || got.Prefix[0] != want.Prefix[0] {
		t.Errorf("Head with passed-over declarations = %+v, %v; want %+v", got, ok, want)
	}
}

// VIEWMODEL.md G7: Name() calls per define entry stay constant as entries and declarations grow together.
func TestDefineViewScansOnce(t *testing.T) {
	perEntry := func(n int) float64 {
		calls := 0
		decls := make([]check.Object, n)
		for i := range decls {
			decls[i] = fake{kind: check.ObjLet, name: fmt.Sprintf("let%d", i), calls: &calls}
		}
		prog := &check.Program{Info: &check.Info{}, Packages: []*check.Package{{Path: defPkg, Decls: decls}}}
		coll := &types.Collection{Kind: types.CollDefines, Pkg: defPkg, Name: defLet, Elem: types.DefineType}
		r := render.New(context.Background(), render.Input{Program: prog, Index: control.NewIndex(prog, "")})
		for i := 0; i < n; i++ {
			e := &value.Record{T: types.DefineType, Ident: &value.Identity{Coll: coll}}
			r.Head(e, syntax.KindViewTitle)
		}
		return float64(calls) / float64(n)
	}
	small, large := perEntry(manyDecls), perEntry(growth*manyDecls)
	if large > maxGrowth*small {
		t.Errorf("Name() calls per entry: %.2f at %d entries, %.2f at %d: the lookup scans per entry", small, manyDecls, large, growth*manyDecls)
	}
}
