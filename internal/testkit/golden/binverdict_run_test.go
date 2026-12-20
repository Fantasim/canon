package golden

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	cxxconfig "github.com/fantasim/canonlang/internal/testkit/cxx/config"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// What a driver is built from and with.
const (
	goExtension  = ".go"
	cppExts      = ".h .cpp .hpp"
	cppSource    = ".cpp"
	tsExt        = ".ts"
	jsExt        = ".js"
	genHeader    = ".gen.h"
	packageJSON  = "package.json"
	moduleType   = "{\"type\":\"module\"}\n"
	driverPrefix = "drv_"
	exeDir       = "exe"
	compileJobs  = 2
	libcxxName   = "libcxx"
	sanitizedTag = " asan+ubsan"
	plainTag     = " -O2"

	sanitizerLostFmt = "%s cannot link a program under the sanitizers: its sanitized rows are not run (DECISIONS 718):\n%s"
)

// sanitizeFlags are the flags of the sanitized C++ build (ADR-0028 §9.6).
var sanitizeFlags = append(slices.Clone(cxx.SanitizerFlags), "-fno-omit-frame-pointer")

// binExe is one built driver: a reader of the values of package p its emit e selects, in the mode its verdicts are judged in, holding held; start gives the command that runs it in an argument mode ("" for the verdict dump).
type binExe struct {
	name      string
	target    ir.Target
	p         *ir.Package
	e         *ir.Emit
	held      binwire.Held
	mode      binwire.Mode
	sanitized bool
	start     func(mode ...string) *exec.Cmd
}

// values are the values of p the emit of e selects, which its driver opens: a @reload value has no public Open in Go and C++ (CODEGEN.md §5.9), which read it through its snapshot's Load and Reload; TypeScript opens it with open<V>.
func (x *binExe) values(t *testing.T) []*ir.Value {
	t.Helper()
	vs, err := ir.EmitValues(x.p, x.e)
	if err != nil {
		t.Fatal(err)
	}
	if x.target == ir.TargetTS {
		return vs
	}
	return slices.DeleteFunc(slices.Clone(vs), func(v *ir.Value) bool { return v.Reload })
}

// drive runs x on reqs in an argument mode, its blocks parsed (ADR-0028 §9.6 Decision 1).
func (x *binExe) drive(reqs []bindiff.Request, mode ...string) ([]bindiff.Result, error) {
	return bindiff.Run(x.start(mode...), reqs)
}

// exesOf holds, per project, the memo of its drivers.
var exesOf sync.Map

// readers are the drivers of every package of b with a data emit, in package, then target order: Go, C++ with g++ and clang++ at -O2 and under the sanitizers, TypeScript.
func (b *binBuilt) readers(t *testing.T) []*binExe {
	t.Helper()
	v, _ := exesOf.LoadOrStore(b, &memo.Memo[[]*binExe]{})
	exes := v.(*memo.Memo[[]*binExe]).Get(t, "the drivers", func() []*binExe {
		tc := b.tsToolchain(t)
		return slices.Concat(b.goExes(t), b.cppExes(t), b.tsExes(t, tc))
	})
	if len(exes) == 0 {
		t.Fatal("the drivers: none built")
	}
	return exes
}

// emitted are the packages of b that have a data emit of target.
func (b *binBuilt) emitted(target ir.Target) []*ir.Package {
	var out []*ir.Package
	for _, p := range b.pkgs {
		if dataEmit(p, target) != nil {
			out = append(out, p)
		}
	}
	return out
}

// goModule is the root directory and the module path of the Go module p's go data emit e is written in: the closest root of project.canon with a go_module that e's directory lies under (CODEGEN.md §2.8).
func (b *binBuilt) goModule(t *testing.T, e *ir.Emit) (root, module string) {
	t.Helper()
	for _, gm := range b.proj.GoModules {
		r, ok := b.proj.Root(gm.Root)
		if ok && strings.HasPrefix(e.Dir+"/", r.Path+"/") && e.GoImport == gm.Module+strings.TrimPrefix(e.Dir, r.Path) {
			return r.Path, gm.Module
		}
	}
	t.Fatalf("no go_module holds the Go emit %s (import %s)", e.Dir, e.GoImport)
	return "", ""
}

