//go:build !linux

package benchkit

import "testing"

// Main runs the tests of m: only Linux has the RSS helper, and Measured with it.
func Main(m *testing.M, _ string) int { return m.Run() }
