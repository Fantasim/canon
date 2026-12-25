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

// ADR-0031 §5.5 and DECISIONS 792: the C rows of the generated run, of the table's shape, at the three scales.
func TestCRowsOfARun(t *testing.T) {
	got := map[measureKey]bool{}
	for _, k := range (runShape{keyed: true, c: true, scan: true, scales: []int{1, 10, 100}}).wanted() {
		if k.target == cClang {
			got[k] = true
		}
	}
	every := []string{"B2x", "B3x", "C-row", "B4", "B5", "B6", "B6ctx", "C-walk", "C-scan", "C-scan/array", "C-scan/views", "C-scan/cpp"}
	want := map[measureKey]bool{{"B4nm", cClang, 1}: true, {"B7c", cClang, 100}: true, {"B7m", cClang, 100}: true, {"B7g", cClang, 100}: true}
	for _, s := range []int{1, 10, 100} {
		for _, id := range every {
			want[measureKey{id, cClang, s}] = true
		}
	}
	for _, s := range []int{1, 10} {
		want[measureKey{"B2", cClang, s}], want[measureKey{"B3", cClang, s}] = true, true
	}
	if !maps.Equal(got, want) {
		t.Errorf("the C rows of a run are %v, want %v", got, want)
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

// ADR-0031 §5.5: the generated run refuses a project whose C data emit is gone, before any program is built.
func TestGeneratedRunNeedsTheCEmit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), variantFull)
	if err := writeProject(dir, variantFull, rowsSmall); err != nil {
		t.Fatal(err)
	}
	if err := needC(analyse(t, dir).items, tableName); err != nil {
		t.Errorf("the bench table as written: %v", err)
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
	if err := needC(analyse(t, dir).items, tableName); !errors.Is(err, errNoCEmit) {
		t.Errorf("the emit deleted: %v, want %v", err, errNoCEmit)
	}
}
