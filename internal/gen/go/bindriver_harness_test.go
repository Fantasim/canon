package gogen_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdMutants is how many seeded mutants of each good file a driver test reads (ADR-0028 §9.6).
const (
	bdMutants = 64
	goMod     = "go.mod"
)

// bdDir holds the modules and drivers every test shares (TestMain).
var bdDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gogen-driver-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bdDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// bdProject is a Canon project whose data emits' drivers the tests build: a directory of sources (edited by edit, when set) or the texts of its files by path (sources), the values a driver cannot open, each as "package.value" with its reason, and why a mutant binwire gives no verdict on (ErrNoForm) is left out (noForm; "" when none is, and such a mutant fails the test).
type bdProject struct {
	name    string
	src     string
	sources map[string]string
	edit    func(name string, s []byte) []byte
	allow   []diag.Code
	skip    map[string]string
	noForm  string
}

// bdReload is why a @reload value is not driven.
const bdReload = "@reload: no public Open, its snapshot's Reload(dir) has its own tests (binread_snapshot_test.go)"

// bdGoData makes binwire's vectors a project of data emits of Go: each package of it gets an emit go beside its emit bin and json, whose out is under the project's root.
func bdGoData(name string, s []byte) []byte {
	if name == dataProjectFile {
		return []byte(dataProjectHead)
	}
	pkg, _, ok := strings.Cut(name, "/")
	if !ok || !strings.HasSuffix(name, ".canon") {
		return s
	}
	text := strings.ReplaceAll(string(s), `emit bin { out: "bin/" }`, `emit bin { out: "@out/bin/`+pkg+`/" }`)
	text = strings.ReplaceAll(text, `emit json { out: "json/" }`, `emit json { out: "@out/json/`+pkg+`/" }`)
	return []byte(text + `emit go { out: "@out/go/` + pkg + `", package: "` + pkg + `", mode: data }` + "\n")
}

// bdNoRewards is bdGoData of the coded vectors without `rewards`, a list, which a data emit refuses (E8015).
func bdNoRewards(name string, s []byte) []byte {
	text := strings.Replace(string(s), "let rewards: [Reward] = [{ badge: champion, extra: [founder, veteran], stream: side }, { badge: veteran }]\n", "", 1)
	return bdGoData(name, []byte(text))
}

// bdFixDrops are the declarations of binwire's refusal fixtures that a Go data reader cannot take, and the diagnostic canon gives for them (a data emit refuses them as C++'s does).
var bdFixDrops = []struct {
	names []string
	code  diag.Code
}{
	{[]string{"bonus"}, diag.E8013.Def().Code},
	{[]string{"carrier", "tag", "capped", "refkeys", "deep"}, diag.E8015.Def().Code},
	{[]string{"Multi", "multi"}, diag.E8019.Def().Code},
	{[]string{"R", "Nest", "nest"}, diag.E8017.Def().Code},
	{[]string{"NoneDisc", "nonedisc"}, diag.E8019.Def().Code},
}

// bdDecl matches the first line of a declaration, its kind and name.
var bdDecl = regexp.MustCompile(`^(record|type|variant|enum|let|export fn)\s+(\w+)`)

// bdFixEdit makes binwire's refusal fixtures a data emit of Go, each declaration of bdFixDrops left out: a block ends at its closing brace in the first column, with the doc comment above it.
func bdFixEdit(name string, s []byte) []byte {
	if !strings.HasPrefix(name, "fix/") && name != dataProjectFile {
		return nil
	}
	var drops []string
	for _, d := range bdFixDrops {
		drops = append(drops, d.names...)
	}
	lines := strings.Split(string(s), "\n")
	var out, docs []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "///") {
			docs = append(docs, line)
			continue
		}
		if m := bdDecl.FindStringSubmatch(line); m != nil && slices.Contains(drops, m[2]) {
			docs = nil
			for strings.HasSuffix(line, "{") && lines[i] != "}" {
				i++
			}
			continue
		}
		out, docs = append(append(out, docs...), line), nil
	}
	return bdGoData(name, []byte(strings.Join(out, "\n")))
}

