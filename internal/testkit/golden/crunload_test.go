package golden

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
)

func readCPackages(t *testing.T) []cPackage {
	t.Helper()
	opened := openExamplesCopy(t)
	a, err := opened.p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	proj, _, err := readProject(opened.copy)
	if err != nil {
		t.Fatal(err)
	}
	goldens := cGoldens(t)
	var out []cPackage
	var names []string
	for _, p := range a.IR() {
		for _, e := range p.Emits {
			if e.Target != ir.TargetC {
				continue
			}
			c := newCPackage(t, proj, p, e, goldens)
			c.at = cTreePath(t, opened.copy, e.Dir)
			out, names = append(out, c), append(names, p.Name)
		}
	}
	if slices.Sort(names); !slices.Equal(names, cExamples) {
		t.Fatalf("packages with an emit c: %v, want %v", names, cExamples)
	}
	if len(goldens) != 0 {
		t.Fatalf("C goldens no emit c writes: %v", slices.Sorted(maps.Keys(goldens)))
	}
	linkImports(t, out)
	return out
}

// cTreePath is where an emit's directory lies in a tree: its path from the project at root, under cTreeRoot.
func cTreePath(t *testing.T, root, dir string) string {
	t.Helper()
	if filepath.IsAbs(dir) {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		dir = rel
	}
	at := path.Join(cTreeRoot, filepath.ToSlash(dir))
	if !filepath.IsLocal(at) {
		t.Fatalf("emit c directory %s leaves the tree", dir)
	}
	return at
}

// linkImports gives each package the C packages it imports, transitively, each the copy its view uses.
func linkImports(t *testing.T, pkgs []cPackage) {
	t.Helper()
	for i := range pkgs {
		seen := map[string]bool{}
		queue := slices.Clone(pkgs[i].view.Imports)
		for len(queue) > 0 {
			ref := queue[0]
			queue = queue[1:]
			at := slices.IndexFunc(ref.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
			if at < 0 || seen[ref.Name] {
				continue
			}
			seen[ref.Name] = true
			dep := cImport(t, pkgs, ref.Name, ref.Emits[at].Dir)
			pkgs[i].deps = append(pkgs[i].deps, dep)
			queue = append(queue, dep.view.Imports...)
		}
	}
}

// cImport is the package name under the emit c writing to dir.
func cImport(t *testing.T, pkgs []cPackage, name, dir string) cPackage {
	t.Helper()
	i := slices.IndexFunc(pkgs, func(c cPackage) bool { return c.view.Name == name && c.e.Dir == dir })
	if i < 0 {
		t.Fatalf("no emit c of %s writes to %s", name, dir)
	}
	return pkgs[i]
}

// newCPackage is p under its emit c, with its goldens, driver and baked cpp emit.
func newCPackage(t *testing.T, proj *project.Project, p *ir.Package, e *ir.Emit, goldens map[string]map[string][]byte) cPackage {
	t.Helper()
	c := cPackage{view: ir.CopyOf(proj, p, e), e: e, stem: p.Name[strings.LastIndex(p.Name, ".")+1:]}
	c.claim(t, goldens)
	for _, o := range p.Emits {
		if o.Target == ir.TargetCpp && o.Mode == ir.ModeBaked {
			c.cpp, c.cppView = o, ir.CopyOf(proj, p, o)
		}
	}
	return c
}

// claim takes from goldens the directory that holds what c's emit generates, byte for byte, and writes c's driver.
func (c *cPackage) claim(t *testing.T, goldens map[string]map[string][]byte) {
	t.Helper()
	files, err := cgen.Generate(c.view, c.e)
	if err != nil {
		t.Fatalf("%s: %v", c.view.Name, err)
	}
	for _, dir := range slices.Sorted(maps.Keys(goldens)) {
		golden := goldens[dir]
		if len(golden) != len(files) || slices.ContainsFunc(files, func(f ir.File) bool { return !bytes.Equal(golden[f.Path], f.Content) }) {
			continue
		}
		c.files = golden
		delete(goldens, dir)
		break
	}
	if c.files == nil {
		t.Fatalf("%s: no golden directory holds the %d files its emit c writes (run TestExamples)", c.view.Name, len(files))
	}
	drv, err := cgen.DriverSource(c.view, c.e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("%s: DriverSource wrote %d files: %v", c.view.Name, len(drv), err)
	}
	c.driver, c.files = drv[0].Path, maps.Clone(c.files)
	c.files[c.driver] = drv[0].Content
}

// cGoldens are the files of every examples/**/expected directory holding canon_c.h that a MANIFEST lists, by
// directory and name.
func cGoldens(t *testing.T) map[string]map[string][]byte {
	t.Helper()
	manifests, err := discoverManifests(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]map[string][]byte{}
	for _, m := range manifests {
		text, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(text)) {
			fields := strings.Fields(line)
			if len(fields) != cManifestFields {
				continue
			}
			at := filepath.Join(filepath.Dir(m), filepath.FromSlash(fields[1]))
			body, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			if dirs[filepath.Dir(at)] == nil {
				dirs[filepath.Dir(at)] = map[string][]byte{}
			}
			dirs[filepath.Dir(at)][path.Base(fields[1])] = body
		}
	}
	maps.DeleteFunc(dirs, func(_ string, files map[string][]byte) bool { return files[cRuntimeFile] == nil })
	return dirs
}

// tree writes c's golden files and driver, the more sources given beside them, and the files of the packages it
// imports, each at its relative path, into a new directory.
func (c cPackage) tree(t *testing.T, more map[string][]byte) string {
	t.Helper()
	files := map[string][]byte{}
	for _, p := range append([]cPackage{c}, c.deps...) {
		for name, body := range p.files { //canon:unordered each file alone
			files[p.in(name)] = body
		}
	}
	for name, body := range more { //canon:unordered each file alone
		files[c.in(name)] = body
	}
	dir := t.TempDir()
	writeFiles(t, dir, files)
	return dir
}

// in is the path in a tree of c's file name.
func (c cPackage) in(name string) string { return path.Join(c.at, name) }

// linked are the sources c's driver links, as paths in a tree: its own, then each imported package's.
func (c cPackage) linked() []string {
	out := []string{c.in(c.driver), c.in(c.stem + cSourceSuffix)}
	for _, p := range c.deps {
		out = append(out, p.in(p.stem+cSourceSuffix))
	}
	return out
}
