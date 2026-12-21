package cc

import (
	_ "embed"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// wrapText is the C file of the aborting allocators.
//
//go:embed text/wrap.c.txt
var wrapText string

// NoAlloc links sources (files of dir) on row with allocators that abort (-Wl,--wrap), runs the program and returns its output.
// The error is a failed build or a run that did not end well, an abort when the program allocated (CT-09).
func NoAlloc(t *testing.T, dir string, row Row, sources ...string) (string, error) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, wrapSource), []byte(wrapText), filePerm); err != nil {
		t.Fatal(err)
	}
	args := slices.Concat(row.Flags, sources, []string{wrapSource, wrapFlag, outFlag, driverName})
	if out, err := compile(dir, row.Compiler, args...); err != nil {
		return out, err
	}
	return compile(dir, filepath.Join(dir, driverName))
}
