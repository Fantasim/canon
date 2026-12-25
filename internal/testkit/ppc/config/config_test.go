package config_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/ppc/config"
)

// ADR-0031 §9.2 BE-RUN: any non-empty CANON_PPC_ALL asks for all.
func TestAll(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  bool
	}{{"", false}, {"1", true}} {
		t.Setenv(config.AllEnv, tt.value)
		if got := config.All(); got != tt.want {
			t.Errorf("All() with %q = %v", tt.value, got)
		}
	}
}
