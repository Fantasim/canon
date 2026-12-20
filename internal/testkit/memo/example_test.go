package memo_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// quiet is a Tester that is never skipped or failed, so a build that succeeds needs nothing of it.
type quiet struct{}

func (quiet) Helper()               {}
func (quiet) Name() string          { return "Example" }
func (quiet) Skipf(string, ...any)  {}
func (quiet) Fatalf(string, ...any) {}
func (quiet) Skipped() bool         { return false }
func (quiet) Failed() bool          { return false }

// Example shows a build that runs once: the second call returns the value the first built.
func Example() {
	var m memo.Memo[int]
	builds := 0
	build := func() int { builds++; return 7 }
	fmt.Println(m.Get(quiet{}, "the value", build), m.Get(quiet{}, "the value", build), builds)
	// Output: 7 7 1
}
