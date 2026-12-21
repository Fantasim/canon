package config_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/cc/config"
)

// Example shows the variable that turns a missing C compiler into a failure.
func Example() {
	fmt.Println(config.RequireCCEnv)
	// Output: CANON_REQUIRE_CC
}
