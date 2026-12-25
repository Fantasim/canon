package progen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// TestBinReaders is IMPLEMENTATION-PLAN.md §7.7 item 6 (ADR-0028 §9.6, §9.10, A7 (b), D-BINDIFF; BINARY.md §6.3, §6.4).
func TestBinReaders(t *testing.T) {
	t.Parallel()
	from, to := cases(shortBinReaders)
	batch := binBatch
	if *flagN == 0 {
		batch = shortBinReaders
	}
	if !readsC(hostOS) {
		t.Logf(binCLeftOut, hostOS)
	}
	seen, seenC := map[string]int{}, map[string]int{}
	var all bdiff
	var progs []*bprog
	for i := from; i < to; i += batch {
		built := binBatchProgs(t, i, min(i+batch, to))
		progs = append(progs, built...)
		all.add(runBinBatch(t, built, seen, seenC))
	}
	met, unmet := all.firstMet()
	t.Logf("%s: %d programs, %d files read by the drivers, each compared with binwire.Verdict; %d skipped (%s); "+
		"first refusals: %s; ties whose first variant no file meets: %s", testBinReaders, len(progs), all.read, all.skipped, binNeverBit, met, unmet)
	t.Logf("%s: files read by driver: %v", testBinReaders, all.by)
	judgeBinRows(t, seen, to-from, binReaderOnly)
	judgeCRows(t, seenC, to-from)
	judgeBinVariants(t, all.first, seen[covRefInt])
}

// judgeCRows is judgeBinRows for what the C drivers read, on a host readsC accepts.
func judgeCRows(t *testing.T, seen map[string]int, n int) {
	t.Helper()
	if n < len(binProds) || !readsC(hostOS) {
		return
	}
	for _, c := range missingRows(seen, binReaderOnly) {
		t.Errorf("coverage: no file the C drivers read in this run's %d cases holds %s", n, c)
	}
}

// binBatchProgs are cases from..to of TestBinReaders, each built alone first, with its C emits (buildCase): a program
// that does not build fails the run with its seed, finding and source, and leaves the batch.
func binBatchProgs(t *testing.T, from, to int) []*bprog {
	t.Helper()
	var progs []*bprog
	for i := from; i < to; i++ {
		seed := caseSeed(suiteBinReaders, i)
		announce(suiteBinReaders, testBinReaders, i, seed)
		p, err := buildCase(genBinProgram(seed, i))
		if err != nil {
			t.Errorf("%s case %d seed %d: %v\n%s", suiteBinReaders, i, seed, err, p.files[p.name+"/"+p.name+canonExt])
			continue
		}
		progs = append(progs, p)
	}
	return progs
}

// runBinBatch builds progs together, builds every data emit's driver, and compares each driver's verdicts on its
// values' files and their mutants with binwire's; the constructs of the files read are added to seen, those the C
// drivers read to seenC too.
func runBinBatch(t *testing.T, progs []*bprog, seen, seenC map[string]int) bdiff {
	t.Helper()
	if len(progs) == 0 {
		return bdiff{}
	}
	dir, err := writeBinProgs(progs)
	defer os.RemoveAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildBin(dir, nil, nil)
	if err != nil {
		t.Errorf("%s: cases %d to %d (-progen.seed %d), each built alone, do not build together: %v", suiteBinReaders, progs[0].i, progs[len(progs)-1].i, *flagSeed, err)
		return bdiff{}
	}
	batch := fmt.Sprintf("%s: cases %d to %d (-progen.seed %d)", suiteBinReaders, progs[0].i, progs[len(progs)-1].i, *flagSeed)
	drivers, errs := b.drivers(t, filepath.Join(dir, binWorkDir), cBuildsOf(t, progs[0].i/binBatch))
	for _, err := range errs {
		t.Errorf("%s: a generated reader does not build: %v", batch, err)
	}
	if missing := missingTargets(drivers); len(missing) > 0 {
		t.Errorf("%s: no driver of %v was built", batch, missing)
	}
	d := diffAll(drivers, filepath.Join(dir, binWorkDir), func(d *bdriver) ([]bcase, error) {
		return b.readerCases(d, progs)
	})
	read, readC, seconds := judgeAsked(t, batch, drivers, d, progs)
	seenC[covSeveral] += seconds
	for _, f := range d.failures {
		t.Errorf("%s: %s", batch, f)
	}
	for _, p := range progs {
		for name, tags := range p.tags { //canon:unordered sums
			for _, c := range tags {
				seen[c] += countIf(read[name])
				seenC[c] += countIf(readC[name] && c != covSeveral)
			}
		}
	}
	return d
}

