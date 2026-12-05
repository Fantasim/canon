package gogen_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

const evalCodeMod = "example.com/ec"

// evalCodeToken stands for the division code in the driver text.
const evalCodeToken = "CODE"

// evalCodeFn is one directory's package: n / d, which fails with E4102 when d is 0.
const evalCodeFn = "/// Division.\npackage %s\n\n/// n over d.\nexport fn div(n: Int, d: Int) -> Int { return n / d }\n\nemit go { out: \"@out/go/%s\", package: \"%s\" }\n"

// evalCodeDriver recovers the panic of each directory's div through the method, and a foreign error through the same assertion.
const evalCodeDriver = `package ec_test

import (
	"errors"
	"testing"

	"example.com/ec/go/a"
	"example.com/ec/go/b"
)

func recoverCode(t *testing.T, f func()) (code string) {
	t.Helper()
	defer func() {
		e, ok := recover().(interface{ CanonEvalCode() string })
		if !ok {
			t.Fatal("the panic does not carry CanonEvalCode")
		}
		code = e.CanonEvalCode()
	}()
	f()
	return ""
}

func TestAcross(t *testing.T) {
	if got := recoverCode(t, func() { a.Div(1, 0) }); got != "CODE" {
		t.Errorf("a: %q", got)
	}
	if got := recoverCode(t, func() { b.Div(1, 0) }); got != "CODE" {
		t.Errorf("b: %q", got)
	}
	if _, ok := any(errors.New("x")).(interface{ CanonEvalCode() string }); ok {
		t.Error("a foreign error matches")
	}
}
`

// CODEGEN.md §6.3 (DECISIONS 647): two output directories each have their own rt.EvalError, and the panic of either matches interface{ CanonEvalCode() string } with code E4102; a foreign errors.New does not.
func TestEvalErrorAcrossDirectories(t *testing.T) {
	dir := t.TempDir()
	project := "project ec {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"" + evalCodeMod + "\"\n  }\n}\n"
	srcs := [][2]string{{"project.canon", project}}
	for _, name := range []string{"a", "b"} {
		srcs = append(srcs, [2]string{name + "/" + name + ".canon", strings.NewReplacer("%s", name).Replace(evalCodeFn)})
	}
	for _, src := range srcs {
		path := filepath.Join(dir, filepath.FromSlash(src[0]))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src[1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		files[strings.TrimPrefix(o.Path, outRoot)] = o.Content
	}
	files["go.mod"] = []byte("module " + evalCodeMod + "\n\ngo " + goVersion(t) + "\n")
	files["driver_test.go"] = []byte(strings.ReplaceAll(evalCodeDriver, evalCodeToken, string(eDivZero)))
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
