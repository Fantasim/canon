package cc_test

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	quietDriver  = "#include <unistd.h>\nint main(void) {\n\tstatic const char s[] = \"ok\\n\";\n\treturn write(1, s, sizeof s - 1) < 0;\n}\n"
	mallocDriver = "#include <stdlib.h>\n#include <unistd.h>\nint main(void) {\n\tvolatile char *p = malloc(8);\n\tp[0] = 'a';\n\treturn write(1, \"ok\", 2) < 0;\n}\n"
	brokenDriver = "int main(void) { return undeclared_name; }\n"
	okOutput     = "ok\n"
	driverName   = "driver.c"
)

// DECISIONS 728, CODEGEN.md §8a.11 CT-09: a driver linked with aborting allocators runs to the end when it never allocates, and dies of SIGABRT when it calls malloc.
func TestNoAlloc(t *testing.T) {
	row := hostedRows(t)[0]
	dir := t.TempDir()
	write(t, dir, driverName, quietDriver)
	out, err := cc.NoAlloc(t, dir, row, driverName)
	if err != nil || out != okOutput {
		t.Errorf("no allocation: output %q, error %v", out, err)
	}
	dir = t.TempDir()
	write(t, dir, driverName, mallocDriver)
	if _, err := cc.NoAlloc(t, dir, row, driverName); !aborted(err) {
		t.Errorf("malloc: error %v, want death by SIGABRT", err)
	}
}

// aborted reports whether err is a process killed by SIGABRT.
func aborted(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGABRT
}

// DECISIONS 740: a build that fails is the sentinel ErrBuild, not a failed run.
func TestNoAllocBuildFails(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, driverName, brokenDriver)
	_, err := cc.NoAlloc(t, dir, hostedRows(t)[0], driverName)
	if !errors.Is(err, cc.ErrBuild) {
		t.Errorf("error %v, want ErrBuild", err)
	}
}
