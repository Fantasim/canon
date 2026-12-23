package cxx

import (
	"sync"
	"syscall"
)

// quietCrashes makes a program a test means to abort end at once: the kernel holds a dying program until the host's
// crash handler (a core_pattern that is a pipe) is done with it, whatever the core limit; coreSkip bytes is the one
// limit it skips the handler for. The test process and what it starts then leave no core.
var quietCrashes = sync.OnceFunc(func() {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil {
		return
	}
	lim.Cur = coreSkip
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &lim) // refused under a hard limit of 0: the runs are slower, no less checked
})
