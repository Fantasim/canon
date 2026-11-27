package cppgen_test

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/txtar"

	canonbuild "github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// f32GoSrc is F32-GO's Float32 fixture and f32TSArchive F32-TS's: built here for C++, so the three targets run the vectors the evaluator computes from the same sources.
	f32GoSrc     = "../go/testdata/float32/src"
	f32TSArchive = "../ts/testdata/ts/float32.txtar"
	f32OwnSrc    = "testdata/float32/l"
	f32Golden    = "testdata/float32/golden"
	f32Project   = "project f32 {\n  canon: \"0.1\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	f32Root      = "@out/cpp/"
	f32Shared    = "shared" // the Go fixture's packages a and b, and l
	f32TS        = "ts"     // the TypeScript fixture's package a
	f32EmitLine  = "emit cpp { out: \"@out/cpp/%s\", namespace: \"%s::%s\", mode: types }"
	f32Failures  = "failures: 0\n"
)

// f32EmitRE is a Go or TS emit line of a fixture, which the C++ build replaces.
var f32EmitRE = regexp.MustCompile(`(?m)^emit (go|ts) \{.*\}$`)

// f32Built is one fixture project's build, made once per test binary.
type f32Built struct {
	once  sync.Once
	files map[string][]byte // the cpp outputs, by path under @out/cpp/
	err   error
}

var f32Builds = map[string]*f32Built{f32Shared: {}, f32TS: {}}

// f32Main runs every package's conformance vectors of a fixture project and prints the failures.
var f32Main = map[string]string{
	f32Shared: "#include \"a.gen.h\"\n#include \"b.gen.h\"\n#include \"l.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    const int failures = f32::a::conformance::RunAConformance() + f32::b::conformance::RunBConformance() +\n" +
		"                         f32::l::conformance::RunLConformance();\n    std::printf(\"failures: %d\\n\", failures);\n    return 0;\n}\n",
	f32TS: "#include \"a.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", f32ts::a::conformance::RunAConformance());\n    return 0;\n}\n",
}

// f32Sources are the fixture project's Canon files by slash path, each Go or TS emit made a types-mode C++ one in namespace ns::<package>.
func f32Sources(name string) (map[string][]byte, error) {
	tree := map[string][]byte{"project.canon": []byte(f32Project)}
	if name == f32TS {
		ar, err := txtar.ParseFile(f32TSArchive)
		if err != nil {
			return nil, err
		}
		for _, f := range ar.Files {
			if path.Ext(f.Name) == ".canon" {
				tree[f.Name] = cppEmits(f.Data, "f32ts", path.Dir(f.Name))
			}
		}
		return tree, nil
	}
	for _, src := range []string{f32GoSrc, f32OwnSrc} {
		err := fs.WalkDir(os.DirFS(src), ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path.Ext(p) != ".canon" || p == "project.canon" {
				return err
			}
			data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(p)))
			rel := p
			if src == f32OwnSrc {
				rel = path.Join("l", p)
				data = withoutPending(data)
			}
			tree[rel] = cppEmits(data, "f32", path.Dir(rel))
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return tree, nil
}

// cppEmits is a package source with its Go or TS emit replaced by a types-mode C++ emit.
func cppEmits(src []byte, ns, pkg string) []byte {
	return f32EmitRE.ReplaceAll(src, []byte(fmt.Sprintf(f32EmitLine, pkg, ns, pkg)))
}

// f32Generate builds the fixture project through the real pipeline, so the vectors are the evaluator's, and returns its C++ outputs.
func f32Generate(name string) (map[string][]byte, error) {
	tree, err := f32Sources(name)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "cppgen-f32-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, p := range slices.Sorted(maps.Keys(tree)) {
		data := tree[p]
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			return nil, err
		}
	}
	proj, err := canonbuild.Open(canonbuild.OS(), dir, canonbuild.Options{})
	if err != nil {
		return nil, err
	}
	res, err := proj.Build(context.Background(), canonbuild.BuildOptions{Check: true})
	if err != nil {
		return nil, err
	}
	for _, f := range res.Findings.List {
		return nil, fmt.Errorf("%s %s", f.Code, f.Message)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		if rel, ok := strings.CutPrefix(o.Path, f32Root); ok {
			files[rel] = o.Content
		}
	}
	return files, nil
}

// f32Files are the fixture project's C++ outputs, built once.
func f32Files(t *testing.T, name string) map[string][]byte {
	t.Helper()
	b := f32Builds[name]
	b.once.Do(func() { b.files, b.err = f32Generate(name) })
	if b.err != nil {
		t.Fatal(b.err)
	}
	return b.files
}

