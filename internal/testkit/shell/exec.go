package shell

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/config"
)

// execute runs path with an empty environment (env -i) and stdin, returning its stdout; a failure
// carries the process's stderr. A process still running after runTimeout is killed.
func execute(stdin io.Reader, path string, args ...string) ([]byte, error) {
	return executeWithin(runTimeout, "", stdin, path, args...)
}

// executeWithin is execute with the time limit given, in dir ("" for the test's own directory): the shell is killed at limit, and a
// grandchild that outlives it while holding an output pipe is an error after waitDelay.
func executeWithin(limit time.Duration, dir string, stdin io.Reader, path string, args ...string) ([]byte, error) {
	_ = config.Shells()
	var stdout, stderr bytes.Buffer
	// Not exec.CommandContext: gosec G204 reads its variable path as a tainted launch (as benchkit/helper_linux.go does).
	cmd := &exec.Cmd{
		Path:      path,
		Dir:       dir,
		Args:      append([]string{path}, args...),
		Env:       []string{},
		Stdin:     stdin,
		Stdout:    &stdout,
		Stderr:    &stderr,
		WaitDelay: waitDelay,
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf(badToolFmt, path, err)
	}
	timer := time.AfterFunc(limit, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	err := cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = errWaitDelay
	}
	if err != nil {
		return stdout.Bytes(), fmt.Errorf(badToolFmt, path, fmt.Errorf(execFailFmt, err, stderr.String()))
	}
	return stdout.Bytes(), nil
}
