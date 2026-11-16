package benchkit_test

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// The machine line opens every bench report.
func Example() {
	fmt.Println(strings.HasPrefix(benchkit.Machine(), "machine: "))
	// Output: true
}
