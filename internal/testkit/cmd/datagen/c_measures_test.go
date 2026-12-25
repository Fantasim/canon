//go:build linux

package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// cHeaderGlob are the headers openStack reads.
const cHeaderGlob = "*.gen.h"

// cStackStated is a wrapper's stack sentence, then `///` lines alone, then the wrapper itself (gen/c's TestCBinStack reads it so).
var cStackStated = regexp.MustCompile("it takes at most (\\d+) bytes of stack; an unoptimized build takes more\\.\n(?:///.*\n)*static inline bool (\\w+)\\(")

// cBench is one compiler's rows of the bench: its programs and the C++ reader of the same compiler they are compared with.
type cBench struct {
	cRow
	cxx     target
	scratch bool
}

// cTarget is the driver of c under the walk arguments args as a target, memoised as name.
func (c cRow) cTarget(value, name string, args ...string) target {
	return target{value: value, name: name, driver: func(mode string) *exec.Cmd { return command(c.driver, append([]string{mode}, args...)...) }}
}

// cMeasures are C's rows (ADR-0031 §5.5) of every compiler at every scale.
func (b *bench) cMeasures() {
	b.t.Helper()
	for _, c := range b.cBenches() {
		b.cSymbols(c)
		for _, s := range b.scales {
			b.cScale(c, s)
		}
		b.cLinear(c)
	}
}

// cBenches are the C compilers' programs, each with the C++ reader it is compared with.
func (b *bench) cBenches() []cBench {
	b.t.Helper()
	var out []cBench
	for _, c := range b.rd.c {
		all := targetsOf(b.rd, b.sub.value.Name)
		i := slices.IndexFunc(all, func(tg target) bool { return tg.name == cxxOfC[c.name] })
		if i < 0 {
			b.t.Fatalf("%s: no C++ reader %s to compare with", c.name, cxxOfC[c.name])
		}
		out = append(out, cBench{cRow: c, cxx: all[i], scratch: b.takesScratch()})
	}
	return out
}

// takesScratch reports whether the value's C Open takes a caller scratch, which B2 and B3 then time twice.
func (b *bench) takesScratch() bool {
	return keptLine(b.t, command(b.rd.c[0].harness, modeKept, b.files[b.scales[0]].bin), keyScratch)[keyScratch] == 1
}

// cScale is every C row at scale s, B6 and the context's size included, in both runs (DECISIONS 792).
func (b *bench) cScale(c cBench, s int) {
	b.t.Helper()
	f := b.files[s]
	b.cWalk(c, s, f)
	if f.key != "" {
		b.cOpenRow(c, s, f)
		b.cRowTime(c, s, f)
	} else {
		b.t.Logf(cNoKeyFmt, c.name, s, b.word())
	}
	b.cAllocs(c, s, f)
	b.cMapped(c, s, f)
	b.cKept(c, s, f)
	b.cWalkOpen(c, s, f)
	b.cScan(c, s, f)
}

// cWalk is B2: open and every field of every row against the C++ JSON parse and the C++ binary reader of the same compiler; a value with a scratch is timed twice.
func (b *bench) cWalk(c cBench, s int, f fileSet) {
	b.t.Helper()
	variants := []cVariant{{idB2, idB2Cxx, c.name, nil}}
	if c.scratch {
		variants = append(variants, cVariant{idB2Open, idB2CxxOpen, c.name + cOpenSuffix, []string{walkOpenArg}})
	}
	for _, v := range variants {
		walk := b.walkOf(c.cTarget(b.sub.value.Name, v.memo, v.args...), s)
		if f.json != "" {
			b.timed(v.json, c.name, s, walk, b.parseOf(c.cxx, s), noBound)
		}
		b.timed(v.cxx, c.name, s, walk, b.walkOf(c.cxx, s), noBound)
	}
}

// cOpenRow is B3: the open of the file in memory and one row, against the C++ JSON parse and the C++ reader's same measure.
func (b *bench) cOpenRow(c cBench, s int, f fileSet) {
	b.t.Helper()
	lines := b.oneLines(c.name, c.harness, f, s, oneRuns)
	rows := []cVariant{{idB3, idB3Cxx, keySized, nil}}
	if c.scratch {
		rows = append(rows, cVariant{idB3Open, idB3CxxOpen, keyAlone, nil})
	}
	cxxOne := b.oneOf(c.cxx, s)
	for _, v := range rows {
		got := seededSide(float64(least(lines, v.memo)), func(runs int) float64 {
			return float64(least(b.oneLines(c.name, c.harness, f, s, runs), v.memo))
		})
		b.t.Logf(cOneFmt, c.name, s, v.memo, time.Duration(got.value), c.cxx.name, time.Duration(cxxOne.value))
		if f.json != "" {
			b.timed(v.json, c.name, s, got, b.parseOf(c.cxx, s), noBound)
		}
		b.timed(v.cxx, c.name, s, got, cxxOne, noBound)
	}
}

