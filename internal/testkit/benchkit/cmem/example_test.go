//go:build linux

package cmem_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/benchkit/cmem"
)

// The bench is a test's body: make bench-c-mem runs it at its scales.
func Example() {
	run := cmem.Run
	fmt.Println(run != nil)
	// Output: true
}
