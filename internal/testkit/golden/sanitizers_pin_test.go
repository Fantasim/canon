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

// stand is a tester that records what a probe asked of it and ends the goroutine as testing.T does.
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
	noCompiler    = "no-such-g++"
	memoFirstName = "TestFirst"
)
