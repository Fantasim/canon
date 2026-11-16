//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// TestMain runs the tests, or, in the RSS helper, the one command it measures.
func TestMain(m *testing.M) {
	os.Exit(benchkit.Main(m, os.Getenv(benchkit.HelperEnv)))
}

// step is one measured command of a bench row, named for the report.
type step struct {
	name string
	benchkit.Measurement
}

// ADR-0027 §13.4(b): runMeasured fails the test on any failure of the command.
func runMeasured(t *testing.T, name string, cmd *exec.Cmd) step {
	t.Helper()
	out, m, err := benchkit.Measured(t, cmd)
	if err != nil {
		t.Fatalf("%s: %v\n%s", name, err, tail(out))
	}
	return step{name: name, Measurement: m}
}

// command is a command of the bench, in dir.
func command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd
}

// tail is the last tailBytes of a command's output: a compiler's first errors come last in a flood.
func tail(out []byte) string {
	if len(out) > tailBytes {
		out = out[len(out)-tailBytes:]
	}
	return string(out)
}

// String is the step as one report line: name, seconds, peak RSS of the largest process in MB.
func (s step) String() string {
	return fmt.Sprintf(stepFmt, s.name, s.Wall.Seconds(), float64(s.RSS)/megabyte)
}
