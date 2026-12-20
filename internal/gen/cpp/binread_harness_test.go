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

	"github.com/fantasim/canonlang/internal/binwire"
	canonbuild "github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// brProject is a fixture project built through the real pipeline in data mode: its stage-E IR, its C++ outputs by path under @out/cpp/, and its binary data files by value.
type brProject struct {
	pkgs []*ir.Package
	cpp  map[string][]byte
	bins map[string][]byte
}

// brBuild builds the Canon sources under src, each `mode: baked` made `mode: <mode>` and edit applied to each source, through canon build; it fails the test on any finding.
func brBuild(t *testing.T, src, mode string, edit func(name string, b []byte) []byte) *brProject {
	t.Helper()
	return brBuildWarn(t, src, mode, edit, false)
}

// brBuildWarn is brBuild with warnings accepted when warn is set (binwire's vectors hold no doc comments); an edit that returns nil leaves its source out, and a source's JSON files come along.
func brBuildWarn(t *testing.T, src, mode string, edit func(name string, b []byte) []byte, warn bool) *brProject {
	t.Helper()
	return brAnalyzeWarn(t, brTree(t, src, mode, edit), warn)
}

// brTree writes the Canon sources under src, each `mode: baked` made `mode: <mode>` and edit applied, beside stProject, in a new directory.
func brTree(t *testing.T, src, mode string, edit func(name string, b []byte) []byte) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "project.canon"), []byte(stProject), 0o644); err != nil {
		t.Fatal(err)
	}
	err := fs.WalkDir(os.DirFS(src), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".canon" && path.Ext(p) != ".json" {
			return err
		}
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		if data = edit(p, bytes.ReplaceAll(data, []byte(stBaked), []byte("mode: "+mode))); data == nil {
			return nil
		}
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// brAnalyze builds the project at dir and keeps its IR and outputs.
func brAnalyze(t *testing.T, dir string) *brProject {
	t.Helper()
	return brAnalyzeWarn(t, dir, false)
}

// brAnalyzeWarn is brAnalyze, a warning no failure when warn is set.
func brAnalyzeWarn(t *testing.T, dir string, warn bool) *brProject {
	t.Helper()
	b, findings, err := brAnalyzeTry(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if !warn || !strings.HasPrefix(f, "W") {
			t.Fatal(f)
		}
	}
	return b
}

// brAnalyzeTry builds the project at dir: its IR and outputs, each finding as `<code> <message>`, or the error that stopped the build.
func brAnalyzeTry(dir string) (*brProject, []string, error) {
	proj, err := canonbuild.Open(canonbuild.OS(), dir, canonbuild.Options{})
	if err != nil {
		return nil, nil, err
	}
	an, err := proj.Analyze(context.Background(), nil)
	if err != nil {
		return nil, nil, err
	}
	res, err := proj.Build(context.Background(), canonbuild.BuildOptions{Check: true})
	if err != nil {
		return nil, nil, err
	}
	var findings []string
	for _, f := range res.Findings.List {
		findings = append(findings, fmt.Sprintf("%s %s", f.Code, f.Message))
	}
	b := &brProject{pkgs: an.IR(), cpp: map[string][]byte{}, bins: map[string][]byte{}}
	for _, o := range res.Outputs {
		if rel, ok := strings.CutPrefix(o.Path, stRoot); ok {
			b.cpp[rel] = o.Content
		} else if strings.HasSuffix(o.Path, binExt) {
			b.bins[strings.TrimSuffix(path.Base(o.Path), binExt)] = o.Content
		}
	}
	return b, findings, nil
}

// brSources builds the project of src, each source's path under the project's root to its text, beside stProject, through canon build (brAnalyze).
func brSources(t *testing.T, src map[string]string) *brProject {
	t.Helper()
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	for _, name := range slices.Sorted(maps.Keys(src)) {
		writeBytes(t, filepath.Join(dir, filepath.FromSlash(name)), []byte(src[name]))
	}
	return brAnalyze(t, dir)
}

// value is package pkg's value name and the package.
func (b *brProject) value(t *testing.T, pkg, name string) (*ir.Package, *ir.Value) {
	t.Helper()
	for _, p := range b.pkgs {
		if p.Name != pkg {
			continue
		}
		for _, v := range p.Values {
			if v.Name == name {
				return p, v
			}
		}
	}
	t.Fatalf("no value %s.%s", pkg, name)
	return nil, nil
}

// brFile is one file a driver opens: the value it is read as, and its bytes.
type brFile struct {
	value string
	data  []byte
}

// brRun compiles the project's C++ with driver, each source with mode's flags, writes files under the build directory and runs the binary once per compiler over every file, its arguments `<value> <path>` pairs; each run's blocks, parsed as bindiff.Parse reads a driver's output (ADR-0028 §9.6).
func brRun(t *testing.T, b *brProject, driver string, mode []string, files []brFile) map[string][]bindiff.Result {
	t.Helper()
	dir, sources := stLayout(t, b.cpp, driver)
	var args []string
	for i, f := range files {
		p := filepath.Join(dir, "in", fmt.Sprintf("%04d%s", i, binExt))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.data, 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, f.value, p)
	}
	all, include := cxx.Toolchain(t)
	compilers := rowsFor(t, all, mode)
	outs, errs := make([]string, len(compilers)), make([]error, len(compilers))
	var wg sync.WaitGroup
	for i, cc := range compilers {
		bb := build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, mode: mode, sources: sources}
		wg.Go(func() { outs[i], errs[i] = buildOne(bb, args) })
	}
	wg.Wait()
	got := map[string][]bindiff.Result{}
	for i, cc := range compilers {
		if errs[i] != nil {
			t.Fatalf("%s: %v", filepath.Base(cc), errs[i])
		}
		res, err := bindiff.Parse(strings.NewReader(outs[i]))
		if err != nil || len(res) != len(files) {
			t.Fatalf("%s: %v, %d blocks for %d files:\n%s", filepath.Base(cc), err, len(res), len(files), outs[i])
		}
		got[filepath.Base(cc)] = res
	}
	return got
}

