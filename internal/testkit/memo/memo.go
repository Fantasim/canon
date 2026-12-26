package memo

import (
	"strings"
	"sync"
)

// building holds, by the name of each test running a build, what it builds.
var building sync.Map

// Tester is the part of testing.TB a memoized build uses, so a test can stand in for it.
type Tester interface {
	Helper()
	Name() string
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
	Skipped() bool
	Failed() bool
}

// outcome is how a memoized build ended.
type outcome int

// Memo builds a value once per test binary and remembers how the build ended: a later caller of a
// build that skipped skips, of one that failed fails, each naming the first caller, and none goes
// on with what was not built (DECISIONS 718). The zero Memo is ready.
type Memo[T any] struct {
	once    sync.Once
	value   T
	outcome outcome
	by      string
}

// Get is the value, built by build on the first call, which runs on t; what names it in a message.
func (m *Memo[T]) Get(t Tester, what string, build func() T) T {
	t.Helper()
	m.once.Do(func() { m.run(t, what, build) })
	switch m.outcome {
	case skipped:
		t.Skipf(skippedFormat, what, m.by)
	case failed:
		t.Fatalf(failedFormat, what, m.by)
	case built:
	}
	return m.value
}

// Do is Get for a build that keeps its result elsewhere.
func (m *Memo[T]) Do(t Tester, what string, build func()) {
	t.Helper()
	m.Get(t, what, func() T {
		var zero T
		build()
		return zero
	})
}

// Building is what the build that the test named test, or a test it is a subtest of, is running builds. A build must
// not wait for a parallel test slot, which the tests waiting for it may all hold (testkit/each asks).
func Building(test string) (what string, ok bool) {
	for name := test; ; {
		if v, ok := building.Load(name); ok {
			what, ok = v.(string)
			return what, ok
		}
		i := strings.LastIndex(name, subtestSep)
		if i < 0 {
			return "", false
		}
		name = name[:i]
	}
}

// run runs build and records its outcome: a skip or a failure ends the goroutine through the deferred record.
func (m *Memo[T]) run(t Tester, what string, build func() T) {
	m.by = t.Name()
	if _, nested := building.LoadOrStore(m.by, what); !nested {
		defer building.Delete(m.by)
	}
	defer func() {
		if m.outcome != built && t.Skipped() && !t.Failed() {
			m.outcome = skipped
		}
	}()
	m.value = build()
	m.outcome = built
}
