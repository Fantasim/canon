package config_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/config"
)

// Each sum is its own variable's: a new shell runs no C++ test again.
func TestSums(t *testing.T) {
	for _, tt := range []struct {
		env string
		sum func() string
	}{
		{config.ShellsSumEnv, config.Shells},
		{config.TypeScriptSumEnv, config.TypeScript},
		{config.CompilersSumEnv, config.Compilers},
	} {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv(tt.env, "1 2 /bin/x")
			if got := tt.sum(); got != "1 2 /bin/x" {
				t.Errorf("%q", got)
			}
		})
	}
}
