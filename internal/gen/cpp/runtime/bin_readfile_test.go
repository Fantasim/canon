package cppruntime

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// TestBinReadFileLength's sparse file, and how the driver reads a case.
const (
	readFileMain = "bin_readfile_main.cpp"
	fileMode     = "file"
	sizeMode     = "size"
	sizeLabel    = "x.cbin"
	openPrefix   = "cannot open "
	readPrefix   = "cannot read "
	sparseName   = "sparse.cbin"
	brokenName   = "broken.cbin"
	missingName  = "missing.cbin"
	vectorName   = "scalars.cbin"
	okVerdict    = "ok"
)

// binNightly runs TestBinReadFileLength, which reads a sparse file of 2^30 + 8 bytes whole (BINARY.md §6.1 step 1).
var binNightly = flag.Bool("binrt.nightly", false, "run TestBinReadFileLength: a sparse file of 2^30 + 8 bytes read through ReadFile")

// fileCase is the driver line reading path through ReadFile and ReadHead.
func fileCase(path string) string { return fileMode + fieldSep + path + newline }

// TestBinReadFileFailures proves CODEGEN.md §7.5a and BINARY.md §6.1 step 1: ReadFile's own failures are `cannot open <path>` and `cannot read <path>`, a file is kept whole, and ReadHead given a length past 2^30 and no bytes at all refuses `length` before reading a byte.
func TestBinReadFileFailures(t *testing.T) {
	dir := t.TempDir()
	vector := filepath.Join(dir, vectorName)
	v1 := specVectors(t)[1]
	if err := os.WriteFile(vector, v1, filePerm); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, missingName)
	cases := []probeCase{
		{fileCase(missing), openPrefix + missing},
		{fileCase(dir), readPrefix + dir},
		{fileCase(vector), strconv.Itoa(len(v1)) + fieldSep + okVerdict},
		{sizeMode + fieldSep + strconv.Itoa(pastMaxFile) + newline, diag.E8154.TextLength(sizeLabel, pastMaxFile)},
	}
	eachCompiler(t, readFileMain, checkedFlags(), func(t *testing.T, exe string) {
		compareOutput(t, readFileMain, exe, cases)
	})
}

// TestBinReadFileLength proves BINARY.md §6.1 step 1 (adjudication R16) for a path, nightly only: a sparse file of 2^30 + 8 bytes is refused `length` naming 1073741832, with a valid magic and a broken one alike, keeping at most 2^30 bytes.
func TestBinReadFileLength(t *testing.T) {
	if !*binNightly {
		t.Skip("nightly only: -binrt.nightly reads a sparse file of 2^30 + 8 bytes")
	}
	dir := t.TempDir()
	v1 := specVectors(t)[1]
	var cases []probeCase
	for _, c := range []struct {
		name  string
		magic []byte
	}{{sparseName, v1[:headCrcBytes]}, {brokenName, []byte(sizeLabel)}} {
		path := filepath.Join(dir, c.name)
		if err := os.WriteFile(path, c.magic, filePerm); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, pastMaxFile); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, probeCase{fileCase(path), diag.E8154.TextLength(path, pastMaxFile)})
	}
	eachCompiler(t, readFileMain, binFlags(), func(t *testing.T, exe string) {
		var in strings.Builder
		for _, c := range cases {
			in.WriteString(c.line)
		}
		got := strings.Split(strings.TrimSuffix(execute(t, exe, in.String()), newline), newline)
		for i, c := range cases {
			kept, text, _ := strings.Cut(got[min(i, len(got)-1)], fieldSep)
			if n, err := strconv.Atoi(kept); err != nil || n > maxFileBytes || text != c.want {
				t.Errorf("%s: kept %s bytes, %q; want at most %d, %q", strings.TrimSpace(c.line), kept, text, maxFileBytes, c.want)
			}
		}
	})
}
