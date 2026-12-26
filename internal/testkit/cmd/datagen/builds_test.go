//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/types"
)

// canonBuild is `canon build` of the project in dir, cold: its state directory and outputs removed first. Its CPU time, the least of reps runs, and its peak resident set from one more, measured run.
func canonBuild(t *testing.T, canon, dir string, reps int) (cpu time.Duration, peak int64) {
	t.Helper()
	cold := func() *exec.Cmd {
		benchkit.ClearCache(t, dir, canonState)
		if err := os.RemoveAll(filepath.Join(dir, outDir)); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(canon, canonBuildArg)
		cmd.Dir = dir
		return cmd
	}
	for i := range reps {
		if c := start(t, cold(), "").cpu; i == 0 || c < cpu {
			cpu = c
		}
	}
	return cpu, rssOf(t, cold(), "")
}

// binEmitOf are the emit bin and the emit json of p, both written by the project's own text: the same values (ADR-0028 §10.4 B8, in process).
func binEmitOf(t *testing.T, p *ir.Package) (bin, json *ir.Emit) {
	t.Helper()
	for _, e := range p.Emits {
		switch e.Target {
		case ir.TargetBin:
			bin = e
		case ir.TargetJSON:
			json = e
		}
	}
	if bin == nil || json == nil {
		t.Fatal("the package lacks an emit bin or an emit json")
	}
	return bin, json
}

// emitPhases are the CPU times of the binary emit and of the JSON emit of the same values in process, the least of five each.
func emitPhases(t *testing.T, p *ir.Package) (bin, json time.Duration) {
	t.Helper()
	be, je := binEmitOf(t, p)
	for i := range minimumOf {
		b, j := processCPU(t, func() { _, _ = bingen.Generate(p, be) }), processCPU(t, func() { _, _ = jsongen.Generate(p, je) })
		if i == 0 || b < bin {
			bin = b
		}
		if i == 0 || j < json {
			json = j
		}
	}
	return bin, json
}

// sizes is B1 at each scale that has a JSON text: the binary file against the `@text` text of the same value.
func (b *bench) sizes() {
	b.t.Helper()
	for _, s := range b.scales {
		f := b.files[s]
		b.t.Logf(sizeFmt, s, f.rows, f.binSize, f.jsonLen)
		if f.json != "" {
			b.ratio(idB1, targetFile, s, float64(f.binSize), float64(f.jsonLen), *flagB1)
		}
	}
}

// emitCheck is B8's emit phase: the binary emit against the JSON emit of the same IR value, in process.
func (b *bench) emitCheck(p *ir.Package) {
	b.t.Helper()
	bin, json := emitPhases(b.t, p)
	b.t.Logf(emitFmt, bin, json)
	again := func(of int) *side {
		first := [2]time.Duration{bin, json}
		return seededSide(float64(first[of]), func(int) float64 {
			x, y := emitPhases(b.t, p)
			return float64([2]time.Duration{x, y}[of])
		})
	}
	b.timed(idB8Emit, targetBuild, 1, again(0), again(1), boundB8Emit)
	b.settle()
}

// buildCost is B8's two builds at 1×: the types emits and `emit bin`, against the same with `emit json`.
func (b *bench) buildCost() {
	b.t.Helper()
	var cpu [2]time.Duration
	var rss [2]int64
	var sides [2]*side
	for i, v := range []string{variantTypesBin, variantTypesJSON} {
		dir := filepath.Join(b.dir, v)
		if err := writeProject(dir, v, rows1x); err != nil {
			b.t.Fatal(err)
		}
		cpu[i], rss[i] = canonBuild(b.t, b.canon, dir, buildReps)
		b.t.Logf(buildFmt, v, cpu[i], rss[i])
		sides[i] = seededSide(float64(cpu[i]), func(runs int) float64 {
			again, _ := canonBuild(b.t, b.canon, dir, runs)
			return float64(again)
		})
	}
	b.timed(idB8CPU, targetBuild, 1, sides[0], sides[1], boundB8CPU)
	b.ratio(idB8RSS, targetBuild, 1, float64(rss[0]), float64(rss[1]), boundB8RSS)
}

// realValue is one word of -datagen.values: value pkg/name, the JSON text file of the same value, and the package and record whose types decoders read that text.
type realValue struct {
	pkg, name, json, textPkg, record string
}

