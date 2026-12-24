//go:build linux

package benchkit_test

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/testkit/config"
)

func TestMain(m *testing.M) {
	os.Exit(benchkit.Main(m, os.Getenv(benchkit.HelperEnv)))
}

// The RSS helper's own test: the test process holds rssHeld bytes, a command started through
// the helper reports less than rssSmall.
const (
	rssHeld  = 192 << 20
	rssSmall = 96 << 20
	rssPage  = 4096
	rssTrue  = "true"
)

// NFR-01 peak RSS (log-2026-09-29 M4 P14): a measure reports the command's own, never the test's.
func TestMeasuredRSSIsOwn(t *testing.T) {
	held := make([]byte, rssHeld)
	for i := 0; i < len(held); i += rssPage {
		held[i] = 1
	}
	path, err := exec.LookPath(rssTrue)
	if err != nil {
		t.Skip("no `true` command")
	}
	_, m, err := benchkit.Measured(t, exec.Command(path))
	if err != nil || m.RSS <= 0 || m.RSS >= rssSmall || m.Wall <= 0 {
		t.Errorf("`true` peaked at %d bytes in %v (%v) while the test holds %d", m.RSS, m.Wall, err, len(held))
	}
	held[len(held)-1] = 1
}

// DECISIONS 441: a command killed by a signal is reported with its signal (the scale bench records
// an OOM kill), not as an anonymous failure; one that exits non-zero keeps no measurement.
func TestMeasuredSignal(t *testing.T) {
	_ = config.Shells()
	_, m, err := benchkit.Measured(t, exec.Command("sh", "-c", "kill -9 $$"))
	if !errors.Is(err, benchkit.ErrSignaled) || m.Signal != syscall.SIGKILL || m.Wall <= 0 || m.RSS <= 0 {
		t.Errorf("a killed command: %+v, %v; want SIGKILL, a wall time, a peak and %v", m, err, benchkit.ErrSignaled)
	}
	_, m, err = benchkit.Measured(t, exec.Command("sh", "-c", "exit 3"))
	if err == nil || errors.Is(err, benchkit.ErrSignaled) || m != (benchkit.Measurement{}) {
		t.Errorf("a failing command: %+v, %v; want no measurement and an error that is not %v", m, err, benchkit.ErrSignaled)
	}
}
