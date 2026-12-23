//go:build !linux

package gogen_test

import "testing"

// buildBounded builds the module in dir, then skips the rest: only Linux reports a peak resident set.
func buildBounded(t *testing.T, dir string) {
	t.Helper()
	goCmd(t, dir, "build", "./...")
	t.Skip("no peak resident set to read")
}