// cVariant is one timing of a C row: its id against the JSON parse and against C++, the memo name or the harness key it reads, and the driver's arguments.
type cVariant struct {
	json, cxx, memo string
	args            []string
}

// cRowTime is C-row: Find and Read of one row, warm.
func (b *bench) cRowTime(c cBench, s int, f fileSet) {
	b.t.Helper()
	row := leastSide(1, func(int) float64 {
		l := fields(b.t, start(b.t, command(c.harness, modeRow, f.bin, f.key), ""), modeRow, keyPS)[0]
		return float64(l[keyPS]) / picoPerNano
	})
	b.timed(idCRow, c.name, s, row, nil, noBound)
}

// cWalkOpen is C-walk: a full walk against the open alone, both in one process on the file in memory.
func (b *bench) cWalkOpen(c cBench, s int, f fileSet) {
	b.t.Helper()
	walk, open := b.harnessWalk(c, s, f, keyWalkNS), b.harnessWalk(c, s, f, keyOpenNS)
	b.t.Logf(cWalkFmt, c.name, s, time.Duration(open.value), time.Duration(walk.value))
	b.timed(idCWalk, c.name, s, walk, open, noBound)
}

// harnessWalk is the side of the figure key of the harness's walk mode, open alone or walk, its first run shared by both.
func (b *bench) harnessWalk(c cBench, s int, f fileSet, key string) *side {
	b.t.Helper()
	name := fmt.Sprintf(sideFmt, key, c.name, s)
	if x, ok := b.sides[name]; ok {
		return x
	}
	line := func() map[string]int64 {
		return fields(b.t, start(b.t, command(c.harness, modeWalk, f.bin), ""), modeWalk, keyOpenNS, keyWalkNS)[0]
	}
	first := line()
	for _, k := range []string{keyWalkNS, keyOpenNS} {
		b.sides[fmt.Sprintf(sideFmt, k, c.name, s)] = seededSide(float64(first[k]), func(int) float64 { return float64(line()[k]) })
	}
	return b.sides[name]
}

// cAllocs is B4's count: what the driver allocated from the open to the end of the walk of a file after a warm-up.
func (b *bench) cAllocs(c cBench, s int, f fileSet) {
	b.t.Helper()
	out := start(b.t, command(c.driver, modeAlloc), requests(b.sub.value.Name, f.bin, 2)).stdout
	var last string
	for _, line := range strings.Split(out, "\n") {
		if n, ok := strings.CutPrefix(line, cAllocPrefix); ok {
			last = n
		}
	}
	n, err := strconv.ParseInt(last, decimal, int64Bits)
	if err != nil {
		b.t.Fatalf("%s: the alloc output %q: %v", c.name, out, err)
	}
	b.check(idB4, c.name, s, float64(n), noBound)
}

// cSymbols is B4's other half: the allocators among the undefined symbols of the reader's own objects (nm -u).
func (b *bench) cSymbols(c cBench) {
	b.t.Helper()
	var found []string
	for _, obj := range c.objects {
		for _, sym := range cc.UndefinedSymbols(b.t, obj) {
			if slices.Contains(cc.Allocators, sym) {
				found = append(found, sym)
			}
		}
	}
	b.t.Logf(cSymbolsFmt, c.name, found)
	b.check(idB4Symbols, c.name, 1, float64(len(found)), noBound)
}

// tmpfsAt reports whether path is on a tmpfs, where a mapped file's pages count as dirty and walkmap measures the file.
func tmpfsAt(t *testing.T, path string) bool {
	t.Helper()
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		t.Fatal(err)
	}
	return int64(fs.Type) == tmpfsMagic
}

// cMapped is B5: the private-dirty growth during open and walk of the mapped file, the largest of the runs; on a tmpfs it is unmeasured, a miss.
func (b *bench) cMapped(c cBench, s int, f fileSet) {
	b.t.Helper()
	if tmpfsAt(b.t, f.bin) {
		b.t.Logf(cTmpfsFmt, c.name, s, f.bin)
		b.check(idB5, c.name, s, math.Inf(1), noBound)
		return
	}
	var grown int64
	for range minimumOf {
		out := start(b.t, command(c.driver, modeWalkmap), requests(b.sub.value.Name, f.bin, 1))
		l := fields(b.t, out, modeWalkmap, keyBeforeKB, keyAfterKB)[0]
		grown = max(grown, (l[keyAfterKB]-l[keyBeforeKB])*kibibyte)
	}
	b.dirty[fmt.Sprintf(memoFmt, c.name, s)] = grown
	b.check(idB5, c.name, s, float64(grown), noBound)
}

// cKept is B6: the bytes kept per row (the heap the open grows), and the context's size.
func (b *bench) cKept(c cBench, s int, f fileSet) {
	b.t.Helper()
	l := keptLine(b.t, command(c.harness, modeKept, f.bin), keySizeof, keyScratch, keyNeed)
	b.t.Logf(cKeptFmt, c.name, s, b.word(), l[keyBytes], l[keyRows], l[keySizeof], l[keyScratch], l[keyNeed], b.openStack())
	b.check(idB6, c.name, s, float64(l[keyBytes])/float64(max(l[keyRows], 1)), noBound)
	b.check(idB6Context, c.name, s, float64(l[keySizeof]), noBound)
}

