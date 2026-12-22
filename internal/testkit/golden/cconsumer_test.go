package golden

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// CODEGEN.md §8a.10, CT-07: examples/features/c's consumer at every C standard, output in expected/consumer.txt.
func TestCExampleConsumer(t *testing.T) {
	expected, err := filepath.Abs(filepath.Join(examplesDir, "features", "c", expectedDir))
	if err != nil {
		t.Fatal(err)
	}
	outRoot := filepath.Join(expected, "c", outDir, "c")
	sources := []string{
		filepath.Join(expected, "consumer.c"),
		filepath.Join(outRoot, "shop", "c.gen.c"),
		filepath.Join(outRoot, "zoo", "zoo.gen.c"),
	}
	var first []byte
	for _, row := range cc.StandardRows(t) {
		out := runCRow(t, row, outRoot, sources)
		if first == nil {
			first = out
			compareOrUpdate(t, filepath.Join(expected, "consumer.txt"), out)
			continue
		}
		if !bytes.Equal(out, first) {
			t.Errorf("%s: %v\n%s", row.Name, errDiffers, out)
		}
	}
	if first == nil {
		t.Fatal("no C row ran")
	}
}

// runCRow builds sources with row in a temporary directory, runs the program and returns its output.
func runCRow(t *testing.T, row cc.Row, include string, sources []string) []byte {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "consumer")
	args := append(append([]string(nil), row.Flags...), "-I", include, "-o", bin)
	if out, err := cxx.Compile(exec.Command(row.Compiler, append(args, sources...)...)); err != nil || len(out) != 0 {
		t.Fatalf("%s: %v\n%s", row.Name, err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: run: %v\n%s", row.Name, err, out)
	}
	return out
}
