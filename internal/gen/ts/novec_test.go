package tsgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// DECISIONS 594, 531 (D-KEYREAD), CONFORMANCE.md §6: a translated fn is written whenever it has a body, and tested exactly when it has vectors: nothingAt (c[k] into values of an empty enum) and its caller callsNothing get none from internal/conform, so they are written with no test, and twice keeps its test (before, the build stopped at a malformed fn); the module type-checks under both compilers, strict, and its conformance file passes under node.
func TestNoVectorsWrittenUntested(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, rangeWorld(t, "novec").generate(t))
	var module, conformance string
	for _, p := range paths {
		switch {
		case strings.HasSuffix(filepath.ToSlash(p), conformanceSuffix):
			conformance = readFile(t, p)
		case strings.HasSuffix(filepath.ToSlash(p), moduleSuffix):
			module = readFile(t, p)
		}
	}
	for _, want := range []string{"export function nothingAt(s: string): Nothing {", "export function callsNothing(s: string): Nothing {", "export function twice(n: number): number {"} {
		if !strings.Contains(module, want) {
			t.Errorf("a.ts lacks %q", want)
		}
	}
	if !strings.Contains(conformance, `test("twice conformance"`) || strings.Contains(conformance, "nothingAt") || strings.Contains(conformance, "callsNothing") {
		t.Errorf("the conformance file is not twice's alone:\n%s", conformance)
	}
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, root, paths...))
}

// DECISIONS 594, CONFORMANCE.md §7.1: a package whose translated fns all lack vectors writes them and no conformance file.
func TestNoVectorsNoConformanceFile(t *testing.T) {
	var module bool
	for _, o := range rangeWorld(t, "novec_none").generate(t) {
		switch {
		case strings.HasSuffix(o.Path, ".conformance.test.ts"):
			t.Errorf("%s is written", o.Path)
		case strings.HasSuffix(o.Path, "/a/a.ts"):
			module = strings.Contains(string(o.Content), "export function callsNothing(s: string): Nothing {")
		}
	}
	if !module {
		t.Error("callsNothing is not written")
	}
}
