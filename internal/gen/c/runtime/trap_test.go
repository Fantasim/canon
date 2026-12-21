package cruntime

import (
	"errors"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The trap program and what its runs end with (CODEGEN.md §8a.8 CS-34, §8a.11 CT-14).
const (
	trapSource   = "trap.c"
	trapExe      = "trap"
	userTrapFlag = "-DUSER_TRAP"
	userExit     = 3
	asCxx        = "-x"
	cxxLanguage  = "c++"
	linuxOS      = "linux"
	noGNU        = "-U__GNUC__"
	noClang      = "-U__clang__"
	endedFmt     = "%s: ended %v, want %v"
)

// reFreestandingError is canon_c.h's #error for a freestanding compiler that is neither GCC nor Clang.
var reFreestandingError = regexp.MustCompile(`#error "([^"]*CANON_C_TRAP[^"]*)"`)

// trapCase is one build of trap.c: its compiler and flags, and the signal or exit status its run ends with.
type trapCase struct {
	name     string
	compiler string
	flags    []string
	signals  []syscall.Signal
	exit     int
}

// CODEGEN.md §8a.8 CS-34, §8a.9 (DECISIONS 727): a check that fails with no canon_eval traps through CANON_C_TRAP(): abort() hosted (std::abort() from C++), __builtin_trap() freestanding under GCC and Clang (SIGILL or SIGTRAP), the program's own when it defines one first; a freestanding compiler that is neither stops the compile with #error naming CANON_C_TRAP().
func TestTrap(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != linuxOS {
		t.Skip("the trap's signals are read as Linux reports them")
	}
	aborted := []syscall.Signal{syscall.SIGABRT}
	trapped := []syscall.Signal{syscall.SIGILL, syscall.SIGTRAP}
	for _, c := range []trapCase{
		{"hosted gcc", gccName, nil, aborted, 0},
		{"hosted clang", clangName, nil, aborted, 0},
		{"hosted g++", gxxName, []string{asCxx, cxxLanguage}, aborted, 0},
		{"freestanding gcc", gccName, []string{freestanding}, trapped, 0},
		{"freestanding clang", clangName, []string{freestanding}, trapped, 0},
		{"program's own, hosted", gccName, []string{userTrapFlag}, nil, userExit},
		{"program's own, freestanding", clangName, []string{userTrapFlag, freestanding}, nil, userExit},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runTrap(t, c)
		})
	}
	t.Run("neither GCC nor Clang", func(t *testing.T) {
		t.Parallel()
		dir := scratch(t, Header, trapSource)
		out, err := cc(dir, tool(t, clangName), std99, freestanding, noGNU, noClang, syntaxOnly, trapSource)
		if want := reFreestandingError.FindStringSubmatch(Header)[1]; err == nil || !strings.Contains(out, want) {
			t.Errorf("compiled (%v) without %q:\n%s", err, want, out)
		}
	})
}

// runTrap builds and runs trap.c as c says and checks how the run ends.
func runTrap(t *testing.T, c trapCase) {
	t.Helper()
	dir := scratch(t, Header, trapSource)
	args := append(slices.Clone(c.flags), optO2, outFlag, trapExe, trapSource)
	mustCC(t, dir, tool(t, c.compiler), args...)
	cmd := exec.Command("./" + trapExe)
	cmd.Dir = dir
	_, err := cxx.Combined(cmd)
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf(endedFmt, c.name, err, "a trap")
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	switch {
	case !ok:
		t.Fatalf(endedFmt, c.name, err, "a wait status")
	case c.signals != nil && !(status.Signaled() && slices.Contains(c.signals, status.Signal())):
		t.Errorf(endedFmt, c.name, err, c.signals)
	case c.signals == nil && status.ExitStatus() != c.exit:
		t.Errorf(endedFmt, c.name, err, c.exit)
	}
}
