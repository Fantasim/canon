//go:build linux

package main

import (
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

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
	for _, c := range b.rd.c {
		all := targetsOf(b.rd, b.sub.value.Name)
		i := slices.IndexFunc(all, func(tg target) bool { return tg.name == cxxOfC[c.name] })
		if i < 0 {
			b.t.Fatalf("%s: no C++ reader %s to compare with", c.name, cxxOfC[c.name])
		}
		cb := cBench{cRow: c, cxx: all[i], scratch: b.takesScratch()}
		b.cSymbols(cb)
		for _, s := range b.scales {
			b.cScale(cb, s)
		}
		b.cLinear(cb)
	}
}

// takesScratch reports whether the value's C Open takes a caller scratch, which B2 and B3 then time twice.
func (b *bench) takesScratch() bool {
	out := fields(b.t, start(b.t, command(b.rd.c[0].harness, modeKept, b.files[b.scales[0]].bin), "").stdout, modeKept)
	return out[0][keyScratch] == 1
}

// cScale is every C row at scale s; the real run measures B2 to B5, C-row, C-walk and C-scan (DECISIONS 792).
func (b *bench) cScale(c cBench, s int) {
	b.t.Helper()
	f := b.files[s]
	b.cWalk(c, s, f)
	if f.key != "" {
		b.cOpenRow(c, s, f)
		b.cRowTime(c, s, f)
	}
	b.cAllocs(c, s, f)
	b.cMapped(c, s, f)
	if !b.real {
		b.cKept(c, s, f)
	}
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
		walk := float64(b.walkOf(c.cTarget(b.sub.value.Name, v.memo, v.args...), s))
		if f.json != "" {
			b.ratio(v.json, c.name, s, walk, float64(b.parseOf(c.cxx, s)), noBound)
		}
		b.ratio(v.cxx, c.name, s, walk, float64(b.walkOf(c.cxx, s)), noBound)
	}
}

// cOpenRow is B3: the open of the file in memory and one row, against the C++ JSON parse and the C++ reader's same measure.
func (b *bench) cOpenRow(c cBench, s int, f fileSet) {
	b.t.Helper()
	out := start(b.t, command(c.harness, modeOne, f.bin, f.key, strconv.Itoa(oneRuns), strconv.Itoa(warmOneMS)), "").stdout
	lines := fields(b.t, out, modeOne)
	if err := warmed(lines); err != nil {
		b.t.Fatalf("%s %dx: %v", c.name, s, err)
	}
	rows := []cVariant{{idB3, idB3Cxx, keySized, nil}}
	if c.scratch {
		rows = append(rows, cVariant{idB3Open, idB3CxxOpen, keyAlone, nil})
	}
	cxxOne := b.oneOf(c.cxx, s)
	for _, v := range rows {
		got := float64(least(lines, v.memo))
		b.t.Logf(cOneFmt, c.name, s, v.memo, time.Duration(got), c.cxx.name, time.Duration(cxxOne))
		if f.json != "" {
			b.ratio(v.json, c.name, s, got, float64(b.parseOf(c.cxx, s)), noBound)
		}
		b.ratio(v.cxx, c.name, s, got, float64(cxxOne), noBound)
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
	l := fields(b.t, start(b.t, command(c.harness, modeRow, f.bin, f.key), "").stdout, modeRow)[0]
	b.check(idCRow, c.name, s, float64(l[keyPS])/picoPerNano, noBound)
}

// cWalkOpen is C-walk: a full walk against the open alone, both in one process on the file in memory; its walk is C-scan's base.
func (b *bench) cWalkOpen(c cBench, s int, f fileSet) {
	b.t.Helper()
	l := fields(b.t, start(b.t, command(c.harness, modeWalk, f.bin), "").stdout, modeWalk)[0]
	b.t.Logf(cWalkFmt, c.name, s, time.Duration(l[keyOpenNS]), time.Duration(l[keyWalkNS]))
	b.walked[fmt.Sprintf(memoFmt, c.name, s)] = l[keyWalkNS]
	b.ratio(idCWalk, c.name, s, float64(l[keyWalkNS]), float64(l[keyOpenNS]), noBound)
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
			if slices.Contains(allocators[:], sym) {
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
		out := start(b.t, command(c.driver, modeWalkmap), requests(b.sub.value.Name, f.bin, 1)).stdout
		l := fields(b.t, out, modeWalkmap)[0]
		grown = max(grown, (l[keyAfterKB]-l[keyBeforeKB])*kibibyte)
	}
	b.dirty[fmt.Sprintf(memoFmt, c.name, s)] = grown
	b.check(idB5, c.name, s, float64(grown), noBound)
}

// cKept is B6: the bytes kept per row (the heap the open grows), and the context's size.
func (b *bench) cKept(c cBench, s int, f fileSet) {
	b.t.Helper()
	l := keptLine(b.t, command(c.harness, modeKept, f.bin))
	b.t.Logf(cKeptFmt, c.name, s, l[keyBytes], l[keyRows], l[keySizeof])
	b.check(idB6, c.name, s, float64(l[keyBytes])/float64(max(l[keyRows], 1)), noBound)
	b.check(idB6Context, c.name, s, float64(l[keySizeof]), noBound)
}

// cScan is C-scan: the 3-field scan of every row through Read against the full walk of the same run (DECISIONS 792); the driver's eager and views arrays and the C++ reader are reported. A value without fields to scan is left out by name, `items` misses.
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
	run := func(mode string) map[string]int64 {
		out := start(b.t, command(c.driver, append([]string{mode}, b.sub.scan...)...), requests(b.sub.value.Name, f.bin, 1)).stdout
		return fields(b.t, out, mode)[0]
	}
	scan, eager := run(modeScan3), run(modeArray)
	cxx := fields(b.t, start(b.t, c.cxx.bin(modeScan, f.bin), "").stdout, modeScan)[0]
	b.t.Logf(cScanFmt, c.name, s, time.Duration(scan[keyCPUNS]), time.Duration(eager[keyCPUNS]), time.Duration(eager[keyViewsNS]), c.cxx.name, time.Duration(cxx[keyCPUNS]))
	b.ratio(idCScan, c.name, s, float64(scan[keyCPUNS]), float64(b.walked[fmt.Sprintf(memoFmt, c.name, s)]), noBound)
	b.ratio(idCScanArray, c.name, s, float64(scan[keyCPUNS]), float64(eager[keyCPUNS]), noBound)
	b.ratio(idCScanViews, c.name, s, float64(scan[keyCPUNS]), float64(eager[keyViewsNS]), noBound)
	b.ratio(idCScanCxx, c.name, s, float64(scan[keyCPUNS]), float64(cxx[keyCPUNS]), noBound)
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
	b.ratio(idB7CPU, c.name, scaleHead, float64(b.walkOf(tg, scaleHead)), float64(b.walkOf(tg, scaleMedium)), noBound)
	d := b.dirty[fmt.Sprintf(memoFmt, c.name, scaleHead)] - b.dirty[fmt.Sprintf(memoFmt, c.name, scaleMedium)]
	b.check(idB7Mem, c.name, scaleHead, math.Abs(float64(d)), noBound)
	peak := rssOf(b.t, tg.driver(modeWalk), requests(tg.value, b.files[scaleHead].bin, 1))
	b.check(idB7Cap, c.name, scaleHead, float64(peak), noBound)
}
