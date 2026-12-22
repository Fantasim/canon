package config_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// CacheDir is CacheEnv's value when it is an absolute path; a relative one is unset.
func TestCacheDir(t *testing.T) {
	abs := t.TempDir()
	for value, want := range map[string]bool{"": false, "cache": false, abs: true} {
		t.Setenv(config.CacheEnv, value)
		if dir, ok := config.CacheDir(); ok != want || (ok && dir != value) {
			t.Errorf("CacheDir() of %q = %q, %v; want %v", value, dir, ok, want)
		}
	}
}

// Slots reads SlotsEnv as a positive integer; anything else is unset.
func TestSlots(t *testing.T) {
	tests := []struct {
		name, value string
		want        int
		wantOK      bool
	}{
		{"unset", "", 0, false},
		{"positive", "3", 3, true},
		{"zero", "0", 0, false},
		{"negative", "-2", 0, false},
		{"text", "many", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(config.SlotsEnv, tt.value)
			got, ok := config.Slots()
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Errorf("Slots() = %d, %v; want %d, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
