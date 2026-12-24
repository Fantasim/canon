package lane

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
)

// ToolEnv is the environment every child tool runs with: the parent's plus memory and CPU caps. The memory limit is above
// the 3 GiB deadcode holds, as SelfMemLimit is above the typed repository: under a lower one the collector never stops.
func ToolEnv() []string {
	return append(append(os.Environ(), toolLimits...), procsEnv+strconv.Itoa(ToolProcs()))
}

// ToolProcs is how many CPUs a child tool may use: past maxToolProcs it gains nothing.
func ToolProcs() int { return min(runtime.NumCPU(), maxToolProcs) }

// Exclusive blocks until no other audit runs on this machine, so concurrent runs queue
// instead of stacking. The lock is released when the process exits.
func Exclusive(log func(string, ...any)) error {
	f, err := os.OpenFile(filepath.Join(os.TempDir(), lockName), os.O_CREATE|os.O_RDWR, lockPerm)
	if err != nil {
		return fmt.Errorf("open lock: %w", err)
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		return nil
	}
	log("waiting for another audit run to finish")
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	return nil
}
