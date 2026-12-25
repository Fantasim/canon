package progen_test

import (
	"context"
	"flag"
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
	"time"

	"github.com/fantasim/canonlang/internal/binwire"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// bdriver is one built driver: a reader of the values data emit e of package p selects, the mode its verdicts are
// judged in and the ids it holds; cmd starts it under ctx, and limit bounds one run of it.
type bdriver struct {
	name  string
	p     *ir.Package
	e     *ir.Emit
	held  binwire.Held
	mode  binwire.Mode
	cmd   func(ctx context.Context) *exec.Cmd
	limit time.Duration
}

// flagBinLimit bounds one run of a driver: a reader that never ends on a mutant fails the run, naming it (SPEC §1).
var flagBinLimit = flag.Duration("progen.binlimit", binDriverLimit, "the longest one run of a binary reader's driver may take")

// readerTargets are the targets whose readers every run must build at least one driver of on the host goos.
func readerTargets(goos string) []ir.Target {
	all := []ir.Target{ir.TargetGo, ir.TargetCpp, ir.TargetC, ir.TargetTS}
	return slices.DeleteFunc(all, func(tg ir.Target) bool { return tg == ir.TargetC && !readsC(goos) })
}

// missingTargets are the reader targets none of drivers reads in.
func missingTargets(drivers []*bdriver) []ir.Target {
	return slices.DeleteFunc(readerTargets(hostOS), func(tg ir.Target) bool {
		return slices.ContainsFunc(drivers, func(d *bdriver) bool { return d.e.Target == tg })
	})
}

// bemit is a data emit and its package.
type bemit struct {
	p *ir.Package
	e *ir.Emit
}

// dataEmits are the data emits of target in b's packages, in package then declaration order.
func (b *bbuilt) dataEmits(target ir.Target) []bemit {
	var out []bemit
	for _, p := range b.pkgs {
		for _, e := range p.Emits {
			if e.Target == target && e.Mode == ir.ModeData {
				out = append(out, bemit{p, e})
			}
		}
	}
	return out
}

// drivers builds every data emit's driver of b under work: Go, C++ with each compiler but libc++'s rows, C each way
// of builds, TypeScript.
// A target whose drivers do not build gives its error and none of them; the others are still built.
func (b *bbuilt) drivers(t *testing.T, work string, builds []cbuild) ([]*bdriver, []error) {
	t.Helper()
	var out []*bdriver
	var errs []error
	gos, err := b.goDrivers(filepath.Join(work, kindGo))
	out, errs = keepBuilt(out, errs, gos, err)
	cpps, cppErrs := b.cppDrivers(t, filepath.Join(work, kindCpp))
	out, errs = append(out, cpps...), append(errs, cppErrs...)
	cs, cErrs := b.cDrivers(filepath.Join(work, kindC), builds)
	out, errs = append(out, cs...), append(errs, cErrs...)
	tss, err := b.tsDrivers(t, filepath.Join(work, kindTS))
	out, errs = keepBuilt(out, errs, tss, err)
	return out, errs
}

// keepBuilt adds built to out, or err to errs when the build failed.
func keepBuilt(out []*bdriver, errs []error, built []*bdriver, err error) ([]*bdriver, []error) {
	if err != nil {
		return out, append(errs, err)
	}
	return append(out, built...), errs
}

// driverName is a driver's directory and binary name: its package, then its emit's place among them.
func driverName(p *ir.Package, k int) string {
	return fmt.Sprintf("%s%s_%d", binDriverPrefix, strings.ReplaceAll(p.Name, ".", "_"), k)
}

// goModuleOf is the root and module path of the go_module e's directory lies under (CODEGEN.md §2.8).
func (b *bbuilt) goModuleOf(e *ir.Emit) (string, string, error) {
	for _, gm := range b.proj.GoModules {
		r, ok := b.proj.Root(gm.Root)
		if ok && strings.HasPrefix(e.Dir+"/", r.Path+"/") {
			return r.Path, gm.Module, nil
		}
	}
	return "", "", fmt.Errorf("%w: %s", errBinNoModule, e.Dir)
}

// goDrivers writes, per Go module, its Go outputs and a main package per go data emit, and builds them in one go build.
func (b *bbuilt) goDrivers(work string) ([]*bdriver, error) {
	args := map[string][]string{}
	var out []*bdriver
	for k, be := range b.dataEmits(ir.TargetGo) {
		root, module, err := b.goModuleOf(be.e)
		if err != nil {
			return nil, err
		}
		dir := filepath.Join(work, filepath.FromSlash(root))
		if args[dir] == nil {
			args[dir] = []string{"build", "-o", filepath.Join(dir, binExeDir) + string(filepath.Separator)}
			if err := b.writeTree(dir, root, binGoExt, goModText(module)); err != nil {
				return nil, err
			}
		}
		files, err := gogen.DriverSource(be.p, be.e)
		if err != nil {
			return nil, err
		}
		name := driverName(be.p, k)
		if err := writeTypedFile(filepath.Join(dir, name, binGoMain), files[0].Content); err != nil {
			return nil, err
		}
		args[dir] = append(args[dir], "./"+name)
		exe := filepath.Join(dir, binExeDir, name)
		out = append(out, &bdriver{name: kindGo, p: be.p, e: be.e, held: bindiff.HeldOf(b.pkgs, be.p, be.e), mode: binwire.Strict,
			cmd: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, exe) }, limit: *flagBinLimit})
	}
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod -trimpath", "GOPROXY=off", "GOWORK=off")
	for _, dir := range slices.Sorted(maps.Keys(args)) {
		if res, err := command(dir, env, binDriverTimeout, goTool, args[dir]...); err != nil {
			return nil, fmt.Errorf("%w\n%s", err, clip(string(res)))
		}
	}
	return out, nil
}

