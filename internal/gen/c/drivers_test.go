package cgen_test

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const driversDir = "testdata/drivers"

// driver is the test template name with args, as a C or C++ source.
func driver(t *testing.T, name string, args ...any) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(driversDir, name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(string(text), args...)
}

// writeFiles writes the generated files and the named sources into a new directory.
func writeFiles(t *testing.T, files []ir.File, sources map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sources[name]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// run builds src and the other sources of dir on row, links them with the row's compiler and returns what the program prints.
func run(t *testing.T, dir string, row cc.Row, src string, others ...string) string {
	t.Helper()
	objs := []string{cc.Object(t, dir, row, src, "-O2")}
	for _, o := range others {
		objs = append(objs, cc.Object(t, dir, row, o, "-O2"))
	}
	prog := filepath.Join(dir, strings.TrimSuffix(src, ".c"))
	if out, err := exec.Command(row.Compiler, append(objs, "-o", prog)...).CombinedOutput(); err != nil {
		t.Fatalf("link %s: %v\n%s", src, err, out)
	}
	out, err := exec.Command(prog).Output()
	if err != nil {
		t.Fatalf("run %s: %v", src, err)
	}
	return string(out)
}

// hostedC99 are the standard rows at C99, gcc's and clang's, where ISO C reads trigraphs.
func hostedC99(t *testing.T) []cc.Row {
	t.Helper()
	var out []cc.Row
	for _, row := range cc.StandardRows(t) {
		if strings.HasSuffix(row.Name, "-std=c99") {
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		t.Fatal("no C99 row")
	}
	return out
}
