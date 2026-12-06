package binwire_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/types"
)

// childEnv marks the test binary run by TestDeterminism as its child.
const childEnv = "CANON_BINWIRE_DETERMINISM_CHILD"

// BINARY.md §2 (BIN-01): each example and vector value encodes to the same bytes twice in one process and in two fresh processes, one with GOMAXPROCS=1 and one with 8.
func TestDeterminism(t *testing.T) {
	var outs []string
	for _, procs := range []string{"1", "8"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDeterminismChild$", "-test.count=1", "-test.v")
		cmd.Env = append(os.Environ(), childEnv+"=1", "GOMAXPROCS="+procs)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("GOMAXPROCS=%s: %v\n%s", procs, err, out)
		}
		outs = append(outs, digestLines(string(out)))
	}
	if outs[0] == "" || outs[0] != outs[1] {
		t.Errorf("GOMAXPROCS=1:\n%s\nGOMAXPROCS=8:\n%s", outs[0], outs[1])
	}
	if in := digests(t); in != outs[0] {
		t.Errorf("in process:\n%s\nchild:\n%s", in, outs[0])
	}
}

// TestDeterminismChild prints each value's digest, encoded twice; it does nothing outside TestDeterminism's child.
func TestDeterminismChild(t *testing.T) {
	if os.Getenv(childEnv) == "" {
		return
	}
	fmt.Print(digests(t))
}

// digests is one line per example and vector value: its name and its file's SHA-256, the same on a second encoding.
func digests(t *testing.T) string {
	t.Helper()
	values := exampleValues(t)
	for _, p := range analyze(t, vectorsDir, nil) {
		for _, v := range p.Values {
			values = append(values, exampleValue{p, v})
		}
	}
	var b strings.Builder
	for _, ev := range values {
		first, err := binwire.Encode(inputOf(t, ev.p, ev.v))
		again, againErr := binwire.Encode(inputOf(t, ev.p, ev.v))
		if fmt.Sprint(err) != fmt.Sprint(againErr) || string(first) != string(again) {
			t.Errorf("%s.%s: two encodings differ", ev.p.Name, ev.v.Name)
		}
		fmt.Fprintf(&b, "digest %s.%s %x %v\n", ev.p.Name, ev.v.Name, sha256.Sum256(first), err)
	}
	return b.String()
}

// digestLines are the digest lines of a child's output.
func digestLines(out string) string {
	var b strings.Builder
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "digest ") {
			b.WriteString(line)
		}
	}
	return b.String()
}

// BINARY.md §2 (BIN-01): encodings running at once, sharing the plan cache, give each vector its golden bytes.
func TestConcurrentEncode(t *testing.T) {
	pkgs := analyze(t, vectorsDir, nil)
	var wg sync.WaitGroup
	errs := make(chan string, len(vectors)*concurrentRounds)
	for range concurrentRounds {
		for _, vc := range vectors {
			p, v := valueIn(t, pkgs, vc.pkg, vc.name)
			in := inputOf(t, p, v)
			want, err := os.ReadFile(filepath.Join(vectorsDir, vc.pkg+"."+vc.name+types.BinaryDataExt))
			if err != nil {
				t.Fatal(err)
			}
			wg.Go(func() {
				if got, err := binwire.Encode(in); err != nil || !bytes.Equal(got, want) {
					errs <- fmt.Sprintf("%s.%s: %v", vc.pkg, vc.name, err)
				}
			})
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// concurrentRounds is how many times TestConcurrentEncode encodes each vector at once.
const concurrentRounds = 4