// parseReal is the word `<package>/<value>=<JSON file>@<package>/<record>`.
func parseReal(word string) (realValue, error) {
	left, right, ok := strings.Cut(word, valueSep)
	file, text, ok2 := strings.Cut(right, textSep)
	pkg, name, ok3 := strings.Cut(left, pathSep)
	textPkg, record, ok4 := strings.Cut(text, pathSep)
	if !ok || !ok2 || !ok3 || !ok4 {
		return realValue{}, fmt.Errorf("%q: %w", word, errBadValue)
	}
	return realValue{pkg, name, file, textPkg, record}, nil
}

// roundWait is the wait between two rounds of a run: the sleep of one that is judged, none where nothing is.
func roundWait(judged bool) func(time.Duration) {
	if judged {
		return time.Sleep
	}
	return func(time.Duration) {}
}

// realBinary is -datagen.real (ADR-0028 §10.4 Decision 7, §10.5 step 6; R4 of log 2026-12-14 04:05): on each value of a built project, of any kind, B1, B2, B4, B5, B6 (a), and B3 on a table or keyed list, through its data package's drivers and the project's decoders; a miss fails when gate is set. The results by `<package>/<value>`.
func realBinary(t *testing.T, dir, values string, gate bool) map[string][]result {
	t.Helper()
	wait := roundWait(gate)
	if gate && reflect.ValueOf(wait).Pointer() != reflect.ValueOf(time.Sleep).Pointer() {
		t.Fatal("a judged run does not sleep between rounds")
	}
	out := map[string][]result{}
	var words []realValue
	for _, w := range strings.Fields(values) {
		v, err := parseReal(w)
		if err != nil {
			t.Fatal(err)
		}
		words = append(words, v)
	}
	t.Log(benchkit.Machine())
	t.Log(hostCores().note)
	all := analyseAll(t, dir)
	measureC := cMeasured(t, all, words)
	for _, v := range words {
		sub := subjectOf(t, dir, all, v)
		src := driversOf(t, packageNamed(t, all, v.pkg))
		bin := emitOf(sub.data, ir.TargetBin, ir.ModeNone)
		if bin == nil {
			t.Fatalf("package %s has no emit bin", v.pkg)
		}
		files := map[int]fileSet{1: fileOf(t, filepath.Join(dir, filepath.FromSlash(bin.Dir), v.name+types.BinaryDataExt), filepath.Join(dir, filepath.FromSlash(v.json)), sub.shape.rows, sub.shape.key)}
		reason, reported := reportedValues[v.pkg+pathSep+v.name]
		if reported {
			t.Logf(reportedValueFmt, v.pkg, v.name, reason)
		}
		b := newBench(t, realBoundsOf(v.pkg+pathSep+v.name))
		b.scales, b.files, b.real, b.reportAll, b.sub = []int{1}, files, true, reported, sub
		src.cSrc = cSourceOf(t, sub, src.cSrc, measureC)
		b.readsC = src.cSrc != nil
		b.wait = wait
		b.rd = sub.buildReaders(t, filepath.Join(t.TempDir(), workDirName), src)
		b.sizes()
		for _, tg := range targetsOf(b.rd, v.name) {
			b.target(tg)
		}
		b.cMeasures()
		for _, r := range b.finish() {
			if gate {
				t.Errorf("%s/%s %s %s: %.4g is past %.4g", v.pkg, v.name, r.id, r.target, r.got, r.bound)
			}
		}
		out[v.pkg+pathSep+v.name] = b.results
	}
	return out
}

// The refusals of a run's C part: a generated run without C, a part of the values read by C, and, where -datagen.requirec asks for C, no value or not `items` measured.
var (
	errNoCEmit  = errors.New("no C data emit reads it: the generated run measures C")
	errPartialC = errors.New("a C data emit for some values only: every one or none")
	errNoC      = errors.New("-datagen.requirec: C's rows of no value are measured")
	errNoItemsC = errors.New("-datagen.requirec: C's rows of items/items, which the strict bounds hang on, are not measured")
)

// shape is what decides the rows this run must hold: a generated run's always holds C's.
func (b *bench) shape() runShape {
	c := !b.real || b.readsC
	r := runShape{real: b.real, keyed: b.sub.shape.key != "", c: c, scan: !b.real || b.word() == valueItems || len(b.sub.scan) > 0, scales: b.scales}
	if c {
		e := emitOf(b.sub.data, ir.TargetC, ir.ModeData)
		r.scratch = ir.PlanCNames(b.sub.data, e).TakesScratch(b.sub.value)
	}
	return r
}

