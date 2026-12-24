//go:build linux

package benchkit_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/testkit/config"
)

// The cancellation test: a context of cancelAfter around a shell whose background sleep would
// outlive it by far; Measured must return within cancelAfter plus the 10 s WaitDelay and margin.
const (
	cancelAfter  = time.Second
	sleepSeconds = 30
	returnBound  = cancelAfter + 10*time.Second + 2*time.Second
	reapWait     = 2 * time.Second
	reapPoll     = 20 * time.Millisecond
	zombieState  = "Z"
)

// alive reports whether pid is a running process (a zombie awaiting its reaper is dead).
func alive(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	_, rest, ok := bytes.Cut(data, []byte(") "))
	return ok && !bytes.HasPrefix(rest, []byte(zombieState))
}

// ADR-0027 §13.4(b): a cancel (the bench's timeout) ends the command and its grandchildren.
func TestMeasuredCancelKillsTree(t *testing.T) {
	_ = config.Shells()
	ctx, cancel := context.WithTimeout(context.Background(), cancelAfter)
	defer cancel()
	script := fmt.Sprintf("sleep %d & echo $!; wait", sleepSeconds)
	start := time.Now()
	out, _, err := benchkit.Measured(t, exec.CommandContext(ctx, "sh", "-c", script))
	elapsed := time.Since(start)
	pid, perr := strconv.Atoi(strings.TrimSpace(string(out)))
	if perr != nil {
		t.Fatalf("the shell printed %q, not the sleep's pid (%v)", out, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if err == nil || elapsed > returnBound {
		t.Errorf("a cancelled command returned after %v with %v; want an error within %v", elapsed, err, returnBound)
	}
	deadline := time.Now().Add(reapWait)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(reapPoll)
	}
	if alive(pid) {
		t.Errorf("the grandchild sleep (pid %d) outlived the cancelled command", pid)
	}
}

// ADR-0027 §13.4(b): the command sees neither the helper's report descriptor nor HelperEnv.
func TestMeasuredCommandIsClean(t *testing.T) {
	_ = config.Shells()
	script := fmt.Sprintf(`[ -e /dev/fd/3 ] && echo fd3; [ -n "${%s+x}" ] && echo env; true`, benchkit.HelperEnv)
	out, _, err := benchkit.Measured(t, exec.Command("sh", "-c", script))
	if err != nil || len(out) != 0 {
		t.Errorf("the measured command saw %q (%v); want nothing of the helper", out, err)
	}
}
