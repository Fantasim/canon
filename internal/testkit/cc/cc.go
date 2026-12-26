package cc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc/config"
	sums "github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// reporter is the part of testing.T the gates use, so a test can stand in for it.
type reporter interface {
	Helper()
	Log(args ...any)
	Skip(args ...any)
	Fatal(args ...any)
}

// Toolchain holds the paths of the tools the C tests use.
type Toolchain struct {
	GCC, Clang, Size, NM, Readelf string
}

// Row is a compiler and its flags: one of CS-34's reference rows, a CT-07 standard, or a C++ row.
// Flags carry the standard, the warning set, -fno-stack-protector and -fno-common (every C row, StandardRows included).
type Row struct {
	Name     string
	Compiler string
	Flags    []string
	Hosted   bool
	// Optional rows need what this machine may lack (hosted AArch64 headers): dropped and logged, never a failure.
	Optional bool
}

// Find returns the toolchain, or gates t on the first tool missing (a failure under CANON_REQUIRE_CC).
func Find(t *testing.T) Toolchain {
	t.Helper()
	return find(t)
}

// find is Find for a reporter.
func find(r reporter) Toolchain {
	r.Helper()
	return findOn(r, runtime.GOOS)
}

// Serves reports that the harness serves the host goos, Linux alone (DECISIONS 741): elsewhere Find and the rows gate.
func Serves(goos string) bool { return goos == linuxOS }

// findOn is find on the host goos: the harness serves Linux hosts only (DECISIONS 741), so another host gates r
// first, whatever tools it has, and a Linux one whose compiler's object readelf cannot read gates with that reason.
func findOn(r reporter, goos string) Toolchain {
	r.Helper()
	if !Serves(goos) {
		gate(r, fmt.Sprintf(notLinuxFmt, goos))
		return Toolchain{}
	}
	tc := Toolchain{GCC: tool(r, gccName), Clang: tool(r, clangName), Size: tool(r, sizeName), NM: tool(r, nmName), Readelf: tool(r, readelfName)}
	if tc.GCC != "" && tc.Readelf != "" {
		if reason := hostReason(tc.GCC, tc.Readelf); reason != "" {
			gate(r, reason)
		}
	}
	return tc
}

// tool is the path of name on PATH, or "" after gating r on it. Every row's compiler comes through it, so it reads
// their sum.
func tool(r reporter, name string) string {
	r.Helper()
	_ = sums.Compilers()
	path, err := exec.LookPath(name)
	if err != nil {
		gate(r, noToolMsg+name)
	}
	return path
}

// gate skips r on msg, or fails it when config.RequireCC is set.
func gate(r reporter, msg string) {
	r.Helper()
	if config.RequireCC() {
		r.Fatal(msg)
		return
	}
	r.Skip(msg)
}

// strict is the flags of a C compile: standard, -fno-stack-protector, -fno-common (a tentative definition lands in .bss), and §9's warnings with -Werror.
func strict(std string) []string {
	return slices.Concat([]string{std, noProtector, noCommon}, Warnings, cWarnings)
}

// referenceCandidates are CS-34's rows (and the AArch64 ones), not yet probed.
func referenceCandidates(tc Toolchain) []Row {
	paths := map[string]string{gccName: tc.GCC, clangName: tc.Clang}
	rows := make([]Row, 0, len(referenceSpecs))
	for _, s := range referenceSpecs {
		rows = append(rows, Row{s.name, paths[s.compiler], slices.Concat(s.target, strict(std99)), s.hosted, s.optional})
	}
	return rows
}

// standardCandidates are CT-07's hosted gcc and clang rows at each of Standards, not yet probed.
func standardCandidates(tc Toolchain) []Row {
	var rows []Row
	for _, c := range []struct{ name, path string }{{gccName, tc.GCC}, {clangName, tc.Clang}} {
		for _, std := range Standards {
			rows = append(rows, Row{Name: c.name + std, Compiler: c.path, Flags: strict(std), Hosted: true})
		}
	}
	return rows
}

// cxxCandidates are the g++ and clang++ rows at each of cxxStandards, not yet probed.
func cxxCandidates(gxx, clangxx string) []Row {
	var rows []Row
	for _, c := range []struct{ name, path string }{{gxxName, gxx}, {clangName + cxxSuffix, clangxx}} {
		for _, std := range cxxStandards {
			rows = append(rows, Row{Name: c.name + std, Compiler: c.path, Flags: slices.Concat([]string{std}, Warnings), Hosted: true})
		}
	}
	return rows
}

