package memo

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
)

// stand is a Tester that records what a build asked of it and ends the goroutine as testing.T does.
type stand struct {
	name            string
	skipped, failed bool
	msg             string
}

func (s *stand) Helper()       {}
func (s *stand) Name() string  { return s.name }
func (s *stand) Skipped() bool { return s.skipped }
func (s *stand) Failed() bool  { return s.failed }

func (s *stand) Skipf(format string, args ...any) {
	s.skipped, s.msg = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (s *stand) Fatalf(format string, args ...any) {
	s.failed, s.msg = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// inGoroutine runs f on its own goroutine, which a skip or a failure of the stand ends.
func inGoroutine(f func()) {
	var wg sync.WaitGroup
	wg.Go(f)
	wg.Wait()
}

// DECISIONS 718, IMPLEMENTATION-PLAN §7.8: a skipped or failed build skips or fails every later caller alike, a good one runs once.
func TestMemoRemembersHowTheBuildEnded(t *testing.T) {
	cases := []struct {
		name                string
		build               func(first *stand) int
		firstSkip, firstBad bool
		laterSkip, laterBad bool
		wantFmt             string
	}{
		{"skip", func(s *stand) int { s.Skipf(caseReason); return 0 }, true, false, true, false, skippedFormat},
		{"fatal", func(s *stand) int { s.Fatalf(caseReason); return 0 }, false, true, false, true, failedFormat},
		{"built", func(*stand) int { return caseValue }, false, false, false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var m Memo[int]
			builds := 0
			first, later := &stand{name: firstName}, &stand{name: laterName}
			inGoroutine(func() {
				m.Get(first, caseWhat, func() int { builds++; return c.build(first) })
			})
			inGoroutine(func() {
				if got := m.Get(later, caseWhat, func() int { builds++; return -1 }); !c.laterSkip && !c.laterBad && got != caseValue {
					t.Errorf("later caller got %d, want %d", got, caseValue)
				}
			})
			if first.skipped != c.firstSkip || first.failed != c.firstBad {
				t.Errorf("first: skipped %t failed %t", first.skipped, first.failed)
			}
			if later.skipped != c.laterSkip || later.failed != c.laterBad {
				t.Errorf("later: skipped %t failed %t (%s)", later.skipped, later.failed, later.msg)
			}
			if builds != 1 {
				t.Errorf("%d builds, want 1", builds)
			}
			if c.wantFmt != "" && later.msg != fmt.Sprintf(c.wantFmt, caseWhat, firstName) {
				t.Errorf("later message %q does not name the first caller", later.msg)
			}
		})
	}
}

// DECISIONS 718: a caller that starts while the first build is still running waits for it and then skips with it, where the first build skips late. The blocked-waiter interleaving is likely, not guaranteed: the later goroutine may run only after the build ends, which the memo answers alike.
func TestMemoLaterCallerWaitsForTheFirstBuild(t *testing.T) {
	var m Memo[int]
	first, later := &stand{name: firstName}, &stand{name: laterName}
	started, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		m.Get(first, caseWhat, func() int { close(started); <-release; first.Skipf(caseReason); return 0 })
	})
	<-started
	wg.Go(func() { m.Get(later, caseWhat, func() int { t.Error("the later caller built"); return 0 }) })
	close(release)
	wg.Wait()
	if !first.skipped || !later.skipped || later.failed {
		t.Errorf("first skipped %t, later skipped %t failed %t (%s)", first.skipped, later.skipped, later.failed, later.msg)
	}
}

// DECISIONS 801: a test is building from the start of its build to its end, however it ends, a build nested in it
// included, and so are its subtests; no other test is.
func TestBuilding(t *testing.T) {
	var outer, inner Memo[int]
	s := &stand{name: firstName}
	check := func(name, want string) {
		if what, ok := Building(name); what != want || ok != (want != "") {
			t.Errorf("Building(%q) = %q, %t, want %q", name, what, ok, want)
		}
	}
	inGoroutine(func() {
		outer.Get(s, caseWhat, func() int {
			inner.Get(s, "a part", func() int { return 0 })
			check(firstName, caseWhat)
			check(firstName+"/sub/below", caseWhat)
			check(firstName+"Too", "")
			check(laterName, "")
			s.Fatalf(caseReason)
			return 0
		})
	})
	check(firstName, "")
}

// DECISIONS 718: Do, which keeps no value, builds once and ends a later caller as the first ended.
func TestMemoDoRemembersItsEnd(t *testing.T) {
	var m Memo[struct{}]
	runs := 0
	for range 2 {
		m.Do(t, caseWhat, func() { runs++ })
	}
	if runs != 1 {
		t.Errorf("built %d times, want once", runs)
	}
	var skippedMemo Memo[struct{}]
	first, later := &stand{name: firstName}, &stand{name: laterName}
	inGoroutine(func() { skippedMemo.Do(first, caseWhat, func() { first.Skipf(caseReason) }) })
	inGoroutine(func() { skippedMemo.Do(later, caseWhat, func() { t.Error("built twice") }) })
	if !first.skipped || !later.skipped || later.failed {
		t.Errorf("first skipped %t, later skipped %t failed %t", first.skipped, later.skipped, later.failed)
	}
}

const (
	caseReason = "no toolchain"
	caseWhat   = "the drivers"
	caseValue  = 7
	firstName  = "TestFirst"
	laterName  = "TestLater"
)
