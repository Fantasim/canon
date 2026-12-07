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
	"slices"
	"strings"
	"sync"
	"testing"

	canonbuild "github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// stSrc is the structured fixture: records, optional records, variants, optional scalars and lists as parameters, records and optionals as results.
	stSrc     = "testdata/structured/src"
	stGolden  = "testdata/structured/golden"
	stProject = "project st {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	stRoot    = "@out/cpp/"
	stBaked   = "mode: baked"
	stMain    = "#include \"s/s.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", st::s::conformance::RunSConformance());\n    return 0;\n}\n"
)

// stModes are the modes the fixture is built in: the hooks a record result is built through exist in every mode (DECISIONS 323, 527); a types emit refuses the precomputed method the fixture reads (E8014).
var stModes = []string{"baked", "data"}

// stBuilt is one mode's build of the fixture, made once per test binary.
type stBuilt struct {
	once  sync.Once
	files map[string][]byte
	err   error
}

var stBuilds = map[string]*stBuilt{"baked": {}, "data": {}}

// stGenerate builds the fixture through the real pipeline in one mode, so the vectors are the evaluator's, and returns its C++ outputs.
func stGenerate(mode string) (map[string][]byte, error) { return buildFixture(stSrc, mode) }

// buildFixture builds the Canon sources under src through the real pipeline, each `mode: baked` made mode, and returns the C++ outputs by path under @out/cpp/.
func buildFixture(src, mode string) (map[string][]byte, error) {
	return buildFixtureAccepting(src, mode)
}

// buildFixtureAccepting is buildFixture for a fixture that holds findings of the codes given, warnings it means to have: a parameter named like a C++ type is not lowerCamel (W1003).
func buildFixtureAccepting(src, mode string, accept ...diag.Code) (map[string][]byte, error) {
	all, err := fixtureOutputs(src, mode, accept...)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(all)) {
		if rel, ok := strings.CutPrefix(p, stRoot); ok {
			files[rel] = all[p]
		}
	}
	return files, nil
}

// fixtureOutputs are every output of the fixture under src built in mode, by their project paths, its JSON data files included.
func fixtureOutputs(src, mode string, accept ...diag.Code) (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "cppgen-st-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "project.canon"), []byte(stProject), 0o644); err != nil {
		return nil, err
	}
	err = fs.WalkDir(os.DirFS(src), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".canon" {
			return err
		}
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		data = bytes.ReplaceAll(data, []byte(stBaked), []byte("mode: "+mode))
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, data, 0o644)
	})
	if err != nil {
		return nil, err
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
		if slices.Contains(accept, f.Code) {
			continue
		}
		return nil, fmt.Errorf("%s %s", f.Code, f.Message)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		files[o.Path] = o.Content
	}
	return files, nil
}

// stFiles are one mode's outputs, built once.
func stFiles(t *testing.T, mode string) map[string][]byte {
	t.Helper()
	b := stBuilds[mode]
	b.once.Do(func() { b.files, b.err = stGenerate(mode) })
	if b.err != nil {
		t.Fatal(b.err)
	}
	return b.files
}

// CONFORMANCE.md §2.1, §2.3, §2.6, §7.2; CODEGEN.md §2.7, §5.10 (DECISIONS 524-528): every structured shape of the fixture generates in every mode (before CPP-STRUCT each stopped with "malformed IR"), equals its golden and gives the same bytes twice.
func TestStructuredGolden(t *testing.T) {
	for _, mode := range stModes {
		files := stFiles(t, mode)
		again, err := stGenerate(mode)
		if err != nil {
			t.Fatal(err)
		}
		var gen []string
		for _, p := range slices.Sorted(maps.Keys(files)) {
			if !bytes.Equal(files[p], again[p]) {
				t.Errorf("%s/%s differs between two builds", mode, p)
			}
			if strings.HasSuffix(p, ".gen.h") || strings.HasSuffix(p, ".gen.cpp") {
				gen = append(gen, p)
			}
		}
		checkF32Goldens(t, filepath.Join(stGolden, mode), files, gen)
	}
}

// CONFORMANCE.md §2.3, §2.6, §3, §7.1, §7.2 (DECISIONS 524-528): the fixture's C++ compiles warning-free with g++ and clang++ (-std=c++17 -Wall -Wextra -Wpedantic -Werror) in every mode and passes every vector the evaluator computed: reads of record, optional record and variant parameters, optional scalars (none, entry checks when present), lists (len, index, E4002, for, element and count checks), record results built through the hooks (written-order checks, defaults, copies, optional sub-records, a foreign record) and optional results.
func TestStructuredConformanceRuns(t *testing.T) {
	for _, mode := range stModes {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			dir, sources := stLayout(t, stFiles(t, mode), stMain)
			compilers, include := cxx.Toolchain(t)
			var mu sync.Mutex
			var wg sync.WaitGroup
			for _, cc := range compilers {
				for i, set := range cxx.RunSets(cc) {
					units, plain := splitDecoders(sources)
					b := build{cc: cc, include: include, bin: filepath.Join(dir, fmt.Sprintf("%s-%d", filepath.Base(cc), i)), dir: dir, mode: set, sources: units, plain: plain}
					wg.Go(func() {
						out, err := buildOne(b, nil)
						mu.Lock()
						defer mu.Unlock()
						if err != nil {
							t.Error(err)
						} else if out != f32Failures {
							t.Errorf("%s %s: %s", filepath.Base(cc), strings.Join(set, " "), out)
						}
					})
				}
			}
			wg.Wait()
		})
	}
}

// stLayout writes the outputs under one directory as the build lays them out, s's header including "../f/f.gen.h", and the driver as main.cpp; it returns the translation units, the driver last.
func stLayout(t *testing.T, files map[string][]byte, driver string) (dir string, sources []string) {
	t.Helper()
	dir = t.TempDir()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, files[p], 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(p, ".cpp") {
			sources = append(sources, p)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, append(sources, "main.cpp")
}

// CODEGEN.md §2.7 (ADR-0027 §5.7, C++ placement): a pure function with a record result is declared in step (4) and defined after the hooks and value accessors; a translated method whose signature names a record is declared in its class and defined after the hooks as well; a pure function of scalars stays defined in step (4), before the classes.
func TestStructuredPlacement(t *testing.T) {
	for _, mode := range stModes {
		h := string(stFiles(t, mode)["s/s.gen.h"])
		at := func(s string) int {
			i := strings.Index(h, s)
			if i < 0 {
				t.Fatalf("%s: %q not in s.gen.h", mode, s)
			}
			return i
		}
		classes, hooks := at("\nclass Item {"), at("\nstruct SMake {")
		order := []struct {
			name         string
			before, then int
		}{
			{"Item_plus defined before the classes", at("inline int64_t Item_plus("), classes},
			{"Item_seen declared before the classes", at("inline View Item_seen(int64_t stats_atk"), classes},
			{"Seen declared in its class", classes, at("    View Seen(int64_t k) const;")},
			{"Item_seen defined after the hooks", hooks, at(") {\n    const Stats t1 = detail::SMake::Stats(")},
			{"Seen defined after the hooks", hooks, at("inline View Item::Seen(int64_t k) const {")},
			{"Plus defined after the hooks", hooks, at("inline int64_t Item::Plus(const Item& o, int64_t n) const {")},
		}
		for _, o := range order {
			if o.before >= o.then {
				t.Errorf("%s: %s: out of order", mode, o.name)
			}
		}
	}
}