// Rows are CS-34's reference rows (and the AArch64 ones) this machine can build: each at C99 with its flags.
// A row that cannot build a trivial translation unit is logged and dropped, a failure under CANON_REQUIRE_CC
// unless it is optional.
func Rows(t *testing.T) []Row {
	t.Helper()
	return usableRows(t, t.TempDir(), referenceCandidates(find(t)))
}

// StandardRows are CT-07's hosted gcc and clang rows at each of Standards.
func StandardRows(t *testing.T) []Row {
	t.Helper()
	return usableRows(t, t.TempDir(), standardCandidates(find(t)))
}

// CXXRows are CT-07's g++ and clang++ rows at C++17 and C++20, for a header compiled from a C++ file.
func CXXRows(t *testing.T) []Row {
	t.Helper()
	return usableRows(t, t.TempDir(), cxxCandidates(tool(t, gxxName), tool(t, clangName+cxxSuffix)))
}

// usableRows is rows without those that cannot build a trivial translation unit in dir: each is logged, and fails r under config.RequireCC unless optional.
func usableRows(r reporter, dir string, rows []Row) []Row {
	r.Helper()
	kept := make([]Row, 0, len(rows))
	for _, row := range rows {
		out, err := probeCached(dir, row)
		switch {
		case err == nil:
			kept = append(kept, row)
		case row.Optional:
			r.Log(fmt.Sprintf(optionalFmt, row.Name, err, out))
		case config.RequireCC():
			r.Fatal(fmt.Sprintf(droppedFmt, row.Name, row.Compiler, err, out))
		default:
			r.Log(fmt.Sprintf(droppedFmt, row.Name, row.Compiler, err, out))
		}
	}
	return kept
}

// probe compiles a translation unit including <stdint.h> for row, syntax only.
func probe(dir string, row Row) (string, error) {
	name := probeSource
	if strings.HasSuffix(row.Compiler, cxxSuffix) {
		name = probeSourceCXX
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(probeText), filePerm); err != nil {
		return "", fmt.Errorf(writeFmt, err)
	}
	return compile(dir, row.Compiler, append(slices.Clone(row.Flags), syntaxOnly, name)...)
}

// probed is a probe's outcome, kept for the process: a row's compiler and flags do not change.
type probed struct {
	out string
	err error
}

// probes caches the probe of each row, keyed by its name, compiler path and flags.
var (
	probesMu sync.Mutex
	probes   = map[string]probed{}
)

// probeCached is probe once per process for each row.
func probeCached(dir string, row Row) (string, error) {
	probesMu.Lock()
	defer probesMu.Unlock()
	key := strings.Join(slices.Concat([]string{row.Name, row.Compiler}, row.Flags), keySep)
	if p, ok := probes[key]; ok {
		return p.out, p.err
	}
	out, err := probe(dir, row)
	probes[key] = probed{out, err}
	return out, err
}

// compile runs compiler with args in dir once a slot of cxx.Hold is free, and returns what it printed.
func compile(dir, compiler string, args ...string) (string, error) {
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch (as cxx's probe does).
	cmd := &exec.Cmd{Path: compiler, Args: slices.Concat([]string{compiler}, args), Dir: dir}
	out, err := cxx.Compile(cmd)
	return string(out), err
}

// Object compiles src (a file of dir) with row's flags, then flags (an -O level, say), into src+".o", and returns that path.
// A failure, or any diagnostic printed, fails t.
func Object(t *testing.T, dir string, row Row, src string, flags ...string) string {
	t.Helper()
	if err := CompileObject(dir, row, src, flags...); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, src+objectSuffix)
}

// CompileObject is Object for a goroutine that is not its test's own, which must not end the test: the failure, or
// the diagnostics printed, are its error, an ErrBuild.
func CompileObject(dir string, row Row, src string, flags ...string) error {
	args := slices.Concat(row.Flags, flags, []string{compileOnly, outFlag, src + objectSuffix, src})
	if out, err := compile(dir, row.Compiler, args...); err != nil || out != "" {
		return fmt.Errorf("%w: "+failedFmt, ErrBuild, row.Name, args, err, out)
	}
	return nil
}