// goTree writes the module Go drivers are built in: every Go output of b under root, the root stripped, with go.mod.
func (b *binBuilt) goTree(t *testing.T, dir, root, module string) {
	t.Helper()
	files := map[string][]byte{goModFile: []byte("module " + module + "\n\ngo " + goLang(t) + "\n")}
	for p, body := range b.out { //canon:unordered each file alone
		if rest, ok := strings.CutPrefix(p, root+"/"); ok && strings.HasSuffix(p, goExtension) {
			files[rest] = body
		}
	}
	writeFiles(t, dir, files)
}

// goLang is the language version of the Go that runs the tests.
func goLang(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "go")
}

// goModuleDir is a module Go drivers are built in: its directory, and the arguments of the one `go build` that builds them all.
type goModuleDir struct {
	dir  string
	args []string
}

// goExes are the Go drivers of b: for each module its packages have, one main package per package with a go data emit, built together.
func (b *binBuilt) goExes(t *testing.T) []*binExe {
	t.Helper()
	mods := map[string]*goModuleDir{}
	var exes []*binExe
	for _, p := range b.emitted(ir.TargetGo) {
		e := dataEmit(p, ir.TargetGo)
		root, module := b.goModule(t, e)
		m := mods[root]
		if m == nil {
			m = &goModuleDir{dir: workDir(t, "go")}
			m.args = []string{"build", "-o", filepath.Join(m.dir, exeDir) + string(filepath.Separator)}
			b.goTree(t, m.dir, root, module)
			mods[root] = m
		}
		files, err := gogen.DriverSource(p, e)
		if err != nil || len(files) != 1 {
			t.Fatalf("DriverSource of %s: %d files: %v", p.Name, len(files), err)
		}
		name := driverPrefix + strings.ReplaceAll(p.Name, ".", "_")
		writeFiles(t, m.dir, map[string][]byte{name + "/main.go": files[0].Content})
		m.args = append(m.args, "./"+name)
		exe := filepath.Join(m.dir, exeDir, name)
		exes = append(exes, &binExe{name: "go", target: ir.TargetGo, p: p, e: e, held: bindiff.HeldOf(b.pkgs, p, e), mode: binwire.Strict,
			start: func(mode ...string) *exec.Cmd { return exec.Command(exe, mode...) }})
	}
	for _, root := range slices.Sorted(maps.Keys(mods)) {
		cmd := exec.Command("go", mods[root].args...)
		cmd.Dir = mods[root].dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(mods[root].args, " "), err, out)
		}
	}
	return exes
}

// cppRoot is the directory the C++ of p's data emit is compiled from, as paths under the project: the emit's directory, or the one above it and the emits of the packages it imports (their headers are `<package>/<package>.gen.h` under it).
func (b *binBuilt) cppRoot(p *ir.Package, e *ir.Emit) string {
	root := e.Dir
	for _, imp := range p.Imports {
		if i := slices.IndexFunc(imp.Emits, func(ie *ir.Emit) bool { return ie.Target == ir.TargetCpp }); i >= 0 {
			root = commonDir(root, imp.Emits[i].Dir)
		}
	}
	return root
}

// commonDir is the deepest directory that holds both root and other, root itself when it holds other.
func commonDir(root, other string) string {
	for !strings.HasPrefix(other+"/", root+"/") {
		root = path.Dir(root)
	}
	return root
}

// cppBuild is one C++ driver to compile: the package, its compiler, whether the sanitizers are on, and where its sources are.
type cppBuild struct {
	p       *ir.Package
	e       *ir.Emit
	cc      string
	san     bool
	dir     string
	sources []string
	include string
}

// exe is the driver cb builds, as a binExe with its binary's path.
func (b *binBuilt) exe(cb cppBuild) (*binExe, string) {
	name := filepath.Base(cb.cc) + plainTag
	if cb.san {
		name = filepath.Base(cb.cc) + sanitizedTag
	}
	bin := filepath.Join(cb.dir, fmt.Sprintf("%s-%t", filepath.Base(cb.cc), cb.san))
	x := &binExe{name: name, target: ir.TargetCpp, p: cb.p, e: cb.e, held: bindiff.HeldOf(b.pkgs, cb.p, cb.e), mode: binwire.Strict, sanitized: cb.san,
		start: func(mode ...string) *exec.Cmd { return exec.Command(bin, mode...) }}
	return x, bin
}

