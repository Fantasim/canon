//go:build linux

package main

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// target is one reader under measure: its driver (§9), its harness over the `types` decoder and, but for TypeScript, its harness over the data reader.
type target struct {
	value  string
	name   string
	ts     bool
	driver func(mode string) *exec.Cmd
	json   func(args ...string) *exec.Cmd
	bin    func(args ...string) *exec.Cmd
}

// command is name with args as an exec.Cmd.
func command(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

// targetsOf are the readers of r: Go, C++ with each compiler, TypeScript.
func targetsOf(r readers, value string) []target {
	out := []target{{
		value:  value,
		name:   targetGo,
		driver: func(mode string) *exec.Cmd { return command(r.goDriver, mode) },
		json:   func(args ...string) *exec.Cmd { return command(r.goHarness, args...) },
		bin:    func(args ...string) *exec.Cmd { return command(r.goHarness, args...) },
	}}
	for _, c := range r.cxx {
		out = append(out, target{
			value:  value,
			name:   c.name,
			driver: func(mode string) *exec.Cmd { return command(c.driver, mode) },
			json:   func(args ...string) *exec.Cmd { return command(c.types, args...) },
			bin:    func(args ...string) *exec.Cmd { return command(c.data, args...) },
		})
	}
	node := func(args ...string) *exec.Cmd {
		return command(nodeBin, append([]string{nodeMemory, nodeGC}, args...)...)
	}
	return append(out, target{
		value:  value,
		name:   targetTS,
		ts:     true,
		driver: func(mode string) *exec.Cmd { return node(r.driverJS, mode) },
		json: func(args ...string) *exec.Cmd {
			return node(append([]string{filepath.Join(r.js, tsHarnessFile)}, args...)...)
		},
	})
}

// counted reports whether t counts allocations: V8 has no allocation counter (ADR-0028 §10.4 B4).
func (tg target) counted() bool { return !tg.ts }

// jsonLines are the lines of the `parse` mode of the baseline harness on path, five runs in one process.
func (tg target) jsonLines(t *testing.T, path string) []map[string]int64 {
	t.Helper()
	p := start(t, tg.json(modeParse, path, strconv.Itoa(minimumOf)), "")
	if tg.ts {
		return fields(t, p, modeParse, keyParseUS, keyJSONUS, keyDecodeUS)
	}
	return fields(t, p, modeParse, keyCPUNS, tg.counter())
}

// jsonCPU is the CPU time of the JSON parse of path, the least of five: the types decoder's (parse<V> for TypeScript) and, for TypeScript, JSON.parse plus decode<V>.
func (tg target) jsonCPU(t *testing.T, path string) (decoder, viaJSON time.Duration) {
	t.Helper()
	lines := tg.jsonLines(t, path)
	if tg.ts {
		viaJSON, decode := least(lines, keyJSONUS), least(lines, keyDecodeUS)
		return time.Duration(least(lines, keyParseUS)) * time.Microsecond, time.Duration(composed(float64(viaJSON+decode), viaJSON, decode)) * time.Microsecond
	}
	return time.Duration(least(lines, keyCPUNS)), 0
}

// walkSide is the CPU time of opening the file and reading every field of every row through the driver's walk mode: the CPU of a run of one file and of one of 1+extra files, the least of all runs of each, the difference over extra, which leaves the process's start out.
func (tg target) walkSide(t *testing.T, path string, extra int) *side {
	t.Helper()
	mk := func() *exec.Cmd { return tg.driver(modeWalk) }
	one, many := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
	s := &side{}
	s.again = func() float64 {
		one = min(one, minCPU(t, minimumOf, mk, requests(tg.value, path, 1)))
		many = min(many, minCPU(t, minimumOf, mk, requests(tg.value, path, 1+extra)))
		s.value = composed(float64((many-one)/time.Duration(extra)), int64(one), int64(many))
		return s.value
	}
	s.again()
	return s
}

// allocs are the allocations of the driver's alloc mode on path, in Open and in the read (after its warm-up file), as the target counts them; a driver line that is no two counts ends the test.
func (tg target) allocs(t *testing.T, path string) int64 {
	t.Helper()
	p := start(t, tg.driver(modeAlloc), requests(tg.value, path, 2))
	var words []string
	open, read := cxxOpenNews, cxxReadNews
	if tg.name == targetGo {
		lines := strings.Split(strings.TrimSpace(p.stderr), "\n")
		words = strings.Fields(lines[len(lines)-1])
		open, read = goOpenMallocs, goReadMallocs
	} else {
		words = strings.Fields(strings.TrimSpace(p.stdout))
	}
	if len(words) <= max(open, read) {
		t.Fatalf("%s: the alloc line %q has no allocation counts", tg.name, words)
	}
	o, oerr := strconv.ParseInt(words[open], decimal, int64Bits)
	r, rerr := strconv.ParseInt(words[read], decimal, int64Bits)
	if err := errors.Join(oerr, rerr); err != nil {
		t.Fatalf("%s: the alloc line %q: %v", tg.name, words, err)
	}
	t.Logf(allocFmt, tg.name, o, r)
	return o + r
}

// growth is the peak resident set the command mk makes grows over the one of mkBase, both on their stdin.
func growth(t *testing.T, mk, mkBase func() *exec.Cmd, stdin string) int64 {
	t.Helper()
	return rssOf(t, mk(), stdin) - rssOf(t, mkBase(), "")
}

// walkOf is the walk CPU of the target at scale s.
func (b *bench) walkOf(tg target, s int) *side {
	b.t.Helper()
	return b.sideOf(fmt.Sprintf(sideFmt, modeWalk, tg.name, s), func() *side {
		w := tg.walkSide(b.t, b.files[s].bin, extraOf(s))
		b.t.Logf(walkFmt, tg.name, s, time.Duration(w.value))
		return w
	})
}

// extraOf is how many files past the first a walk run reads at scale s.
func extraOf(s int) int {
	switch {
	case s <= 1:
		return extraSmall
	case s <= scaleJSONMax:
		return extraMedium
	}
	return extraLarge
}

// growthOf is the peak resident set the driver's walk of scale s grows over the driver started on no file, measured once; its peak is kept for B7's cap.
func (b *bench) growthOf(tg target, s int) int64 {
	b.t.Helper()
	key := fmt.Sprintf(memoFmt, tg.name, s)
	if g, ok := b.grows[key]; ok {
		return g
	}
	mk := func() *exec.Cmd { return tg.driver(modeWalk) }
	peak := rssOf(b.t, mk(), requests(tg.value, b.files[s].bin, 1))
	g := peak - rssOf(b.t, mk(), "")
	b.grows[key], b.grows[key+peakSuffix] = g, peak
	b.t.Logf(growthFmt, tg.name, s, g, peak)
	return g
}

// target measures every check of tg at every scale.
func (b *bench) target(tg target) {
	b.t.Helper()
	for _, s := range b.scales {
		if f := b.files[s]; f.json != "" {
			b.versusJSON(tg, s, f)
		}
	}
	b.linear(tg)
	if tg.ts && b.files[1].key != "" {
		b.oneRow(tg)
	}
}

// versusJSON is B2-B6 at scale s: the reader against the types decoder of the JSON text of the same value.
func (b *bench) versusJSON(tg target, s int, f fileSet) {
	b.t.Helper()
	dec, via := tg.jsonCPU(b.t, f.json)
	b.t.Logf(jsonFmt, tg.name, s, dec, via)
	parse := b.sideOf(fmt.Sprintf(sideFmt, modeParse, tg.name, s), func() *side {
		return seededSide(float64(dec), func(int) float64 {
			again, _ := tg.jsonCPU(b.t, f.json)
			return float64(again)
		})
	})
	walk := b.walkOf(tg, s)
	b.timed(idB2, tg.name, s, walk, parse, boundB2)
	if tg.ts {
		b.timed(idB2+jsonSuffix, tg.name, s, walk, seededSide(float64(via), func(int) float64 {
			_, again := tg.jsonCPU(b.t, f.json)
			return float64(again)
		}), boundB2JSON)
	} else if f.key != "" {
		b.timed(idB3, tg.name, s, b.oneOf(tg, s), parse, boundB3Native)
	}
	b.allocations(tg, s, f)
	b.memory(tg, s, f)
	b.kept(tg, s, f)
}

// parseOf is the CPU time of tg's JSON parse at scale s.
func (b *bench) parseOf(tg target, s int) *side {
	b.t.Helper()
	return b.sideOf(fmt.Sprintf(sideFmt, modeParse, tg.name, s), func() *side {
		return leastSide(minimumOf, func(int) float64 {
			d, _ := tg.jsonCPU(b.t, b.files[s].json)
			return float64(d)
		})
	})
}

// oneLines are the lines of the one mode of the program harness on f: runs timed ones after the warm-up.
func (b *bench) oneLines(name, harness string, f fileSet, s, runs int) []map[string]int64 {
	b.t.Helper()
	return b.warmLines(name, s, command(harness, modeOne, f.bin, f.key, strconv.Itoa(runs), strconv.Itoa(warmOneMS)), keyAlone, keySized)
}

// warmLines are cmd's one-mode lines, each warmed.
func (b *bench) warmLines(name string, s int, cmd *exec.Cmd, keys ...string) []map[string]int64 {
	b.t.Helper()
	lines := fields(b.t, start(b.t, cmd, ""), modeOne, append(keys, keyWarmNS)...)
	if err := warmed(lines); err != nil {
		b.t.Fatalf("%s %dx: %v", name, s, err)
	}
	return lines
}

// oneOf is the CPU time of tg's open of the file in memory plus one row at scale s, warm.
func (b *bench) oneOf(tg target, s int) *side {
	b.t.Helper()
	return b.sideOf(fmt.Sprintf(sideFmt, modeOne, tg.name, s), func() *side {
		f := b.files[s]
		return leastSide(oneRuns, func(runs int) float64 {
			return float64(least(b.warmLines(tg.name, s, tg.bin(modeOne, f.bin, f.key, strconv.Itoa(runs), strconv.Itoa(warmOneMS)), keyCPUNS), keyCPUNS))
		})
	})
}

// warmed is nil when each one-mode line first ran its open and find untimed for warmOneMS of CPU, as the JSON parse's
// least of five follows its own first run: a cold numerator meets colder caches and often a slower core (B3).
// A line that did not warm is errCold.
func warmed(lines []map[string]int64) error {
	for i, l := range lines {
		if l[keyWarmNS] < int64(warmOneMS*time.Millisecond) {
			return fmt.Errorf("line %d warmed %v: %w", i, time.Duration(l[keyWarmNS]), errCold)
		}
	}
	return nil
}

// counter is the key of the allocations in the JSON parse's line.
func (tg target) counter() string {
	if tg.name == targetGo {
		return keyMallocs
	}
	return keyNews
}

// allocations is B4: the driver's allocations in Open and the read against the JSON parse's.
func (b *bench) allocations(tg target, s int, f fileSet) {
	b.t.Helper()
	if !tg.counted() {
		return
	}
	json := least(tg.jsonLines(b.t, f.json), tg.counter())
	b.t.Logf(jsonAllocFmt, tg.name, s, json)
	b.ratio(idB4, tg.name, s, float64(tg.allocs(b.t, f.bin)), float64(json), boundB4)
}

// memory is B5: the peak memory the reader's walk grows, against the JSON parse's.
func (b *bench) memory(tg target, s int, f fileSet) {
	b.t.Helper()
	parse := func(reps string) func() *exec.Cmd {
		return func() *exec.Cmd { return tg.json(modeParse, f.json, reps) }
	}
	json := growth(b.t, parse("1"), parse("0"), "")
	bound := boundB5Native
	if tg.ts {
		bound = boundB5TS
	}
	b.ratio(idB5, tg.name, s, float64(b.growthOf(tg, s)), float64(json), bound)
}

// keptLine is the harness line `kept` of cmd: the bytes kept, the rows (1 for a value read whole) and, from a data
// harness of C++ or Go, the bytes of the rows' ids.
func keptLine(t *testing.T, cmd *exec.Cmd, keys ...string) map[string]int64 {
	t.Helper()
	return fields(t, start(t, cmd, ""), modeKept, append(keys, keyBytes, keyRows)...)[0]
}

// perRow is the bytes per row a harness line `kept` reports; per value for a value without rows.
func perRow(t *testing.T, cmd *exec.Cmd) float64 {
	t.Helper()
	l := keptLine(t, cmd)
	return float64(l[keyBytes]) / float64(max(l[keyRows], 1))
}

// kept is B6 per row (per value without rows). C++ and Go: (a) the rows without the key order and a table's ids, against
// the same run's types decoder without its lists' spare capacity (log 2026-12-15), (b) the whole against canon 0.4.0's
// figure; TypeScript: all-in against JSON.parse plus decode, the file counted.
func (b *bench) kept(tg target, s int, f fileSet) {
	b.t.Helper()
	var slackKey []string
	if !tg.ts {
		slackKey = []string{keySlack}
	}
	jl := keptLine(b.t, tg.json(modeKeptJSON, f.json, strconv.Itoa(f.rows)), slackKey...)
	rowsJSON := float64(max(jl[keyRows], 1))
	json := float64(jl[keyBytes]) / rowsJSON
	if tg.ts {
		b.t.Logf(keptFmt, tg.name, s, json)
		b.ratio(idB6, tg.name, s, perRow(b.t, tg.json(modeKeptBin, f.bin)), json, boundB6TS)
		return
	}
	l := keptLine(b.t, tg.bin(modeKeptBin, f.bin), keyIDs)
	rows := float64(max(l[keyRows], 1))
	bin := float64(l[keyBytes]) / rows
	order := float64(b.sub.shape.orderBytes(l[keyRows])) / rows
	ids := float64(l[keyIDs]) / rows
	slack := float64(jl[keySlack]) / rowsJSON
	b.t.Logf(keptJSONFmt, tg.name, s, json, slack)
	b.t.Logf(keptBinFmt, tg.name, s, bin, order, ids)
	b.ratio(idB6Rows, tg.name, s, bin-order-ids, json-slack, boundB6Rows)
	if b.real {
		return
	}
	figure, bound := float64(v040KeptPerRowCpp), boundB6Cpp
	if tg.name == targetGo {
		figure, bound = float64(v040KeptPerRowGo), boundB6Go
	}
	b.ratio(idB6V040, tg.name, s, bin, figure, bound)
}

// linear is B7: the 100× values against the 10× ones, in CPU and memory, and the 100× run's peak against the cap.
func (b *bench) linear(tg target) {
	b.t.Helper()
	if _, ok := b.files[scaleMedium]; !ok {
		return
	}
	if _, ok := b.files[scaleHead]; !ok {
		return
	}
	b.timed(idB7CPU, tg.name, scaleHead, b.walkOf(tg, scaleHead), b.walkOf(tg, scaleMedium), boundB7)
	b.ratio(idB7Mem, tg.name, scaleHead, float64(b.growthOf(tg, scaleHead)), float64(b.growthOf(tg, scaleMedium)), boundB7)
	b.check(idB7Cap, tg.name, scaleHead, float64(b.grows[fmt.Sprintf(memoFmt, tg.name, scaleHead)+peakSuffix]), capB7)
}

// oneRow is TypeScript's B3: head plus one chunk in at most 5 ms at 1×, and at the largest scale open plus one row within 1.5 times 100 opens at 1× plus one row at 1×, both warm.
func (b *bench) oneRow(tg target) {
	b.t.Helper()
	small, large := b.files[1], b.files[slices.Max(b.scales)]
	line := func(runs int) map[string]int64 {
		out := start(b.t, tg.json(modeScale, small.bin, large.bin, small.key, large.key, strconv.Itoa(runs)), "")
		return fields(b.t, out, modeScale, keyOpen1, keyOne1, keyOpenN, keyOneN)[0]
	}
	l := line(minimumOf)
	us := func(l map[string]int64, k string) float64 { return float64(time.Duration(l[k]) * time.Microsecond) }
	b.t.Logf(oneRowFmt, l[keyOpen1], l[keyOne1], l[keyOpenN], l[keyOneN])
	b.alone(idB3, tg.name, 1, us(l, keyOne1), float64(boundB3TS))
	if len(b.scales) > 1 || b.scales[0] != 1 {
		large := func(l map[string]int64) float64 { return us(l, keyOneN) }
		unscaled := func(l map[string]int64) float64 {
			return composed(float64(scaleHead)*us(l, keyOpen1)+max(us(l, keyOne1)-us(l, keyOpen1), 0), l[keyOpen1], l[keyOne1])
		}
		b.timed(idB3+scaleSuffix, tg.name, slices.Max(b.scales),
			seededSide(large(l), func(runs int) float64 { return large(line(runs)) }),
			seededSide(unscaled(l), func(runs int) float64 { return unscaled(line(runs)) }), boundB3TSScale)
	}
}
