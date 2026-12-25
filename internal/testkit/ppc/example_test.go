package ppc_test

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/ppc"
)

// Example shows that a file that is no PowerPC executable is refused.
func Example() {
	_, err := ppc.Load([]byte("not a program"))
	fmt.Println(errors.Is(err, ppc.ErrProgram))
	// Output: true
}
