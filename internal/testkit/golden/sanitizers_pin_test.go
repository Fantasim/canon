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

// probeStand is the sanitizerReporter the probe's policy test hands sanitizersLink: it records the failure and ends the goroutine as testing.T does.
type probeStand struct {
	failed bool
	msg    string
}

func (s *probeStand) Helper() {}

func (s *probeStand) Logf(format string, args ...any) { s.msg = fmt.Sprintf(format, args...) }

func (s *probeStand) Fatalf(format string, args ...any) {
	s.failed, s.msg = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// DECISIONS 718: a compiler that cannot link a sanitized program loses its sanitized rows, logged; under CANON_REQUIRE_CXX the loss fails.
func TestSanitizersLinkPolicy(t *testing.T) {
	for _, c := range []struct {
		name, require string
		wantFailed    bool
	}{{"logged", "", false}, {"required", "1", true}} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(cxxconfig.RequireCxxEnv, c.require)
			s := &probeStand{}
			cc := filepath.Join(t.TempDir(), noCompiler)
			ok := false
			var wg sync.WaitGroup
			wg.Go(func() { ok = sanitizersLink(s, cc) })
			wg.Wait()
			_, out := cxx.SanitizersProbe(cc)
			if ok || s.failed != c.wantFailed || out == "" || s.msg != fmt.Sprintf(sanitizerLostFmt, noCompiler, out) {
				t.Errorf("ok %t failed %t message %q", ok, s.failed, s.msg)
			}
		})
	}
}

const noCompiler = "no-such-g++"
