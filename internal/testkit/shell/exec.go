package shell

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// execute runs path with an empty environment (env -i) and stdin, returning its stdout; a failure
// carries the process's stderr. A process still running after runTimeout is killed.
func execute(stdin io.Reader, path string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := &exec.Cmd{
		Path:   path,
		Args:   append([]string{path}, args...),
		Env:    []string{},
		Stdin:  stdin,
		Stdout: &stdout,
		Stderr: &stderr,
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf(badToolFmt, path, err)
	}
	timer := time.AfterFunc(runTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if err := cmd.Wait(); err != nil {
		return stdout.Bytes(), fmt.Errorf(badToolFmt, path, fmt.Errorf(execFailFmt, err, stderr.String()))
	}
	return stdout.Bytes(), nil
}
