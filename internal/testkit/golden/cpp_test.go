package golden

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
// cxx.Modes (W4: both with and without exceptions), runs each binary with args under a
// timeout, and returns the output of each run; a failed build or a non-zero exit fails the test.
func buildAndRun(t *testing.T, dir string, sources []string, args ...string) []string {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	var outs []string
	for _, cc := range compilers {
		for i, mode := range cxx.Modes {
			bin := filepath.Join(dir, filepath.Base(cc)+"-"+string(rune('a'+i)))
			cmdArgs := append(append(append([]string(nil), cxx.Flags...), mode...), "-I", dir, "-I", include, "-o", bin)
			for _, s := range sources {
				cmdArgs = append(cmdArgs, filepath.Join(dir, s))
			}
			out, err := cxx.Compile(exec.Command(cc, cmdArgs...))
			if err != nil {
				t.Fatalf("%s: %v\n%s", filepath.Base(cc), err, out)
			}
			runCtx, runCancel := context.WithTimeout(context.Background(), cxx.Timeout)
			var stdout, stderr bytes.Buffer
			run := exec.CommandContext(runCtx, bin, args...)
			run.Stdout, run.Stderr = &stdout, &stderr
			err = run.Run()
			runCancel()
			if err != nil {
				t.Fatalf("%s: run: %v\n%s%s", filepath.Base(cc), err, stdout.String(), stderr.String())
			}
			// Windows' text-mode stdout ends lines "\r\n"; every other platform, and the wants, "\n".
			outs = append(outs, strings.ReplaceAll(stdout.String(), "\r\n", "\n"))
		}
	}
	return outs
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
