//go:build linux

package benchkit

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Main runs the tests of m, or, when helper (the value of HelperEnv, read by the caller) is set, the
// RSS helper; a package's TestMain is `os.Exit(benchkit.Main(m, os.Getenv(benchkit.HelperEnv)))`.
func Main(m *testing.M, helper string) int {
	if helper != "" {
		return rssHelper(os.Args[1:])
	}
	return m.Run()
}

// rssHelper runs the command of args (its path, then its argv) and reports its peak RSS, wall time
// and signal on the report descriptor. ru_maxrss keeps the peak of the memory a process replaced
// at exec, so only this small process can start the command and report its own.
func rssHelper(args []string) int {
	if len(args) < helperArgs {
		return exitUsage
	}
	syscall.CloseOnExec(reportFD) // inherited open across exec, it would leak into the command
	runtime.LockOSThread()        // Pdeathsig fires when the thread that started the command ends
	cmd := &exec.Cmd{
		Path: args[0], Args: args[1:], Env: childEnv(os.Environ()), Stdout: os.Stdout, Stderr: os.Stderr,
		SysProcAttr: &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL},
	}
	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return exitFail
	}
	return report(cmd.ProcessState, wall)
}

// childEnv is the helper's environment without HelperEnv: the command runs as it would unmeasured.
func childEnv(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, HelperEnv+envSep) })
}

// report writes the measurement of state to the report descriptor and returns the helper's exit:
// the command's, or exitSignaled when a signal killed it.
func report(state *os.ProcessState, wall time.Duration) int {
	usage, ok := state.SysUsage().(*syscall.Rusage)
	if !ok {
		return exitFail
	}
	var sig syscall.Signal
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		sig = ws.Signal()
	}
	line := strings.Join([]string{strconv.FormatInt(usage.Maxrss, decimal), strconv.FormatInt(int64(wall), decimal), strconv.Itoa(int(sig))}, rssSep)
	if _, err := os.NewFile(reportFD, reportName).WriteString(line); err != nil {
		return exitFail
	}
	if sig != 0 {
		return exitSignaled
	}
	return state.ExitCode()
}