// writeTree writes every output of b under root ("" for all) whose extension exts names into dir, root stripped, and
// go.mod when mod is not empty.
func (b *bbuilt) writeTree(dir, root, exts, mod string) error {
	if mod != "" {
		if err := writeTypedFile(filepath.Join(dir, goModFile), []byte(mod)); err != nil {
			return err
		}
	}
	for q, body := range b.out { //canon:unordered each file alone
		rest, ok := strings.CutPrefix(q, root+"/")
		if root == "" {
			rest, ok = q, true
		}
		if ok && path.Ext(q) != "" && strings.Contains(exts, path.Ext(q)) {
			if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(rest)), body); err != nil {
				return err
			}
		}
	}
	return nil
}

// cppRoot is the deepest directory holding e's directory and every cpp emit's of the packages p imports.
func cppRoot(p *ir.Package, e *ir.Emit) string {
	root := e.Dir
	for _, imp := range p.Imports {
		for _, ie := range imp.Emits {
			if ie.Target == ir.TargetCpp {
				root = commonDir(root, ie.Dir)
			}
		}
	}
	return root
}

// commonDir is the deepest directory above root, root included, that holds dir; it stops where path.Dir does.
func commonDir(root, dir string) string {
	for !strings.HasPrefix(dir+"/", root+"/") && path.Dir(root) != root {
		root = path.Dir(root)
	}
	return root
}

// cppDrivers writes each cpp data emit's tree and driver and compiles it with every compiler at cxx.Flags: the
// drivers that compiled, and an error per driver that did not.
func (b *bbuilt) cppDrivers(t *testing.T, work string) ([]*bdriver, []error) {
	t.Helper()
	compilers := slices.DeleteFunc(cxx.Compilers(t), func(cc string) bool { return strings.Contains(filepath.Base(cc), binLibcxx) })
	var all []*bdriver
	var jobs []func() error
	for k, be := range b.dataEmits(ir.TargetCpp) {
		dir := filepath.Join(work, driverName(be.p, k))
		sources, err := b.cppTree(dir, be.p, be.e)
		if err != nil {
			return nil, []error{err}
		}
		for _, cc := range compilers {
			bin := filepath.Join(dir, filepath.Base(cc)+binExeSuffix)
			jobs = append(jobs, func() error { return compileDriver(cc, dir, bin, sources) })
			all = append(all, &bdriver{name: filepath.Base(cc), p: be.p, e: be.e, held: bindiff.HeldOf(b.pkgs, be.p, be.e), mode: binwire.Strict,
				cmd: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, bin) }, limit: *flagBinLimit})
		}
	}
	var out []*bdriver
	var errs []error
	for i, err := range runJobs(jobs) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", all[i].name, all[i].e.Dir, err))
			continue
		}
		out = append(out, all[i])
	}
	return out, errs
}

