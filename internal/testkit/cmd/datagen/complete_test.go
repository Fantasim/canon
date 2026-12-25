//go:build linux

package main

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// needC refuses a package whose value name no C data emit reads.
func needC(p *ir.Package, name string) error {
	if !hasCData(p, name) {
		return fmt.Errorf("package %s, value %s: %w", p.Name, name, errNoCEmit)
	}
	return nil
}

// measureKey is one row a run holds: a check, its target and its scale.
type measureKey struct {
	id, target string
	scale      int
}

// runShape is what decides the rows a run must hold: the mode, whether the value has a key, takes a scratch in C, is read by C and has fields to scan, and the scales asked for.
type runShape struct {
	real, keyed, scratch, c, scan bool
	scales                        []int
}

// wanted is every row a run of this shape must hold, whether bounded or reported.
func (r runShape) wanted() []measureKey {
	var out []measureKey
	add := func(target string, scale int, ids ...string) {
		for _, id := range ids {
			out = append(out, measureKey{id, target, scale})
		}
	}
	for _, s := range r.scales {
		if s <= scaleJSONMax {
			add(targetFile, s, idB1)
		}
		for _, tg := range append([]string{targetGo, targetTS}, cxxCompilers...) {
			add(tg, s, r.readerRows(tg, s)...)
		}
		if r.c {
			add(cGCC, s, r.cRows(s)...)
			add(cClang, s, r.cRows(s)...)
		}
	}
	r.addOnce(add)
	return out
}

// readerRows are the rows of a Go, C++ or TypeScript reader at scale s: none past the JSON text's last scale.
func (r runShape) readerRows(target string, s int) []string {
	if s > scaleJSONMax {
		return nil
	}
	ids := []string{idB2, idB5}
	if target == targetTS {
		return append(ids, idB2+jsonSuffix, idB6)
	}
	ids = append(ids, idB4, idB6Rows)
	if !r.real {
		ids = append(ids, idB6V040)
	}
	if r.keyed {
		ids = append(ids, idB3)
	}
	return ids
}

// cRows are the rows of a C compiler at scale s.
func (r runShape) cRows(s int) []string {
	ids := []string{idB2Cxx, idB4, idB5, idB6, idB6Context, idCWalk}
	walks, ones := []string{idB2}, []string{idB3}
	if r.scratch {
		ids = append(ids, idB2CxxOpen)
		walks, ones = append(walks, idB2Open), append(ones, idB3Open)
	}
	if r.keyed {
		ids = append(ids, idB3Cxx, idCRow)
		if r.scratch {
			ids = append(ids, idB3CxxOpen)
		}
	} else {
		ones = nil
	}
	if s <= scaleJSONMax {
		ids = append(append(ids, walks...), ones...)
	}
	if r.scan {
		ids = append(ids, idCScan, idCScanArray, idCScanViews, idCScanCxx)
	}
	return ids
}

// addOnce adds the rows a run holds once: the linearity, TypeScript's B3, the objects' symbols and the build's cost.
func (r runShape) addOnce(add func(string, int, ...string)) {
	has := func(s int) bool { return slices.Contains(r.scales, s) }
	compilers := []string{}
	if r.c {
		compilers = []string{cGCC, cClang}
	}
	for _, c := range compilers {
		add(c, 1, idB4Symbols)
	}
	if has(scaleMedium) && has(scaleHead) {
		for _, tg := range append(append([]string{targetGo, targetTS}, cxxCompilers...), compilers...) {
			add(tg, scaleHead, idB7CPU, idB7Mem, idB7Cap)
		}
	}
	if r.keyed && has(1) {
		add(targetTS, 1, idB3)
		if len(r.scales) > 1 {
			add(targetTS, slices.Max(r.scales), idB3+scaleSuffix)
		}
	}
	if !r.real {
		add(targetBuild, 1, idB8CPU, idB8RSS, idB8Emit)
	}
}

