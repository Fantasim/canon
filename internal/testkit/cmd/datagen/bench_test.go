//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// The flags of the bench; make bench-binary sets -datagen.scales, make realdata-binary the others.
var (
	flagScales  = flag.String("datagen.scales", "", "run TestBenchBinary at these multiples of the 7,696 rows, space-separated (make bench-binary: "+defaultScales+")")
	flagReal    = flag.String("datagen.real", "", "measure B1-B6 (a) on the values of this built project, without generating (make realdata-binary)")
	flagValues  = flag.String("datagen.values", "", "with -datagen.real: the values, space-separated, each <package>/<value>=<JSON file>@<package>/<record> (doc.go)")
	flagV040    = flag.String("datagen.v040", "", "the canon 0.4.0 binary: TestV040KeptPerRow measures v040KeptPerRowCpp and v040KeptPerRowGo with it")
	flagStandIn = flag.Bool("datagen.standin", false, "run TestRealOnStandIn, TestCPlantedOnStandIn and TestCPlantedRead, which build three toolchains")
	flagB1      = flag.Float64("datagen.b1", boundB1, "B1's bound; a scratch run with 0.01 must fail")
	flagNeedC   = flag.Bool("datagen.requirec", false, "with -datagen.real: fail when C's rows of no value are measured (an @reload value's never are) or those of items/items are not, instead of leaving them out")
)

// result is one check: its measure, target, scale, value and bound (a value at most the bound passes).
type result struct {
	id, target string
	scale      int
	got, bound float64
	reported   bool
}

// fileSet are the files of one scale: the binary file and the JSON text (none past 10×), with their sizes and the key of the last row.
type fileSet struct {
	bin, json        string
	binSize, jsonLen int64
	key              string
	rows             int
}

// bench is one run: the scales, their files, the programs and what was measured.
type bench struct {
	t       *testing.T
	canon   string
	dir     string
	scales  []int
	files   map[int]fileSet
	rd      readers
	sub     *subject
	real    bool
	results []result
	grows   map[string]int64
	dirty   map[string]int64
	sides   map[string]*side
	pending []*pendingRatio
	wait    func(time.Duration) // between two rounds of DECISIONS 794
	readsC  bool                // whether a real run's value is read by C; a generated run's always is

	bounds    map[boundKey]limit
	reportAll bool
}

// newBench is a run under bounds with nothing measured.
func newBench(t *testing.T, bounds map[boundKey]limit) *bench {
	return &bench{t: t, bounds: bounds, wait: time.Sleep, grows: map[string]int64{}, dirty: map[string]int64{}, sides: map[string]*side{}}
}

// limitOf is the rule of check id on target at scale: the run's table at that scale, else at every scale, else the bound
// std the caller names; a value reported whole (DECISIONS 693) has none but B1's and C's exact rows (DECISIONS 792), which stay bounded.
func (b *bench) limitOf(id, target string, scale int, std float64) limit {
	if b.reportAll && id != idB1 && !exactC(id, target) {
		return limit{reported: true}
	}
	for _, s := range []int{scale, everyScale} {
		if l, ok := b.bounds[boundKey{id, familyOf(target), s}]; ok {
			return l
		}
	}
	return limit{bound: std}
}

// check records one result and prints it beside its bound, or reported alone when it has none (DECISIONS 693).
func (b *bench) check(id, target string, scale int, got, std float64) {
	b.t.Helper()
	l := b.limitOf(id, target, scale, std)
	b.results = append(b.results, result{id, target, scale, got, l.bound, l.reported})
	if l.reported {
		b.t.Logf(reportedFmt, id, target, scale, got)
		return
	}
	verdict := verdictOK
	if got > l.bound {
		verdict = verdictMiss
	}
	b.t.Logf(resultFmt, id, target, scale, got, l.bound, verdict)
}

// ratio records got/base as check id; a base that is not positive or a measure that is negative (a value too small for
// the clock) is unmeasured, a miss, never a ratio.
func (b *bench) ratio(id, target string, scale int, got, base, bound float64) {
	b.t.Helper()
	if base <= 0 || got < 0 {
		b.t.Logf(unmeasuredFmt, id, target, scale, got, base)
		b.check(id, target, scale, math.Inf(1), bound)
		return
	}
	b.check(id, target, scale, got/base, bound)
}

