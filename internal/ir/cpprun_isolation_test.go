package ir_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	cppRunIsoProbe = "testdata/e2e/cpprun/isolation.cpp.txt"
	cppRunIsoSep   = "|"
)

// TestCppRunIsolation is ADR-0028 §13.4 (DOCTRINE §5): every concurrent (compiler, mode) run executes in a private copy of the project directory, so the file it writes is the file it reads back. It fails when the runs share the directory, since a run of the other mode rewrites the file during the pause.
func TestCppRunIsolation(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	src, err := os.ReadFile(cppRunIsoProbe)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cppRunProbe), src, e2eFileMode); err != nil {
		t.Fatal(err)
	}
	cppRunWrite(t, dir, nil)
	outs := cppRunSourcesOutputs(t, dir, []string{cppRunProbe}, nil, nil)
	for _, out := range outs {
		mine, read, ok := strings.Cut(strings.TrimSuffix(out, "\n"), cppRunIsoSep)
		if !ok || mine != read {
			t.Errorf("a run read another's write: %q", out)
		}
	}
}
