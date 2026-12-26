package cxx_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	sums "github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// coreLimit, set in a child, is the soft core limit it starts under.
const coreLimit = "CANON_CXX_CORE_LIMIT"

// CODEGEN.md §8a.9, §8a.11 CT-14: whatever core limit the tests start under, a program run beside the harness still ends by SIGABRT, with no crash handler started on it.
func TestTrapSkipsTheCrashHandler(t *testing.T) {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil {
		t.Fatal(err)
	}
	if soft, err := strconv.ParseUint(os.Getenv(coreLimit), 10, 64); err == nil {
		lim.Cur = soft
		if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &lim); err != nil {
			t.Fatal(err)
		}
		trapQuietly(t, lim.Max)
		return
	}
	// The children compile: go test keeps this result by what this process reads, run alone by -run too.
	_ = sums.Compilers()
	for _, soft := range []uint64{0, 1024, lim.Max} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTrapSkipsTheCrashHandler$")
		cmd.Env = append(os.Environ(), fmt.Sprint(coreLimit, "=", min(soft, lim.Max)))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("under a core limit of %d: %v\n%s", soft, err, out)
		}
	}
}

// trapQuietly compiles a program that aborts and runs it, under a hard core limit of hard: a hard limit of 0 forbids the one that skips the handler.
func trapQuietly(t *testing.T, hard uint64) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trap.cpp"), []byte("#include <cstdlib>\nint main() { std::abort(); }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(cxx.Compilers(t)[0], "-o", "trap", "trap.cpp")
	cmd.Dir = dir
	if out, err := cxx.Compile(cmd); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil {
		t.Fatal(err)
	}
	if lim.Cur != 1 && hard != 0 {
		t.Errorf("the core limit is %d: Linux gives each trap of a test to the host's crash handler and waits for it", lim.Cur)
	}
	var exit *exec.ExitError
	if err := exec.Command(filepath.Join(dir, "trap")).Run(); !errors.As(err, &exit) {
		t.Fatalf("the program ended %v, want a signal", err)
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGABRT {
		t.Errorf("the program ended %v, want SIGABRT", exit)
	} else if hard != 0 && status.CoreDump() {
		t.Error("a crash handler took the program's core under a core limit of 1 byte")
	}
}