// cSourceOf is src where the subject's C rows are measured, after giving the subject the fields C-scan reads; nil where C is not measured, or where the value is @reload, whose container no Open of its own gives (CODEGEN.md §8a.12 CBR-14), which is logged by name.
func cSourceOf(t *testing.T, sub *subject, src *cSource, measured bool) *cSource {
	t.Helper()
	if !measured {
		return nil
	}
	if sub.value.Reload {
		t.Logf(cReloadFmt, sub.data.Name, sub.value.Name)
		return nil
	}
	sub.scan = realScanFields(sub.value)
	return src
}

// realScanFields are the three fields C-scan reads of a real value, as P5 §4.1's price, kind and name: the first required Int, enum and String of its row record, nil where it lacks one.
func realScanFields(v *ir.Value) []string {
	if v.Type.Elem == nil {
		return nil
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		return nil
	}
	var out []string
	for _, kind := range []types.Kind{types.Int, types.Enum, types.String} {
		i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Type.Kind == kind && !f.Optional && f.Input == nil })
		if i < 0 {
			return nil
		}
		out = append(out, rec.Fields[i].Name)
	}
	return out
}

// cCovered reports whether C's rows are measured when with of total values are read by a C data emit, measured naming
// those whose rows are really taken (an @reload value's are not): every value is read or none is; required, some are
// measured and `items` among them.
func cCovered(with, total int, measured []string, required bool) (bool, error) {
	switch {
	case with != 0 && with != total:
		return false, fmt.Errorf("%d of %d values: %w", with, total, errPartialC)
	case required && len(measured) == 0:
		return false, errNoC
	case required && !slices.Contains(measured, valueItems):
		return false, errNoItemsC
	}
	return with != 0, nil
}

// cMeasured is cCovered of the values of words in the project.
func cMeasured(t *testing.T, all []*ir.Package, words []realValue) bool {
	t.Helper()
	with := 0
	var taken []string
	for _, v := range words {
		p := packageNamed(t, all, v.pkg)
		if !hasCData(p, v.name) {
			continue
		}
		with++
		if i := slices.IndexFunc(p.Values, func(x *ir.Value) bool { return x.Name == v.name }); i >= 0 && !p.Values[i].Reload {
			taken = append(taken, v.pkg+pathSep+v.name)
		}
	}
	measured, err := cCovered(with, len(words), taken, *flagNeedC)
	if err != nil {
		t.Fatal(err)
	}
	if !measured {
		t.Log(cNotMeasured)
	}
	return measured
}

