package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The C topic, its sample program's files, the fence that is its trap header, and the example it is built against.
const (
	cTopic      = "c"
	cMain       = "main.c"
	cTrapHeader = "trap.h"
	cTrapMark   = "/* trap.h */"
	cInclude    = "-include"
	cOutDir     = "../../examples/features/c/expected/c/out/c"
)

// CODEGEN.md §8a.10, DECISIONS 276: canon guide c's C samples compile on features.c and print the topic's output.
func TestGuideCProgramCompiles(t *testing.T) {
	var program, trap, want []string
	for _, f := range fencesOf(cTopic, guideTexts(t)[cTopic]) {
		switch {
		case f.lang == "c" && strings.HasPrefix(f.body, cTrapMark):
			trap = append(trap, f.body)
		case f.lang == "c":
			program = append(program, f.body)
		case f.lang == "text":
			want = append(want, f.body)
		}
	}
	if len(program) == 0 || len(trap) != 1 || len(want) != 1 {
		t.Fatalf("program %d, trap %d, output %d fences", len(program), len(trap), len(want))
	}
	dir := writeFiles(t, map[string]string{cMain: strings.Join(program, ""), cTrapHeader: trap[0]})
	out, err := filepath.Abs(cOutDir)
	if err != nil {
		t.Fatal(err)
	}
	rows := cc.StandardRows(t)
	if len(rows) == 0 {
		t.Fatal("no C row")
	}
	for _, row := range rows {
		for _, extra := range [][]string{nil, {cInclude, filepath.Join(dir, cTrapHeader)}} {
			got := runGuideC(t, row, slices.Concat(row.Flags, extra), dir, out)
			if got != want[0] {
				t.Errorf("%s %v: prints\n%s", row.Name, extra, got)
			}
		}
	}
}

func runGuideC(t *testing.T, row cc.Row, flags []string, dir, out string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "guide")
	shop, zoo := filepath.Join(out, "shop"), filepath.Join(out, "zoo")
	args := append(flags, "-I", shop, "-o", bin, filepath.Join(dir, cMain),
		filepath.Join(shop, "c.gen.c"), filepath.Join(zoo, "zoo.gen.c"))
	if msg, err := cxx.Compile(exec.Command(row.Compiler, args...)); err != nil || len(msg) != 0 {
		t.Fatalf("%s: %v\n%s", row.Name, err, msg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = os.Environ()
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: run: %v", row.Name, err)
	}
	return string(got)
}
