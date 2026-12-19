package config_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/shell/config"
)

func Example() {
	fmt.Println(config.RequireShellEnv)
	// Output: CANON_REQUIRE_SHELL
}
