//go:build linux

package gogen_test

import (
	"os/exec"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// buildBounded builds the module in dir, and fails when the largest process of the build peaked above maxRSS, whatever this process holds. env sets what goCmd sets: Measured refuses a command with an environment of its own.
func buildBounded(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("env", slices.Concat(moduleEnv, []string{"go", "build", "./..."})...)
	cmd.Dir = dir
	defer cxx.Hold()()
	out, m, err := benchkit.Measured(t, cmd)
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	t.Logf("go build peak resident set: %d MB", m.RSS>>20)
	if m.RSS > maxRSS {
		t.Errorf("go build peaked at %d bytes, over %d", m.RSS, maxRSS)
	}
}