// f32Flat writes the outputs into one directory, each package's runtime headers once (they are byte-identical), and the driver as main.cpp; it returns the translation units, the driver last.
// A decoder source (nlohmann/json, no pure function) is built once, without the set's flags: f32Run links it into every build.
func f32Flat(t *testing.T, files map[string][]byte, driver string) (dir string, sources []string) {
	t.Helper()
	dir = t.TempDir()
	seen := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		base := path.Base(p)
		if prev, ok := seen[base]; ok {
			if !bytes.Equal(prev, files[p]) {
				t.Fatalf("%s differs between packages", base)
			}
			continue
		}
		seen[base] = files[p]
		if err := os.WriteFile(filepath.Join(dir, base), files[p], 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(base, ".cpp") {
			sources = append(sources, base)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, append(sources, "main.cpp")
}

// DECISIONS 534, 535, 536 (D-F32ARITH, D-F32BOUND, D-F32FIX), CONFORMANCE.md §3, §5: the translated Float32 fns of the Go and TypeScript fixtures, built for C++, equal their goldens (generated files only; the runtime is CPP-RT-FORMULAS'), and a second build gives the same bytes (CODEGEN.md §2.7).
func TestFloat32Golden(t *testing.T) {
	for _, name := range []string{f32Shared, f32TS} {
		files := f32Files(t, name)
		again, err := f32Generate(name)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(f32Golden, name)
		var gen []string
		for _, p := range slices.Sorted(maps.Keys(files)) {
			if !bytes.Equal(files[p], again[p]) {
				t.Errorf("%s/%s differs between two builds", name, p)
			}
			if strings.HasSuffix(p, ".gen.h") || strings.HasSuffix(p, ".gen.cpp") {
				gen = append(gen, p)
			}
		}
		checkF32Goldens(t, dir, files, gen)
	}
}

// checkF32Goldens compares (or with -update rewrites) the generated files under dir, and finds a golden no longer generated.
func checkF32Goldens(t *testing.T, dir string, files map[string][]byte, gen []string) {
	t.Helper()
	if *update {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range gen {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if *update {
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, files[p], 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("%v (run with -update)", err)
		}
		if !bytes.Equal(files[p], want) {
			t.Errorf("%s differs from its golden (run with -update and read the diff)", full)
		}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err == nil && !slices.Contains(gen, filepath.ToSlash(rel)) {
			t.Errorf("golden %s is no longer generated", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// f32Sets are the flag sets the Float32 fixtures build and run at for cc (CONFORMANCE.md §7.1; ADR-0027 §3.2): -O2 and -O3, each at cxx.RunSets' sets (-march=x86-64-v3, and for Clang also -ffp-contract=fast, where the CPU runs FMA; -O2 with host defaults elsewhere), and GCC at -ffp-contract=fast too.
func f32Sets(cc string) [][]string {
	var out [][]string
	for _, opt := range []string{"-O2", "-O3"} {
		for _, set := range cxx.RunSets(cc) {
			out = append(out, append(slices.Clone(set), opt))
			if strings.Contains(filepath.Base(cc), "g++") && slices.Contains(set, "-march=x86-64-v3") {
				out = append(out, append(slices.Clone(set), opt, "-ffp-contract=fast"))
			}
		}
	}
	return out
}

// f32Run builds dir's sources with every compiler at every f32Sets set, all at once, runs each binary and returns the outputs by build: the conformance units and the driver at the set, which is where the pure functions are inlined, a decoder source (`<last>.gen.cpp`) once at cxx.Flags.
func f32Run(t *testing.T, dir string, sources []string) map[string]string {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	var mu sync.Mutex
	outs, errs := map[string]string{}, []error(nil)
	var wg sync.WaitGroup
	for _, cc := range compilers {
		for i, set := range f32Sets(cc) {
			label := filepath.Base(cc) + " " + strings.Join(set, " ")
			units, plain := splitDecoders(sources)
			b := build{cc: cc, include: include, bin: filepath.Join(dir, fmt.Sprintf("%s-%d", filepath.Base(cc), i)), dir: dir, mode: set, sources: units, plain: plain}
			wg.Go(func() {
				out, err := buildOne(b, nil)
				mu.Lock()
				defer mu.Unlock()
				outs[label] = out
				if err != nil {
					errs = append(errs, err)
				}
			})
		}
	}
	wg.Wait()
	if err := joinErrs(errs); err != nil {
		t.Fatal(err)
	}
	return outs
}

// splitDecoders separates the decoder sources from the conformance units and the driver.
func splitDecoders(sources []string) (units, decoders []string) {
	for _, s := range sources {
		if strings.HasSuffix(s, ".gen.cpp") && !strings.HasSuffix(s, "_conformance.gen.cpp") {
			decoders = append(decoders, s)
			continue
		}
		units = append(units, s)
	}
	return units, decoders
}

// DECISIONS 534, 535, 536, CONFORMANCE.md §1, §3, §5, §7.1, §7.2: the C++ of both fixtures compiles warning-free and passes every vector the evaluator computed (each operator at each width mix, comparisons, unary minus, abs, min, max, clamp, Float32 of an Int and of a Float, widening, E3202 at a store, exit, branch and argument, E4104 of an operation and of Float32(f), lets, vars, compound assignment, ??, joins, calls across widths, refined bounds, subnormals, -0.0, the largest binary32, a loop accumulator, L-0148's rarity), with g++ and clang++ at -O2 and -O3 and the fusing flags (the canary call is CPP-TEMPLATES', ADR-0027 §22.2).
func TestFloat32ConformanceRuns(t *testing.T) {
	for _, name := range []string{f32Shared, f32TS} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, sources := f32Flat(t, f32Files(t, name), f32Main[name])
			outs := f32Run(t, dir, sources)
			for _, label := range slices.Sorted(maps.Keys(outs)) {
				if outs[label] != f32Failures {
					t.Errorf("%s: %s", label, outs[label])
				}
			}
		})
	}
}
