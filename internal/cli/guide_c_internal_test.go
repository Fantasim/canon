package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The C topic, its sample program's files, the fence that is its trap header, and the example it is built against. The
// topic's data section starts at cDataHead; its program reads the files the section's own project builds.
const (
	cTopic      = "c"
	cMain       = "main.c"
	cTrapHeader = "trap.h"
	cTrapMark   = "/* trap.h */"
	cInclude    = "-include"
	cOutDir     = "../../examples/features/c/expected/c/out/c"
	// c.md's times are the bench-binary runs of 2026-12-25 (BENCH-CBIN), its baked ones ADR-0031 §4.7's.
	cDataHead  = "## Data files"
	cDataOut   = "guide/cdata/out"
	cDataC     = "c"
	cDataDir   = "data"
	cDataGen   = "cdata.gen.c"
	cDataBin   = "canon_c_bin.c"
	cMapMark   = "/* map.c */"
	cRomMark   = "/* rom.c */"
	cRomHeader = "items_cbin.h"
	cRomName   = "items_cbin"
	cRomData   = "items.cbin"
	cCompile   = "-c"
	cMapFile   = "map.c"
	cRomFile   = "rom.c"
)

// CODEGEN.md §8a.10, DECISIONS 276: canon guide c's C samples compile on features.c and print the topic's output.
func TestGuideCProgramCompiles(t *testing.T) {
	var program, trap, want []string
	baked, _, _ := strings.Cut(guideTexts(t)[cTopic], cDataHead)
	for _, f := range fencesOf(cTopic, baked) {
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

// CODEGEN.md §8a.12 CBR-01, CBR-04, CBR-08, CBR-14: canon guide c's data samples compile, run and print as written.
func TestGuideCDataProgramCompiles(t *testing.T) {
	_, section, ok := strings.Cut(guideTexts(t)[cTopic], cDataHead)
	if !ok {
		t.Fatalf("no %q in topic %q", cDataHead, cTopic)
	}
	var program, mapped, linked, want []string
	for _, f := range fencesOf(cTopic, section) {
		switch {
		case f.lang == "c" && strings.HasPrefix(f.body, cMapMark):
			mapped = append(mapped, f.body)
		case f.lang == "c" && strings.HasPrefix(f.body, cRomMark):
			linked = append(linked, f.body)
		case f.lang == "c":
			program = append(program, f.body)
		case f.lang == "text":
			want = append(want, f.body)
		}
	}
	if len(program) == 0 || len(mapped) != 1 || len(linked) != 1 || len(want) != 1 {
		t.Fatalf("program %d, map %d, rom %d, output %d fences", len(program), len(mapped), len(linked), len(want))
	}
	project := writeFiles(t, guideProjects(t)[cTopic])
	buildGuideProject(t, project)
	out := filepath.Join(project, filepath.FromSlash(cDataOut))
	data := filepath.Join(out, cDataDir)
	dir := writeFiles(t, map[string]string{cMain: strings.Join(program, ""), cMapFile: mapped[0], cRomFile: linked[0]})
	writeRomHeader(t, filepath.Join(data, cRomData), filepath.Join(dir, cRomHeader))
	for _, row := range cc.StandardRows(t) {
		if got := runGuideCData(t, row, dir, filepath.Join(out, cDataC), data); got != want[0] {
			t.Errorf("%s: prints\n%s", row.Name, got)
		}
	}
}

// writeRomHeader writes what `xxd -i` with a `const` added writes for file.
func writeRomHeader(t *testing.T, file, header string) {
	t.Helper()
	bytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "const unsigned char %s[] = {", cRomName)
	for _, c := range bytes {
		fmt.Fprintf(&b, "%d,", c)
	}
	fmt.Fprintf(&b, "};\nconst unsigned int %s_len = %d;\n", cRomName, len(bytes))
	if err := os.WriteFile(header, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// runGuideCData compiles the two other samples, then builds the program with them and runs it beside the data files.
func runGuideCData(t *testing.T, row cc.Row, dir, gen, data string) string {
	t.Helper()
	work := t.TempDir()
	for _, name := range []string{cMapFile, cRomFile} {
		object := filepath.Join(work, name+".o")
		compileGuideC(t, row, slices.Concat(row.Flags, []string{cCompile, "-I", gen, "-I", dir, "-o", object, filepath.Join(dir, name)}))
	}
	bin := filepath.Join(work, "guide")
	compileGuideC(t, row, slices.Concat(row.Flags, []string{"-I", gen, "-o", bin, filepath.Join(dir, cMain),
		filepath.Join(gen, cDataGen), filepath.Join(gen, cDataBin)}))
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = data
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: run: %v\n%s", row.Name, err, got)
	}
	return string(got)
}

func compileGuideC(t *testing.T, row cc.Row, args []string) {
	t.Helper()
	if msg, err := cxx.Compile(exec.Command(row.Compiler, args...)); err != nil || len(msg) != 0 {
		t.Fatalf("%s: %v\n%s", row.Name, err, msg)
	}
}
