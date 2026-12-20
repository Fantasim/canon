package ir_test

import (
	"path/filepath"
	"testing"
)

// TestSlashedWalkedPath is DOCTRINE.md §5 (paths are '/'): a path walked on Windows, with '\\', compares with the '/' literals of the golden scan as on Linux.
func TestSlashedWalkedPath(t *testing.T) {
	for _, c := range []struct {
		name, in string
		sep      rune
		want     string
	}{
		{"windows golden", `..\gen\cpp\testdata\golden\a.gen.cpp`, '\\', cppGoldenRoot + "a.gen.cpp"},
		{"windows example", `..\..\examples\x\expected\y.h`, '\\', "../../examples/x" + expectedDir + "y.h"},
		{"linux unchanged", "../gen/cpp/a.h", '/', "../gen/cpp/a.h"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := slashed(c.in, c.sep)
			if got != c.want {
				t.Fatalf("slashed(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
	if slashed("a/b", filepath.Separator) != "a/b" {
		t.Fatal("host separator changed a slashed path")
	}
}
