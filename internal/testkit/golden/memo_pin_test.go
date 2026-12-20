package golden

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	cxxconfig "github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// stand is a tester that records what a build asked of it and ends the goroutine as testing.T does.
type stand struct {
	name            string
	skipped, failed bool
	msg             string
}

func (s *stand) Helper()       {}
func (s *stand) Name() string  { return s.name }
func (s *stand) Skipped() bool { return s.skipped }
func (s *stand) Failed() bool  { return s.failed }

func (s *stand) Logf(format string, args ...any) { s.msg = fmt.Sprintf(format, args...) }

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
		{"skip", func(s *stand) int { s.Skipf(memoCaseReason); return 0 }, true, false, true, false, memoSkipFmt},
		{"fatal", func(s *stand) int { s.Fatalf(memoCaseReason); return 0 }, false, true, false, true, memoFailFmt},
		{"built", func(*stand) int { return memoCaseValue }, false, false, false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var m memo[int]
			builds := 0
			first, later := &stand{name: memoFirstName}, &stand{name: memoLaterName}
			inGoroutine(func() {
				m.get(first, memoCaseWhat, func() int { builds++; return c.build(first) })
			})
			inGoroutine(func() {
				if got := m.get(later, memoCaseWhat, func() int { builds++; return -1 }); !c.laterSkip && !c.laterBad && got != memoCaseValue {
					t.Errorf("later caller got %d, want %d", got, memoCaseValue)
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
			if c.wantFmt != "" && later.msg != fmt.Sprintf(c.wantFmt, memoCaseWhat, memoFirstName) {
				t.Errorf("later message %q does not name the first caller", later.msg)
			}
		})
	}
}

// DECISIONS 718: a caller that starts while the first build is still running waits for it and then skips with it, where the first build skips late.
func TestMemoLaterCallerWaitsForTheFirstBuild(t *testing.T) {
	var m memo[int]
	first, later := &stand{name: memoFirstName}, &stand{name: memoLaterName}
	started, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		m.get(first, memoCaseWhat, func() int { close(started); <-release; first.Skipf(memoCaseReason); return 0 })
	})
	<-started
	wg.Go(func() { m.get(later, memoCaseWhat, func() int { t.Error("the later caller built"); return 0 }) })
	close(release)
	wg.Wait()
	if !first.skipped || !later.skipped || later.failed {
		t.Errorf("first skipped %t, later skipped %t failed %t (%s)", first.skipped, later.skipped, later.failed, later.msg)
	}
}

// DECISIONS 718: a compiler that cannot link a sanitized program loses its sanitized rows, logged; under CANON_REQUIRE_CXX the loss fails.
func TestSanitizersLinkPolicy(t *testing.T) {
	for _, c := range []struct {
		name, require string
		wantFailed    bool
	}{{"logged", "", false}, {"required", "1", true}} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(cxxconfig.RequireCxxEnv, c.require)
			s := &stand{name: memoFirstName}
			cc := filepath.Join(t.TempDir(), noCompiler)
			ok := false
			inGoroutine(func() { ok = sanitizersLink(s, cc) })
			_, out := cxx.SanitizersProbe(cc)
			if ok || s.failed != c.wantFailed || out == "" || s.msg != fmt.Sprintf(sanitizerLostFmt, noCompiler, out) {
				t.Errorf("ok %t failed %t message %q", ok, s.failed, s.msg)
			}
		})
	}
}

const (
	noCompiler     = "no-such-g++"
	memoCaseReason = "no toolchain"
	memoCaseWhat   = "the drivers"
	memoCaseValue  = 7
	memoFirstName  = "TestFirst"
	memoLaterName  = "TestLater"
)