// bdOnly keeps the sources under prefix, and the project file.
func bdOnly(prefix string, edit func(string, []byte) []byte) func(string, []byte) []byte {
	return func(name string, s []byte) []byte {
		if strings.HasPrefix(name, prefix) || name == dataProjectFile {
			return edit(name, s)
		}
		return nil
	}
}

// bdWarn are the findings binwire's fixtures give: no doc comments, and a doc comment left on nothing by a dropped declaration.
var bdWarn = []diag.Code{diag.W1001.Def().Code, diag.W1002.Def().Code}

// bdProjects are the projects driven: the differential's, binread's, binwire's vectors and refusal fixtures.
var bdProjects = []bdProject{
	{name: "diff", src: diffSrc},
	{name: "br", src: binReadSrc, skip: map[string]string{"br.lefts": bdReload, "br.rights": bdReload}},
	{name: "vec", src: "../../binwire/testdata/vectors", edit: bdOnly("vec/", bdGoData), allow: bdWarn},
	{name: "vcoded", src: "../../binwire/testdata/vectors", edit: bdOnly("coded/", bdNoRewards), allow: bdWarn},
	{name: "fix", src: "../../binwire/testdata/fixtures", edit: bdFixEdit, allow: bdWarn},
	{name: "shop", sources: map[string]string{"base/base.canon": shopBaseSource, "shop/shop.canon": shopSource}, skip: map[string]string{"shop.items": bdReload, "shop.config": bdReload}},
	{name: "boxes", sources: map[string]string{"base/base.canon": boxesBaseSource, "boxes/boxes.canon": boxesSource}},
	{name: "dep", sources: map[string]string{"dep/dep.canon": depSource}},
	{name: "deps", sources: map[string]string{"deps/deps.canon": depShapesSource}},
	{name: "defs", sources: map[string]string{"defsdata/defsdata.canon": definesSource, "defsdata/monsters.h": monstersHeader}},
	{name: "depdef", sources: map[string]string{"dep/dep.canon": depDefineSource, "dep/monsters.h": monstersHeader}},
	{name: "lp", sources: map[string]string{lpReaderLibFile: lpReaderLib, lpReaderAppFile: lpReaderApp, lpReaderTypFile: lpReaderTyp, lpReaderBakFile: lpReaderBak}},
	{name: "uz", sources: bdUnsetSources},
	{name: "nv", sources: bdNeverSources, noForm: bdOwed113},
	{name: "uk", sources: map[string]string{"uk/uk.canon": bdUnionKeySrc}},
}

// bdUnionKeySrc is a literal union over a ref into a keyed list keyed by an enum: its base is that member's wire (CODEGEN.md §5.8).
const bdUnionKeySrc = `/// A literal union over a ref keyed by an enum.
package uk

/// An event.
enum Ev { ea, eb }

/// An element, keyed by its event.
record E {
  /// Its key.
  ev: Ev
}

/// The events.
let evs: [E] keyed by ev = [{ ev: ea }, { ev: eb }]

/// A ref and a union over it.
record H {
  /// A ref.
  other: ref evs
  /// A ref or a literal.
  u: ref evs | "ea" = other
}

/// A ref equal to the literal.
let h: H = { other: ea }

/// A ref that is not.
let h2: H = { other: eb }

emit json { out: "@out/json/uk/" }
emit bin { out: "@out/bin/uk/" }
emit go { out: "@out/go/uk", package: "uk", mode: data }
`

func init() { bdProjects = append(bdProjects, bdEmptySources...) }

// bdUnsetSources are the fixture of TestBinDriverHeldKeys: zones, keyed by an id of lib's baked items {sword, axe}, whose rows ref the list itself in a map's keys and as the keys of keyed lists inside them.
var bdUnsetSources = map[string]string{
	"lib/lib.canon": fmt.Sprintf(unsetLib, unsetItems(unsetBuilt)),
	"uz/uz.canon":   fmt.Sprintf(unsetSrc, bdWideDecl(), unsetRow("sword", "", "")+unsetRow("axe", "", "")),
}

// bdWideDecl is Wide's fields before its key.
func bdWideDecl() string {
	decl, _ := unsetWideFields()
	return decl
}

// bdBuilt is a project built once, whatever test asks first, with its module on disk and the driver of each package built as asked.
type bdBuilt struct {
	pr   bdProject
	once sync.Once
	d    *dataBuild
	dir  string
	mu   sync.Mutex
	exes map[string]*bdExe
}

