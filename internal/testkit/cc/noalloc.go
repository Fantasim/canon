package cc

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// wrapText is the C file of the aborting allocators.
//
//go:embed text/wrap.c.txt
var wrapText string

// NoAlloc links sources (files of dir) on row with allocators that abort (-Wl,--wrap), runs the program and returns its standard output.
// The error wraps ErrBuild when the link fails or prints anything; otherwise it is the run's: an ExitError killed by SIGABRT when the program allocated (CT-09).
func NoAlloc(t *testing.T, dir string, row Row, sources ...string) (string, error) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, wrapSource), []byte(wrapText), filePerm); err != nil {
		t.Fatal(err)
	}
	args := slices.Concat(row.Flags, sources, []string{wrapSource, wrapFlag, outFlag, driverName})
	if out, err := compile(dir, row.Compiler, args...); err != nil || out != "" {
		return "", fmt.Errorf(buildFmt, ErrBuild, err, out)
	}
	return runDriver(filepath.Join(dir, driverName))
}

// runDriver runs the program at path, under a cxx slot and cxx.Timeout, and returns its standard output; stderr joins the error.
func runDriver(path string) (string, error) {
	defer cxx.Hold()()
	var stdout, stderr bytes.Buffer
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch (as cxx's probe does).
	cmd := &exec.Cmd{Path: path, Args: []string{path}, Dir: filepath.Dir(path), Stdout: &stdout, Stderr: &stderr}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf(runFmt, err, stderr.String())
	}
	timer := time.AfterFunc(cxx.Timeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if err := cmd.Wait(); err != nil {
		return stdout.String(), fmt.Errorf(runFmt, err, stderr.String())
	}
	return stdout.String(), nil
}
