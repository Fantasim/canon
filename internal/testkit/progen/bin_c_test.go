package progen_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/must"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// hostOS is the host the C drivers are judged on: cc serves Linux alone, and elsewhere they are left out (DECISIONS 741).
var hostOS = runtime.GOOS

// readsC reports that the C drivers are built, and their files and coverage asked for, on the host goos.
func readsC(goos string) bool { return cc.Serves(goos) }

// withC is p with an emit c: data in the main package, baked in ids, whose table ids it holds (BINARY.md §6.3).
func withC(p *bprog) *bprog {
	q := *p
	q.files = maps.Clone(p.files)
	main := p.name + "/" + p.name + canonExt
	q.files[main] += fmt.Sprintf(binCEmit, p.name)
	if q.c2 = secondValues(p); q.c2 != nil {
		q.files[main] += fmt.Sprintf(binCSecondEmit, p.name, strings.Join(q.c2, ", "))
	}
	q.files[p.name+"/ids/ids"+canonExt] += cEmit(p.name + "/ids")
	return &q
}

// secondValues are the values of p's second C data emit, a part of its public ones, nil for none: every binCSecondEvery
// seed has one.
func secondValues(p *bprog) []string {
	var lets []string
	for _, m := range binPublicLet.FindAllStringSubmatch(p.files[p.name+"/"+p.name+canonExt], -1) {
		lets = append(lets, m[1])
	}
	if p.seed%binCSecondEvery != 0 || len(lets) < binHalf {
		return nil
	}
	sub := binSubset(progen.NewRand(p.seed), lets, true)
	if len(sub) == len(lets) {
		sub = sub[1:]
	}
	return sub
}

// buildAlone builds p by itself, writing nothing.
func buildAlone(p *bprog) error {
	dir, err := writeBinProgs([]*bprog{p})
	defer os.RemoveAll(dir)
	if err == nil {
		_, err = buildBin(dir, nil, nil)
	}
	return err
}

// buildCase is p with its C emits, built by itself: a program C alone refuses is a failure, as any other.
func buildCase(p *bprog) (*bprog, error) {
	q := withC(p)
	return q, buildAlone(q)
}

// TestBinReadersRefusedByC: a long String constant, C's alone to refuse, fails the case (CODEGEN.md §8a.9).
func TestBinReadersRefusedByC(t *testing.T) {
	long := genBinProgram(caseSeed(suiteBinReaders, 0), 0)
	long.files[long.name+"/"+long.name+canonExt] += fmt.Sprintf(binCLongConst, strings.Repeat("z", binCLongBytes))
	if err := buildAlone(long); err != nil {
		t.Fatalf("without its C emits: %v", err)
	}
	_, err := buildCase(long)
	if !errors.Is(err, errBinFindings) || !strings.Contains(err.Error(), string(diag.E8019.Def().Code)) {
		t.Fatalf("a program C alone refuses: %v", err)
	}
}

// cbuild is one way a C driver is built: its drivers' name, the compiler and every flag.
type cbuild struct {
	name, compiler string
	flags          []string
}

// cBuildsAll are gcc and clang -O2, then gcc sanitized (ADR-0031 §5.2); none on a host readsC refuses.
func cBuildsAll(t *testing.T) []cbuild {
	t.Helper()
	if !readsC(hostOS) {
		return nil
	}
	var out []cbuild
	rows := c99Rows(t)
	for _, row := range rows {
		name := filepath.Base(row.Compiler)
		out = append(out, cbuild{name + binCPlainTag, row.Compiler, append(slices.Clone(row.Flags), binCO2)})
	}
	first := out[0]
	name := filepath.Base(first.compiler) + binCSanitizedTag
	return append(out, cbuild{name, first.compiler, append(slices.Clone(first.flags), binCSanitize, binCNoRecover)})
}

