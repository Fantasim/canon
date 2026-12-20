package tsgen_test

import (
	"strings"
	"testing"
)

const (
	winSep       = "\\"
	slashSep     = "/"
	moduleSuffix = "/a/a.ts"
	testSuffix2  = "/a/a.conformance.test.ts"
)

// hasPathSuffix reports whether the written path p ends in suffix, a '/' path (DOCTRINE §5): the paths writeOutputs returns are the host's, so a Windows backslash is read as the separator it is.
func hasPathSuffix(p, suffix string) bool {
	return strings.HasSuffix(strings.ReplaceAll(p, winSep, slashSep), suffix)
}

// DOCTRINE §5 (paths are '/'): a written path matches a '/' suffix on either host's separator.
func TestHasPathSuffix(t *testing.T) {
	for _, c := range []struct {
		name, path, suffix string
		want               bool
	}{
		{"slashed module", "/tmp/x/a/a.ts", moduleSuffix, true},
		{"backslashed module", "C:\\Temp\\x\\a\\a.ts", moduleSuffix, true},
		{"backslashed conformance", "C:\\Temp\\x\\a\\a.conformance.test.ts", testSuffix2, true},
		{"backslashed other module", "C:\\Temp\\x\\b\\b.ts", moduleSuffix, false},
		{"conformance is not the module", "C:\\Temp\\x\\a\\a.conformance.test.ts", moduleSuffix, false},
	} {
		if got := hasPathSuffix(c.path, c.suffix); got != c.want {
			t.Errorf("%s: hasPathSuffix(%q, %q) = %v, want %v", c.name, c.path, c.suffix, got, c.want)
		}
	}
}