// judgeAsked fails a driver that was not given a file of each of its values, and a second C emit whose driver reads
// other values than its values: names; it returns the values read, by any driver and by a C one, and the number of
// drivers of second C emits.
func judgeAsked(t *testing.T, batch string, drivers []*bdriver, d bdiff, progs []*bprog) (read, readC map[string]bool, seconds int) {
	t.Helper()
	read, readC = map[string]bool{}, map[string]bool{}
	for _, dr := range drivers {
		vs, err := readerValues(dr)
		if err != nil {
			t.Errorf("%s: %s: %v", batch, dr.name, err)
		}
		var names []string
		for _, v := range vs {
			names = append(names, v.Name)
			asked := d.asked[askedKey(dr, v.Name)]
			if !asked {
				t.Errorf("%s: %s (%s) was given no file of %s", batch, dr.name, dr.e.Dir, v.Name)
			}
			read[dr.p.Name+"."+v.Name] = read[dr.p.Name+"."+v.Name] || asked
			readC[dr.p.Name+"."+v.Name] = readC[dr.p.Name+"."+v.Name] || asked && dr.e.Target == ir.TargetC
		}
		if dr.e.Target == ir.TargetC && dr.e != cEmitOf(dr.p) {
			seconds++
			judgeSecond(t, batch, dr, names, progs)
		}
	}
	return read, readC, seconds
}

// judgeSecond fails a second C emit's driver whose values are not those its values: names.
func judgeSecond(t *testing.T, batch string, dr *bdriver, names []string, progs []*bprog) {
	t.Helper()
	k := slices.IndexFunc(progs, func(p *bprog) bool { return p.name == rootPkg(dr.p.Name) })
	if k < 0 || !slices.Equal(slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(progs[k].c2))) {
		t.Errorf("%s: %s (%s) reads %v, not the values: of its emit", batch, dr.name, dr.e.Dir, names)
	}
}

// readerCases are, for each value d opens, the file emit bin wrote, its binMutants mutants and its directed hostile
// set, each labelled with its program's case, seed and package, its value, and the mutant's operators or the case.
func (b *bbuilt) readerCases(d *bdriver, progs []*bprog) ([]bcase, error) {
	vs, err := readerValues(d)
	if err != nil {
		return nil, err
	}
	k := slices.IndexFunc(progs, func(p *bprog) bool { return p.name == rootPkg(d.p.Name) })
	if k < 0 {
		return nil, fmt.Errorf("%w: %s", errBinNoProgram, d.p.Name)
	}
	p := progs[k]
	var out []bcase
	for _, v := range vs {
		f, ok := b.file(d.p.Name, v.Name)
		if !ok {
			return nil, fmt.Errorf("%w: %s.%s", errBinNoFile, d.p.Name, v.Name)
		}
		where := fmt.Sprintf("case %d seed %d (-progen.seed %d -progen.from %d) %s.%s", p.i, p.seed, *flagSeed, p.i, d.p.Name, v.Name)
		out = append(out, bcase{v, f.data, where + " " + f.path})
		for _, m := range bindiff.Mutants(f.data, binMutants) {
			out = append(out, bcase{v, m.File, fmt.Sprintf("%s mutant seed %d %v stale %t", where, m.Seed, m.Ops, m.Stale)})
		}
		directed, err := b.directedFiles(d.p, v, f.data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		for _, c := range directed {
			out = append(out, bcase{v, c.File, where + " hostile " + c.Name})
		}
	}
	return out, nil
}

// directedFiles are bindiff.Hostile's files of value v of p from its good file, made once a build (ADR-0028 §9.6).
func (b *bbuilt) directedFiles(p *ir.Package, v *ir.Value, good []byte) ([]bindiff.Case, error) {
	once, _ := b.directed.LoadOrStore(p.Name+"."+v.Name, sync.OnceValues(func() ([]bindiff.Case, error) {
		return bindiff.Hostile(good, p, v, nil)
	}))
	return once.(func() ([]bindiff.Case, error))()
}

// countIf is 1 when cond holds, else 0.
func countIf(cond bool) int {
	if cond {
		return 1
	}
	return 0
}

// rootPkg is the program a package belongs to: its name's first segment.
func rootPkg(name string) string {
	for i, r := range name {
		if r == '.' {
			return name[:i]
		}
	}
	return name
}

// TestBinCoverage is ADR-0028 §9.6's coverage table, toolchains or not, on this seed and the nightly ones.
func TestBinCoverage(t *testing.T) {
	for _, suite := range []string{suiteBinData, suiteBinReaders} {
		for _, seed := range append([]uint64{*flagSeed}, binNightlySeeds...) {
			if missing := missingRows(generatedRows(suite, seed), nil); len(missing) > 0 {
				t.Errorf("%s seed %d: the first %d cases generate none of %q", suite, seed, len(binProds), missing)
			}
		}
	}
	rows := slices.Sorted(slices.Values(binRows()))
	if len(slices.Compact(rows)) != len(binRows()) {
		t.Errorf("the coverage table lists a row twice: %v", binRows())
	}
}

// generatedRows counts the constructs the first cases of suite, one per production, generate from seed.
func generatedRows(suite string, seed uint64) map[string]int {
	seen := map[string]int{}
	for i := range len(binProds) {
		for _, tags := range genBinProgram(caseSeed(suite, i)-*flagSeed+seed, i).tags { //canon:unordered sums
			for _, c := range tags {
				seen[c]++
			}
		}
	}
	return seen
}
