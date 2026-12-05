package workspace_test

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
)

// recordTB records what a test would have done instead of stopping the running one.
type recordTB struct {
	testing.TB
	fatal, skip string
}

func (r *recordTB) Fatalf(f string, a ...any) { r.fatal = sprintf(f, a...) }
func (r *recordTB) Skipf(f string, a ...any)  { r.skip = sprintf(f, a...) }

func sprintf(f string, a ...any) string { return strings.TrimSpace(fmt.Sprintf(f, a...)) }

// ADR-0028 §12.11
func TestCannotNotifyRequire(t *testing.T) {
	fake := errors.New("no space: " + syscall.ENOSPC.Error())
	tests := []struct {
		name, env           string
		wantFatal, wantSkip bool
	}{
		{"required fails", "1", true, false},
		{"unset skips", "", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CANON_REQUIRE_WATCH", tc.env)
			r := &recordTB{TB: t}
			cannotNotify(r, fake)
			if (r.fatal != "") != tc.wantFatal || (r.skip != "") != tc.wantSkip {
				t.Fatalf("fatal=%q skip=%q", r.fatal, r.skip)
			}
			if tc.wantFatal && !strings.Contains(r.fatal, "fs.inotify.max_user_watches") {
				t.Fatalf("failure does not name the limit: %q", r.fatal)
			}
		})
	}
}
