package cc

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc/config"
)

// missingCompiler names no file: every probe of it fails.
const (
	missingCompiler = "/nonexistent/canon-cc-probe"
	aarch64Name     = "aarch64"
)

// recorder stands in for *testing.T: it records what a gate asked for and returns, so the code after it runs.
type recorder struct {
	skipped, failed bool
	logged          []string
}

func (r *recorder) Helper()           {}
func (r *recorder) Log(args ...any)   { r.logged = append(r.logged, fmt.Sprint(args...)) }
func (r *recorder) Skip(args ...any)  { r.skipped = true }
func (r *recorder) Fatal(args ...any) { r.failed = true }

// CODEGEN.md §8a.11 CT-07 (DECISIONS 731): a missing toolchain skips the test, and fails it under CANON_REQUIRE_CC.
func TestFindGate(t *testing.T) {
	tests := []struct {
		name, require string
		wantSkip      bool
		wantFail      bool
	}{
		{"skips without the variable", "", true, false},
		{"fails with the variable", "1", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			t.Setenv(config.RequireCCEnv, tt.require)
			r := &recorder{}
			find(r)
			if r.skipped != tt.wantSkip || r.failed != tt.wantFail {
				t.Errorf("skipped %v failed %v, want %v and %v", r.skipped, r.failed, tt.wantSkip, tt.wantFail)
			}
		})
	}
}

// CODEGEN.md §8a.11 CT-07: a row that cannot build is logged and dropped, a failure under CANON_REQUIRE_CC unless optional.
func TestUsableRows(t *testing.T) {
	broken := Row{Name: "broken", Compiler: missingCompiler, Flags: nil}
	optional := Row{Name: "optional", Compiler: missingCompiler, Optional: true}
	tests := []struct {
		name     string
		require  string
		row      Row
		wantFail bool
	}{
		{"required row fails", "1", broken, true},
		{"optional row only logs", "1", optional, false},
		{"row logs without the variable", "", broken, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(config.RequireCCEnv, tt.require)
			r := &recorder{}
			kept := usableRows(r, t.TempDir(), []Row{tt.row})
			if len(kept) != 0 || r.failed != tt.wantFail || (!r.failed && len(r.logged) == 0) {
				t.Errorf("kept %d, failed %v, logged %d", len(kept), r.failed, len(r.logged))
			}
		})
	}
}

// DECISIONS 740 (CT-09 "when testkit/cc has that row"): the AArch64 rows are optional, every other reference row is required.
func TestOptionalRows(t *testing.T) {
	for _, s := range referenceSpecs {
		if want := strings.Contains(s.name, aarch64Name); s.optional != want {
			t.Errorf("%s: optional = %v, want %v", s.name, s.optional, want)
		}
	}
}

// CODEGEN.md §8a.11 CT-07: a row's probe runs once per process, so the second call needs no directory.
func TestProbeCached(t *testing.T) {
	tc := find(t)
	row := Row{Name: "cached", Compiler: tc.GCC, Flags: []string{std99}}
	if out, err := probeCached(t.TempDir(), row); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := probeCached(filepath.Join(t.TempDir(), "absent"), row); err != nil {
		t.Errorf("second probe ran again: %v: %s", err, out)
	}
}
