package cc_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// Example shows the warning promise every C compile carries; it never invokes a compiler.
func Example() {
	fmt.Println(cc.Warnings[0], len(cc.Standards))
	// Output: -Wall 4
}
