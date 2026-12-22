package golden

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// cppCompileDir holds the driver TestPipelineCppCompiles compiles alongside the golden.
var cppCompileDir = filepath.Join("testdata", "cpp")

// staleSchema is a fingerprint that never matches potions.cbin's real one (CPP-06).
const staleSchema = "pipeline.Potion@00000000"

// buildAndRun compiles sources in dir with every compiler cxx.Toolchain finds and every mode of
// cxx.Modes (W4: both with and without exceptions), all at once, runs each binary with args under a
// timeout, and returns the output of each run; a failed build or a non-zero exit fails the test.
func buildAndRun(t *testing.T, dir string, sources []string, args ...string) []string {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	flags := append(slices.Clone(cxx.Flags), "-I", ".", "-I", include)
	return eachRow(t, compilers, func(cc string, i int) (string, error) {
		bin := filepath.Join(dir, filepath.Base(cc)+"-"+string(rune('a'+i)))
		return buildOne(dir, cc, slices.Concat(flags, cxx.Modes[i], []string{"-o", bin}, sources), append([]string{bin}, args...))
	})
}

// eachRow runs f for every compiler and mode of cxx.Modes at once and returns the outputs in that order, failing t with the first error.
func eachRow(t *testing.T, compilers []string, f func(cc string, mode int) (string, error)) []string {
	t.Helper()
	outs := make([]string, len(compilers)*len(cxx.Modes))
	errs := make([]error, len(outs))
	var wg sync.WaitGroup
	for c, cc := range compilers {
		for i := range cxx.Modes {
			at := c*len(cxx.Modes) + i
			wg.Go(func() { outs[at], errs[at] = f(cc, i) })
		}
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	return outs
}

// buildOne compiles in dir with cc and flags, then runs the program and arguments of run, and returns its standard output.
func buildOne(dir, cc string, flags, run []string) (string, error) {
	build := exec.Command(cc, flags...)
	build.Dir = dir
	if out, err := cxx.Compile(build); err != nil {
		return "", fmt.Errorf("%s: %w\n%s", filepath.Base(cc), err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, run[0], run[1:]...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: run: %w\n%s%s", filepath.Base(cc), err, stdout.String(), stderr.String())
	}
	// Windows' text-mode stdout ends lines "\r\n"; every other platform, and the wants, "\n".
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n"), nil
}

// copyGolden copies every regenerated pipeline C++ source and header into dir.
func copyGolden(t *testing.T, expected, dir string) {
	t.Helper()
	for _, name := range []string{
		"canon_runtime.h", "canon_runtime_bin.h",
		"pipeline.gen.h", "pipeline.gen.cpp", "pipeline_conformance.gen.cpp",
	} {
		b, err := os.ReadFile(filepath.Join(expected, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, filePerm); err != nil {
			t.Fatal(err)
		}
	}
}

// potionsCbin is the pipeline's binary data file, which its data-mode snapshot reads (CODEGEN.md §5.11; BINARY.md §5).
const potionsCbin = "potions.cbin"

// writeDataDirs lays out good/ (potions.cbin), stale/ (its schema replaced, resealed) and an empty missing/ (CPP-06, ADR-0028 §6.14).
func writeDataDirs(t *testing.T, expected, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(expected, potionsCbin))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := binwire.HeadSchema(data)
	if err != nil {
		t.Fatal(err)
	}
	writeFile := func(sub string, b []byte) {
		full := filepath.Join(dir, sub, potionsCbin)
		if err := os.MkdirAll(filepath.Dir(full), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, b, filePerm); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("good", data)
	writeFile("stale", bindiff.Reseal(bytes.Replace(data, []byte(schema), []byte(staleSchema), 1)))
	if err := os.MkdirAll(filepath.Join(dir, "missing"), dirPerm); err != nil {
		t.Fatal(err)
	}
}

// TestPipelineCppCompiles builds the regenerated pipeline files with every found toolchain and exception mode, -Werror, and checks RunPipelineConformance() and the loaded values (M2 acceptance 2, DECISIONS 190).
func TestPipelineCppCompiles(t *testing.T) {
	t.Parallel()
	expected := filepath.Join(examplesDir, "pipeline", "expected")
	dir := t.TempDir()
	copyGolden(t, expected, dir)
	writeDataDirs(t, expected, dir)
	main, err := os.ReadFile(filepath.Join(cppCompileDir, "main.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), main, filePerm); err != nil {
		t.Fatal(err)
	}
	outs := buildAndRun(t, dir, []string{"pipeline.gen.cpp", "pipeline_conformance.gen.cpp", "main.cpp"}, dir)
	for _, out := range outs {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
	}
}
