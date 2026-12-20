package cxx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

const (
	fakeFailScript  = "#!/bin/sh\necho 'yvals_core.h:923: error STL1000: Unexpected compiler version' >&2\nexit 1\n"
	fakeOKScript    = "#!/bin/sh\nexit 0\n"
	fakeClangScript = "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = -dM ] && echo '#define __clang__ 1'; done\nexit 0\n"
	fakeNoSanScript = "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in -fsanitize*) echo 'ld.exe: cannot find -lasan' >&2; exit 1;; esac; done\nexit 0\n"
)

// fakeCompiler writes a #!/bin/sh compiler named name under a fresh directory and returns its path.
func fakeCompiler(t *testing.T, name, script string) string {
	t.Helper()
	if runtime.GOOS == osWindows {
		t.Skip("a fake compiler is a #!/bin/sh script")
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), wrapperPerm); err != nil {
		t.Fatal(err)
	}
	return path
}

// IMPLEMENTATION-PLAN.md §7.8: a row that cannot build the trivial C++17 program is dropped and named with its output.
func TestFilterRowsDropsBrokenCompiler(t *testing.T) {
	good := fakeCompiler(t, "good", fakeOKScript)
	bad := fakeCompiler(t, "bad", fakeFailScript)
	kept, failures := filterRows([]string{good, bad})
	if len(kept) != 1 || kept[0] != good {
		t.Errorf("kept = %v, want [%s]", kept, good)
	}
	if len(failures) != 1 || !strings.Contains(failures[0], bad) || !strings.Contains(failures[0], "STL1000") {
		t.Errorf("failures = %q, want one naming %s and quoting the output", failures, bad)
	}
}

// TestCompilersDropsBrokenOnPath proves lookupCompilers hands out no row for a broken g++ on PATH.
func TestCompilersDropsBrokenOnPath(t *testing.T) {
	bad := fakeCompiler(t, "g++", fakeFailScript)
	t.Setenv(config.RequireCxxEnv, "")
	t.Setenv("PATH", filepath.Dir(bad))
	if got := lookupCompilers(t); len(got) != 0 {
		t.Errorf("lookupCompilers = %v, want none", got)
	}
}

// TestIsClang proves IsClang reads the __clang__ predefined macro, not the file name.
func TestIsClang(t *testing.T) {
	if !IsClang(fakeCompiler(t, "g++", fakeClangScript)) {
		t.Error("a compiler defining __clang__ is not IsClang")
	}
	if IsClang(fakeCompiler(t, "clang++", fakeOKScript)) {
		t.Error("a compiler without __clang__ is IsClang")
	}
}

// TestSanitizersLink proves the probe is false for a compiler that cannot link the sanitizer runtime.
func TestSanitizersLink(t *testing.T) {
	if SanitizersLink(fakeCompiler(t, "nosan", fakeNoSanScript)) {
		t.Error("SanitizersLink true for a compiler that cannot link")
	}
	if !SanitizersLink(fakeCompiler(t, "san", fakeOKScript)) {
		t.Error("SanitizersLink false for a compiler that links")
	}
}

// TestProbesConcurrent proves the caches are once-safe: many goroutines get one answer (-race, GOMAXPROCS 2 and 4).
func TestProbesConcurrent(t *testing.T) {
	cc := fakeCompiler(t, "g++", fakeClangScript)
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !IsClang(cc) || !SanitizersLink(cc) {
				t.Error("probe answers differ")
			}
			if ok, _ := rowProbe(cc); !ok {
				t.Error("row probe answers differ")
			}
		}()
	}
	wg.Wait()
}
