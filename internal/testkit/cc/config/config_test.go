package config_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc/config"
)

// CODEGEN.md §8a.11 CT-07: any non-empty CANON_REQUIRE_CC makes a missing toolchain a failure.
func TestRequireCC(t *testing.T) {
	tests := []struct {
		name, value string
		want        bool
	}{
		{"unset", "", false},
		{"one", "1", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(config.RequireCCEnv, tt.value)
			if got := config.RequireCC(); got != tt.want {
				t.Errorf("RequireCC() = %v, want %v", got, tt.want)
			}
		})
	}
}
