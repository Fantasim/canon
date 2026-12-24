package cgen_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

var update = flag.Bool("update", false, "rewrite the goldens under testdata/golden instead of comparing")

// CODEGEN.md §10, §8a.1 CS-01, §8a.4 CS-07-CS-09, §5.15: every generated file of a types, baked or data emit c, the binary runtime's aside, equals its golden byte for byte; -update rewrites them.
func TestGoldens(t *testing.T) {
	want := map[string]bool{}
	for _, s := range slices.Concat(subjects(t), dataSubjects(t), snapSubjects(t)) {
		want[s.p.Name] = true
		t.Run(s.p.Name, func(t *testing.T) {
			files := slices.DeleteFunc(generate(t, s), func(f ir.File) bool { return strings.HasPrefix(f.Path, binRuntime) }) // TestDataFiles compares them with the runtime
			dir := filepath.Join(goldenDir, s.p.Name)
			if *update {
				rewrite(t, dir, files)
				return
			}
			var names []string
			for _, f := range files {
				names = append(names, f.Path)
				golden, err := os.ReadFile(filepath.Join(dir, f.Path))
				if err != nil {
					t.Fatalf("%v (run with -update)", err)
				}
				if !bytes.Equal(f.Content, golden) {
					t.Errorf("%s differs from its golden (run with -update and read the diff)", f.Path)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if !slices.Contains(names, e.Name()) {
					t.Errorf("golden %s is no longer generated", e.Name())
				}
			}
		})
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !want[e.Name()] && !*update {
			t.Errorf("golden directory %s belongs to no subject", e.Name())
		}
	}
}

func rewrite(t *testing.T, dir string, files []ir.File) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
