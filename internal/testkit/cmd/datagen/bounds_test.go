//go:build linux

package main

import (
	"maps"
	"math"
	"testing"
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
)

// familyOf is the family of target; B1 and B8's targets are none of them and keep to the callers' bounds.
func familyOf(target string) string {
	switch target {
	case targetGo:
		return familyGo
	case targetTS:
		return familyTS
	case targetFile, targetBuild:
		return ""
	}
	return familyCpp
}

// generatedBounds and realBounds are the bounds each run takes over the bounds its callers name (DECISIONS 693, 703; ADR-0028 §10.4, §10.5), chosen once.
var (
	generatedBounds = map[boundKey]limit{
		{idB6V040, familyGo, everyScale}: {bound: boundB6Go},
		{idB6, familyTS, everyScale}:     {bound: boundB6TS},
		{idB6, familyTS, scaleMedium}:    {bound: boundB6TS10x},
		{idB3, familyCpp, scaleMedium}:   {reported: true},
	}
	realBounds = map[boundKey]limit{
		{idB2, familyTS, everyScale}:              {bound: boundRealB2TS},
		{idB2 + jsonSuffix, familyTS, everyScale}: {reported: true},
		{idB4, familyCpp, everyScale}:             {bound: boundRealB4Cpp},
		{idB6Rows, familyGo, everyScale}:          {bound: boundRealB6Go},
		{idB6Rows, familyCpp, everyScale}:         {bound: boundRealB6Cpp},
		{idB6, familyTS, everyScale}:              {bound: boundB6TS},
	}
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
	if !maps.Equal(generatedBounds, wantGenerated) || !maps.Equal(realBounds, wantReal) {
		t.Errorf("DECISIONS 693, 703: the generated bounds are %v and the real ones %v, want %v and %v", generatedBounds, realBounds, wantGenerated, wantReal)
	}
	if _, ok := reportedValues["text.client/textClientTable"]; !ok || len(reportedValues) != 1 {
		t.Errorf("DECISIONS 693: the reported values are %v, want text.client/textClientTable alone", reportedValues)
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