// failures are the checks over their bounds; a reported one has none.
func (b *bench) failures() []result {
	var out []result
	for _, r := range b.results {
		if !r.reported && r.got > r.bound {
			out = append(out, r)
		}
	}
	return out
}

// buildFull writes the 1× project, builds it with canon and returns its dir.
func (b *bench) buildFull() string {
	b.t.Helper()
	dir := filepath.Join(b.dir, fullDir)
	if err := writeProject(dir, variantFull, rows1x); err != nil {
		b.t.Fatal(err)
	}
	cpu, rss := canonBuild(b.t, b.canon, dir, 1)
	b.t.Logf(buildFmt, variantFull, cpu, rss)
	return dir
}

// stageIR holds what the bench needs of the 1× IR, which it frees before any program runs.
func (b *bench) stageIR(dir string) driverSrc {
	b.t.Helper()
	a := analyse(b.t, dir)
	src, err := generatedSources(b.t, a.items)
	if err != nil {
		b.t.Fatal(err)
	}
	b.sub = subjectOf(b.t, dir, a.all, benchValue)
	b.sub.scan = scanFields()
	built := filepath.Join(dir, outDir)
	binPath, jsonPath := filepath.Join(built, builtBin), filepath.Join(built, builtJSON)
	b.files = map[int]fileSet{}
	for _, s := range b.scales {
		b.files[s] = b.scaleFiles(a, s, binPath, jsonPath)
	}
	b.emitCheck(a.items)
	runtime.GC()
	debug.FreeOSMemory()
	return src
}

// fileOf is the sizes and key of a scale whose files are at bin and json (empty: none).
func fileOf(t *testing.T, bin, json string, rows int, key string) fileSet {
	t.Helper()
	f := fileSet{bin: bin, json: json, rows: rows, key: key}
	st, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	f.binSize = st.Size()
	if json != "" {
		if st, err = os.Stat(json); err != nil {
			t.Fatal(err)
		}
		f.jsonLen = st.Size()
	}
	return f
}

// scaleFiles are the files of scale s: the build's at 1×, the writers' (bingen, wire.Text) over the scaled value above.
func (b *bench) scaleFiles(a analysed, s int, built, builtJSON string) fileSet {
	b.t.Helper()
	q, entries := scaledItems(b.t, a.items, s)
	bin := binFile(b.t, q)
	if s == 1 {
		want, err := os.ReadFile(built)
		if err != nil || !bytes.Equal(bin, want) {
			b.t.Fatalf("the writers' 1x file is not the build's (%v)", err)
		}
		return fileOf(b.t, built, builtJSON, rows1x, b.sub.shape.key)
	}
	dir := filepath.Join(b.dir, fmt.Sprintf(scaleDirFmt, s))
	binPath := filepath.Join(dir, binName)
	write(b.t, dir, binName, bin)
	jsonPath := ""
	if s <= scaleJSONMax {
		jsonPath = filepath.Join(dir, jsonName)
		write(b.t, dir, jsonName, jsonFile(b.t, a.items, entries))
	}
	return fileOf(b.t, binPath, jsonPath, rows1x*s, fmt.Sprintf(itemKeyFmt, rows1x*s))
}

// TestBenchBinary is ADR-0028 §10.4 (D-BINBENCH): B1-B8 per target and scale; any miss fails it.
func TestBenchBinary(t *testing.T) {
	if *flagReal != "" {
		realBinary(t, *flagReal, *flagValues, true)
		return
	}
	scales, err := parseScales(*flagScales)
	if err != nil {
		t.Fatal(err)
	}
	if len(scales) == 0 {
		t.Skip("guarded by -datagen.scales: run with `make bench-binary`")
	}
	t.Log(benchkit.Machine())
	t.Log(hostCores().note)
	b := newBench(t, generatedBounds)
	b.scales, b.dir = scales, t.TempDir()
	b.canon = benchkit.BuildCanon(context.Background(), t)
	dir := b.buildFull()
	src := b.stageIR(dir)
	b.rd = b.sub.buildReaders(t, filepath.Join(b.dir, workDirName), src)
	b.sizes()
	for _, tg := range targetsOf(b.rd, tableName) {
		b.target(tg)
	}
	b.cMeasures()
	b.buildCost()
	for _, r := range b.finish() {
		t.Errorf("%s %s %dx: %.4g is past %.4g", r.id, r.target, r.scale, r.got, r.bound)
	}
}