// cppBuilds are every driver to compile: each package with a cpp data emit, with each compiler, plain, and sanitized when b has a hostile set to read under them.
func (b *binBuilt) cppBuilds(t *testing.T) []cppBuild {
	t.Helper()
	all, include := cxx.Toolchain(t)
	compilers := slices.DeleteFunc(all, func(cc string) bool { return strings.Contains(filepath.Base(cc), libcxxName) })
	var out []cppBuild
	for _, p := range b.emitted(ir.TargetCpp) {
		e := dataEmit(p, ir.TargetCpp)
		dir, sources := b.cppTree(t, p, e)
		for _, cc := range compilers {
			out = append(out, cppBuild{p, e, cc, false, dir, sources, include})
			if b.dir != "" && sanitizersLink(t, cc) {
				out = append(out, cppBuild{p, e, cc, true, dir, sources, include})
			}
		}
	}
	return out
}

// sanitizerReporter is the part of testing.T the sanitizer probe uses, so a test can stand in for it.
type sanitizerReporter interface {
	Helper()
	Logf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// sanitizersLink reports whether cc links a program under the sanitizers (MinGW's g++ cannot): a row that cannot is skipped and logged with the compiler's output, and fails quoting it under CANON_REQUIRE_CXX (DECISIONS 718).
func sanitizersLink(t sanitizerReporter, cc string) bool {
	t.Helper()
	ok, out := cxx.SanitizersProbe(cc)
	if ok {
		return true
	}
	if cxxconfig.RequireCxx() {
		t.Fatalf(sanitizerLostFmt, filepath.Base(cc), out)
	}
	t.Logf(sanitizerLostFmt, filepath.Base(cc), out)
	return false
}

// cppExes are the C++ drivers of b: each package with a cpp data emit, compiled by g++ and clang++ at -O2 and again under the sanitizers, compileJobs at a time.
func (b *binBuilt) cppExes(t *testing.T) []*binExe {
	t.Helper()
	sem := make(chan struct{}, compileJobs)
	var wg sync.WaitGroup
	builds := b.cppBuilds(t)
	exes, errs := make([]*binExe, len(builds)), make([]error, len(builds))
	for i, cb := range builds {
		x, bin := b.exe(cb)
		exes[i] = x
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			errs[i] = compileCpp(cb, bin)
		})
	}
	wg.Wait()
	failed := false
	for i, err := range errs {
		if err != nil {
			t.Errorf("%s %s: %v", exes[i].p.Name, exes[i].name, err)
			failed = true
		}
	}
	if failed {
		t.FailNow()
	}
	return exes
}

// cppTree writes p's C++ and its driver in a new directory and returns it with the sources to compile, relative to it.
func (b *binBuilt) cppTree(t *testing.T, p *ir.Package, e *ir.Emit) (dir string, sources []string) {
	t.Helper()
	dir = workDir(t, "cpp")
	root := b.cppRoot(p, e)
	files := map[string][]byte{}
	header := ""
	for q, body := range b.out { //canon:unordered each file alone
		rest, ok := strings.CutPrefix(q, root+"/")
		if !ok || !strings.Contains(cppExts, path.Ext(q)) {
			continue
		}
		files[rest] = body
		if path.Ext(q) == cppSource {
			sources = append(sources, rest)
		}
		if strings.HasSuffix(q, "/"+lastSegment(p.Name)+genHeader) {
			header = path.Dir(rest)
		}
	}
	drv, err := cppgen.DriverSource(p, e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("DriverSource of %s: %d files: %v", p.Name, len(drv), err)
	}
	at := path.Join(header, drv[0].Path)
	files[at] = drv[0].Content
	writeFiles(t, dir, files)
	slices.Sort(sources)
	return dir, append(sources, at)
}

// lastSegment is the last segment of a package name.
func lastSegment(name string) string { return name[strings.LastIndex(name, ".")+1:] }

