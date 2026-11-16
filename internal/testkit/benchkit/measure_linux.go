//go:build linux

package benchkit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Measurement is a command's own peak resident set in bytes (the largest process of its tree), its
// wall time and, when a signal killed it, that signal.
type Measurement struct {
	RSS    int64
	Wall   time.Duration
	Signal syscall.Signal
}

// Measured runs cmd through the RSS helper: output and measurement (kept with ErrSignaled on a signal kill, none on a
// non-zero exit: DECISIONS 441). It sets Path, Args, Cancel (kills the helper's group), an unset WaitDelay, and Env,
// Stdout, Stderr, ExtraFiles, SysProcAttr, refusing a cmd that sets those; a grandchild outlives a killed test process.
func Measured(t *testing.T, cmd *exec.Cmd) ([]byte, Measurement, error) {
	t.Helper()
	if cmd.Stdout != nil || cmd.Stderr != nil || cmd.Env != nil || cmd.ExtraFiles != nil || cmd.SysProcAttr != nil {
		return nil, Measurement{}, fmt.Errorf("%v: %w", cmd.Args, errCommandSet)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	command := cmd.Args
	var out bytes.Buffer
	if err := throughHelper(cmd, w, &out); err != nil {
		_ = w.Close()
		t.Fatal(err)
	}
	runErr := runLocked(cmd)
	_ = w.Close()
	m, rerr := readReport(r)
	switch {
	case runErr == nil && rerr != nil:
		t.Fatalf("the RSS helper's report: %v\n%s", rerr, out.Bytes())
	case runErr == nil:
		return out.Bytes(), m, nil
	case rerr == nil && m.Signal != 0:
		return out.Bytes(), m, fmt.Errorf("%v: %w", m.Signal, ErrSignaled)
	}
	return out.Bytes(), Measurement{}, fmt.Errorf("%v: %w", command, runErr)
}

// throughHelper rewrites cmd to start this test binary as the RSS helper, in a process group of its
// own that a cancelled context kills whole, its report written to w and its output to out.
func throughHelper(cmd *exec.Cmd, w *os.File, out io.Writer) error {
	helper, err := os.Executable()
	if err != nil {
		return fmt.Errorf("the RSS helper's binary: %w", err)
	}
	cmd.Args = append([]string{helper, cmd.Path}, cmd.Args...)
	cmd.Path = helper
	cmd.Env = append(os.Environ(), HelperEnv+envSep+helperValue)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.ExtraFiles = []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = waitDelay
	}
	if cmd.Cancel != nil {
		cmd.Cancel = func() error {
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			switch {
			case err == nil:
				return nil
			case errors.Is(err, syscall.ESRCH):
				return os.ErrProcessDone
			}
			return fmt.Errorf("kill the RSS helper's group: %w", err)
		}
	}
	return nil
}

// runLocked runs cmd from a thread locked for the run: the helper's Pdeathsig follows that thread,
// so the helper dies with this process and never with a thread the runtime retires.
func runLocked(cmd *exec.Cmd) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

// readReport is the measurement the RSS helper wrote to r.
func readReport(r io.Reader) (Measurement, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Measurement{}, fmt.Errorf("read the RSS helper's report: %w", err)
	}
	f := strings.Fields(string(data))
	if len(f) != rssFields {
		return Measurement{}, fmt.Errorf("the RSS helper's report %q: %w", data, errBadReport)
	}
	kib, rerr := strconv.ParseInt(f[0], decimal, rssBits)
	ns, werr := strconv.ParseInt(f[1], decimal, rssBits)
	sig, serr := strconv.Atoi(f[signalField])
	if err := errors.Join(rerr, werr, serr); err != nil {
		return Measurement{}, fmt.Errorf("the RSS helper's report %q: %w", data, err)
	}
	return Measurement{RSS: kib * rssUnit, Wall: time.Duration(ns), Signal: syscall.Signal(sig)}, nil
}
