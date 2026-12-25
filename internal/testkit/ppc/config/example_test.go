package config_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/ppc/config"
)

// Example shows the variable that makes the PowerPC tests run all they can.
func Example() {
	fmt.Println(config.AllEnv)
	// Output: CANON_PPC_ALL
}