// cShare is what batch builds beside the first of cBuildsAll, by the seed of its first case: 0 none, else that build.
// Three runs whose seeds differ modulo binCShares give every batch each.
func cShare(seed uint64, batch int) int {
	return int((caseSeed(suiteBinReaders, batch*binBatch) - *flagSeed + seed) % binCShares)
}

// cBuildsOf are the builds of batch: the first of cBuildsAll always, and the one cShare names.
func cBuildsOf(t *testing.T, batch int) []cbuild {
	t.Helper()
	all := cBuildsAll(t)
	if k := cShare(*flagSeed, batch); k > 0 && len(all) > 0 {
		return []cbuild{all[0], all[k]}
	}
	return all[:min(1, len(all))]
}

// TestBinCShares: over the Makefile's seeds, every batch of its sizes builds with clang and with the sanitizers.
func TestBinCShares(t *testing.T) {
	for _, n := range binRunSizes {
		for batch := range (n + binBatch - 1) / binBatch {
			got := map[int]bool{}
			for _, seed := range binNightlySeeds {
				got[cShare(seed, batch)] = true
			}
			if len(got) != binCShares {
				t.Errorf("-progen.n %d batch %d: the shares of %v are %v", n, batch, binNightlySeeds, got)
			}
		}
	}
}

// The Makefile's BIN_READERS_N, FUZZ_BINARY_N and PROGEN_SEEDS, which binRunSizes and binNightlySeeds copy.
func TestBinMakefileCopies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Makefile asks a POSIX shell")
	}
	ask := func(name string) string {
		t.Setenv(name, "") // `?=` yields to the environment: the Makefile's own value is read
		must.NoError(t, os.Unsetenv(name))
		return fixture.AskMake(t, makefilePath, filepath.Dir(makefilePath), "$("+name+")")
	}
	words := func(n ...uint64) string { return strings.Trim(fmt.Sprint(n), "[]") }
	for _, c := range []struct{ name, want string }{
		{"BIN_READERS_N", words(uint64(binMakeReaders))}, {"FUZZ_BINARY_N", words(uint64(binMakeFuzz))}, {"PROGEN_SEEDS", words(binNightlySeeds...)},
	} {
		if got := strings.Join(strings.Fields(ask(c.name)), " "); got != c.want {
			t.Errorf("the Makefile's %s is %q, the tests copy %q", c.name, got, c.want)
		}
	}
}

// cprog is a C data emit's driver to link: its sources by path under the work directory.
type cprog struct {
	be      bemit
	sources []string
}

// cSourcesOf writes b's C headers and sources under work with a driver per C data emit, and names what each driver
// links: itself, one binary runtime for all (identical in every directory, CBR-12), its .gen.c and those of the
// packages it imports.
func (b *bbuilt) cSourcesOf(work string) ([]cprog, error) {
	emits := b.dataEmits(ir.TargetC)
	if len(emits) == 0 {
		return nil, nil
	}
	if err := b.writeC(work); err != nil {
		return nil, err
	}
	rt := path.Join(emits[0].e.Dir, binCRuntime)
	var out []cprog
	for _, be := range emits {
		drv, err := cgen.DriverSource(ir.CopyOf(b.proj, be.p, be.e), be.e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", be.p.Name, err)
		}
		at := path.Join(be.e.Dir, drv[0].Path)
		if err := writeTypedFile(filepath.Join(work, filepath.FromSlash(at)), drv[0].Content); err != nil {
			return nil, err
		}
		sources, err := b.cLinked(be.p, be.e, []string{at, rt})
		if err != nil {
			return nil, err
		}
		out = append(out, cprog{be, sources})
	}
	return out, nil
}

// writeC writes under work every output of b in an emit c's directory.
func (b *bbuilt) writeC(work string) error {
	dirs := map[string]bool{}
	for _, p := range b.pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetC {
				dirs[e.Dir] = true
			}
		}
	}
	for q, body := range b.out { //canon:unordered each file alone
		if dirs[path.Dir(q)] {
			if err := writeTypedFile(filepath.Join(work, filepath.FromSlash(q)), body); err != nil {
				return err
			}
		}
	}
	return nil
}