// bdExe is one driver built once.
type bdExe struct {
	once sync.Once
	path string
	err  error
}

var bdCache sync.Map

// bdBuild is the project pr built, its module written with each package's driver under drv_<package>.
func bdBuild(t *testing.T, pr bdProject) *bdBuilt {
	t.Helper()
	v, _ := bdCache.LoadOrStore(pr.name, &bdBuilt{exes: map[string]*bdExe{}})
	b := v.(*bdBuilt)
	b.once.Do(func() {
		b.pr = pr
		b.d = bdBuildData(t, pr)
		files := maps.Clone(b.d.files)
		for _, pkg := range bdPackages(b.d) {
			p := b.d.pkgs[pkg]
			drv, err := gogen.DriverSource(p, bdGoEmit(p))
			if err != nil || len(drv) != 1 {
				t.Fatalf("DriverSource of %s: %d files: %v", pkg, len(drv), err)
			}
			files["drv_"+pkg+"/main.go"] = drv[0].Content
		}
		files[goMod] = []byte("module " + bdModule(b.d) + "\n\ngo " + goVersion(t) + "\n")
		dir, err := os.MkdirTemp(bdDir, pr.name+"-")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range sortedPaths(files) {
			path := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(path), dataDirPerm); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, files[p], dataFilePerm); err != nil {
				t.Fatal(err)
			}
		}
		b.dir = dir
	})
	if b.dir == "" {
		t.Fatalf("project %s did not build (the first test to need it says why)", pr.name)
	}
	return b
}

// bdGoEmit is the go emit of p.
func bdGoEmit(p *ir.Package) *ir.Emit {
	for _, e := range p.Emits {
		if e.Target == ir.TargetGo {
			return e
		}
	}
	return nil
}

// bdExeOf is the driver of package pkg built, with vet, once.
func bdExeOf(t *testing.T, b *bdBuilt, pkg string) string {
	t.Helper()
	b.mu.Lock()
	x, ok := b.exes[pkg]
	if !ok {
		x = &bdExe{}
		b.exes[pkg] = x
	}
	b.mu.Unlock()
	x.once.Do(func() {
		x.path = filepath.Join(b.dir, "drv_"+pkg+".exe")
		for _, args := range [][]string{{"vet", "./drv_" + pkg}, {"build", "-ldflags=-s -w", "-o", x.path, "./drv_" + pkg}} {
			cmd := exec.Command("go", args...)
			cmd.Dir = b.dir
			if out, err := cmd.CombinedOutput(); err != nil {
				x.err = fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
				return
			}
		}
	})
	if x.err != nil {
		t.Fatal(x.err)
	}
	return x.path
}

// bdDifferential is the comparison of package pkg's driver with binwire.Verdict: the held sets of its reader, and its driver as the command (the driver of the reader the differential tests share the line protocol of).
func bdDifferential(t *testing.T, b *bdBuilt, pkg string, mode ...string) *differential {
	t.Helper()
	p := b.d.pkgs[pkg]
	e := bdGoEmit(p)
	var pkgs []*ir.Package
	for _, name := range slices.Sorted(maps.Keys(b.d.pkgs)) {
		pkgs = append(pkgs, b.d.pkgs[name])
	}
	pl, held := ir.PlanGoNames(p, e), bindiff.HeldOf(pkgs, p, e)
	x := &differential{p: p, pkgs: pkgs, pl: pl, held: held, lists: ownerLists(p, pkgs, pl, held), vals: map[string]*ir.Value{}}
	exe := bdExeOf(t, b, pkg)
	x.cmd = bdCmd(exe, mode...)
	for _, v := range p.Values {
		x.vals[v.Name] = v
	}
	return x
}

