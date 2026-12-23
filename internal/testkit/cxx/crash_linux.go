package cxx

import (
	"sync"
	"syscall"
)

// quietCrashes makes a program a test means to abort end at once: the kernel holds a dying program until the host's
// crash handler (a core_pattern that is a pipe) is done with it, a core limit of 0 included; coreSkip bytes is the
// limit it skips the handler for. A limit someone set is left alone.
var quietCrashes = sync.OnceFunc(func() {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil || lim.Cur != 0 {
		return
	}
	lim.Cur = coreSkip
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &lim) // refused under a hard limit of 0: the runs are slower, no less checked
})
