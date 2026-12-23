package cgen_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// The flags of an AddressSanitizer build on a hosted row.
var asanFlags = []string{"-g", "-O1", "-fsanitize=address", "-fno-omit-frame-pointer", "-fno-sanitize-recover=all"}

// CODEGEN.md §8a.5 CS-10, §8a.9, DECISIONS 760: walking a recursive table's nested rows with GetNext, Retired is false on each without reading past the id block (AddressSanitizer, both header modes), and true on the retired entry.
func TestDeepRetired(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		dir := deepFiles(t, header, map[string]string{"walk.c": driver(t, "deep_walk.c", "deep.gen.h")})
		for _, row := range hostedC99(t) {
			out, err := asanRun(t, dir, row.Compiler, row.Flags, "walk.c")
			if err != nil || out != "steps 80 retired 0 entry1 1\n" {
				t.Errorf("%s%s: %v\n%s", row.Name, headerNames[header], err, out)
			}
		}
	}
}

// CODEGEN.md §8a.5 CS-10, §8a.9, DECISIONS 760: Key and GetId of a nested row, which no entry is, trap.
func TestDeepKeyAndIDTrap(t *testing.T) {
	t.Parallel()
	for _, call := range []string{"deep_Nodes_Key(v, r).len", "deep_Nodes_GetId(v, r)"} {
		each.Row(t, bothHeaders, func(h ir.CHeader) string { return call + headerNames[h] }, func(t *testing.T, _ int, header ir.CHeader) {
			dir := deepFiles(t, header, map[string]string{"trap.c": driver(t, "deep_trap.c", "deep.gen.h", call, call)})
			expectTrap(t, dir, call+headerNames[header])
		})
	}
}

// expectTrap builds trap.c with the package's .gen.c on each hosted row and checks the program ends by a signal.
func expectTrap(t *testing.T, dir, what string) {
	t.Helper()
	for _, row := range hostedC99(t) {
		prog := filepath.Join(dir, "trap")
		build := exec.Command(row.Compiler, slices.Concat(row.Flags, []string{"-O2", "-o", prog, "trap.c", "deep.gen.c"})...)
		build.Dir = dir
		if out, err := cxx.Compile(build); err != nil {
			t.Fatalf("%s: %v\n%s", row.Name, err, out)
		}
		out, err := exec.Command(prog).CombinedOutput()
		if ee, ok := err.(*exec.ExitError); !ok || ee.ProcessState.Exited() {
			t.Errorf("%s: %s on a nested row did not trap: %v\n%s", row.Name, what, err, out)
		}
	}
}

// deepFiles writes the deep package's output under header with the named sources.
func deepFiles(t *testing.T, header ir.CHeader, sources map[string]string) string {
	t.Helper()
	p := packageNamed(t, analyzed(t, declaredDir, map[string]string{"out": t.TempDir()}, true), "deep")
	e := *cEmit(p)
	e.CHeader = header
	files, err := cgen.Generate(p, &e)
	if err != nil {
		t.Fatal(err)
	}
	return writeFiles(t, files, sources)
}

// asanRun builds src with the package's .gen.c under AddressSanitizer and runs it, giving what it printed.
func asanRun(t *testing.T, dir, compiler string, flags []string, src string) (string, error) {
	t.Helper()
	prog := filepath.Join(dir, "asan")
	build := exec.Command(compiler, slices.Concat(flags, asanFlags, []string{"-o", prog, src, "deep.gen.c"})...)
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", compiler, err, out)
	}
	out, err := exec.Command(prog).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("asan run: %w", err)
	}
	return string(out), nil
}