// complete records each row the run must hold and does not as a miss, by name.
func (b *bench) complete(r runShape) {
	b.t.Helper()
	held := map[measureKey]bool{}
	for _, x := range b.results {
		held[measureKey{x.id, x.target, x.scale}] = true
	}
	for _, k := range r.wanted() {
		if !held[k] {
			b.t.Logf(missingFmt, k.id, k.target, k.scale)
			b.results = append(b.results, result{id: k.id, target: k.target, scale: k.scale, got: math.Inf(1)})
		}
	}
}

// generatedSources are the drivers of the bench table's package, refused where no C data emit reads the table.
func generatedSources(t *testing.T, p *ir.Package) (driverSrc, error) {
	t.Helper()
	if err := needC(p, tableName); err != nil {
		return driverSrc{}, err
	}
	return driversOf(t, p), nil
}

// pinned is the rows of words, each `<target> <scale> <id>...`.
func pinned(t *testing.T, words ...string) map[measureKey]bool {
	t.Helper()
	out := map[measureKey]bool{}
	for _, w := range words {
		f := strings.Fields(w)
		s, err := strconv.Atoi(f[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range f[2:] {
			out[measureKey{id, f[0], s}] = true
		}
	}
	return out
}

// ADR-0031 §5.5 (DECISIONS 792): every row of a generated and of a real run of a value C reads, keyed, with a scratch and keyless, by hand.
func TestRowsOfARun(t *testing.T) {
	const c = "B2x B3x C-row B4 B5 B6 B6ctx C-walk C-scan C-scan/array C-scan/views C-scan/cpp"
	const native = "B2 B5 B4 B6a B6b B3"
	const script = "B2 B5 B2/json B6"
	generated := []string{
		"file 1 B1", "file 10 B1", "build 1 B8c B8r B8e",
		"gcc 1 B4nm B2 B3 " + c, "gcc 10 B2 B3 " + c, "gcc 100 B7c B7m B7g " + c,
		"clang 1 B4nm B2 B3 " + c, "clang 10 B2 B3 " + c, "clang 100 B7c B7m B7g " + c,
		"go 1 " + native, "go 10 " + native, "go 100 B7c B7m B7g",
		"g++ 1 " + native, "g++ 10 " + native, "g++ 100 B7c B7m B7g",
		"clang++ 1 " + native, "clang++ 10 " + native, "clang++ 100 B7c B7m B7g",
		"ts 1 B3 " + script, "ts 10 " + script, "ts 100 B7c B7m B7g B3/scale",
	}
	const realNative = "B2 B5 B4 B6a B3"
	real := []string{
		"file 1 B1", "gcc 1 B4nm B2 B3 " + c, "clang 1 B4nm B2 B3 " + c,
		"go 1 " + realNative, "g++ 1 " + realNative, "clang++ 1 " + realNative, "ts 1 B3 " + script,
	}
	const cOpen = "B2x B2xo B3x B3xo C-row B4 B5 B6 B6ctx C-walk C-scan C-scan/array C-scan/views C-scan/cpp B2o B3o"
	scratch := []string{
		"file 1 B1", "gcc 1 B4nm B2 B3 " + cOpen, "clang 1 B4nm B2 B3 " + cOpen,
		"go 1 " + realNative, "g++ 1 " + realNative, "clang++ 1 " + realNative, "ts 1 B3 " + script,
	}
	const cKeyless, keyless = "B2x B4 B5 B6 B6ctx C-walk C-scan C-scan/array C-scan/views C-scan/cpp", "B2 B5 B4 B6a"
	noKey := []string{
		"file 1 B1", "gcc 1 B4nm B2 " + cKeyless, "clang 1 B4nm B2 " + cKeyless,
		"go 1 " + keyless, "g++ 1 " + keyless, "clang++ 1 " + keyless, "ts 1 " + script,
	}
	for _, run := range []struct {
		name  string
		shape runShape
		want  []string
	}{
		{"generated", runShape{keyed: true, c: true, scan: true, scales: []int{1, 10, 100}}, generated},
		{"real", runShape{real: true, keyed: true, c: true, scan: true, scales: []int{1}}, real},
		{"with a scratch", runShape{real: true, keyed: true, scratch: true, c: true, scan: true, scales: []int{1}}, scratch},
		{"without a key", runShape{real: true, c: true, scan: true, scales: []int{1}}, noKey},
	} {
		got := map[measureKey]bool{}
		rows := run.shape.wanted()
		for _, k := range rows {
			got[k] = true
		}
		if want := pinned(t, run.want...); !maps.Equal(got, want) || len(rows) != len(want) {
			t.Errorf("%s: %d rows %v, want %v", run.name, len(rows), got, want)
		}
	}
}

// A row that was not measured is a miss that names it: the linearity, the bytes kept, the scan, a scale, a compiler.
func TestAMissingRowIsAMiss(t *testing.T) {
	shape := runShape{keyed: true, c: true, scan: true, scales: []int{1, 10, 100}}
	for _, c := range []struct {
		name    string
		dropped func(measureKey) bool
	}{
		{"nothing", func(measureKey) bool { return false }},
		{"the linearity", func(k measureKey) bool {
			return k.target == cGCC && slices.Contains([]string{idB7CPU, idB7Mem, idB7Cap}, k.id)
		}},
		{"the bytes kept", func(k measureKey) bool { return k.id == idB6 || k.id == idB6Context }},
		{"the scan", func(k measureKey) bool { return k.id == idCScan || k.id == idCScanArray }},
		{"a scale", func(k measureKey) bool { return k.scale == scaleMedium }},
		{"a compiler", func(k measureKey) bool { return k.target == cClang }},
	} {
		b := newBench(t, generatedBounds)
		var dropped []measureKey
		for _, k := range shape.wanted() {
			if c.dropped(k) {
				dropped = append(dropped, k)
				continue
			}
			b.results = append(b.results, result{id: k.id, target: k.target, scale: k.scale, reported: true})
		}
		b.complete(shape)
		var missed []measureKey
		for _, r := range b.failures() {
			missed = append(missed, measureKey{r.id, r.target, r.scale})
		}
		if !slices.Equal(missed, dropped) {
			t.Errorf("%s: missed %v, want %v", c.name, missed, dropped)
		}
	}
}

// ADR-0031 §5.5: a generated run refuses a project without its C data emit, and one that measured nothing misses its rows.
func TestGeneratedRunNeedsTheCEmit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), variantFull)
	if err := writeProject(dir, variantFull, rowsSmall); err != nil {
		t.Fatal(err)
	}
	a := analyse(t, dir)
	if _, err := generatedSources(t, a.items); err != nil {
		t.Errorf("the bench table as written: %v", err)
	}
	b := newBench(t, generatedBounds)
	b.scales, b.sub = []int{1}, subjectOf(t, dir, a.all, benchValue)
	missed := map[measureKey]bool{}
	for _, r := range b.finish() {
		missed[measureKey{r.id, r.target, r.scale}] = true
	}
	for _, k := range []measureKey{{idB4Symbols, cGCC, 1}, {idCScan, cClang, 1}, {idB2, targetGo, 1}, {idB8CPU, targetBuild, 1}} {
		if !missed[k] {
			t.Errorf("a run that measured nothing does not miss %v: %v", k, missed)
		}
	}
	path := filepath.Join(dir, rootDir, canonFile)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cut := regexp.MustCompile(`(?m)^emit c .*\n`).ReplaceAll(body, nil)
	if err := os.WriteFile(path, cut, filePerm); err != nil {
		t.Fatal(err)
	}
	if _, err := generatedSources(t, analyse(t, dir).items); !errors.Is(err, errNoCEmit) {
		t.Errorf("the emit deleted: %v, want %v", err, errNoCEmit)
	}
}
