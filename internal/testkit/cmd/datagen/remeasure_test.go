//go:build linux

package main

import (
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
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

// timedIDs are the rows that are times or ratios of times, the only ones measured again; every other row is exact.
var timedIDs = []string{
	idB2, idB2 + jsonSuffix, idB2Open, idB2Cxx, idB2CxxOpen, idB3, idB3 + scaleSuffix, idB3Open, idB3Cxx, idB3CxxOpen,
	idB7CPU, idB8CPU, idB8Emit, idCRow, idCWalk, idCScan, idCScanArray, idCScanViews, idCScanCxx,
}

// pendingRatio is a time ratio not judged yet: num over den (nil: num itself, C-row), and the rounds it was measured again.
type pendingRatio struct {
	id, target    string
	scale, rounds int
	num, den      *side
	std           float64
}

// figure is the ratio as it stands; a time of zero or less on either side is unmeasured, past any bound (DECISIONS 794).
func (p *pendingRatio) figure() float64 {
	switch {
	case p.num.value <= 0 || p.den != nil && p.den.value <= 0:
		return math.Inf(1)
	case p.den == nil:
		return p.num.value
	}
	return p.num.value / p.den.value
}

// timed records the ratio num/den of CPU times as check id, judged by settle; an exact row is refused, a miss.
func (b *bench) timed(id, target string, scale int, num, den *side, std float64) {
	b.t.Helper()
	if !slices.Contains(timedIDs, id) {
		b.t.Logf(refusedFmt, id, target, scale)
		b.check(id, target, scale, math.Inf(1), std)
		return
	}
	b.pending = append(b.pending, &pendingRatio{id: id, target: target, scale: scale, num: num, den: den, std: std})
}

// alone records a time judged on its own, which is not measured again (TypeScript's B3): zero or less is unmeasured, a miss.
func (b *bench) alone(id, target string, scale int, value, std float64) {
	b.t.Helper()
	if value <= 0 {
		b.t.Logf(unmeasuredFmt, id, target, scale, value, value)
		value = math.Inf(1)
	}
	b.check(id, target, scale, value, std)
}

// composed is value, a time made of parts, or 0, unmeasured, when one of its parts is zero or less.
func composed(value float64, parts ...int64) float64 {
	for _, p := range parts {
		if p <= 0 {
			return 0
		}
	}
	return value
}

// settle is DECISIONS 794: while a pending ratio is past its bound and has a round left, both its sides are measured again,
// one after the other, each round at least remeasureGap after the one before; then every pending ratio is judged on the
// figures its sides ended with, so that a side that serves several ratios gives them all its least.
func (b *bench) settle() {
	b.t.Helper()
	for round := 0; slices.ContainsFunc(b.pending, b.missed); round++ {
		if round > 0 {
			b.wait(remeasureGap)
		}
		b.remeasure()
	}
	for _, p := range b.pending {
		v := p.figure()
		if math.IsInf(v, 1) {
			base := 0.0
			if p.den != nil {
				base = p.den.value
			}
			b.t.Logf(unmeasuredFmt, p.id, p.target, p.scale, p.num.value, base)
		}
		b.check(p.id, p.target, p.scale, v, p.std)
	}
	b.pending = nil
}

// missed reports whether p is past its bound and has a round left.
func (b *bench) missed(p *pendingRatio) bool {
	l := b.limitOf(p.id, p.target, p.scale, p.std)
	return p.rounds < remeasureRounds && !l.reported && p.figure() > l.bound
}

// remeasure is one round over the pending ratios past their bounds.
func (b *bench) remeasure() {
	b.t.Helper()
	for _, p := range b.pending {
		if !b.missed(p) {
			continue
		}
		p.rounds++
		was, bound := p.figure(), b.limitOf(p.id, p.target, p.scale, p.std).bound
		num, den := p.num.again(), 0.0
		if p.den != nil {
			den = p.den.again()
		}
		b.t.Logf(roundFmt, p.id, p.target, p.scale, p.rounds, num, den, was, bound, loadNow(b.t))
	}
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

// fake is a side whose runs give figures in turn, the last one for ever, noting the runs each was asked.
type fake struct {
	figures []float64
	runs    []int
}

func (f *fake) side() *side {
	return leastSide(minimumOf, func(runs int) float64 {
		f.runs = append(f.runs, runs)
		return f.figures[min(len(f.runs), len(f.figures))-1]
	})
}

// fakeRun is a run under the generated bounds whose waits are noted, never slept.
func fakeRun(t *testing.T, waits *[]time.Duration) *bench {
	b := newBench(t, generatedBounds)
	b.wait = func(d time.Duration) { *waits = append(*waits, d) }
	return b
}

// DECISIONS 794: a time ratio past its bound has both sides measured again, five runs a time, up to three rounds 30 s
// apart, the least of all runs kept; one met at once costs no run and no wait; a time of zero is a miss. The figures are
// literals on purpose: they are the decision's.
func TestMissedRatioIsMeasuredAgain(t *testing.T) {
	const gap = 30 * time.Second
	for _, c := range []struct {
		name     string
		num, den []float64
		calls    int
		got      float64
		missed   bool
		waits    []time.Duration
	}{
		{"met at once", []float64{1}, []float64{1}, 1, 1, false, nil},
		{"a load spike passes after a round", []float64{9, 1}, []float64{1}, 2, 1, false, nil},
		{"a slower reader still misses", []float64{3}, []float64{1}, 4, 3, true, []time.Duration{gap, gap}},
		{"a faster run of the base is kept too", []float64{9}, []float64{4, 3}, 4, 3, true, []time.Duration{gap, gap}},
		{"a later run that is worse leaves the least", []float64{9, 12, 11, 10}, []float64{1, 0.5, 2}, 4, 18, true, []time.Duration{gap, gap}},
		{"a base of zero", []float64{1}, []float64{0}, 4, math.Inf(1), true, []time.Duration{gap, gap}},
		{"a time of zero", []float64{0}, []float64{1}, 4, math.Inf(1), true, []time.Duration{gap, gap}},
	} {
		num, den := &fake{figures: c.num}, &fake{figures: c.den}
		var waits []time.Duration
		b := fakeRun(t, &waits)
		b.timed(idB2Cxx, cGCC, 1, num.side(), den.side(), noBound)
		b.settle()
		asked := slices.Repeat([]int{5}, c.calls)
		if !slices.Equal(num.runs, asked) || !slices.Equal(den.runs, asked) || !slices.Equal(waits, c.waits) {
			t.Errorf("%s: runs %v and %v, waits %v, want %v of each and %v", c.name, num.runs, den.runs, waits, asked, c.waits)
		}
		if got := b.results[0].got; got != c.got || (len(b.failures()) == 1) != c.missed {
			t.Errorf("%s: %+v, want %v and missed %v", c.name, b.results, c.got, c.missed)
		}
	}
	if reflect.ValueOf(newBench(t, nil).wait).Pointer() != reflect.ValueOf(time.Sleep).Pointer() {
		t.Error("a run does not sleep between its rounds")
	}
}

// DECISIONS 794: a side two ratios read is judged in both on the figure it ended with, C-row is measured again, and an exact row is not.
func TestASharedSideIsJudgedAfter(t *testing.T) {
	shared, slow, met, row := &fake{figures: []float64{4, 1}}, &fake{figures: []float64{9}}, &fake{figures: []float64{5}}, &fake{figures: []float64{2 * boundCRow, 1}}
	var waits []time.Duration
	b := fakeRun(t, &waits)
	base := shared.side()
	b.timed(idB2Cxx, cGCC, 1, met.side(), base, noBound)
	b.timed(idCWalk, cGCC, 1, slow.side(), base, noBound)
	b.timed(idCRow, cGCC, 1, row.side(), nil, noBound)
	b.check(idB4, cGCC, 1, 1, noBound)
	b.settle()
	var got []string
	for _, r := range b.failures() {
		got = append(got, r.id)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{idB2Cxx, idB4, idCWalk}) || len(row.runs) != 2 {
		t.Errorf("failures %v after %d runs of C-row, want B2x (its base came down), B4 and C-walk after 2", got, len(row.runs))
	}
}

// DECISIONS 794: an exact row handed to timed is refused and missed, never measured again; a time alone, C-row or
// TypeScript's B3, is a miss at zero.
func TestExactRowsAreNeverTimed(t *testing.T) {
	for _, id := range []string{"B1", "B4", "B4nm", "B5", "B6", "B6a", "B6b", "B6ctx", "B7m", "B7g", "B8r"} {
		f := &fake{figures: []float64{9, 0.001}}
		var waits []time.Duration
		b := fakeRun(t, &waits)
		b.timed(id, cGCC, 1, f.side(), nil, noBound)
		b.settle()
		if len(b.failures()) != 1 || len(f.runs) != 1 || waits != nil {
			t.Errorf("%s through timed: failures %+v after %d runs", id, b.failures(), len(f.runs))
		}
	}
	row := &fake{figures: []float64{0}}
	var waits []time.Duration
	b := fakeRun(t, &waits)
	b.timed(idCRow, cGCC, 1, row.side(), nil, noBound)
	b.settle()
	b.alone(idB3, targetTS, 1, 0, float64(boundB3TS))
	b.alone(idB3, targetTS, 1, 1, float64(boundB3TS))
	if f := b.failures(); len(f) != 2 || f[0].id != idCRow || f[1].id != idB3 {
		t.Errorf("times of zero: failures %+v, want C-row and B3", f)
	}
}

// DECISIONS 794: a time made of parts is unmeasured when a part is.
func TestComposedTimes(t *testing.T) {
	if composed(7, 1, 2) != 7 || composed(7, 0, 2) != 0 || composed(7, 1, -1) != 0 {
		t.Error("a composed time does not follow its parts")
	}
}

// DECISIONS 794: a judged run's rounds stand apart, one whose figures nothing judges, a planted one's, do not wait.
func TestRoundWait(t *testing.T) {
	sleep := reflect.ValueOf(time.Sleep).Pointer()
	if got := reflect.ValueOf(roundWait(true)).Pointer(); got != sleep {
		t.Error("a judged run does not sleep between rounds")
	}
	if got := reflect.ValueOf(roundWait(false)).Pointer(); got == sleep {
		t.Error("a run that judges nothing sleeps between rounds")
	}
}
