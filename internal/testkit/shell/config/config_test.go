package config_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell/config"
)

// SHELL.md SH-21, SH-26: RequireShell is the switch that turns a missing shell into a failed test.
func TestRequireShell(t *testing.T) {
	tests := []struct {
		name, value string
		want        bool
	}{
		{"unset", "", false},
		{"one", "1", true},
		{"any text", "yes", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(config.RequireShellEnv, tt.value)
			if got := config.RequireShell(); got != tt.want {
				t.Errorf("RequireShell() = %v, want %v", got, tt.want)
			}
		})
	}
}