// bdFiles are, for each value of package pkg, its good file, its directed hostile files (strict mode) and n seeded mutants, but for those its project leaves out (bdProject.noForm).
func bdFiles(t *testing.T, b *bdBuilt, pkg string, n int) []diffFile {
	t.Helper()
	var out []diffFile
	for _, v := range bdEmitted(b.d.pkgs[pkg]) {
		bv := bdValue(t, b.d, pkg, v.Name)
		out = append(out, diffFile{v.Name, "as built", bv.file})
		cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				out = append(out, diffFile{v.Name, c.Name, c.File})
			}
		}
		dropped := 0
		for i, m := range bindiff.Mutants(bv.file, n) {
			if b.pr.noForm != "" && bdNoForm(bv, m.File) {
				dropped++
				continue
			}
			out = append(out, diffFile{v.Name, fmt.Sprintf("mutant %d %v", i, m.Ops), m.File})
		}
		if dropped > 0 {
			t.Logf("%s: %d mutants left out: %s", v.Name, dropped, b.pr.noForm)
		}
	}
	return out
}

// bdNoForm reports a file of bv's value on which binwire.Verdict gives no verdict, ErrNoForm.
func bdNoForm(bv binValue, file []byte) bool {
	_, err := binwire.Verdict(bv.p, bv.v, file, binwire.Reader{})
	return errors.Is(err, binwire.ErrNoForm)
}

// bdBuildData builds project pr through the real pipeline.
func bdBuildData(t *testing.T, pr bdProject) *dataBuild {
	t.Helper()
	src := pr.src
	switch {
	case pr.sources != nil:
		src = bdSourcesDir(t, pr.sources)
	case pr.edit != nil:
		src = bdTree(t, pr.src, pr.edit)
	}
	d := &dataBuild{files: projectBuild(t, src, pr.allow...), pkgs: map[string]*ir.Package{}}
	d.files[goMod] = []byte("module " + dataModule + "\n\ngo " + goVersion(t) + "\n")
	a, err := openProject(t, src).Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range a.IR() {
		d.pkgs[p.Name] = p
	}
	return d
}

// bdSourcesDir writes the sources (path to text, beside the project file) in a new directory.
func bdSourcesDir(t *testing.T, sources map[string]string) string {
	t.Helper()
	files := map[string][]byte{dataProjectFile: []byte(dataProjectHead)}
	for p, s := range sources { //canon:unordered each file alone
		files[p] = []byte(s)
	}
	return writeSourceTree(t, files)
}

// writeSourceTree writes files in a new directory.
func writeSourceTree(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for _, p := range sortedPaths(files) {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), dataDirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, files[p], dataFilePerm); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// bdTree is a copy of directory src in a new directory, edit applied to each file by its path (nil drops it).
func bdTree(t *testing.T, src string, edit func(string, []byte) []byte) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if body = edit(filepath.ToSlash(rel), body); body == nil {
			return nil
		}
		to := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(to), dataDirPerm); err != nil {
			return err
		}
		return os.WriteFile(to, body, dataFilePerm)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// bdPackages are the packages of d with a go data emit, which a driver reads.
func bdPackages(d *dataBuild) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(d.pkgs)) {
		if e := bdGoEmit(d.pkgs[name]); e != nil && e.Mode == ir.ModeData {
			out = append(out, name)
		}
	}
	return out
}

// bdEmitted are the values of p the emit of its go copy writes, which a driver opens: a @reload value has no public Open.
func bdEmitted(p *ir.Package) []*ir.Value {
	e := bdGoEmit(p)
	var out []*ir.Value
	for _, v := range p.Values {
		if (len(e.Values) == 0 || slices.Contains(e.Values, v.Name)) && !v.Reload {
			out = append(out, v)
		}
	}
	return out
}

// bdModule is the Go module the emits of d write: the import path of its first go emit, less the emit's directory.
func bdModule(d *dataBuild) string {
	e := bdGoEmit(d.pkgs[bdPackages(d)[0]])
	return strings.TrimSuffix(e.GoImport, "/"+strings.TrimPrefix(e.Out, outRoot))
}

// bdValue is the value name of package pkg with its encoded file, which emit bin writes under bin/<package>/ or bin/.
func bdValue(t *testing.T, d *dataBuild, pkg, name string) binValue {
	t.Helper()
	for _, v := range d.pkgs[pkg].Values {
		for _, path := range []string{dataBinPath(pkg, name), binReadBins + name + dataExt} {
			if file, ok := d.files[path]; ok && v.Name == name {
				return binValue{p: d.pkgs[pkg], v: v, file: file}
			}
		}
	}
	t.Fatalf("no file for %s.%s", pkg, name)
	return binValue{}
}
