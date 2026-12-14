package golden

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// binaryExample is the acceptance package's directory under examples/ (ADR-0028 §10.2).
	binaryExample = "features/binary"
	// binaryMain is the driver under testdata/cpp.
	binaryMain = "binary_main.cpp"
	// binaryDriverOK is the line the driver ends with when every check held.
	binaryDriverOK = "failures: 0\n"
)

// binaryDriverSources are the translation units of the driver, relative to the copied C++ tree.
var binaryDriverSources = []string{"binary/binary.gen.cpp", "ids/ids.gen.cpp", binaryMain}

// copyTree copies the files of src into dst, keeping their layout.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
}

// binaryDriverFlags are cxx.Flags at -O2 (ADR-0028 §10.2: every toolchain row at -O2).
func binaryDriverFlags() []string {
	flags := slices.DeleteFunc(slices.Clone(cxx.Flags), func(f string) bool { return strings.HasPrefix(f, "-O") })
	return append(flags, "-O2")
}

// TestExamplesCppDataDriver: ADR-0028 §10.2, CODEGEN.md §5.9, finding 401.
func TestExamplesCppDataDriver(t *testing.T) {
	expected := filepath.Join(examplesDir, filepath.FromSlash(binaryExample), expectedDir, "binary", outDir)
	compilers := cxx.Compilers(t)
	dir := t.TempDir()
	copyTree(t, filepath.Join(expected, "cpp"), dir)
	copyTree(t, filepath.Join(expected, "data"), filepath.Join(dir, "data"))
	main, err := os.ReadFile(filepath.Join(cppCompileDir, binaryMain))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, binaryMain), main, filePerm); err != nil {
		t.Fatal(err)
	}
	for _, cc := range compilers {
		for i, mode := range cxx.Modes {
			out := runBinaryDriver(t, cc, mode, i, dir)
			if !strings.HasSuffix(out, binaryDriverOK) {
				t.Errorf("%s %v: driver output:\n%s", filepath.Base(cc), mode, out)
			}
		}
	}
}

// runBinaryDriver compiles binaryDriverSources in dir with cc, once per exception mode, and runs the
// binary on dir/data, returning its standard output.
func runBinaryDriver(t *testing.T, cc string, mode []string, n int, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "binary-"+filepath.Base(cc)+"-"+string(rune('a'+n)))
	args := append(append(binaryDriverFlags(), mode...), "-I", dir, "-o", bin)
	for _, s := range binaryDriverSources {
		args = append(args, filepath.Join(dir, filepath.FromSlash(s)))
	}
	if out, err := cxx.Compile(exec.Command(cc, args...)); err != nil {
		t.Fatalf("%s: %v\n%s", filepath.Base(cc), err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	run := exec.CommandContext(ctx, bin, filepath.Join(dir, "data"))
	run.Stdout, run.Stderr = &stdout, &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("%s: run: %v\n%s%s", filepath.Base(cc), err, stdout.String(), stderr.String())
	}
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n")
}
