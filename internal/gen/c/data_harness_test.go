package cgen_test

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// dataDir holds the data-mode fixtures (CODEGEN.md §8a.12); binExt is a data file's extension, cOut and binOut where the fixtures' emits write.
const (
	dataDir = "testdata/data"
	binExt  = ".cbin"
	cOut    = "@out/c/"
	binOut  = "@out/bin/"
	// binRuntime starts the names of the binary runtime's two files.
	binRuntime = "canon_c_bin."
	// generatedMark is in a generated file's name; byteParam a generated function's first line that takes file bytes, byteReadPlant a read put after it.
	generatedMark, headerExt = ".gen.", "h"
	byteParam, byteReadPlant = "const uint8_t *bytes, size_t len, canon_bin_error *err) {", "\n    if (bytes[0] != 0u) return false;"
)

// dataNames are the fixtures with a data emit c and a golden, in name order; knotsName is one more, of what their cycles and sets have none of, and shapeName one of a hundred fields in several chunks. hostileNames are those read damaged, readNames those of the program that reads them all.
var (
	dataNames    = []string{"bags", "coded", "deps", "forms", "groves", "held", "hollow", "mixed", "nested", "plain", "refs", "single", "sorts", "trees", "users", "vec"}
	hostileNames = append(slices.Clone(dataNames), knotsName)
	readNames    = append(slices.Clone(hostileNames), shapeName)
)

const (
	knotsName = "knots"
	shapeName = "shape"
	// shapeRows is its number of rows: three chunks of BINARY.md §5.4, the last one short; one in retiredEvery is retired.
	shapeRows    = 520
	retiredEvery = 50
)

// dataBuild is a fixture project canon build built: its IR, its C outputs by their path below @out/c/, its data files by `<package>.<value>`.
type dataBuild struct {
	pkgs []*ir.Package
	c    map[string][]byte
	bins map[string][]byte
}

var dataBuilt memo.Memo[*dataBuild]

// dataProject is the data fixtures' build, made once per run.
func dataProject(t *testing.T) *dataBuild {
	t.Helper()
	return dataBuilt.Get(t, "the data fixtures' build", func() *dataBuild { return built(t, dataSources(t)) })
}

// dataSources is a copy of the data fixtures' project, shape's table written as its rows' numbers, probes' (data_handles_test.go), and knots' enums.
func dataSources(t *testing.T) string {
	t.Helper()
	dir := fixture.Project(t, dataDir)
	var b strings.Builder
	b.WriteString("package " + shapeName + "\n\n/// The items.\nlet items: table Item = {\n")
	for i := range shapeRows {
		if i%retiredEvery == 1 {
			b.WriteString("  retired")
		}
		fmt.Fprintf(&b, "  r%d { n: %[1]d, ns: [%[1]d, 7] }\n", i)
	}
	writeInto(t, dir, map[string][]byte{shapeName + "/rows.canon": []byte(b.String() + "}\n"), probesName + "/rows.canon": []byte(probeRows()), knotsName + "/enums.canon": []byte(knotEnums())})
	return dir
}

// knotEnums are the enums of 40, 512 and 513 members of knots.
func knotEnums() string {
	var b strings.Builder
	b.WriteString("package " + knotsName + "\n")
	for _, e := range []struct {
		name, member string
		n            int
	}{{"Grade", "g", 40}, {"Edge", "e", 512}, {"Past", "p", 513}} {
		fmt.Fprintf(&b, "\n/// One of %d.\nenum %s {", e.n, e.name)
		for i := range e.n {
			fmt.Fprintf(&b, " %s%d,", e.member, i)
		}
		b.WriteString(" }\n")
	}
	return b.String()
}

// built builds the project at dir through canon build, without writing; a finding whose code is not allowed fails t.
func built(t *testing.T, dir string, allowed ...diag.Code) *dataBuild {
	t.Helper()
	return builtBy(t, dir, buildAsk{roots: map[string]string{"out": t.TempDir()}, allowed: allowed})
}

