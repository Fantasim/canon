//go:build linux

package main

import (
	"context"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// The planted regression: the stand-in's generated C and the lines it follows.
var (
	plantInclude = regexp.MustCompile(`(?m)^#include "binary\.gen\.h"\n`)
	plantOpen    = regexp.MustCompile(`(?m)^bool features_binary_d_Items_Open_L[0-9a-f]+\(.*\{\n`)
	plantRead    = regexp.MustCompile(`(?m)^void features_binary_d_Items_Read_L[0-9a-f]+\(.*\{\n`)
)

// limit is the rule of one check: its bound, or none (reported alone, DECISIONS 693).
type limit struct {
	bound    float64
	reported bool
}

// boundKey is a check, the family of reader it measures and the scale it holds at (everyScale: each).
type boundKey struct {
	id, family string
	scale      int
}

// everyScale is the scale of a bound that holds at each scale.
const everyScale = 0

// The families of reader that share a bound: Go, C++ (every compiler) and TypeScript.
const (
	familyGo  = "go"
	familyCpp = "cpp"
	familyTS  = "ts"
	familyC   = "c"
)

// familyOf is the family of target; B1 and B8's targets are none of them and keep to the callers' bounds.
func familyOf(target string) string {
	switch target {
	case targetGo:
		return familyGo
	case targetTS:
		return familyTS
	case cGCC, cClang:
		return familyC
	case targetFile, targetBuild:
		return ""
	}
	return familyCpp
}

// exactC reports a C row no load moves, which binds every real value (DECISIONS 792 (3)).
func exactC(id, target string) bool {
	return familyOf(target) == familyC && slices.Contains([]string{idB4, idB4Symbols, idB5, idB6, idB6Context}, id)
}

// cBounds are C's bounds of ADR-0031 §5.5 on the generated table (DECISIONS 792). No caller names a C bound: a row the table lacks has noBound, and misses.
var cBounds = map[boundKey]limit{
	{idB2, familyC, everyScale}:         {bound: boundCB2},
	{idB2Open, familyC, everyScale}:     {bound: boundCB2},
	{idB2Cxx, familyC, everyScale}:      {bound: boundCB2Cxx},
	{idB2CxxOpen, familyC, everyScale}:  {bound: boundCB2Cxx},
	{idB3, familyC, everyScale}:         {bound: boundCB3},
	{idB3Open, familyC, everyScale}:     {bound: boundCB3},
	{idB3Cxx, familyC, everyScale}:      {bound: boundCB3Cxx},
	{idB3CxxOpen, familyC, everyScale}:  {bound: boundCB3Cxx},
	{idB4, familyC, everyScale}:         {bound: boundCB4},
	{idB4Symbols, familyC, everyScale}:  {bound: boundCB4},
	{idB5, familyC, everyScale}:         {bound: boundCB5},
	{idB6, familyC, everyScale}:         {bound: boundCB6},
	{idB6Context, familyC, everyScale}:  {bound: boundCB6Context},
	{idB7CPU, familyC, everyScale}:      {bound: boundB7},
	{idB7Mem, familyC, everyScale}:      {bound: boundCB7Mem},
	{idB7Cap, familyC, everyScale}:      {bound: capB7},
	{idCRow, familyC, everyScale}:       {bound: boundCRow},
	{idCWalk, familyC, everyScale}:      {bound: boundCWalk},
	{idCScan, familyC, everyScale}:      {bound: boundCScan},
	{idCScanArray, familyC, everyScale}: {reported: true},
	{idCScanViews, familyC, everyScale}: {reported: true},
	{idCScanCxx, familyC, everyScale}:   {reported: true},
}

// realCBounds are what the real `items` takes in place of cBounds: ADR-0031 §5.5's own bounds (DECISIONS 792).
var realCBounds = map[boundKey]limit{
	{idB2Cxx, familyC, everyScale}:      {bound: boundRealCB2Cxx},
	{idB2CxxOpen, familyC, everyScale}:  {bound: boundRealCB2Cxx},
	{idB3Cxx, familyC, everyScale}:      {bound: boundRealCB3Cxx},
	{idB3CxxOpen, familyC, everyScale}:  {bound: boundRealCB3Cxx},
	{idCWalk, familyC, everyScale}:      {bound: boundRealCWalk},
	{idCScan, familyC, everyScale}:      {reported: true},
	{idCScanArray, familyC, everyScale}: {bound: boundRealCScan},
}

// overlaid is m with every row of over in place of its own.
func overlaid(m, over map[boundKey]limit) map[boundKey]limit {
	out := maps.Clone(m)
	maps.Copy(out, over)
	return out
}

// reportedRows is every row of m, reported alone.
func reportedRows(m map[boundKey]limit) map[boundKey]limit {
	out := map[boundKey]limit{}
	//canon:unordered map to map
	for key := range m {
		out[key] = limit{reported: true}
	}
	return out
}

// realBoundsOf are the bounds of the real value named word: the real run's on `items`, the others reporting what `items` alone is held to.
func realBoundsOf(word string) map[boundKey]limit {
	if word == valueItems {
		return realBounds
	}
	return realOtherBounds
}

// generatedBounds and realBounds are the bounds each run takes over the bounds its callers name (DECISIONS 693, 703; ADR-0028 §10.4, §10.5), chosen once.
var (
	generatedBounds = overlaid(cBounds, map[boundKey]limit{
		{idB6V040, familyGo, everyScale}: {bound: boundB6Go},
		{idB6, familyTS, everyScale}:     {bound: boundB6TS},
		{idB6, familyTS, scaleMedium}:    {bound: boundB6TS10x},
		{idB3, familyCpp, scaleMedium}:   {reported: true},
	})
	realBounds = overlaid(overlaid(cBounds, realCBounds), map[boundKey]limit{
		{idB2, familyTS, everyScale}:              {bound: boundRealB2TS},
		{idB2 + jsonSuffix, familyTS, everyScale}: {reported: true},
		{idB4, familyCpp, everyScale}:             {bound: boundRealB4Cpp},
		{idB6Rows, familyGo, everyScale}:          {bound: boundRealB6Go},
		{idB6Rows, familyCpp, everyScale}:         {bound: boundRealB6Cpp},
		{idB6, familyTS, everyScale}:              {bound: boundB6TS},
	})
	realOtherBounds = overlaid(realBounds, reportedRows(realCBounds))
)

// reportedValues are the real values measured with no bound but B1's, and why (DECISIONS 693).
var reportedValues = map[string]string{valueTextClient: reasonTextClient}

// The value that is almost all text and why it has no speed or memory bound (DECISIONS 693).
const (
	valueTextClient  = "text.client/textClientTable"
	reasonTextClient = "almost all text: the bounds were derived on the item table, and every reader is correct on it (owed 152)"
)

// DECISIONS 693 (ADR-0028 §10.4, §10.5): a reported-only ratio prints its value and never fails the run, a bounded one past its bound still does, an unmeasured one fails where a bound applies, and the real run's bounds differ from the generated run's where 693 says so.
func TestBoundsOfTheTwoRuns(t *testing.T) {
	t.Run("reported cannot fail", func(t *testing.T) {
		b := &bench{t: t, bounds: realBounds}
		b.ratio(idB2+jsonSuffix, targetTS, 1, 99, 1, boundB2JSON)
		b.ratio(idB2+jsonSuffix, targetTS, 1, 1, 0, boundB2JSON)
		b.check(idB2+jsonSuffix, targetTS, 1, math.Inf(1), boundB2JSON)
		if len(b.results) != 3 || len(b.failures()) != 0 || !b.results[0].reported {
			t.Errorf("results %+v, failures %+v: want three reported results and no failure", b.results, b.failures())
		}
	})
	t.Run("bounded still fails", func(t *testing.T) {
		b := &bench{t: t, bounds: realBounds}
		b.ratio(idB2, targetTS, 1, boundRealB2TS, 1, boundB2)
		b.ratio(idB2, targetTS, 1, boundRealB2TS+0.01, 1, boundB2)
		b.ratio(idB2, targetTS, 1, 1, 0, boundB2)
		if got := len(b.failures()); got != 2 {
			t.Errorf("%d failures, want the one past its bound and the unmeasured one: %+v", got, b.results)
		}
	})
	t.Run("a reported value", func(t *testing.T) {
		b := &bench{t: t, bounds: realBounds, reportAll: true}
		b.ratio(idB4, targetGo, 1, 9, 1, boundB4)
		b.ratio(idB6Rows, targetGo, 1, 1, 0, boundB6Rows)
		b.ratio(idB1, targetFile, 1, boundB1, 1, boundB1)
		b.ratio(idB1, targetFile, 1, 2, 1, boundB1)
		if f := b.failures(); len(f) != 1 || f[0].id != idB1 {
			t.Errorf("failures %+v, want B1 alone: it is bounded for a reported value as for any", f)
		}
	})
	t.Run("the runs differ", func(t *testing.T) {
		real, generated := &bench{bounds: realBounds}, &bench{bounds: generatedBounds}
		for _, c := range []struct {
			id, target string
			real, gen  limit
		}{
			{idB2, targetTS, limit{bound: boundRealB2TS}, limit{bound: boundB2}},
			{idB4, "g++", limit{bound: boundRealB4Cpp}, limit{bound: boundB4}},
			{idB4, "clang++", limit{bound: boundRealB4Cpp}, limit{bound: boundB4}},
			{idB6Rows, targetGo, limit{bound: boundRealB6Go}, limit{bound: boundB6Rows}},
			{idB6V040, targetGo, limit{bound: boundB6Go}, limit{bound: boundB6Go}},
		} {
			if got := real.limitOf(c.id, c.target, 1, c.gen.bound); got != c.real {
				t.Errorf("real %s %s: %+v, want %+v", c.id, c.target, got, c.real)
			}
			if got := generated.limitOf(c.id, c.target, 1, c.gen.bound); got != c.gen {
				t.Errorf("generated %s %s: %+v, want %+v", c.id, c.target, got, c.gen)
			}
		}
	})
}

// DECISIONS 693, 703 (ADR-0028 §10.4, §10.5): the real run's and the generated run's tables are pinned, and one value is reported alone.
func TestBoundTablesAreTheADRs(t *testing.T) {
	wantGenerated := map[boundKey]limit{
		{idB6V040, familyGo, 0}: {bound: 0.75}, {idB6, familyTS, 0}: {bound: 1.15},
		{idB6, familyTS, 10}: {bound: 1.25}, {idB3, familyCpp, 10}: {reported: true},
	}
	wantReal := map[boundKey]limit{
		{idB2, familyTS, 0}: {bound: 0.15}, {idB2 + jsonSuffix, familyTS, 0}: {reported: true}, {idB4, familyCpp, 0}: {bound: 0.15},
		{idB6Rows, familyGo, 0}: {bound: 1.25}, {idB6Rows, familyCpp, 0}: {bound: 1.10}, {idB6, familyTS, 0}: {bound: 1.15},
	}
	maps.Copy(wantGenerated, wantC())
	maps.Copy(wantReal, wantRealC())
	if !maps.Equal(generatedBounds, wantGenerated) || !maps.Equal(realBounds, wantReal) {
		t.Errorf("DECISIONS 693, 703: the generated bounds are %v and the real ones %v, want %v and %v", generatedBounds, realBounds, wantGenerated, wantReal)
	}
	for _, id := range []string{"B2x", "B2xo", "B3x", "B3xo", "C-walk", "C-scan/array"} {
		wantReal[boundKey{id, familyC, 0}] = limit{reported: true}
	}
	if !maps.Equal(realBoundsOf("items/items"), realBounds) || !maps.Equal(realBoundsOf("model/model"), wantReal) {
		t.Errorf("DECISIONS 792: another real value's bounds are %v, want %v", realBoundsOf("model/model"), wantReal)
	}
	if _, ok := reportedValues["text.client/textClientTable"]; !ok || len(reportedValues) != 1 {
		t.Errorf("DECISIONS 693: the reported values are %v, want text.client/textClientTable alone", reportedValues)
	}
}

// wantC are the C rows of the generated table (ADR-0031 §5.5, DECISIONS 792), as the bench holds them.
func wantC() map[boundKey]limit {
	want := map[boundKey]limit{}
	bounds := map[string]float64{
		"B2": 0.10, "B2o": 0.10, "B2x": 2, "B2xo": 2, "B3": 0.02, "B3o": 0.02, "B3x": 1.5, "B3xo": 1.5,
		"B4": 0, "B4nm": 0, "B5": 65536, "B6": 0, "B6ctx": 56, "B7c": 12, "B7m": 8192, "B7g": 3 << 30,
		"C-row": 1000, "C-walk": 1.25, "C-scan": 0.8,
	}
	//canon:unordered map to map
	for id, bound := range bounds {
		want[boundKey{id, familyC, 0}] = limit{bound: bound}
	}
	for _, id := range []string{"C-scan/array", "C-scan/views", "C-scan/cpp"} {
		want[boundKey{id, familyC, 0}] = limit{reported: true}
	}
	return want
}

// wantRealC are the C rows of the real `items`: ADR-0031 §5.5's own figures where DECISIONS 792 keeps them.
func wantRealC() map[boundKey]limit {
	want := wantC()
	for _, id := range []string{"B2x", "B2xo", "B3x", "B3xo"} {
		want[boundKey{id, familyC, 0}] = limit{bound: 0.8}
	}
	want[boundKey{"C-walk", familyC, 0}] = limit{bound: 0.5}
	want[boundKey{"C-scan", familyC, 0}] = limit{reported: true}
	want[boundKey{"C-scan/array", familyC, 0}] = limit{bound: 20}
	return want
}

// checkCBound is that row id of table passes at bound and misses past it, on either compiler.
func checkCBound(t *testing.T, table map[boundKey]limit, id string, bound float64) {
	t.Helper()
	for _, c := range []string{cGCC, cClang} {
		b := &bench{t: t, bounds: table}
		b.check(id, c, scaleHead, bound, noBound)
		b.check(id, c, scaleHead, bound+1, noBound)
		if f := b.failures(); len(f) != 1 || f[0].got != bound+1 {
			t.Errorf("%s %s at %v: failures %+v, want the one past the bound", id, c, bound, f)
		}
	}
}

// ADR-0031 §5.5 and DECISIONS 792: each C row, on either compiler and at every scale, misses past its bound and passes at it, in both runs; a row the table lacks misses.
func TestCBoundsFail(t *testing.T) {
	checkCBounds(t, generatedBounds, wantC())
	checkCBounds(t, realBounds, wantRealC())
	b := &bench{t: t, bounds: generatedBounds}
	b.check(idB6Rows, cGCC, 1, 0, noBound)
	if len(b.failures()) != 1 {
		t.Errorf("a C row the table lacks passes: %+v", b.results)
	}
}

// checkCBounds is checkCBound over every bounded row of want.
func checkCBounds(t *testing.T, table, want map[boundKey]limit) {
	t.Helper()
	//canon:unordered each row alone
	for key, l := range want {
		if !l.reported {
			checkCBound(t, table, key.id, l.bound)
		}
	}
}

// DECISIONS 792 (3): a real value 693 only reports keeps C's exact rows bound and its times reported; the other readers' rows stay reported; gcc is compared with g++ and clang with clang++.
func TestExactRowsBindAReportedValue(t *testing.T) {
	b := newBench(t, realBoundsOf("text.client/textClientTable"))
	b.reportAll = true
	for _, c := range []string{cGCC, cClang} {
		for _, id := range []string{"B4", "B4nm", "B5", "B6", "B6ctx"} {
			b.check(id, c, 1, 1<<30, noBound)
		}
		for _, id := range []string{"B2", "B2x", "B3x", "C-row", "C-walk", "C-scan/array"} {
			b.check(id, c, 1, 1<<30, noBound)
		}
	}
	b.check(idB4, targetGo, 1, 1<<30, boundB4)
	b.check(idB6Rows, "g++", 1, 1<<30, boundB6Rows)
	var missed []string
	for _, r := range b.failures() {
		missed = append(missed, r.id+" "+r.target)
	}
	want := []string{"B4 gcc", "B4nm gcc", "B5 gcc", "B6 gcc", "B6ctx gcc", "B4 clang", "B4nm clang", "B5 clang", "B6 clang", "B6ctx clang"}
	if !slices.Equal(missed, want) {
		t.Errorf("a reported value misses %v, want %v", missed, want)
	}
	if !maps.Equal(cxxOfC, map[string]string{"gcc": "g++", "clang": "clang++"}) {
		t.Errorf("the C compilers are compared with %v", cxxOfC)
	}
}

// plantIn writes insert after the line of the first match of after in the file at path; no match ends the test.
func plantIn(t *testing.T, path string, after *regexp.Regexp, insert string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	at := after.FindIndex(body)
	if at == nil {
		t.Fatalf("%s holds no %s to plant after", path, after)
	}
	out := string(body[:at[1]]) + insert + string(body[at[1]:])
	if err := os.WriteFile(path, []byte(out), filePerm); err != nil {
		t.Fatal(err)
	}
}

// ADR-0031 §0 and §5.5 (B4, B5, C-row): a generated reader that allocates, one made slower, or one that dirties 256 KB in the walk, misses its row on both compilers; the edits are the test's, in the generated C of the stand-in.
func TestCPlantedOnStandIn(t *testing.T) {
	if !*flagStandIn {
		t.Skip("guarded by -datagen.standin: builds three toolchains")
	}
	dir := t.TempDir()
	writeStandIn(t, dir)
	canonBuild(t, benchkit.BuildCanon(context.Background(), t), dir, 1)
	gen := filepath.Join(dir, filepath.FromSlash(standInCGen))
	plantIn(t, gen, plantInclude, plantStdlib)
	plantIn(t, gen, plantOpen, plantAlloc)
	plantIn(t, gen, plantRead, plantDirty+plantSpin)
	words := strings.Fields(standInValues)[0]
	got := realBinary(t, dir, words, false)["features.binary/items"]
	missed := map[measure]bool{}
	for _, r := range got {
		missed[measure{r.id, r.target}] = !r.reported && r.got > r.bound
	}
	for _, c := range []string{cGCC, cClang} {
		for _, id := range []string{idB4Symbols, idCRow} {
			if !missed[measure{id, c}] {
				t.Errorf("%s %s: the planted regression passes: %+v", id, c, got)
			}
		}
		if i := slices.IndexFunc(got, func(r result) bool { return r.id == idB5 && r.target == c }); i < 0 || got[i].got < plantDirtyBytes || math.IsInf(got[i].got, 1) {
			t.Errorf("B5 %s: %d planted bytes are not seen: %+v", c, plantDirtyBytes, got)
		}
	}
}

// DECISIONS 703 (ADR-0028 §10.4).
func TestBoundsOfTheScales(t *testing.T) {
	for _, c := range []struct {
		id, target  string
		scale       int
		got, std    float64
		fails, told bool
	}{
		{idB3, "g++", scaleMedium, 0.03, boundB3Native, false, true},
		{idB3, "clang++", scaleMedium, 0.03, boundB3Native, false, true},
		{idB3, "g++", 1, 0.021, boundB3Native, true, false},
		{idB3, targetGo, scaleMedium, 0.021, boundB3Native, true, false},
		{idB6, targetTS, scaleMedium, 1.26, boundB6TS, true, false},
		{idB6, targetTS, scaleMedium, 1.24, boundB6TS, false, false},
		{idB6, targetTS, 1, 1.16, boundB6TS, true, false},
	} {
		b := &bench{t: t, bounds: generatedBounds}
		b.check(c.id, c.target, c.scale, c.got, c.std)
		if fails := len(b.failures()) == 1; fails != c.fails || b.results[0].reported != c.told {
			t.Errorf("%s %s %dx %v: %+v, want failing %v and reported %v", c.id, c.target, c.scale, c.got, b.results[0], c.fails, c.told)
		}
	}
}