// brWant is binwire.Verdict's verdict on f, read as value v of package p by a reader holding held (BINARY.md §6.3), with no dump: a driver of this package prints its verdict, not its value.
func brWant(t *testing.T, p *ir.Package, v *ir.Value, f []byte, held binwire.Held) bindiff.Result {
	t.Helper()
	r, err := bindiff.Reference(p, v, f, binwire.Strict, held)
	if err != nil {
		t.Fatal(err)
	}
	r.Dump = ""
	return r
}

// brCompare fails each file whose C++ verdict, in any compiler, differs from want's.
func brCompare(t *testing.T, got map[string][]bindiff.Result, want []bindiff.Result, names []string) {
	t.Helper()
	for _, cc := range slices.Sorted(maps.Keys(got)) {
		for i, r := range got[cc] {
			if r.OK != want[i].OK || r.Err != want[i].Err {
				t.Errorf("%s: %s: C++ %q (ok %v), binwire %q (ok %v)", cc, names[i], r.Err, r.OK, want[i].Err, want[i].OK)
			}
		}
	}
}

// binExt is a binary data file's extension (BINARY.md §5.1); brData the mode a fixture's data emits are built in.
const (
	binExt = ".cbin"
	brData = "data"
)

// writeBytes writes data to path, its directory made first.
func writeBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// brFirst is a build of sources in dir with the first compiler cxx.Toolchain finds.
func brFirst(t *testing.T, dir string, sources []string) build {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	return build{cc: compilers[0], include: include, bin: filepath.Join(dir, exe(filepath.Base(compilers[0]))), dir: dir, sources: sources}
}

// brShow is the text of a verdict driver: the headers %[1]s; the declarations %[2]s, a bool Found(const V&) of each class among them, false for an accepted value it finds wrong; and one line of %[3]s per value.
const brShow = `%[1]s#include <cstdio>
#include <string>
#include <vector>

namespace {
std::vector<unsigned char> Bytes(const char* path) {
    std::vector<unsigned char> out;
    std::FILE* f = nullptr;
#ifdef _MSC_VER
    if (fopen_s(&f, path, "rb") != 0) f = nullptr;
#else
    f = std::fopen(path, "rb");
#endif
    if (f == nullptr) return out;
    unsigned char block[4096];
    for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) out.insert(out.end(), block, block + n);
    std::fclose(f);
    return out;
}
%[2]stemplate <class V>
void Show(const std::vector<unsigned char>& b) {
    std::string e;
    const auto v = V::Open(b.data(), b.size(), e);
    if (v == nullptr) {
        std::printf("ERR ");
        std::fwrite(e.data(), 1, e.size(), stdout); // a key may hold a NUL
        std::printf("\n");
    } else {
        std::printf(Found(*v) ? "OK\n" : "ERR an accepted value Found refuses\n");
    }
}
}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) {
        const std::string value = argv[i];
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        std::printf("== %%s\n", argv[i + 1]);
%[3]s    }
    return 0;
}
`

// brClass is a value a driver opens and the C++ class it opens it as.
type brClass struct{ value, class string }

// brShowDriver is a driver opening the bytes of each `<value> <path>` pair of its arguments as the value's class and printing its verdict as bindiff.Parse reads it; headers are its includes and decls its Found overloads (brShow).
func brShowDriver(headers []string, decls string, classes []brClass) string {
	var includes, shows strings.Builder
	for _, h := range headers {
		fmt.Fprintf(&includes, "#include %q\n", h)
	}
	for _, c := range classes {
		fmt.Fprintf(&shows, "        if (value == %q) Show<%s>(b);\n", c.value, c.class)
	}
	return fmt.Sprintf(brShow, includes.String(), decls, shows.String())
}