// buildAsk is how builtBy builds a project: its roots, the packages (none: all) and targets (none: all), the codes it may report, and what tells an output of emit c from one of emit bin.
type buildAsk struct {
	roots    map[string]string
	packages []string
	targets  []ir.Target
	allowed  []diag.Code
	cAt      string
	binAt    string
}

// builtBy is built as ask says.
func builtBy(t *testing.T, dir string, ask buildAsk) *dataBuild {
	t.Helper()
	if ask.cAt == "" {
		ask.cAt, ask.binAt = cOut, binOut
	}
	proj, err := build.Open(build.OS(), dir, build.Options{Roots: ask.roots})
	if err != nil {
		t.Fatal(err)
	}
	an, err := proj.Analyze(context.Background(), ask.packages)
	if err != nil {
		t.Fatal(err)
	}
	refused := func(f diag.Finding) bool { return !slices.Contains(ask.allowed, f.Code) }
	if res := an.Result(); slices.ContainsFunc(res.List, refused) {
		var b strings.Builder
		_ = diag.Render(&b, res.Files, res.List, diag.RenderOptions{})
		t.Fatalf("%s does not check:\n%s", dir, b.String())
	}
	res, err := proj.Build(context.Background(), build.BuildOptions{Packages: ask.packages, Targets: ask.targets, Check: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings.List {
		if refused(f) {
			t.Errorf("%s: %s %s", dir, f.Code, f.Message)
		}
	}
	p := &dataBuild{pkgs: an.IR(), c: map[string][]byte{}, bins: map[string][]byte{}}
	for _, o := range res.Outputs {
		if _, rel, ok := strings.Cut(o.Path, ask.cAt); ok {
			p.c[rel] = o.Content
		}
		if _, rel, ok := strings.Cut(o.Path, ask.binAt); ok {
			p.bins[path.Dir(rel)+"."+strings.TrimSuffix(path.Base(rel), binExt)] = o.Content
		}
	}
	return p
}

// pkg is the project's package name.
func (b *dataBuild) pkg(t *testing.T, name string) *ir.Package {
	t.Helper()
	i := slices.IndexFunc(b.pkgs, func(p *ir.Package) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("no package %s", name)
	}
	return b.pkgs[i]
}

// dataSubjects are the data fixtures under their own emit c.
func dataSubjects(t *testing.T) []subject {
	t.Helper()
	b := dataProject(t)
	var out []subject
	for _, name := range dataNames {
		p := b.pkg(t, name)
		out = append(out, subject{p, cEmit(p)})
	}
	return out
}

// valueOf is package p's value name.
func valueOf(t *testing.T, p *ir.Package, name string) *ir.Value {
	t.Helper()
	i := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("no value %s.%s", p.Name, name)
	}
	return p.Values[i]
}

// heldBy is the held set of p's C reader (BINARY.md §6.3): the tables of the packages it imports whose emit c is baked, and its define tables (CODEGEN.md §8a.12 CBR-02).
func heldBy(pkgs []*ir.Package, p *ir.Package) binwire.Held {
	return bindiff.HeldOf(pkgs, p, cEmit(p))
}

// CODEGEN.md §8a.12 CBR-12, §2.3: a data emit c writes canon_c_bin.h and canon_c_bin.c beside canon_c.h, and canon build writes what Generate gives.
func TestDataFiles(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, name := range dataNames {
		p := b.pkg(t, name)
		files := generate(t, subject{p, cEmit(p)})
		var names []string
		for _, f := range files {
			names = append(names, f.Path)
			switch text := string(f.Content); {
			case f.Path == binRuntime+"h" && text != cruntime.BinHeader, f.Path == binRuntime+"c" && text != cruntime.BinSource:
				t.Errorf("%s/%s is not the runtime's", name, f.Path)
			}
			if !bytes.Equal(b.c[name+"/"+f.Path], f.Content) {
				t.Errorf("%s/%s is not canon build's", name, f.Path)
			}
		}
		if want := []string{"canon_c.h", "canon_c_bin.h", "canon_c_bin.c", name + ".gen.h", name + ".gen.c"}; !slices.Equal(names, want) {
			t.Errorf("%s writes %q, want %q", name, names, want)
		}
	}
}
