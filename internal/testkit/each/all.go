package each

import (
	"fmt"
	"runtime/debug"
	"sync"
)

// reporter is what All needs of a *testing.T: the failures of the items are reported on it.
type reporter interface {
	Helper()
	Errorf(format string, args ...any)
}

// All runs run on every item, each on its own goroutine and in no parallel test slot, so a shared build (testkit/memo) may use it.
// Once all have ended, each that returned an error, panicked or ended its goroutine fails t under its name, in items' order.
// run calls nothing that ends a test (Fatal, Skip, FailNow), and shares nothing it writes with another item.
func All[T any](t reporter, items []T, name func(T) string, run func(item T) error) {
	t.Helper()
	errs := make([]error, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() {
			returned := false
			defer func() { errs[i] = ended(recover(), returned, errs[i]) }()
			errs[i] = run(item)
			returned = true
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf(itemFailedFormat, name(items[i]), err)
		}
	}
}

// ended is the failure of an item whose goroutine is ending: err, what it returned, unless it panicked, with the
// panic and its stack, or ended without returning.
func ended(panicked any, returned bool, err error) error {
	switch {
	case panicked != nil:
		return fmt.Errorf("%w: %v\n%s", errPanicked, panicked, debug.Stack())
	case !returned:
		return errExited
	}
	return err
}