// openStack is the most stack the value's C Open takes, as the generated header states it above the declaration (CODEGEN.md §8a.12 CBR-07).
func (b *bench) openStack() int {
	b.t.Helper()
	e := need(b.t, emitOf(b.sub.data, ir.TargetC, ir.ModeData), b.sub.data, "c data emit")
	pl := ir.PlanCNames(b.sub.data, e)
	name := pl.Accessor(pl.RootPosition(b.sub.value), cruntime.COpen)
	headers, err := filepath.Glob(filepath.Join(b.sub.dir, filepath.FromSlash(e.Dir), cHeaderGlob))
	if err != nil {
		b.t.Fatal(err)
	}
	for _, h := range headers {
		body, err := os.ReadFile(h)
		if err != nil {
			b.t.Fatal(err)
		}
		if n, ok := stackStated(string(body), name); ok {
			return n
		}
	}
	b.t.Fatalf("no header of %s states the stack of %s", b.sub.data.Name, name)
	return 0
}

// stackStated is the figure the comment of the wrapper name states in header.
func stackStated(header, name string) (int, bool) {
	for _, m := range cStackStated.FindAllStringSubmatch(header, -1) {
		if m[2] == name {
			n, err := strconv.Atoi(m[1])
			return n, err == nil
		}
	}
	return 0, false
}

// cScan is C-scan: the 3-field scan of every row through Read, bounded against the open of the same run and compiler (DECISIONS 792, 796 on the real `items`); its ratios to the driver's eager array, the views array and the C++ reader are reported. A value without fields to scan is left out by name, `items` misses.
func (b *bench) cScan(c cBench, s int, f fileSet) {
	b.t.Helper()
	if len(b.sub.scan) == 0 {
		if b.real && b.word() != valueItems {
			b.t.Logf(cScanSkipFmt, c.name, s)
			return
		}
		b.check(idCScan, c.name, s, math.Inf(1), noBound)
		return
	}
	run := func(mode string, keys ...string) map[string]int64 {
		out := start(b.t, command(c.driver, append([]string{mode}, b.sub.scan...)...), requests(b.sub.value.Name, f.bin, 1))
		return fields(b.t, out, mode, append(keys, keyCPUNS)...)[0]
	}
	scan3 := func(int) float64 { return float64(run(modeScan3)[keyCPUNS]) }
	scan := leastSide(1, scan3)
	open := b.harnessWalk(c, s, f, keyOpenNS)
	first := run(modeArray, keyViewsNS)
	eager := seededSide(float64(first[keyCPUNS]), func(int) float64 { return float64(run(modeArray)[keyCPUNS]) })
	views := seededSide(float64(first[keyViewsNS]), func(int) float64 { return float64(run(modeArray, keyViewsNS)[keyViewsNS]) })
	cxx := leastSide(1, func(int) float64 {
		return float64(fields(b.t, start(b.t, c.cxx.bin(modeScan, f.bin), ""), modeScan, keyCPUNS)[0][keyCPUNS])
	})
	b.t.Logf(cScanFmt, c.name, s, time.Duration(scan.value), time.Duration(eager.value), time.Duration(views.value), c.cxx.name, time.Duration(cxx.value))
	b.timed(idCScan, c.name, s, scan, open, noBound)
	b.timed(idCScanArray, c.name, s, scan, eager, noBound)
	b.timed(idCScanViews, c.name, s, scan, views, noBound)
	b.timed(idCScanCxx, c.name, s, scan, cxx, noBound)
}

// word is the value of the run as `<package>/<value>`.
func (b *bench) word() string {
	return b.sub.data.Name + pathSep + b.sub.value.Name
}

// cLinear is B7: 100× against 10×, in the walk's CPU, the dirty growth's difference and the peak memory of the walk.
func (b *bench) cLinear(c cBench) {
	b.t.Helper()
	if _, ok := b.files[scaleMedium]; !ok {
		return
	}
	if _, ok := b.files[scaleHead]; !ok {
		return
	}
	tg := c.cTarget(b.sub.value.Name, c.name)
	b.timed(idB7CPU, c.name, scaleHead, b.walkOf(tg, scaleHead), b.walkOf(tg, scaleMedium), noBound)
	d := b.dirty[fmt.Sprintf(memoFmt, c.name, scaleHead)] - b.dirty[fmt.Sprintf(memoFmt, c.name, scaleMedium)]
	b.check(idB7Mem, c.name, scaleHead, math.Abs(float64(d)), noBound)
	peak := rssOf(b.t, tg.driver(modeWalk), requests(tg.value, b.files[scaleHead].bin, 1))
	b.check(idB7Cap, c.name, scaleHead, float64(peak), noBound)
}
