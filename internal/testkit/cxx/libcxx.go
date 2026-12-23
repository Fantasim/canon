package cxx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// libcxx caches detectLibcxx's result process-wide: at most once per test binary, however many
// tests call Toolchain or Compilers.
var libcxx struct {
	once    sync.Once
	wrapper string
	ok      bool
}

// libcxxRow is clang++'s -stdlib=libc++ wrapper, appended right after plain clangxx wherever
// libc++ is installed: a second row of the compile-and-run matrix "for free" (GOAL 1).
func libcxxRow(t *testing.T, clangxx string) []string {
	t.Helper()
	libcxx.once.Do(func() { libcxx.wrapper, libcxx.ok = detectLibcxx(clangxx) })
	if !libcxx.ok {
		if config.RequireCxx() {
			t.Fatalf("%s: %s", clangxx, noLibcxxMsg)
		}
		return nil
	}
	return []string{libcxx.wrapper}
}

// detectLibcxx writes clangxx's libc++ wrapper when libcxxUsable finds a libc++ install.
func detectLibcxx(clangxx string) (string, bool) {
	if !libcxxUsable() {
		return "", false
	}
	wrapper, err := libcxxWrapper(clangxx)
	return wrapper, err == nil
}

// libcxxUsable reports whether a libc++ install exists: always true on macOS, where Apple
// clang's own SDK bundles it as the platform default, else a libcxxHeaderGlobs match on Linux.
func libcxxUsable() bool {
	switch runtime.GOOS {
	case osDarwin:
		return true
	case osLinux:
		return libcxxHeadersFound()
	default:
		return false
	}
}

// libcxxHeadersFound reports whether any libcxxHeaderGlobs pattern holds a libc++ <vector>.
func libcxxHeadersFound() bool {
	for _, pattern := range libcxxHeaderGlobs {
		matches, err := filepath.Glob(filepath.Join(pattern, "vector"))
		if err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}

// libcxxWrapper is the absolute path of a POSIX shell shim that runs clangxx with libcxxFlag
// prepended to its own arguments, written under os.TempDir() through a per-call unique temp
// file and an atomic rename, so concurrent test binaries sharing one TMPDIR never interfere.
func libcxxWrapper(clangxx string) (string, error) {
	dir := filepath.Join(os.TempDir(), wrapperDirName)
	if err := os.MkdirAll(dir, wrapperPerm); err != nil {
		return "", fmt.Errorf("libc++ wrapper dir: %w", err)
	}
	path := filepath.Join(dir, wrapperName)
	script := wrapperShebang + "exec " + shellQuote(clangxx) + " " + libcxxFlag + " \"$@\"\n"
	if err := writeAtomic(dir, path, script); err != nil {
		return "", err
	}
	return path, nil
}

// writeAtomic writes script to path through a unique temp file in dir, then renames it into place:
// readers see the old or the new complete file, never a partial one, and writers never collide. No process
// is forked meanwhile: its child would hold the file open, and running it would fail with "text file busy".
func writeAtomic(dir, path, script string) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	f, err := os.CreateTemp(dir, wrapperName+wrapperTmpPattern)
	if err != nil {
		return fmt.Errorf("libc++ wrapper write: %w", err)
	}
	tmp := f.Name()
	_, werr := f.WriteString(script)
	cerr := f.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp, wrapperPerm)); err != nil {
		return errors.Join(fmt.Errorf("libc++ wrapper write: %w", err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, path); err != nil {
		return errors.Join(fmt.Errorf("libc++ wrapper rename: %w", err), os.Remove(tmp))
	}
	return nil
}

// shellQuote wraps s in single quotes for a POSIX shell, escaping any single quote it contains.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
