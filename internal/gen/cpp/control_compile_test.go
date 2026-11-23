package cppgen_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// controlMain runs demo.control's conformance vectors.
const controlMain = `#include "control.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::control::conformance::RunControlConformance());
    return 0;
}
`

// CONFORMANCE.md §2.2, §2.5 (DECISIONS 520, 521, 522): every control construct compiles warning-free and agrees with its vectors.
func TestControlCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, controlPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(controlMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRunModes(t, dir, []string{"control.gen.cpp", "control_conformance.gen.cpp", "main.cpp"}, optModes()) {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
	}
}

// optModes are cxx.Modes at the -O1 of cxx.Flags, then each again at -O0 and at -O2, which a later flag overrides it with.
func optModes() [][]string {
	out := slices.Clone(cxx.Modes)
	for _, opt := range []string{"-O0", "-O2"} {
		for _, m := range cxx.Modes {
			out = append(out, append(append([]string(nil), m...), opt))
		}
	}
	return out
}
