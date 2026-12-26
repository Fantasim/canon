package cruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The driver of the binary runtime's tests, one process for many cases, and how a case is written to it.
const (
	binHeaderFile = "canon_c_bin.h"
	binSourceFile = "canon_c_bin.c"
	binMain       = "bin_main.c"
	binRows       = "bin_rows.h"
	binDirPattern = "canon-c-bin-*"
	tab           = "\t"
	crcSmallFlag  = "-DCANON_BIN_CRC_SMALL"
	noTextFlag    = "-DCANON_BIN_NO_TEXT"
	wrapFlag      = "-fsanitize=unsigned-integer-overflow"
	caseFmt       = "case %d %.200q: %.400q, want %.400q"
	countFmt      = "%d lines printed for %d cases"
)

// binCase is one line of the driver's input, without its line break, and the line it prints.
type binCase struct{ in, want string }

// binBuild is one build of the driver, compiled once for the process's tests: every one runs under AddressSanitizer and UBSan.
type binBuild struct {
	name string
	exe  func() (string, error)
}

// binBuilds are the driver by gcc with slicing-by-8 and by clang with the nibble table, which traps on unsigned overflow too: no sum or product of the runtime wraps. noTextBuild is it without texts.
var (
	binBuilds = []binBuild{
		{"gcc, slicing-by-8", onceBuilt(gccName)},
		{"clang, CANON_BIN_CRC_SMALL", onceBuilt(clangName, crcSmallFlag, wrapFlag)},
	}
	noTextBuild = binBuild{"gcc, CANON_BIN_NO_TEXT", onceBuilt(gccName, noTextFlag)}
	// binDirs are the directories the builds left, which TestMain removes.
	binDirs   []string
	binDirsMu sync.Mutex
)

// TestMain runs the tests, then removes the drivers they shared.
func TestMain(m *testing.M) {
	m.Run()
	for _, dir := range binDirs {
		_ = os.RemoveAll(dir)
	}
}

// onceBuilt is the driver compiled by compiler with flags on its first call: C99 under §9's warnings, sanitized (CBR-13, ADR-0031 §5.4).
func onceBuilt(compiler string, flags ...string) func() (string, error) {
	return sync.OnceValues(func() (string, error) {
		dir, err := os.MkdirTemp("", binDirPattern)
		if err != nil {
			return "", err
		}
		binDirsMu.Lock()
		binDirs = append(binDirs, dir)
		binDirsMu.Unlock()
		if err := writeBinSources(dir); err != nil {
			return "", err
		}
		exe := strings.TrimSuffix(binMain, filepath.Ext(binMain))
		args := slices.Concat([]string{std99}, cStrict(), []string{optO1, sanitize, noRecover}, flags, []string{outFlag, exe, binMain})
		if out, err := cc(dir, compiler, args...); err != nil || out != "" {
			return "", fmt.Errorf(failedFmt, compiler, strings.Join(args, space), err, out)
		}
		return filepath.Join(dir, exe), nil
	})
}

// writeBinSources writes the runtime as written and the driver's sources in dir.
func writeBinSources(dir string) error {
	files := map[string]string{headerFile: Header, binHeaderFile: BinHeader, binSourceFile: BinSource}
	for _, name := range []string{binMain, binRows} {
		data, err := os.ReadFile(filepath.Join(sourceDir, name))
		if err != nil {
			return err
		}
		files[name] = string(data)
	}
	for name, text := range files { //canon:unordered each file is written alone
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), filePerm); err != nil {
			return err
		}
	}
	return nil
}

// refusalLine is the driver's line of a refusal: its offset, then its text, or its variant where the runtime holds no text for it.
func refusalLine(at int64, text string) string { return fmt.Sprintf(lineFmt, at, text) }

// runBinCases runs every case through each build of the driver, one process a build.
func runBinCases(t *testing.T, cases []binCase) {
	t.Helper()
	for _, b := range binBuilds {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			b.check(t, cases)
		})
	}
}

// program is b's executable, once tool has said that this host has its compilers and is one the tests serve.
func (b binBuild) program(t *testing.T) string {
	t.Helper()
	tool(t, gccName)
	tool(t, clangName)
	exe, err := b.exe()
	if err != nil {
		t.Fatalf("%s: %v", b.name, err)
	}
	return exe
}

// check runs the cases through b in one process and compares each line it prints, reporting at most reportedMost.
func (b binBuild) check(t *testing.T, cases []binCase) {
	t.Helper()
	exe := b.program(t)
	if len(cases) == 0 {
		t.Fatal("no case")
	}
	var in strings.Builder
	for _, c := range cases {
		in.WriteString(c.in + newline)
	}
	got := strings.Split(strings.TrimSuffix(run(t, filepath.Dir(exe), exe, in.String()), newline), newline)
	if len(got) != len(cases) {
		t.Errorf(countFmt, len(got), len(cases))
	}
	bad := 0
	for i := range min(len(got), len(cases)) {
		if got[i] != cases[i].want {
			if bad++; bad <= reportedMost {
				t.Errorf(caseFmt, i, cases[i].in, got[i], cases[i].want)
			}
		}
	}
	if bad > reportedMost {
		t.Errorf("%d mismatched lines of %d", bad, len(cases))
	}
}
