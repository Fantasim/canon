//go:build linux

package main

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// side is one side of a ratio of CPU times, or the time of C-row: its figure, of the least of all its runs, and again, which takes five runs more and gives the figure of all of them.
type side struct {
	value float64
	again func() float64
}

// seededSide is a side whose first figure is value and whose later runs are measure's: the least of all is kept.
func seededSide(value float64, measure func(runs int) float64) *side {
	s := &side{value: value}
	s.again = func() float64 {
		s.value = min(s.value, measure(minimumOf))
		return s.value
	}
	return s
}

// leastSide is a side first measured over first runs.
func leastSide(first int, measure func(runs int) float64) *side {
	return seededSide(measure(first), measure)
}

// sideOf is the side named key, taken by build once: every ratio that reads it reads the same figure.
func (b *bench) sideOf(key string, build func() *side) *side {
	b.t.Helper()
	if s, ok := b.sides[key]; ok {
		return s
	}
	s := build()
	b.sides[key] = s
	return s
}

// pendingRatio is a time ratio not judged yet: num over den (nil: num itself, C-row), and the rounds it was measured again.
type pendingRatio struct {
	id, target    string
	scale, rounds int
	num, den      *side
	std           float64
}

// figure is the ratio as it stands; an unmeasured one is past any bound.
func (p *pendingRatio) figure() float64 {
	switch {
	case p.den == nil:
		return p.num.value
	case p.den.value <= 0 || p.num.value < 0:
		return math.Inf(1)
	}
	return p.num.value / p.den.value
}

// timed records the ratio num/den of CPU times as check id, judged by settle.
func (b *bench) timed(id, target string, scale int, num, den *side, std float64) {
	b.pending = append(b.pending, &pendingRatio{id: id, target: target, scale: scale, num: num, den: den, std: std})
}

// settle is DECISIONS 794: while a pending ratio is past its bound and has a round left, both its sides are measured again,
// one after the other; then every pending ratio is judged on the figures its sides ended with, so that a side that serves
// several ratios gives them all its least.
func (b *bench) settle() {
	b.t.Helper()
	for b.remeasure() {
	}
	for _, p := range b.pending {
		if p.den == nil {
			b.check(p.id, p.target, p.scale, p.num.value, p.std)
			continue
		}
		b.ratio(p.id, p.target, p.scale, p.num.value, p.den.value, p.std)
	}
	b.pending = nil
}

// remeasure is one round over the pending ratios past their bounds; false when none is left to measure again.
func (b *bench) remeasure() bool {
	b.t.Helper()
	measured := false
	for _, p := range b.pending {
		l := b.limitOf(p.id, p.target, p.scale, p.std)
		if p.rounds == remeasureRounds || l.reported || p.figure() <= l.bound {
			continue
		}
		p.rounds, measured = p.rounds+1, true
		was := p.figure()
		num, den := p.num.again(), 0.0
		if p.den != nil {
			den = p.den.again()
		}
		b.t.Logf(roundFmt, p.id, p.target, p.scale, p.rounds, num, den, was, l.bound, loadNow(b.t))
	}
	return measured
}

// loadNow is the machine's load averages over 1, 5 and 15 minutes.
func loadNow(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(loadFile)
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(string(data))
	return strings.Join(words[:min(loadWords, len(words))], " ")
}

// fakeSide is a side whose runs give figures in turn, the last one for ever, counting them.
func fakeSide(calls *int, figures ...float64) *side {
	measure := func(int) float64 {
		*calls++
		return figures[min(*calls, len(figures))-1]
	}
	return leastSide(minimumOf, measure)
}

// DECISIONS 794: a time ratio past its bound has both sides measured again, up to three rounds, the least of all runs kept; one met at once costs no run more; an exact row is never measured again.
func TestMissedRatioIsMeasuredAgain(t *testing.T) {
	for _, c := range []struct {
		name      string
		num, den  []float64
		calls     int
		got, fail float64
	}{
		{"met at once", []float64{1}, []float64{1}, 1, 1, 0},
		{"a load spike passes after a round", []float64{9, 1}, []float64{1}, 2, 1, 0},
		{"a slower reader still misses", []float64{3}, []float64{1}, 1 + remeasureRounds, 3, 1},
		{"a faster run of the base is kept too", []float64{9}, []float64{4, 3}, 1 + remeasureRounds, 3, 1},
		{"an unmeasured base", []float64{1}, []float64{0}, 1 + remeasureRounds, math.Inf(1), 1},
	} {
		var numCalls, denCalls int
		b := newBench(t, generatedBounds)
		b.timed(idB2Cxx, cGCC, 1, fakeSide(&numCalls, c.num...), fakeSide(&denCalls, c.den...), noBound)
		b.settle()
		if numCalls != c.calls || denCalls != c.calls {
			t.Errorf("%s: %d and %d measures, want %d of each", c.name, numCalls, denCalls, c.calls)
		}
		if got := b.results[0].got; got != c.got || float64(len(b.failures())) != c.fail {
			t.Errorf("%s: %+v, want %v and %v failures", c.name, b.results, c.got, c.fail)
		}
	}
}

// DECISIONS 794: a side two ratios read is judged in both on the figure it ended with, C-row is measured again, and an exact row is not.
func TestASharedSideIsJudgedAfter(t *testing.T) {
	var shared, slow, met, row int
	b := newBench(t, generatedBounds)
	base := fakeSide(&shared, 4, 1)
	b.timed(idB2Cxx, cGCC, 1, fakeSide(&met, 5), base, noBound)
	b.timed(idCWalk, cGCC, 1, fakeSide(&slow, 9), base, noBound)
	b.timed(idCRow, cGCC, 1, fakeSide(&row, 2*boundCRow, 1), nil, noBound)
	b.check(idB4, cGCC, 1, 1, noBound)
	b.settle()
	var got []string
	for _, r := range b.failures() {
		got = append(got, r.id)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{idB2Cxx, idB4, idCWalk}) || row != 2 {
		t.Errorf("failures %v after %d runs of C-row, want B2x (its base came down), B4 and C-walk after 2", got, row)
	}
}