// cEmitOf is p's emit c, nil for none.
func cEmitOf(p *ir.Package) *ir.Emit {
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
	if i < 0 {
		return nil
	}
	return p.Emits[i]
}

// cLinked are met, then the .gen.c of p's emit e and of the packages p imports, directly or not, met does not hold.
func (b *bbuilt) cLinked(p *ir.Package, e *ir.Emit, met []string) ([]string, error) {
	if e == nil {
		return nil, fmt.Errorf("%w: %s", errBinNoCEmit, p.Name)
	}
	src := path.Join(e.Dir, p.Name[strings.LastIndex(p.Name, ".")+1:]+cSourceSuffix)
	if slices.Contains(met, src) {
		return met, nil
	}
	met = append(met, src)
	for _, imp := range p.Imports {
		var err error
		dep := b.pkg(imp.Name)
		if met, err = b.cLinked(dep, cEmitOf(dep), met); err != nil {
			return nil, err
		}
	}
	return met, nil
}

// cDrivers builds every C data emit's driver of b under work each way of builds: the drivers that compiled and linked,
// and an error per source or program that did not, a warning included.
func (b *bbuilt) cDrivers(work string, builds []cbuild) ([]*bdriver, []error) {
	if len(builds) == 0 {
		return nil, nil
	}
	progs, err := b.cSourcesOf(work)
	if err != nil {
		return nil, []error{err}
	}
	failed := cObjects(work, progs, builds)
	var all []*bdriver
	var jobs []func() error
	for _, cb := range builds {
		for k, p := range progs {
			bin := filepath.Join(work, driverName(p.be.p, k)+"_"+cb.name)
			jobs = append(jobs, func() error { return cLink(cb, work, bin, p.sources, failed) })
			all = append(all, &bdriver{name: cb.name, p: p.be.p, e: p.be.e, held: bindiff.HeldOf(b.pkgs, p.be.p, p.be.e), mode: binwire.Strict,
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

// cObject is the object of source src built cb's way.
func cObject(cb cbuild, src string) string { return src + "." + cb.name + binCObjSuffix }

// cObjects compiles each source of progs once a build, and returns the errors of those that failed, by object.
func cObjects(work string, progs []cprog, builds []cbuild) map[string]error {
	var sources []string
	for _, p := range progs {
		sources = append(sources, p.sources...)
	}
	slices.Sort(sources)
	var objs []string
	var jobs []func() error
	for _, cb := range builds {
		for _, src := range slices.Compact(sources) {
			obj := cObject(cb, src)
			objs = append(objs, obj)
			jobs = append(jobs, func() error { return cRun(cb, work, compileOnlyFlag, src, outputFlag, obj) })
		}
	}
	failed := map[string]error{}
	for i, err := range runJobs(jobs) {
		if err != nil {
			failed[objs[i]] = err
		}
	}
	return failed
}

// cLink links the objects of sources into bin, unless one of them did not compile.
func cLink(cb cbuild, work, bin string, sources []string, failed map[string]error) error {
	var objs []string
	for _, src := range sources {
		obj := cObject(cb, src)
		if err := failed[obj]; err != nil {
			return err
		}
		objs = append(objs, obj)
	}
	return cRun(cb, work, append(objs, outputFlag, bin)...)
}

// cRun runs cb's compiler in work with its flags, then args; a diagnostic printed is a failure.
func cRun(cb cbuild, work string, args ...string) error {
	cmd := exec.Command(cb.compiler, append(slices.Clone(cb.flags), args...)...)
	cmd.Dir = work
	out, err := cxx.Compile(cmd)
	if err != nil || len(out) > 0 {
		return fmt.Errorf("%w: %s %s: %v\n%s", errBinCompile, cb.name, strings.Join(args, " "), err, clip(string(out)))
	}
	return nil
}
