package golden

import (
	"sync"
)

// tester is the part of testing.T a memoized build uses, so a test can stand in for it.
type tester interface {
	Helper()
	Name() string
	Logf(format string, args ...any)
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
	Skipped() bool
	Failed() bool
}

// memoOutcome is how a memoized build ended.
type memoOutcome int

const (
	memoFailed memoOutcome = iota
	memoSkipped
	memoBuilt
)

const (
	memoSkipFmt = "%s: skipped, as in %s, which names the missing toolchain"
	memoFailFmt = "%s: did not build, as in %s, which says why"
)

// memo builds a value once per test binary and remembers how the build ended, a skip or a failure included (DECISIONS 718).
type memo[T any] struct {
	once    sync.Once
	value   T
	outcome memoOutcome
	by      string
}

// get is the value, built by build on the first call, which runs on t.
func (m *memo[T]) get(t tester, what string, build func() T) T {
	t.Helper()
	m.once.Do(func() { m.run(t, build) })
	switch m.outcome {
	case memoSkipped:
		t.Skipf(memoSkipFmt, what, m.by)
	case memoFailed:
		t.Fatalf(memoFailFmt, what, m.by)
	}
	return m.value
}

// run runs build and records its outcome: a skip or a failure ends the goroutine through the deferred record.
func (m *memo[T]) run(t tester, build func() T) {
	m.by = t.Name()
	defer func() {
		if m.outcome != memoBuilt && t.Skipped() && !t.Failed() {
			m.outcome = memoSkipped
		}
	}()
	m.value = build()
	m.outcome = memoBuilt
}
