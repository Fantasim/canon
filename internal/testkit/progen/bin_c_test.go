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
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// binCRefusals are the codes only C gives a program (CODEGEN.md §8a.9): no C emit, C names, no C form.
var binCRefusals = []diag.Code{diag.E8004.Def().Code, diag.E8005.Def().Code, diag.E8011.Def().Code, diag.E8019.Def().Code}

// withC is p with an emit c: data in the main package, baked in ids, whose table ids it holds (BINARY.md §6.3).
func withC(p *bprog) *bprog {
	q := *p
	q.files = maps.Clone(p.files)
	q.files[p.name+"/"+p.name+canonExt] += fmt.Sprintf(binCEmit, p.name)
	q.files[p.name+"/ids/ids"+canonExt] += cEmit(p.name + "/ids")
	return &q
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

// buildEither is p with its C emits when it builds with them; when C alone refuses it, with a code of binCRefusals,
// p without them, noC naming the codes and why the findings.
func buildEither(p *bprog) (*bprog, error) {
	with := withC(p)
	err := buildAlone(with)
	if err == nil || !errors.Is(err, errBinFindings) {
		return with, err
	}
	codes := findingCodes(err)
	refused := func(c string) bool { return slices.Contains(binCRefusals, diag.Code(c)) }
	if slices.ContainsFunc(codes, func(c string) bool { return !refused(c) }) || buildAlone(p) != nil {
		return with, err
	}
	p.noC, p.why = strings.Join(codes, " "), err.Error()
	return p, nil
}

// findingCodes are the sorted codes of the error findings err lists, a line each after errBinFindings' text.
func findingCodes(err error) []string {
	var codes []string
	for line := range strings.Lines(strings.TrimPrefix(err.Error(), errBinFindings.Error()+": ")) {
		code, _, _ := strings.Cut(line, " ")
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return slices.Compact(codes)
}

// TestBinReadersWithoutC: a long String constant, C's alone to refuse, drops the C emits (CODEGEN.md §8a.9).
func TestBinReadersWithoutC(t *testing.T) {
	long := genBinProgram(caseSeed(suiteBinReaders, 0), 0)
	long.files[long.name+"/"+long.name+canonExt] += fmt.Sprintf(binCLongConst, strings.Repeat("z", binCLongBytes))
	p, err := buildEither(long)
	if err != nil || p.noC != string(diag.E8019.Def().Code) || strings.Contains(p.files[p.name+"/"+p.name+canonExt], "emit c ") {
		t.Fatalf("a program C alone refuses: noC %q, %v", p.noC, err)
	}
	bad := genBinProgram(caseSeed(suiteBinReaders, 0), 0)
	bad.files[bad.name+"/"+bad.name+canonExt] += binCBadConst
	if p, err := buildEither(bad); !errors.Is(err, errBinFindings) || p.noC != "" {
		t.Fatalf("a program every target refuses: noC %q, %v", p.noC, err)
	}
}

// judgeNoC logs the programs of n built without their C emit, by diagnostic, and fails a run of binCJudged cases or
// more where they are over a tenth.
func judgeNoC(t *testing.T, progs []*bprog, n int) {
	t.Helper()
	by := map[string]int{}
	total := 0
	for _, p := range progs {
		if p.noC != "" {
			by[p.noC]++
			total++
			t.Logf("case %d seed %d has no C emit: %s", p.i, p.seed, clip(p.why))
		}
	}
	t.Logf("%s: %d of %d programs built without a C emit, by diagnostic: %v", testBinReaders, total, len(progs), by)
	if n >= binCJudged && total*binCTenth > len(progs) {
		t.Errorf("%d of %d programs have no C emit, over a tenth: narrow the refused values with the emit's values:", total, len(progs))
	}
}

// cbuild is one way a C driver is built: its drivers' name, the compiler and every flag.
type cbuild struct {
	name, compiler string
	flags          []string
}

// cBuildsAll are gcc and clang at -O2, then gcc under AddressSanitizer and UndefinedBehaviorSanitizer (ADR-0031 §5.2).
func cBuildsAll(t *testing.T) []cbuild {
	t.Helper()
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

// cBuildsOf are the builds of batch: the first of cBuildsAll always, and one other on a share of the batches the seed
// shifts, so a run of binCShares batches or more has each.
func cBuildsOf(t *testing.T, batch int) []cbuild {
	t.Helper()
	all := cBuildsAll(t)
	k := int((*flagSeed + uint64(batch)) % binCShares)
	if k >= binCShares-len(all)+1 {
		return []cbuild{all[0], all[k-(binCShares-len(all))]}
	}
	return all[:1]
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
		sources, err := b.cLinked(be.p, []string{at, rt})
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
		if e := cEmitOf(p); e != nil {
			dirs[e.Dir] = true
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

// cLinked are met, then the .gen.c of p and of the packages it imports, directly or not, met does not hold.
func (b *bbuilt) cLinked(p *ir.Package, met []string) ([]string, error) {
	e := cEmitOf(p)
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
		if met, err = b.cLinked(b.pkg(imp.Name), met); err != nil {
			return nil, err
		}
	}
	return met, nil
}

// cDrivers builds every C data emit's driver of b under work each way of builds: the drivers that compiled and linked,
// and an error per source or program that did not, a warning included.
func (b *bbuilt) cDrivers(work string, builds []cbuild) ([]*bdriver, []error) {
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
