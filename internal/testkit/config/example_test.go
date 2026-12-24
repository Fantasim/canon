package config_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/config"
)

func Example() {
	fmt.Println(config.ShellsSumEnv, config.TypeScriptSumEnv, config.CompilersSumEnv)
	// Output: CANON_SHELLS_SUM CANON_TYPESCRIPT_SUM CANON_COMPILERS_SUM
}
