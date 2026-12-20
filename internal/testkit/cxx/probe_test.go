package cxx

import (
	"fmt"
	"os"
	"os/exec"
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

// DECISIONS 718: a row that cannot build the trivial C++17 program is dropped and named with its output.
func TestFilterRowsDropsBrokenCompiler(t *testing.T) {
	good := fakeCompiler(t, "good", fakeOKScript)
	bad := fakeCompiler(t, "bad", fakeFailScript)
	kept, failures, _ := filterRows([]string{good, bad})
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

// DECISIONS 718: SanitizersProbe hands out the compiler's output with a failed probe, for the log of a dropped sanitized row.
func TestSanitizersProbeOutput(t *testing.T) {
	ok, out := SanitizersProbe(fakeCompiler(t, "nosan2", fakeNoSanScript))
	if ok || !strings.Contains(out, "cannot find -lasan") {
		t.Errorf("SanitizersProbe = %t, %q; want false quoting the linker's output", ok, out)
	}
	if ok, out := SanitizersProbe(fakeCompiler(t, "san2", fakeOKScript)); !ok || out != "" {
		t.Errorf("SanitizersProbe = %t, %q; want true and no output", ok, out)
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

// spyReporter records what usableRows tells a test.
type spyReporter struct{ logs, fatals []string }

func (s *spyReporter) Helper()        {}
func (s *spyReporter) Log(a ...any)   { s.logs = append(s.logs, fmt.Sprint(a...)) }
func (s *spyReporter) Fatal(a ...any) { s.fatals = append(s.fatals, fmt.Sprint(a...)) }

// DECISIONS 718: a dropped row is logged, and under the require switch it is a failure quoting the output.
func TestUsableRowsRequire(t *testing.T) {
	bad := fakeCompiler(t, "bad", fakeFailScript)
	tests := []struct {
		name       string
		require    bool
		wantFatals int
	}{{"logged", false, 0}, {"required", true, 1}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spy := &spyReporter{}
			if kept := usableRows(spy, []string{bad}, tt.require); len(kept) != 0 {
				t.Errorf("kept = %v, want none", kept)
			}
			if len(spy.fatals) != tt.wantFatals {
				t.Fatalf("fatals = %q, want %d", spy.fatals, tt.wantFatals)
			}
			if tt.wantFatals == 1 && (!strings.Contains(spy.fatals[0], bad) || !strings.Contains(spy.fatals[0], "STL1000")) {
				t.Errorf("fatal %q must name the compiler and quote the output", spy.fatals[0])
			}
			if len(spy.logs) == 0 && !tt.require {
				t.Error("a dropped row left no log")
			}
		})
	}
}

// DECISIONS 718: a compiler that cannot even start is dropped with the start error as its reason.
func TestDroppedReasonHoldsStartError(t *testing.T) {
	notExec := filepath.Join(t.TempDir(), "g++")
	if err := os.WriteFile(notExec, []byte("x"), probePerm); err != nil {
		t.Fatal(err)
	}
	startErr := (&exec.Cmd{Path: notExec, Args: []string{notExec}}).Start()
	if startErr == nil {
		t.Fatal("starting a non-executable file succeeded")
	}
	_, failures, _ := filterRows([]string{notExec})
	if len(failures) != 1 || !strings.Contains(failures[0], startErr.Error()) {
		t.Errorf("failures = %q, want the start error quoted", failures)
	}
}

// TestReportDroppedRows logs every compiler row found on PATH, kept or dropped with its reason (DECISIONS 718); it passes either way.
func TestReportDroppedRows(t *testing.T) {
	for _, rows := range candidateRows(t) {
		kept, failures, _ := filterRows(rows)
		for _, cc := range kept {
			t.Logf("row kept: %s", cc)
		}
		for _, msg := range failures {
			t.Logf("row dropped: %s", msg)
		}
	}
}
