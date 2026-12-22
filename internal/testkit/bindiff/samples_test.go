package bindiff_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The binary vectors and fixtures binwire's own tests read (BINARY.md §11; ADR-0028 §9.8), and its TypeScript cases.
var sampleDirs = []string{"../../binwire/testdata/vectors", "../../binwire/testdata/fixtures", "../../binwire/testdata/verdict"}

// sample is one value's good file with its package and value, named `<package>.<value>`.
type sample struct {
	name string
	p    *ir.Package
	v    *ir.Value
	file []byte
}

// sampleFiles holds what samples built.
var sampleFiles memo.Memo[[]sample]

// samples are the good files of every value of copies of the sample projects (fixture.Project), in package then value order.
func samples(t testing.TB) []sample {
	t.Helper()
	return sampleFiles.Get(t, "the sample files", func() []sample {
		var dirs []string
		for _, dir := range sampleDirs {
			dirs = append(dirs, fixture.Project(t, dir))
		}
		list, err := loadSamples(dirs)
		if err != "" {
			t.Fatal(err)
		}
		return list
	})
}

// loadSamples are the good files of every value of the projects dirs.
func loadSamples(dirs []string) ([]sample, string) {
	var out []sample
	for _, dir := range dirs {
		pkgs, err := analyze(dir)
		if err != "" {
			return nil, err
		}
		for _, p := range pkgs {
			if out, err = appendValues(out, p); err != "" {
				return nil, err
			}
		}
	}
	return out, ""
}

// appendValues adds the good file of each value of p.
func appendValues(out []sample, p *ir.Package) ([]sample, string) {
	for _, v := range p.Values {
		b, err := binwire.Encode(inputOf(p, v))
		if err != nil {
			return nil, p.Name + "." + v.Name + ": " + err.Error()
		}
		out = append(out, sample{name: p.Name + "." + v.Name, p: p, v: v, file: b})
	}
	return out, ""
}

// analyze is the IR of the project in dir, or the text of what stops it.
func analyze(dir string) ([]*ir.Package, string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err.Error()
	}
	pr, err := build.Open(project.OS(), filepath.ToSlash(abs), build.Options{})
	if err != nil {
		return nil, err.Error()
	}
	a, err := pr.Analyze(context.Background(), nil)
	if err != nil {
		return nil, err.Error()
	}
	if res := a.Result(); res.Summary.Errors > 0 {
		var b strings.Builder
		_ = diag.Render(&b, res.Files, res.List, diag.RenderOptions{})
		return nil, dir + " does not check:\n" + b.String()
	}
	return a.IR(), ""
}

// inputOf is Encode's input for v as gen/bin builds it: ir.DataMethods, and ir.PackageFns for the carrier only.
func inputOf(p *ir.Package, v *ir.Value) *binwire.Input {
	methods, _ := ir.DataMethods(p)
	in := &binwire.Input{Pkg: p, Value: v, Methods: methods}
	if v.Name == p.FnsValue {
		in.Fns, _ = ir.PackageFns(p.Fns)
	}
	return in
}

// sampleNamed is the sample named name.
func sampleNamed(t testing.TB, name string) sample {
	t.Helper()
	all := samples(t)
	i := slices.IndexFunc(all, func(s sample) bool { return s.name == name })
	if i < 0 {
		t.Fatalf("no sample %s", name)
	}
	return all[i]
}

// variantOf is binwire.Verdict's first refusal of a case's file in its mode with its held set, "" when it accepts it.
func variantOf(t testing.TB, s sample, c bindiff.Case) string {
	t.Helper()
	_, err := binwire.Verdict(s.p, s.v, c.File, binwire.Reader{Label: s.v.Name + ".cbin", Mode: c.Mode, Held: c.Held})
	if err == nil {
		return ""
	}
	r, ok := err.(*binwire.RefusalError)
	if !ok {
		t.Fatalf("%s: %v", s.name, err)
	}
	return r.Variant
}
