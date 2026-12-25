package golden

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// What a C driver is built from: the binary runtime beside each data emit, and the extensions of the generated files; the one host testkit/cc serves (DECISIONS 741), and the line logged on another.
const (
	cHost       = "linux"
	cLeftOut    = "host %s is not linux, which the C harness serves alone (DECISIONS 741): no C driver is built or judged"
	cBinRuntime = "canon_c_bin.c"
	cProgSuffix = ".prog"
	cObjSuffix  = ".o"
)

// cExts are the extensions of the files an emit c writes.
var cExts = []string{".h", ".c"}

// readsC reports that the C drivers are built and judged on the host goos: elsewhere testkit/cc would skip the whole test, and they are left out instead.
func readsC(goos string) bool { return cc.Serves(goos) }

// targets are the readerTargets b's drivers read on its host.
func (b *binBuilt) targets() []ir.Target {
	return slices.DeleteFunc(slices.Clone(readerTargets), func(t ir.Target) bool { return t == ir.TargetC && !readsC(b.goos) })
}

// cBuild is one way the C drivers are built (ADR-0031 §5.2): the drivers' name, the row and the flags beside its own.
type cBuild struct {
	name      string
	row       cc.Row
	flags     []string
	sanitized bool
}

// cBuilds are gcc and clang at -O2, then gcc under AddressSanitizer and UndefinedBehaviorSanitizer.
func cBuilds(t *testing.T) []cBuild {
	t.Helper()
	var out []cBuild
	rows := cHosted(t)
	for _, row := range rows {
		out = append(out, cBuild{filepath.Base(row.Compiler) + plainTag, row, []string{cOptO2}, false})
	}
	return append(out, cBuild{filepath.Base(rows[0].Compiler) + sanitizedTag, rows[0], []string{cOptO2, cSanitizers, cNoRecover}, true})
}

// cEmitOf is the first emit c of p, nil for none.
func cEmitOf(p *ir.Package) *ir.Emit {
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
	if i < 0 {
		return nil
	}
	return p.Emits[i]
}

// cSources are the C of b and the driver of each of pkgs, by path under the project, and the sources each package's driver links: the driver, the binary runtime, its .gen.c and those of the packages it imports, directly or not.
func (b *binBuilt) cSources(t *testing.T, pkgs []*ir.Package) (files map[string][]byte, sources map[string][]string) {
	t.Helper()
	dirs := map[string]bool{}
	for _, p := range b.pkgs {
		if e := cEmitOf(p); e != nil {
			dirs[e.Dir] = true
		}
	}
	files, sources = map[string][]byte{}, map[string][]string{}
	for q, body := range b.out { //canon:unordered each file alone
		if dirs[path.Dir(q)] && slices.Contains(cExts, path.Ext(q)) {
			files[q] = body
		}
	}
	for _, p := range pkgs {
		e := dataEmit(p, ir.TargetC)
		drv, err := cgen.DriverSource(ir.CopyOf(b.proj, p, e), e)
		if err != nil || len(drv) != 1 {
			t.Fatalf("DriverSource of %s: %d files: %v", p.Name, len(drv), err)
		}
		at := path.Join(e.Dir, drv[0].Path)
		files[at] = drv[0].Content
		sources[p.Name] = b.cLinked(t, p, []string{at, path.Join(e.Dir, cBinRuntime)})
	}
	return files, sources
}

// cLinked are met, then the .gen.c of p and of the packages it imports, directly or not, met does not hold.
func (b *binBuilt) cLinked(t *testing.T, p *ir.Package, met []string) []string {
	t.Helper()
	e := cEmitOf(p)
	if e == nil {
		t.Fatalf("%s: a data emit c imports it and it has no emit c", p.Name)
	}
	src := path.Join(e.Dir, lastSegment(p.Name)+cSourceSuffix)
	if slices.Contains(met, src) {
		return met
	}
	met = append(met, src)
	for _, imp := range p.Imports {
		met = b.cLinked(t, b.pkg(imp.Name), met)
	}
	return met
}

