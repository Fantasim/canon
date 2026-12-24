package cxx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	sums "github.com/fantasim/canonlang/internal/testkit/config"
)

// libcxxProbeMain reports which standard library it was built against, so the test proves the
// libc++ row actually links against libc++ and not merely that it compiles.
const libcxxProbeMain = `#include <cstdio>
int main() {
#ifdef _LIBCPP_VERSION
	printf("libc++\n");
#else
	printf("other\n");
#endif
	return 0;
}
`

// TestShellQuote proves shellQuote's output round-trips through a POSIX shell back to the
// original string, including one holding a single quote: the wrapper script libcxxWrapper
// writes depends on it to carry clang++'s own path unchanged (GOAL 1, libcxx.go).
func TestShellQuote(t *testing.T) {
	const posixShell = "/bin/sh"
	if _, err := os.Stat(posixShell); err != nil {
		t.Skip("no POSIX shell here (Windows): the libc++ wrapper is written only where one is")
	}
	_ = sums.Shells()
	cases := []string{"/usr/bin/clang++", "/opt/llvm 21/bin/clang++", "it's/clang++"}
	for _, in := range cases {
		script := "printf '%s' " + shellQuote(in)
		out, err := exec.Command(posixShell, "-c", script).Output()
		if err != nil {
			t.Fatalf("shellQuote(%q): %v", in, err)
		}
		if got := string(out); got != in {
			t.Errorf("shellQuote(%q) round trip = %q, want %q", in, got, in)
		}
	}
}

// TestLibcxxRowBuildsAgainstLibcxx proves Compilers' clang++ -stdlib=libc++ row actually links
// against libc++, or skips cleanly where none is installed.
func TestLibcxxRowBuildsAgainstLibcxx(t *testing.T) {
	wrapper := findLibcxxRow(t, Compilers(t))
	if wrapper == "" {
		t.Skip("no clang++ -stdlib=libc++ row (libc++ not installed here)")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.cpp")
	if err := os.WriteFile(src, []byte(libcxxProbeMain), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "probe")
	args := append(append([]string(nil), Flags...), "-o", bin, src)
	if out, err := exec.Command(wrapper, args...).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	var stdout bytes.Buffer
	run := exec.Command(bin)
	run.Stdout = &stdout
	if err := run.Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got, want := stdout.String(), "libc++\n"; got != want {
		t.Errorf("probe printed %q, want %q", got, want)
	}
}

// findLibcxxRow is the wrapperName entry of compilers, or "" when there is none.
func findLibcxxRow(t *testing.T, compilers []string) string {
	t.Helper()
	for _, cc := range compilers {
		if filepath.Base(cc) == wrapperName {
			return cc
		}
	}
	return ""
}

const (
	// wrapperWriters is how many goroutines write the wrapper at once.
	wrapperWriters = 64
	// wrapperRounds is how many times the race is repeated in fresh directories.
	wrapperRounds = 20
)

// TestLibcxxWrapperConcurrentWriters proves writers sharing one TMPDIR never fail or tear (DOCTRINE §5).
func TestLibcxxWrapperConcurrentWriters(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("the libc++ wrapper is a #!/bin/sh script, written only where a POSIX shell is; Windows holds the file open")
	}
	for round := 0; round < wrapperRounds; round++ {
		t.Setenv("TMPDIR", t.TempDir())
		var wg sync.WaitGroup
		errs := make(chan error, wrapperWriters)
		for i := 0; i < wrapperWriters; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				path, err := libcxxWrapper("/usr/bin/clang++")
				if err != nil {
					errs <- err
					return
				}
				got, err := os.ReadFile(path)
				if err == nil && !bytes.HasPrefix(got, []byte(wrapperShebang)) {
					err = os.ErrInvalid
				}
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
	}
}
