package check_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const coalesceNoneCase = "testdata/accept/coalesce_none.txtar"

// TYPES.md §5.1, §6.5, §7.1, DECISIONS 657: without an expected type, `a ?? none` and `a?.b ?? none` are T?, as is `a ?? b` with b: T?; a literal right operand is still checked against T, so `u ?? 3` with u: UInt8? stays UInt8 (a pin: typing `3` by synthesis would make it Int).
func TestCoalesceNoneTypes(t *testing.T) {
	f, info := checkAcceptCase(t, coalesceNoneCase)
	for _, want := range []struct{ let, expr, typ string }{
		{"x", "a ?? none", "Int?"},
		{"xGone", "gone ?? none", "Int?"},
		{"z", "r?.b ?? none", "Int?"},
		{"zGone", "noR?.b ?? none", "Int?"},
		{"paren", "a ?? (none)", "Int?"},
		{"w", "u ?? 3", "UInt8"},
		{"narrow", "w", "UInt8"},
		{"v", "a ?? o", "Int?"},
		{"vGone", "gone ?? o", "Int?"},
	} {
		e := exprIn(f, want.let, want.expr)
		if e == nil {
			t.Errorf("%s: no expression %q", want.let, want.expr)
			continue
		}
		typ := "<nil>"
		if ty := info.Types[e]; ty != nil {
			typ = ty.String()
		}
		if typ != want.typ {
			t.Errorf("%s: %s is %s, want %s", want.let, want.expr, typ, want.typ)
		}
	}
}

// TYPES.md §6.5, EVALUATION.md §2.2, DECISIONS 657: an untyped `a ?? none` evaluates to a's value, and to none when a is none; the case's test block passes.
func TestCoalesceNoneValues(t *testing.T) {
	cases, err := golden.Load(coalesceNoneCase)
	if err != nil || len(cases) != 1 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	fsys := shopFS{
		shopDir + "/" + projectFile: {Data: []byte(shopProject)},
		shopDir + "/" + builtFile:   &fstest.MapFile{Data: cases[0].Archive.Files[0].Data},
	}
	p, err := build.Open(fsys, "/"+shopDir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Test(context.Background(), []string{builtPackage}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := errorCodes(res.Static.List); len(got) != 0 {
		t.Fatalf("static errors %v, want none", got)
	}
	if len(res.Tests) != 1 {
		t.Fatalf("%d tests ran, want 1", len(res.Tests))
	}
	for _, f := range res.Tests[0].Failures {
		t.Errorf("%s: got %s, findings %v", f.Expect, f.Got, codesOf(f.Findings))
	}
}

// checkAcceptCase checks the accept case at path and returns its first file and Info.
func checkAcceptCase(t *testing.T, path string) (*syntax.File, *check.Info) {
	t.Helper()
	cases, err := golden.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	fs := &source.FileSet{}
	parse := diag.NewBag(fs, "")
	data := cases[0].Archive.Files[0]
	src, err := fs.Add(data.Name, "/"+data.Name, data.Data)
	if err != nil {
		t.Fatal(err)
	}
	f := syntax.Parse(src, syntax.FileSource, parse)
	prog := check.Check(context.Background(), exampleProject(), []*syntax.File{f}, check.Bags{}, literalFolder{})
	return f, prog.Info
}
