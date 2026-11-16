package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/project"
)

// writeTo runs the command with args into a fresh directory and returns it.
func writeTo(t *testing.T, args ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "p")
	var stderr bytes.Buffer
	if code := run(append(args, "-out", dir), &stderr); code != exitOK {
		t.Fatalf("run %v: exit %d: %s", args, code, stderr.String())
	}
	return dir
}

// source is the written package file.
func source(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(canonFile)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ADR-0027 §13.4(b): the same flags write byte-identical files; another seed writes other calls.
func TestSameFlagsSameBytes(t *testing.T) {
	for _, recv := range []string{"0", "7"} {
		a := writeTo(t, "-n", "300", "-recv", recv)
		b := writeTo(t, "-n", "300", "-recv", recv)
		for _, rel := range []string{project.FileName, canonFile, goModFile} {
			x, errX := os.ReadFile(filepath.Join(a, filepath.FromSlash(rel)))
			y, errY := os.ReadFile(filepath.Join(b, filepath.FromSlash(rel)))
			if errX != nil || errY != nil || !bytes.Equal(x, y) {
				t.Errorf("-recv %s: %s differs between two runs (%v, %v)", recv, rel, errX, errY)
			}
		}
		if other := writeTo(t, "-n", "300", "-recv", recv, "-seed", "2"); source(t, a) == source(t, other) {
			t.Errorf("-recv %s: seeds 1 and 2 wrote the same package", recv)
		}
	}
}

// ADR-0027 §13.4(b): -n 5000 -recv 0 is 5,000 captured calls of one free function, 250 to a block.
func TestFreeFunctionCalls(t *testing.T) {
	src := source(t, writeTo(t, "-n", "5000", "-recv", "0"))
	if got := strings.Count(src, "  expect price("); got != 5000 {
		t.Errorf("%d captured calls, want 5000", got)
	}
	if got, want := strings.Count(src, "\ntest \""), 5000/callsPerBlock; got != want {
		t.Errorf("%d test blocks, want %d", got, want)
	}
	if strings.Contains(src, "record Item") {
		t.Error("a free function probe declares a record")
	}
}

// ADR-0027 §13.4(b): -recv 200 is the same 5,000 calls of one method over 200 receivers, 25 each.
func TestMethodCallsOverReceivers(t *testing.T) {
	src := source(t, writeTo(t, "-n", "5000", "-recv", "200"))
	if got := strings.Count(src, "  expect r.price("); got != 5000 {
		t.Errorf("%d captured calls, want 5000", got)
	}
	if got := strings.Count(src, "  let r: Item = "); got != 200 {
		t.Errorf("%d receivers, want 200", got)
	}
	for i, block := range strings.Split(src, "\ntest \"")[1:] {
		if got := strings.Count(block, "  expect "); got != 25 {
			t.Fatalf("receiver block %d holds %d calls, want 25", i, got)
		}
	}
}

// ADR-0027 §13.4(b): every captured value is what the probed function returns.
func TestCapturedValuesAreThePricesOfTheCalls(t *testing.T) {
	p := newProbe(defaultSeed, 400, 8)
	for i, c := range p.calls {
		if want := price(p.heals[c.recv], c.a, c.b); c.want != want {
			t.Fatalf("call %d: captured %d, want %d", i, c.want, want)
		}
		line := fmt.Sprintf(expectMethFmt, c.a, c.b, c.want)
		if !strings.Contains(string(canonSource(p)), line) {
			t.Fatalf("call %d: %q is not in the source", i, line)
		}
	}
}

// ADR-0027 §13.4(b), DECISIONS 542: the arguments are mostly distinct, so the cap has values to choose.
func TestArgumentsAreMostlyDistinct(t *testing.T) {
	seen := map[int64]bool{}
	for _, c := range newProbe(defaultSeed, 5000, 0).calls {
		seen[c.a] = true
	}
	if len(seen) < 4000 {
		t.Errorf("%d distinct values of a in 5000 calls", len(seen))
	}
}

// ADR-0027 §13.4(b): flag errors exit 2 and write nothing; a non-empty -out is refused.
func TestFlagErrors(t *testing.T) {
	dirty := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirty, "x"), nil, filePerm); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no out", []string{"-n", "5"}, errNoOut.Error()},
		{"zero n", []string{"-n", "0", "-out", "x"}, errBadN.Error()},
		{"recv past n", []string{"-n", "5", "-recv", "6", "-out", "x"}, errBadRecv.Error()},
		{"negative recv", []string{"-n", "5", "-recv", "-1", "-out", "x"}, errBadRecv.Error()},
		{"extra argument", []string{"-out", "x", "extra"}, errArgs.Error()},
		{"dirty out", []string{"-out", dirty}, errOutDirty.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if code := run(tt.args, &stderr); code != exitUsage || !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("exit %d, stderr %q; want exit %d and %q", code, stderr.String(), exitUsage, tt.want)
			}
		})
	}
}
