package cxx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

const (
	cachedSource = "unit.cpp"
	cachedText   = "int unit() { return 1; }\n"
	cachedObject = "unit.o"
)

// compiled runs one compile of cachedText in a new directory with run and returns its command, whose ProcessState is nil
// when the cache answered, or had the compiler run by a command of its own.
func compiled(t *testing.T, run func(*exec.Cmd) ([]byte, error)) *exec.Cmd {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cachedSource), []byte(cachedText), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(cxx.Compilers(t)[0], "-c", "-o", cachedObject, cachedSource)
	cmd.Dir = dir
	if out, err := run(cmd); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, cachedObject)); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// entries are the names in dir.
func entries(t *testing.T, dir string) int {
	t.Helper()
	found, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(found)
}

// Compile keeps its results in config.CacheEnv's directory, and in none when it is unset or relative; CompileFresh never does.
func TestCompileCacheIsOptIn(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the cache serves Linux hosts only")
	}
	dir := t.TempDir()
	for _, unset := range []string{"", "relative/cache"} {
		t.Setenv(config.CacheEnv, unset)
		if cmd := compiled(t, cxx.Compile); cmd.ProcessState == nil {
			t.Errorf("%s=%q: the compiler did not run", config.CacheEnv, unset)
		}
	}
	t.Setenv(config.CacheEnv, dir)
	if cmd := compiled(t, cxx.CompileFresh); cmd.ProcessState == nil || entries(t, dir) != 0 {
		t.Error("CompileFresh used the cache")
	}
	compiled(t, cxx.Compile)
	if entries(t, dir) == 0 {
		t.Error("Compile kept nothing")
	}
	if cmd := compiled(t, cxx.CompileFresh); cmd.ProcessState == nil {
		t.Error("CompileFresh took a kept result")
	}
}