// args are the compiler's arguments to build cb into bin: -O2, the sanitizers when asked, the project's directory and the nlohmann/json directory the testkit found (the generated runtime includes it).
func (cb cppBuild) args(bin string) []string {
	flags := slices.DeleteFunc(slices.Clone(cxx.Flags), func(f string) bool { return strings.HasPrefix(f, "-O") })
	flags = append(flags, "-O2")
	if cb.san {
		flags = append(flags, sanitizeFlags...)
	}
	args := append(flags, "-I", cb.dir, "-I", cb.include, "-o", bin)
	for _, s := range cb.sources {
		args = append(args, filepath.Join(cb.dir, filepath.FromSlash(s)))
	}
	return args
}

// compileCpp compiles cb into bin.
func compileCpp(cb cppBuild, bin string) error {
	if out, err := cxx.Compile(exec.Command(cb.cc, cb.args(bin)...)); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// tsToolchain is the TypeScript toolchain when b has a ts data emit, found before any other driver is built so that a host without it skips at no cost (DECISIONS 718); zero otherwise.
func (b *binBuilt) tsToolchain(t *testing.T) tsc.Toolchain {
	t.Helper()
	if len(b.emitted(ir.TargetTS)) == 0 {
		return tsc.Toolchain{}
	}
	return tsc.Find(t)
}

// tsExes are the TypeScript drivers of b: each package with a ts data emit, its module and driver compiled with the first TypeScript compiler, run by node.
func (b *binBuilt) tsExes(t *testing.T, tc tsc.Toolchain) []*binExe {
	t.Helper()
	pkgs := b.emitted(ir.TargetTS)
	if len(pkgs) == 0 {
		return nil
	}
	src := workDir(t, "ts")
	files := map[string][]byte{}
	for q, body := range b.out { //canon:unordered each file alone
		if path.Ext(q) == tsExt {
			files[q] = body
		}
	}
	out := workDir(t, "tsout")
	var drivers []string
	var exes []*binExe
	for _, p := range pkgs {
		e := dataEmit(p, ir.TargetTS)
		drv, err := tsgen.DriverSource(ir.CopyOf(b.proj, p, e), e)
		if err != nil || len(drv) != 1 {
			t.Fatalf("DriverSource of %s: %d files: %v", p.Name, len(drv), err)
		}
		at := path.Join(e.Dir, drv[0].Path)
		files[at] = drv[0].Content
		drivers = append(drivers, filepath.Join(src, filepath.FromSlash(at)))
		js := strings.TrimSuffix(at, tsExt) + jsExt
		exes = append(exes, &binExe{name: "node", target: ir.TargetTS, p: p, e: e, held: bindiff.HeldOf(b.pkgs, p, e), mode: binwire.TypeScript,
			start: func(mode ...string) *exec.Cmd { return nodeCmd(tc, out, js, mode) }})
	}
	writeFiles(t, src, files)
	args := append([]string{tc.Compilers[0].Script, "--outDir", out, "--rootDir", src}, tsc.Args(tc.Typings, drivers...)...)
	if res, err := exec.Command(tc.Node, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", tc.Compilers[0].Name, err, res)
	}
	writeFiles(t, out, map[string][]byte{packageJSON: []byte(moduleType)})
	return exes
}

// nodeCmd is node running the compiled driver js (a path under out, where it runs) in an argument mode.
func nodeCmd(tc tsc.Toolchain, out, js string, mode []string) *exec.Cmd {
	cmd := exec.Command(tc.Node, append([]string{filepath.Join(out, filepath.FromSlash(js))}, mode...)...)
	cmd.Dir = out
	return cmd
}

// requests write files in a new directory, each as `<n>.cbin`, and return the driver's requests, one per file, of value name; a file of a value another reads is a request of that value.
func requests(t *testing.T, dir string, vals []string, files [][]byte) []bindiff.Request {
	t.Helper()
	reqs := make([]bindiff.Request, len(files))
	for i, f := range files {
		p := filepath.Join(dir, fmt.Sprintf("%05d.cbin", i))
		if err := os.WriteFile(p, f, filePerm); err != nil {
			t.Fatal(err)
		}
		reqs[i] = bindiff.Request{Value: vals[i], Path: p}
	}
	return reqs
}
