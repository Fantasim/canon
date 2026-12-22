package cruntime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cckit "github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cc/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// What the runtime's own tests run beside internal/testkit/cc's rows (CODEGEN.md §8a.11 CT-07, §9; ADR-0030 §7.6): its host gate and CANON_REQUIRE_CC are testkit/cc's.
const (
	gccName      = "gcc"
	clangName    = "clang"
	gxxName      = "g++"
	clangxxName  = "clang++"
	nmName       = "nm"
	objdumpName  = "objdump"
	headerFile   = "canon_c.h"
	sourceDir    = "testdata"
	filePerm     = 0o644
	dirPerm      = 0o755
	outFlag      = "-o"
	compileOnly  = "-c"
	syntaxOnly   = "-fsyntax-only"
	std99        = "-std=c99"
	optO2        = "-O2"
	optOs        = "-Os"
	portableFlag = "-DCANON_C_PORTABLE_BITS"
	noProtector  = "-fno-stack-protector"
	freestanding = "-ffreestanding"
	noStdlibInc  = "-nostdlibinc"
	thumbTarget  = "--target=thumbv7em-none-eabi"
	cortexM4     = "-mcpu=cortex-m4"
	space        = " "
	useSource    = "use.c"
	objectFile   = "use.o"
	probeSource  = "probe.c"
	probeText    = "#include <stdint.h>\nint canon_probe(void);\nint canon_probe(void) { return (int)UINT8_MAX; }\n"
	missingFmt   = "%s not on PATH: the C runtime's tests need gcc, clang, g++, clang++, nm, readelf and objdump"
	noTargetFmt  = "%s cannot compile for this row (%v):\n%s"
	failedFmt    = "%s %s: %v\n%s"
)

// cOnlyWarnings are the two of §9's warnings C alone takes, beside cckit.Warnings (DECISIONS 731).
var cOnlyWarnings = []string{"-Wstrict-prototypes", "-Wmissing-prototypes"}

// cStrict is every C compile's warning set: §9's promise with -Werror.
func cStrict() []string { return append(slices.Clone(cckit.Warnings), cOnlyWarnings...) }

// tool is the path of name on PATH, on a host cckit.Find serves (Linux, ELF objects); a missing one skips t, or fails it under CANON_REQUIRE_CC.
func tool(t *testing.T, name string) string {
	t.Helper()
	cckit.Find(t)
	path, err := exec.LookPath(name)
	if err != nil {
		gateCC(t, fmt.Sprintf(missingFmt, name))
	}
	return path
}

// gateCC skips t on msg, or fails it when CANON_REQUIRE_CC is set (ADR-0030 §7.6, DECISIONS 731).
func gateCC(t *testing.T, msg string) {
	t.Helper()
	if config.RequireCC() {
		t.Fatal(msg)
	}
	t.Skip(msg)
}

// scratch is a new directory holding header as canon_c.h beside copies of the named testdata sources.
func scratch(t *testing.T, header string, sources ...string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, headerFile), header)
	for _, s := range sources {
		data, err := os.ReadFile(filepath.Join(sourceDir, s))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, s), string(data))
	}
	return dir
}

// writeFile writes text at path, its directory created, failing t on error.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), filePerm); err != nil {
		t.Fatal(err)
	}
}

// cc runs compiler with args in dir once a compile slot is free, and returns what it printed.
func cc(dir, compiler string, args ...string) (string, error) {
	cmd := exec.Command(compiler, args...)
	cmd.Dir = dir
	out, err := cxx.Compile(cmd)
	return string(out), err
}

// mustCC is cc failing t on an error or on any diagnostic printed.
func mustCC(t *testing.T, dir, compiler string, args ...string) {
	t.Helper()
	out, err := cc(dir, compiler, args...)
	if err != nil || out != "" {
		t.Fatalf(failedFmt, compiler, strings.Join(args, space), err, out)
	}
}

// targetRow gates t when compiler cannot build a translation unit including <stdint.h> with flags: a clang without the row's target (ADR-0030 §7.6).
func targetRow(t *testing.T, compiler string, flags []string) {
	t.Helper()
	if out, err := probe(t, compiler, flags); err != nil {
		gateCC(t, fmt.Sprintf(noTargetFmt, compiler, err, out))
	}
}

// probe compiles a translation unit including <stdint.h> with flags and returns what compiler printed.
func probe(t *testing.T, compiler string, flags []string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, probeSource), probeText)
	return cc(dir, compiler, append(slices.Clone(flags), syntaxOnly, probeSource)...)
}

// output runs the tool name with args in dir and returns its standard output, failing t when it fails.
func output(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	return run(t, dir, tool(t, name), "", args...)
}

// run runs exe with args in dir, stdin as its input, and returns its standard output, failing t when it fails.
func run(t *testing.T, dir, exe, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cxx.Output(cmd)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		t.Fatalf(failedFmt, exe, strings.Join(args, space), err, exit.Stderr)
	}
	if err != nil {
		t.Fatalf(failedFmt, exe, strings.Join(args, space), err, "")
	}
	return string(out)
}
