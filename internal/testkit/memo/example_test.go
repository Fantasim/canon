package memo_test

import (
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// Example shows a build that runs once: the second call returns the value the first built.
func Example() {
	var m memo.Memo[int]
	t := new(testing.T)
	builds := 0
	build := func() int { builds++; return 7 }
	fmt.Println(m.Get(t, "the value", build), m.Get(t, "the value", build), builds)
	// Output: 7 7 1
}
