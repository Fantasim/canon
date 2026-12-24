package cxx

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	sums "github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// Compilers finds every compiler on PATH, plus a clang++ -stdlib=libc++ row wherever libc++ is
// installed (meta/state.md: MSVC unverifiable here; DetectMSVC and MSVCCompileArgs cover it),
// or gates the test.
func Compilers(t *testing.T) []string {
	t.Helper()
	found := lookupCompilers(t)
	if len(found) == 0 {
		gate(t, noCompilerMsg)
	}
	return found
}

// Toolchain finds every compiler on PATH (as Compilers does) and the nlohmann/json include
// directory reachable from the working directory, or gates the test on whichever piece is
// missing.
func Toolchain(t *testing.T) (found []string, include string) {
	t.Helper()
	found = lookupCompilers(t)
	if len(found) == 0 {
		gate(t, noCompilerMsg)
	}
	if dir, ok := findNlohmann(); ok {
		return found, dir
	}
	gate(t, noNlohmannMsg)
	return nil, ""
}

// lookupCompilers is every compilerNames entry found on PATH that passes its probe, with clang++'s
// libc++ row (libcxxRow) right after plain clang++ when it applies.
func lookupCompilers(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, rows := range candidateRows(t) {
		found = append(found, usableRows(t, rows, config.RequireCxx())...)
	}
	return found
}

// candidateRows is every compilerNames entry found on PATH, with its libc++ row: one group per compiler, unprobed.
func candidateRows(t *testing.T) (groups [][]string) {
	t.Helper()
	_ = sums.Compilers()
	for _, c := range compilerNames {
		p, err := exec.LookPath(c)
		if err != nil {
			continue
		}
		rows := []string{p}
		if c == clangxx {
			rows = append(rows, libcxxRow(t, p)...)
		}
		groups = append(groups, rows)
	}
	return groups
}

// reporter is the part of testing.T that usableRows uses, so a test can stand in for it.
type reporter interface {
	Helper()
	Log(args ...any)
	Fatal(args ...any)
}

// usableRows is filterRows with the policy (DECISIONS 718): a dropped row is logged, or fails the test when require.
func usableRows(r reporter, rows []string, require bool) []string {
	r.Helper()
	kept, failures, notes := filterRows(rows)
	for _, msg := range notes {
		r.Log(msg)
	}
	for _, msg := range failures {
		if require {
			r.Fatal(msg)
		}
		r.Log(msg)
	}
	return kept
}

// gate skips the test on msg, or fails it when config.RequireCxx is set.
func gate(t *testing.T, msg string) {
	t.Helper()
	if config.RequireCxx() {
		t.Fatal(msg)
	}
	t.Skip(msg)
}

// FindNlohmann is Toolchain's nlohmann/json.hpp lookup alone, for a caller that needs the
// include directory without also needing a g++ or clang++ on PATH (testkit/golden's MSVC check).
func FindNlohmann() (string, bool) { return findNlohmann() }

// findNlohmann is the include directory holding nlohmann/json.hpp: config.NlohmannInclude's
// override (Windows CI, where no system path holds it) when set, else the vendored copy at
// every depth up to maxParentDirs, else a system install.
func findNlohmann() (string, bool) {
	if dir, ok := config.NlohmannInclude(); ok {
		return hasNlohmann(dir)
	}
	up := ""
	for i := 0; i <= maxParentDirs; i++ {
		if abs, ok := hasNlohmann(filepath.Join(up, "Source", "External")); ok {
			return abs, true
		}
		up = filepath.Join(up, "..")
	}
	for _, dir := range systemIncludeDirs {
		if abs, ok := hasNlohmann(dir); ok {
			return abs, true
		}
	}
	return "", false
}

// hasNlohmann reports whether dir/nlohmann/json.hpp exists, returning dir's absolute form.
func hasNlohmann(dir string) (string, bool) {
	if _, err := os.Stat(filepath.Join(dir, "nlohmann", "json.hpp")); err != nil {
		return "", false
	}
	abs, err := filepath.Abs(dir)
	return abs, err == nil
}
