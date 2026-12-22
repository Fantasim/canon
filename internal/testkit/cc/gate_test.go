package cc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc/config"
)

// missingCompiler names no file: every probe of it fails.
const (
	missingCompiler = "/nonexistent/canon-cc-probe"
	aarch64Name     = "aarch64"
	notLinux        = "plan9"
	gatedNote       = "row %s: probe passes, not run: harness gated"
)

// recorder stands in for *testing.T: it records what a gate asked for and returns, so the code after it runs.
type recorder struct {
	skipped, failed bool
	logged, gated   []string
}

func (r *recorder) Helper()         {}
func (r *recorder) Log(args ...any) { r.logged = append(r.logged, fmt.Sprint(args...)) }
func (r *recorder) Skip(args ...any) {
	r.skipped = true
	r.gated = append(r.gated, fmt.Sprint(args...))
}

func (r *recorder) Fatal(args ...any) {
	r.failed = true
	r.gated = append(r.gated, fmt.Sprint(args...))
}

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

// DECISIONS 718, 741: a host that is not Linux skips the harness, whatever tools it has, and fails it under CANON_REQUIRE_CC.
func TestFindNotLinux(t *testing.T) {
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
			findOn(r, notLinux)
			if r.skipped != tt.wantSkip || r.failed != tt.wantFail || len(r.gated) == 0 || !strings.Contains(r.gated[0], notLinux) {
				t.Errorf("skipped %v failed %v gated %q", r.skipped, r.failed, r.gated)
			}
		})
	}
}

// DECISIONS 741: an object readelf cannot read is a host reason, a readable one is none.
func TestObjectReason(t *testing.T) {
	tc := find(t)
	if got := objectReason(tc.GCC, tc.Readelf); got != "" {
		t.Errorf("this host: %q", got)
	}
	if got := objectReason(tc.GCC, missingCompiler); got == "" {
		t.Error("an unreadable object gave no reason")
	}
}

// DECISIONS 718: the CI job without CANON_REQUIRE_CC reads this log: every missing tool, the host reason, and each row kept or dropped with its reason; it passes either way.
func TestReportDroppedRows(t *testing.T) {
	r := &recorder{}
	tc := find(r)
	for _, msg := range r.gated {
		t.Logf("lost: %s", msg)
	}
	gxx, _ := exec.LookPath(gxxName)
	clangxx, _ := exec.LookPath(clangName + cxxSuffix)
	candidates := slices.Concat(referenceCandidates(tc), standardCandidates(tc), cxxCandidates(gxx, clangxx))
	for _, row := range candidates {
		if runtime.GOOS != linuxOS {
			t.Logf("row not run: %s: host is not linux", row.Name)
			continue
		}
		if row.Compiler == "" {
			t.Logf("row dropped: %s: compiler not found", row.Name)
			continue
		}
		if out, err := probeCached(t.TempDir(), row); err != nil {
			t.Logf("row dropped: %s: %v: %s", row.Name, err, out)
			continue
		}
		if len(r.gated) > 0 {
			t.Logf(gatedNote, row.Name)
			continue
		}
		t.Logf("row kept: %s", row.Name)
	}
}