// cppTree writes the C++ under p's root and its driver beside p's header into dir; the sources to compile.
func (b *bbuilt) cppTree(dir string, p *ir.Package, e *ir.Emit) ([]string, error) {
	root := cppRoot(p, e)
	if err := b.writeTree(dir, root, binCppExts, ""); err != nil {
		return nil, err
	}
	var sources []string
	header := ""
	last := p.Name[strings.LastIndex(p.Name, ".")+1:]
	for _, q := range slices.Sorted(maps.Keys(b.out)) {
		rest, ok := strings.CutPrefix(q, root+"/")
		switch {
		case !ok:
		case path.Ext(q) == binCppSource:
			sources = append(sources, rest)
		case path.Base(q) == last+binGenHeader && path.Dir(q) == e.Dir:
			header = path.Dir(rest)
		}
	}
	drv, err := cppgen.DriverSource(p, e)
	if err != nil {
		return nil, err
	}
	at := path.Join(header, drv[0].Path)
	return append(sources, at), writeTypedFile(filepath.Join(dir, filepath.FromSlash(at)), drv[0].Content)
}

// compileDriver compiles sources under dir with cc into bin.
func compileDriver(cc, dir, bin string, sources []string) error {
	args := append(slices.Clone(cxx.Flags), "-I", dir, outputFlag, bin)
	for _, s := range sources {
		args = append(args, filepath.Join(dir, filepath.FromSlash(s)))
	}
	if out, err := cxx.Compile(exec.Command(cc, args...)); err != nil {
		return fmt.Errorf("%s: %w\n%s", filepath.Base(cc), err, clip(string(out)))
	}
	return nil
}

// runJobs runs jobs at once (cxx bounds the compilers running) and returns each job's error.
func runJobs(jobs []func() error) []error {
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Go(func() { errs[i] = j() })
	}
	wg.Wait()
	return errs
}

// tsDrivers writes every TypeScript output and a driver per ts data emit beside its module, compiles them with the
// first TypeScript compiler, and runs each with node.
func (b *bbuilt) tsDrivers(t *testing.T, work string) ([]*bdriver, error) {
	t.Helper()
	emits := b.dataEmits(ir.TargetTS)
	if len(emits) == 0 {
		return nil, nil
	}
	tc := tsc.Find(t)
	src, js := filepath.Join(work, tsDir), filepath.Join(work, jsDir)
	if err := b.writeTree(src, "", binTSExt, ""); err != nil {
		return nil, err
	}
	var out []*bdriver
	var drivers []string
	for _, be := range emits {
		drv, err := tsgen.DriverSource(ir.CopyOf(b.proj, be.p, be.e), be.e)
		if err != nil {
			return nil, err
		}
		at := filepath.Join(src, filepath.FromSlash(path.Join(be.e.Dir, drv[0].Path)))
		if err := writeTypedFile(at, drv[0].Content); err != nil {
			return nil, err
		}
		drivers = append(drivers, at)
		script := filepath.Join(js, filepath.FromSlash(strings.TrimSuffix(path.Join(be.e.Dir, drv[0].Path), binTSExt)+binJSExt))
		out = append(out, &bdriver{name: nodeTargetName, p: be.p, e: be.e, held: bindiff.HeldOf(b.pkgs, be.p, be.e), mode: binwire.TypeScript,
			cmd: func(ctx context.Context) *exec.Cmd {
				c := exec.CommandContext(ctx, tc.Node, script)
				c.Dir = js
				return c
			},
			limit: *flagBinLimit})
	}
	args := append([]string{tc.Compilers[0].Script, "--outDir", js, "--rootDir", src}, tsc.Args(tc.Typings, drivers...)...)
	if res, err := command(work, nil, binDriverTimeout, tc.Node, args...); err != nil {
		return nil, fmt.Errorf("%s: %w\n%s", tc.Compilers[0].Name, err, clip(string(res)))
	}
	return out, writeTypedFile(filepath.Join(js, packageJSON), []byte(binModuleJSON))
}