// packageNamed is the package called name of all.
func packageNamed(t *testing.T, all []*ir.Package, name string) *ir.Package {
	t.Helper()
	for _, p := range all {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no package %s", name)
	return nil
}

// ADR-0028 §10.4 Decision 7: a word of -datagen.values names a value and its JSON text and decoder; one that does not is refused.
func TestParseReal(t *testing.T) {
	v, err := parseReal("items/items=out/items.json@items.file/ItemFile")
	if err != nil || v != (realValue{"items", "items", "out/items.json", "items.file", "ItemFile"}) {
		t.Errorf("parseReal = %+v, %v", v, err)
	}
	if _, err := parseReal("nope"); !errors.Is(err, errBadValue) {
		t.Errorf("a word that is no value: %v", err)
	}
}

// The acceptance package's copy as a stand-in for a real project: the patch REALDATA-BINARY's BIN_PATCH makes, written here.
var emitLine = regexp.MustCompile(`(?m)^emit .*\n`)

// standInFiles are the files of the stand-in project by path: the sources of examples/features/binary with their emits replaced, a stored fn dropped (a types emit cannot carry it), and a package whose `@text` fn writes the table as JSON.
func standInFiles(t *testing.T) map[string]string {
	t.Helper()
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(standInSource, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return emitLine.ReplaceAllString(string(b), "")
	}
	binary := read(standInPackage)
	binary = strings.Replace(binary, standInStoredFn, "", 1)
	return map[string]string{
		projectFileName:           text(t, textStandInProject),
		standInPackage:            binary + text(t, textStandInBinary),
		"values.canon":            read("values.canon"),
		"big.canon":               read("big.canon"),
		"ids/ids.canon":           read("ids/ids.canon") + text(t, textStandInIDs),
		"itemfile/itemfile.canon": text(t, textStandInFile),
		standInIcon:               "",
	}
}

// writeStandIn writes the stand-in project under dir, the fixture its asset names included.
func writeStandIn(t *testing.T, dir string) {
	t.Helper()
	for rel, body := range standInFiles(t) {
		if rel != projectFileName && rel != standInIcon {
			rel = path.Join(standInDir, rel)
		}
		write(t, dir, rel, []byte(body))
	}
}

// TestRealOnStandIn is -datagen.real on a stand-in built from examples/features/binary (ADR-0028 §10.5 step 6; R4, R8 of log 2026-12-14 04:05): the table `items`, the keyed list `big` and the record `tree` each get every measure of their kind, B3 for the first two alone. It proves the path, not the values: on so few rows the clock decides every ratio, so nothing gates.
func TestRealOnStandIn(t *testing.T) {
	if !*flagStandIn {
		t.Skip("guarded by -datagen.standin: builds three toolchains")
	}
	dir := t.TempDir()
	writeStandIn(t, dir)
	canon := benchkit.BuildCanon(context.Background(), t)
	cpu, rss := canonBuild(t, canon, dir, 1)
	t.Logf(buildFmt, standInDir, cpu, rss)
	got := realBinary(t, dir, standInValues, false)
	for _, value := range slices.Sorted(maps.Keys(standInKeyed)) {
		keyed := standInKeyed[value]
		have := map[measure]bool{}
		for _, r := range got[value] {
			have[measure{r.id, r.target}] = true
		}
		for _, want := range standInMeasures(keyed) {
			if !have[want] {
				t.Errorf("%s: no %s %s", value, want.id, want.target)
			}
		}
		if !keyed && (have[measure{idB3, targetGo}] || have[measure{idB3, targetTS}]) {
			t.Errorf("%s, a value read whole, has a B3", value)
		}
	}
}

// ADR-0031 §5.5: the values of a real run are all read by C or none is, none fails where -datagen.requirec asks for C, and an @reload value's C rows are left out.
func TestCOfTheRealRun(t *testing.T) {
	items, other := "items/items", "model/model"
	for _, c := range []struct {
		with, total int
		taken       []string
		required    bool
		measured    bool
		err         error
	}{
		{0, 2, nil, false, false, nil}, {0, 2, nil, true, false, errNoC}, {2, 2, nil, true, false, errNoC},
		{2, 2, []string{items, other}, true, true, nil}, {2, 2, []string{other}, true, false, errNoItemsC},
		{2, 2, []string{other}, false, true, nil}, {1, 2, []string{other}, false, false, errPartialC},
	} {
		if got, err := cCovered(c.with, c.total, c.taken, c.required); got != c.measured || !errors.Is(err, c.err) {
			t.Errorf("%d of %d, %v, required %v: %v, %v, want %v, %v", c.with, c.total, c.taken, c.required, got, err, c.measured, c.err)
		}
	}
	reload := &subject{data: &ir.Package{Name: "p"}, value: &ir.Value{Name: "v", Reload: true}}
	if src := cSourceOf(t, reload, &cSource{}, true); src != nil {
		t.Errorf("an @reload value has C rows: %+v", src)
	}
}

// measure is one check's id and target.
type measure struct{ id, target string }

// standInMeasures are the checks every value of the stand-in gets, B3 too when it is keyed.
func standInMeasures(keyed bool) []measure {
	var out []measure
	for _, tg := range append([]string{targetGo}, cxxCompilers...) {
		out = append(out, measure{idB2, tg}, measure{idB4, tg}, measure{idB5, tg}, measure{idB6Rows, tg})
		if keyed {
			out = append(out, measure{idB3, tg})
		}
	}
	for _, c := range []string{cGCC, cClang} {
		out = append(out, measure{idB2Cxx, c}, measure{idB4, c}, measure{idB4Symbols, c}, measure{idB5, c})
		if keyed {
			out = append(out, measure{idB2, c}, measure{idB3, c}, measure{idB3Cxx, c}, measure{idCRow, c})
		}
	}
	out = append(out, measure{idB1, targetFile}, measure{idB2, targetTS}, measure{idB5, targetTS}, measure{idB6, targetTS})
	if keyed {
		out = append(out, measure{idB3, targetTS})
	}
	return out
}
