package gogen_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
)

// twice is a package-level translated fn with one vector.
func twice() *ir.ExportFn {
	return spec{name: "twice", params: params(intT, "x"), result: intT, body: bin(ir.OpMul, intT, prm(0, intT), lit(intT, num(2))),
		vecs: []vec{ok(nil, num(4), num(2))}}.build(0)
}

// A translated fn stage E left without a body or a source file, or with its internal error, is a stage E defect (CONFORMANCE.md §6, CODEGEN.md §2.5 T3, decision 196); one without vectors is no defect: it is written, untested, and a package whose fns all lack vectors writes no conformance file (DECISIONS 594).
func TestTranslatedMalformed(t *testing.T) {
	cases := map[string]func(*ir.ExportFn){
		"no body":    func(fn *ir.ExportFn) { fn.Body = nil },
		"no file":    func(fn *ir.ExportFn) { fn.File = "" },
		"its error":  func(fn *ir.ExportFn) { fn.Err = fmt.Errorf("%w: twice", ir.ErrInternal) },
		"a bad read": func(fn *ir.ExportFn) { fn.Body = rd(0, intT) },
		"a bad let":  func(fn *ir.ExportFn) { fn.Body = lcl("z") },
	}
	for _, name := range []string{"no body", "no file", "its error", "a bad read", "a bad let"} {
		fn := twice()
		cases[name](fn)
		p := pkg()
		p.Fns = []*ir.ExportFn{fn}
		if err := generateErr(p, nil); !errors.Is(err, gogen.ErrMalformed) {
			t.Errorf("%s: got %v, want ErrMalformed", name, err)
		}
	}
	untested := twice()
	untested.Vectors = nil
	p := pkg()
	p.Fns = []*ir.ExportFn{untested}
	files, err := gogen.Generate(p, p.Emits[0])
	if err != nil {
		t.Errorf("no vectors: %v, want the fn written", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path, "_conformance_test.go") {
			t.Errorf("no vectors: %s is written", f.Path)
		}
	}
	fn := twice()
	fn.Err = fmt.Errorf("%w: twice", ir.ErrInternal)
	p = pkg()
	p.Fns = []*ir.ExportFn{fn}
	if err := generateErr(p, nil); !errors.Is(err, ir.ErrInternal) {
		t.Errorf("stage E's error is not kept: %v", err)
	}
}

// CONFORMANCE.md §2.2: a call of a lookup whose result a pure function cannot hold is refused, naming it; ir's translator never writes one (E9001), so it is ErrMalformed.
func TestTranslatedLookupRefused(t *testing.T) {
	c := newCalc()
	p := c.pkg()
	c.loud.Result = optT(boolT)
	_, err := gogen.Generate(p, p.Emits[0])
	var d *gogen.DetailError
	if !errors.Is(err, gogen.ErrMalformed) || !errors.As(err, &d) || d.Subject != "loud" {
		t.Errorf("got %v, want ErrMalformed naming loud", err)
	}
}

// CONFORMANCE.md §7.1: two fns whose tests would share a name are a plan Problem, ErrMalformed.
func TestTranslatedTestNamesCollide(t *testing.T) {
	a, ab := record("A"), record("AB")
	m := twice()
	m.Name = "bC"
	n := twice()
	n.Name = "c"
	a.Methods, ab.Methods = []*ir.ExportFn{m}, []*ir.ExportFn{n}
	err := generateErr(pkg(a, ab), nil)
	if !errors.Is(err, gogen.ErrMalformed) || !strings.Contains(err.Error(), "TestABCConformance") {
		t.Errorf("got %v, want a collision of TestABCConformance", err)
	}
}

// CODEGEN.md §5.10: data mode refuses stored package fns, not translated ones; they get their conformance file.
func TestTranslatedDataMode(t *testing.T) {
	p := dataThing()
	p.Fns = []*ir.ExportFn{twice()}
	files, err := gogen.Generate(p, p.Emits[0])
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"rt/rt.go", "demo.gen.go", "demo_conformance_test.go", "rt/bin.go"}
	got := make([]string, len(files))
	for i, f := range files {
		got[i] = f.Path
	}
	if !slices.Equal(got, paths) || !strings.Contains(mainSource(files), "func Twice(x int64) int64") {
		t.Errorf("got %v, want %v, the main file with Twice", got, paths)
	}
}
