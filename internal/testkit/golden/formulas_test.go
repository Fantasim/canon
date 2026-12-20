package golden

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The legacy driver of examples/features/formulas and the flags it builds with (ADR-0027 §13.2).
const (
	formulasLegacyDir  = "legacy"
	formulasDriver     = "capture.cpp"
	formulasCaptured   = "captured.canon"
	formulasDriverBin  = "capture"
	formulasStdFlag    = "-std=c++17"
	formulasOptFlag    = "-O2"
	formulasContractOf = "-ffp-contract=off"
	crlf               = "\r\n"
	lf                 = "\n"
)

// formulasDir is examples/features/formulas.
var formulasDir = filepath.Join(examplesDir, "features", "formulas")

// TestFormulasCapturedFromLegacy: captured.canon is what capture.cpp prints at -O2 -ffp-contract=off with every compiler (ADR-0027 §13.2).
func TestFormulasCapturedFromLegacy(t *testing.T) {
	compilers := cxx.Compilers(t)
	legacy := filepath.Join(formulasDir, formulasLegacyDir)
	path := filepath.Join(formulasDir, formulasCaptured)
	for i, cc := range compilers {
		got := runCapture(t, cc, legacy)
		if *update && i == 0 {
			if err := os.WriteFile(path, got, filePerm); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: %s differs from what %s prints (run -update)\n%s", filepath.Base(cc), formulasCaptured, formulasDriver, firstDifference(want, got))
		}
	}
}

// ADR-0027 §13.2: the capture program's output compares equal to the committed file whatever line ends its platform's stdout writes.
func TestUnixLines(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"windows", "a\r\nb\r\n", "a\nb\n"},
		{"unix", "a\nb\n", "a\nb\n"},
		{"lone CR kept", "a\rb\r\n", "a\rb\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := string(unixLines([]byte(c.in))); got != c.want {
				t.Errorf("unixLines(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// runCapture builds legacy/capture.cpp with cc in a temporary directory and returns its output.
func runCapture(t *testing.T, cc, legacy string) []byte {
	t.Helper()
	bin := filepath.Join(t.TempDir(), formulasDriverBin)
	args := []string{formulasStdFlag, formulasOptFlag, formulasContractOf, includeFlag, legacy, outputFlag, bin, filepath.Join(legacy, formulasDriver)}
	if out, err := cxx.Compile(exec.Command(cc, args...)); err != nil {
		t.Fatalf("%s: build: %v\n%s", filepath.Base(cc), err, out)
	}
	out, err := cxx.Output(exec.Command(bin))
	if err != nil {
		t.Fatalf("%s: run: %v", filepath.Base(cc), err)
	}
	if runtime.GOOS == windowsGOOS {
		out = unixLines(out)
	}
	return out
}

// unixLines is out with every "\r\n" a "\n": the Windows C runtime's text-mode stdout ends lines "\r\n", every other platform and the committed files "\n".
func unixLines(out []byte) []byte {
	return bytes.ReplaceAll(out, []byte(crlf), []byte(lf))
}

// firstDifference names the first line where want and got differ.
func firstDifference(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := range min(len(w), len(g)) {
		if w[i] != g[i] {
			return fmt.Sprintf("line %d\nwant: %s\ngot:  %s", i+1, w[i], g[i])
		}
	}
	return fmt.Sprintf("one output is a prefix of the other: %d lines against %d", len(w), len(g))
}
