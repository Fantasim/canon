package cppruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// The trivial program linksWith builds, and what a lost sanitized row says.
const (
	sanitizerProbe = "sanitizer_probe.cpp"
	probeText      = "int main() { return 0; }\n"
	lostRowFormat  = "%s cannot link %v: its sanitized row does not run (DECISIONS 718)\n%s"
)

// lostRow ends t for a compiler row that cannot link its sanitizers, quoting the compiler's output.
func lostRow(t *testing.T, compiler string, flags []string, out string) {
	t.Helper()
	gateRow(t, fmt.Sprintf(lostRowFormat, name(compiler), flags, out))
}

// gateRow ends t for a row the toolchain cannot serve: a skip, a failure under CANON_REQUIRE_CXX (DECISIONS 718).
func gateRow(t *testing.T, msg string) {
	t.Helper()
	if config.RequireCxx() {
		t.Fatal(msg)
	}
	t.Skip(msg)
}

// sanitizedRow ends t where compiler cannot link cxx.SanitizerFlags, as MinGW's g++, which ships no ASan or UBSan runtime; linksWith quotes why, and where it links after all the row's own build stands.
func sanitizedRow(t *testing.T, compiler string) {
	t.Helper()
	if !cxx.SanitizersLink(compiler) {
		linksWith(t, compiler, cxx.SanitizerFlags)
	}
}

// linksWith ends t where compiler cannot link a trivial program with flags: the sanitizers cxx.SanitizersLink does not probe.
func linksWith(t *testing.T, compiler string, flags []string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, sanitizerProbe), []byte(probeText), filePerm); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, strings.TrimSuffix(sanitizerProbe, cppSuffix))
	if out, err := compile(dir, compiler, slices.Concat([]string{std17}, flags, []string{outFlag, exe, sanitizerProbe})...); err != nil {
		lostRow(t, compiler, flags, fmt.Sprintf("%v\n%s", err, out))
	}
}