// finish ends a run: the pending ratios are settled, each row the run does not hold is a miss, and the misses given.
func (b *bench) finish() []result {
	b.t.Helper()
	b.settle()
	b.complete(b.shape())
	return b.failures()
}

// TestV040KeptPerRow measures, with canon 0.4.0 (the binary built from tag v0.4.0, -datagen.v040), the bytes per row the `types` decoders of the bench table keep in C++ (g++) and Go: the figures v040KeptPerRowCpp and v040KeptPerRowGo name. It builds the types-only variant (0.4.0 refuses `emit bin` and data emits) and runs the harnesses of B6's method.
func TestV040KeptPerRow(t *testing.T) {
	if *flagV040 == "" {
		t.Skip("guarded by -datagen.v040: the figures are measured once")
	}
	dir := filepath.Join(t.TempDir(), variantTypes)
	if err := writeProject(dir, variantTypes, rows1x); err != nil {
		t.Fatal(err)
	}
	cpu, rss := canonBuild(t, *flagV040, dir, 1)
	t.Logf(buildFmt, variantTypes, cpu, rss)
	sub := subjectOf(t, dir, analyse(t, dir).all, benchValue)
	rd := sub.buildReaders(t, filepath.Join(t.TempDir(), workDirName), driverSrc{})
	json := filepath.Join(dir, outDir, builtJSON)
	for _, tg := range targetsOf(rd, tableName) {
		if tg.ts || tg.name == clangName {
			continue
		}
		got := perRow(t, tg.json(modeKeptJSON, json, strconv.Itoa(sub.shape.rows)))
		t.Logf(v040Fmt, tg.name, got)
		want := float64(v040KeptPerRowGo)
		if tg.name != targetGo {
			want = float64(v040KeptPerRowCpp)
		}
		if d := got/want - 1; d > v040Tolerance || d < -v040Tolerance {
			t.Errorf("%s keeps %.2f bytes per row, the constant says %.0f", tg.name, got, want)
		}
	}
}

// ADR-0028 §10.4 Decision 1: a miss exits non-zero: a result past its bound is a failure, one at it is not.
func TestResultsFail(t *testing.T) {
	b := &bench{t: t}
	b.check(idB1, targetFile, 1, boundB1, boundB1)
	b.check(idB1, targetFile, 1, boundB1*scratchB1Factor, boundB1)
	if f := b.failures(); len(f) != 1 || f[0].got <= f[0].bound {
		t.Errorf("failures = %v, want the one result past its bound", f)
	}
}

// Log 2026-12-15: a ratio over a base that is not positive, or of a negative measure, is unmeasured and a miss.
func TestUnmeasuredIsAMiss(t *testing.T) {
	for _, c := range []struct{ got, base float64 }{{1, 0}, {1, -1}, {-1, 1}} {
		b := &bench{t: t}
		b.ratio(idB2, targetGo, 1, c.got, c.base, boundB2)
		if len(b.failures()) != 1 {
			t.Errorf("measure %v over base %v: %v, want a miss", c.got, c.base, b.results)
		}
	}
}

// DECISIONS 703 (ADR-0028 §10.4 Decision 4, B3): 250 ms of CPU untimed, then the minimum of 15 runs.
func TestOneIsWarm(t *testing.T) {
	if warmOneMS != 250 || oneRuns != 15 {
		t.Errorf("DECISIONS 703: the warm-up is %d ms and the timed runs %d, want 250 and 15", warmOneMS, oneRuns)
	}
	warm := int64(warmOneMS * time.Millisecond)
	for _, c := range []struct {
		name  string
		lines []map[string]int64
		cold  bool
	}{
		{"warmed", []map[string]int64{{keyCPUNS: 1, keyWarmNS: warm}, {keyCPUNS: 1, keyWarmNS: warm + 1}}, false},
		{"one short", []map[string]int64{{keyCPUNS: 1, keyWarmNS: warm}, {keyCPUNS: 1, keyWarmNS: warm - 1}}, true},
		{"no warm-up reported", []map[string]int64{{keyCPUNS: 1}}, true},
	} {
		if err := warmed(c.lines); errors.Is(err, errCold) != c.cold {
			t.Errorf("%s: warmed = %v, want cold %v", c.name, err, c.cold)
		}
	}
}