// drivers writes files in a new directory, compiles each source once on cb's row, and links the program of each package of sources.
func (cb cBuild) drivers(t *testing.T, files map[string][]byte, sources map[string][]string) map[string]string {
	t.Helper()
	dir := workDir(t, "c")
	writeFiles(t, dir, files)
	all := slices.Compact(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(sources))...))))
	each.Row(t, all, func(src string) string { return cb.name + " " + src }, func(t *testing.T, _ int, src string) {
		cc.Object(t, dir, cb.row, filepath.FromSlash(src), cb.flags...)
	})
	if t.Failed() {
		t.FailNow()
	}
	progs := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		args := slices.Clone(cb.flags)
		for _, src := range sources[name] {
			args = append(args, filepath.FromSlash(src)+cObjSuffix)
		}
		cmd := exec.Command(cb.row.Compiler, append(args, cLinkOut, name+cProgSuffix)...)
		cmd.Dir = dir
		if out, err := cxx.Compile(cmd); err != nil {
			t.Fatalf("%s: link %s: %v\n%s", cb.name, name, err, out)
		}
		progs[name] = filepath.Join(dir, name+cProgSuffix)
	}
	return progs
}

// cExe is the driver of p's data emit c that prog is, built as cb.
func (b *binBuilt) cExe(cb cBuild, p *ir.Package, prog string) *binExe {
	e := dataEmit(p, ir.TargetC)
	return &binExe{name: cb.name, target: ir.TargetC, p: p, e: e, held: bindiff.HeldOf(b.pkgs, p, e), mode: binwire.Strict, sanitized: cb.sanitized,
		start: func(mode ...string) *exec.Cmd { return exec.Command(prog, mode...) }}
}

// cExes are the C drivers of b: each package with a c data emit, built every way of cBuilds; none on a host readsC refuses.
func (b *binBuilt) cExes(t *testing.T) []*binExe {
	t.Helper()
	pkgs := b.emitted(ir.TargetC)
	if len(pkgs) == 0 || !readsC(b.goos) {
		return nil
	}
	files, sources := b.cSources(t, pkgs)
	var exes []*binExe
	for _, cb := range cBuilds(t) {
		progs := cb.drivers(t, files, sources)
		for _, p := range pkgs {
			exes = append(exes, b.cExe(cb, p, progs[p.Name]))
		}
	}
	return exes
}

// cPlant is a text of the generated C replaced by another, in the file of that base name in the package's emit c directory.
type cPlant struct{ file, from, to string }

// cPlanted is the gcc -O2 driver of package name of b with plant in its files, every place of the text replaced; it fails t when the file does not hold it.
func (b *binBuilt) cPlanted(t *testing.T, name string, plant cPlant) *binExe {
	t.Helper()
	p := b.pkg(name)
	files, sources := b.cSources(t, []*ir.Package{p})
	at := path.Join(cEmitOf(p).Dir, plant.file)
	if !bytes.Contains(files[at], []byte(plant.from)) {
		t.Fatalf("%s does not hold %q", at, plant.from)
	}
	files[at] = bytes.ReplaceAll(files[at], []byte(plant.from), []byte(plant.to))
	cb := cBuilds(t)[0]
	return b.cExe(cb, p, cb.drivers(t, files, sources)[name])
}

// appendEmits adds to each source of the examples' copy at proj the emit c of acceptanceCEmits.
func appendEmits(t *testing.T, proj string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(acceptanceCEmits)) {
		at := filepath.Join(proj, filepath.FromSlash(name))
		src, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), cEmitHead) {
			t.Fatalf("%s declares an emit c of its own: the one the test adds would be a second", name)
		}
		writeFiles(t, proj, map[string][]byte{name: append(src, acceptanceCEmits[name]...)})
	}
}
