package cppgen_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// rowStand stands in for testing.T in the row choice: it records how the choice ended.
type rowStand struct {
	logs            []string
	failed, skipped bool
}

func (s *rowStand) Helper()           {}
func (s *rowStand) Log(args ...any)   { s.logs = append(s.logs, fmt.Sprint(args...)) }
func (s *rowStand) Fatal(args ...any) { s.failed = true; s.Log(args...) }
func (s *rowStand) Skip(args ...any)  { s.skipped = true; s.Log(args...) }

// DECISIONS 718: a compiler that cannot link a sanitized program loses its sanitized row, logged with the compiler's output, and a build no row serves skips; under CANON_REQUIRE_CXX either is a failure. An unsanitized mode keeps every row.
func TestRowsForSanitizedPolicy(t *testing.T) {
	cc := filepath.Join(t.TempDir(), "no-such-g++")
	_, out := cxx.SanitizersProbe(cc)
	lost := fmt.Sprintf(lostSanitizedRow, filepath.Base(cc), cxx.SanitizerFlags, out)
	for _, c := range []struct {
		name, require   string
		failed, skipped bool
	}{{"logged", "", false, true}, {"required", "1", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(config.RequireCxxEnv, c.require)
			s := &rowStand{}
			if kept := rowsFor(s, []string{cc}, bdSanitize); len(kept) != 0 {
				t.Errorf("kept %v", kept)
			}
			if s.failed != c.failed || s.skipped != c.skipped || len(s.logs) == 0 || s.logs[0] != lost {
				t.Errorf("failed %t skipped %t logs %q, want the row's loss quoting %q", s.failed, s.skipped, s.logs, out)
			}
			plain := &rowStand{}
			if kept := rowsFor(plain, []string{cc}, nil); len(kept) != 1 || plain.failed || plain.skipped {
				t.Errorf("an unsanitized mode: kept %v, %+v", kept, plain)
			}
		})
	}
}
