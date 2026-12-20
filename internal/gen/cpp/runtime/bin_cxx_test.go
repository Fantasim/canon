package cppruntime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The drivers of canon_runtime_bin.h and how they are built.
const (
	binHeaderFile = "canon_runtime_bin.h"
	noExceptions  = "-fno-exceptions"
	sanitizeOpt   = "-O1"
	sanitizers    = "-fsanitize=address,undefined"
	sanitizeStop  = "-fno-sanitize-recover=all"
	fieldSep      = "\t"
)

// binFlags are the flags of every driver of canon_runtime_bin.h: C++17, CODEGEN.md §9's warnings as errors, and exceptions disabled (CODEGEN.md §7.5a: it builds with exceptions disabled).
func binFlags(extra ...string) []string {
	return slices.Concat([]string{std17}, strict, []string{noExceptions}, extra)
}

// checkedFlags add the sanitizers that stop a driver at its first read out of bounds, misaligned load or undefined operation: a hostile file must make none (BINARY.md §6.6, §7).
func checkedFlags() []string { return binFlags(sanitizeOpt, sanitizers, sanitizeStop) }

// binScratch is a new directory holding canon_runtime_bin.h as written beside the named testdata sources.
func binScratch(t *testing.T, sources ...string) string {
	t.Helper()
	dir := scratch(t, Header, sources...)
	if err := os.WriteFile(filepath.Join(dir, binHeaderFile), []byte(Bin), filePerm); err != nil {
		t.Fatal(err)
	}
	return dir
}

// eachCompiler builds source of a binScratch directory with flags on every compiler row and runs check on its executable; a sanitized build runs where its row links the sanitizers (sanitizedRow).
func eachCompiler(t *testing.T, source string, flags []string, check func(t *testing.T, exe string)) {
	t.Helper()
	for _, compiler := range compilers(t) {
		t.Run(name(compiler), func(t *testing.T) {
			if slices.Contains(flags, sanitizers) {
				sanitizedRow(t, compiler)
			}
			dir := binScratch(t, source)
			check(t, build(t, dir, compiler, source, flags...))
		})
	}
}
