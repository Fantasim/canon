package cppgen_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// The rows a build of this package's tests runs on, and what a lost row or an unbuilt build says (DECISIONS 718).
const (
	sanitizeFlagPrefix = "-fsanitize="
	lostSanitizedRow   = "%s cannot link %v: its sanitized row is dropped (DECISIONS 718)\n%s"
	noRowBuilds        = "no C++ row builds %v (DECISIONS 718)"
	memoSkipped        = "%s: skipped, as in %s, whose log says why"
	memoFailed         = "%s: did not build, as in %s, which says why"
)

// rowReporter is the part of testing.T the row choice uses, so a test can stand in for it.
type rowReporter interface {
	Helper()
	Log(args ...any)
	Fatal(args ...any)
	Skip(args ...any)
}

// sanitizedMode reports whether the extra flags mode build under a sanitizer.
func sanitizedMode(mode []string) bool {
	return slices.ContainsFunc(mode, func(f string) bool { return strings.HasPrefix(f, sanitizeFlagPrefix) })
}

// rowServes reports whether compiler cc builds with the extra flags mode: every row builds an unsanitized mode, a sanitized one only where cxx.SanitizersProbe links (MinGW's g++ cannot); a row that cannot is logged with the compiler's output, a failure under CANON_REQUIRE_CXX.
func rowServes(t rowReporter, cc string, mode []string) bool {
	t.Helper()
	if !sanitizedMode(mode) {
		return true
	}
	ok, out := cxx.SanitizersProbe(cc)
	if ok {
		return true
	}
	msg := fmt.Sprintf(lostSanitizedRow, filepath.Base(cc), cxx.SanitizerFlags, out)
	if config.RequireCxx() {
		t.Fatal(msg)
		return false
	}
	t.Log(msg)
	return false
}

// rowsFor are the compilers that build with mode (rowServes); when none does, t ends: a skip, a failure under CANON_REQUIRE_CXX.
func rowsFor(t rowReporter, compilers []string, mode []string) []string {
	t.Helper()
	var kept []string
	for _, cc := range compilers {
		if rowServes(t, cc, mode) {
			kept = append(kept, cc)
		}
	}
	if len(kept) == 0 {
		gateRows(t, fmt.Sprintf(noRowBuilds, mode))
	}
	return kept
}

// gateRows ends t for a build no row serves: a skip, a failure under CANON_REQUIRE_CXX.
func gateRows(t rowReporter, msg string) {
	t.Helper()
	if config.RequireCxx() {
		t.Fatal(msg)
		return
	}
	t.Skip(msg)
}

// buildMemo runs a build once per test binary and remembers how it ended: a later caller of a build that skipped skips, of one that failed fails, each naming the first caller, never going on with what was not built.
type buildMemo struct {
	once    sync.Once
	ended   string
	skipped bool
}

// do runs build on t's first call; on every call, t ends as the first caller did when its build did not finish.
func (m *buildMemo) do(t *testing.T, what string, build func()) {
	t.Helper()
	m.once.Do(func() {
		m.ended = t.Name()
		defer func() { m.skipped = m.ended != "" && t.Skipped() && !t.Failed() }()
		build()
		m.ended = ""
	})
	switch {
	case m.ended == "":
		return
	case m.skipped:
		t.Skipf(memoSkipped, what, m.ended)
	default:
		t.Fatalf(memoFailed, what, m.ended)
	}
}
