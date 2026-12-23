package cxx_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// CODEGEN.md §8a.9, §8a.11 CT-14: a program run beside the harness still ends by SIGABRT, with no crash handler started on it.
func TestTrapSkipsTheCrashHandler(t *testing.T) {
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
	if lim.Cur == 0 && lim.Max != 0 {
		t.Error("the core limit is 0: Linux gives each trap of a test to the host's crash handler and waits for it")
	}
	var exit *exec.ExitError
	if err := exec.Command(filepath.Join(dir, "trap")).Run(); !errors.As(err, &exit) {
		t.Fatalf("the program ended %v, want a signal", err)
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGABRT {
		t.Errorf("the program ended %v, want SIGABRT", exit)
	} else if lim.Cur == 1 && status.CoreDump() {
		t.Error("a crash handler took the program's core under a core limit of 1 byte")
	}
}
