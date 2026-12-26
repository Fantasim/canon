package libfuzz_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/libfuzz"
)

// ADR-0027 §15.2: the run's flags, the dictionary last of them, then the corpus and the seeds.
func TestArgs(t *testing.T) {
	t.Parallel()
	r := libfuzz.Run{Work: "w", Dict: "d.dict", MaxLen: 4096, Jobs: libfuzz.Jobs, Total: 10 * time.Minute}
	want := []string{
		"-max_len=4096", "-timeout=10", "-rss_limit_mb=2048", "-jobs=2", "-workers=2", "-max_total_time=600",
		"-print_final_stats=1", "-artifact_prefix=w" + string(filepath.Separator), "-dict=d.dict",
		filepath.Join("w", "corpus"), filepath.Join("w", "seeds"),
	}
	if got := libfuzz.Args(r); !slices.Equal(got, want) {
		t.Errorf("args %q, want %q", got, want)
	}
}

// ADR-0028 §9.7: a fuzzer that fails shows the end of each worker log, the merge is killed past its limit.
func TestFailureAndMerge(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in fuzzer is a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "fuzzer")
	script := "#!/bin/sh\necho \"$@\"\n[ \"$2\" = -max_len=7 ] && exec sleep 60\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fuzz-0.log"), []byte(strings.Repeat("x", 5000)+"the end"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := libfuzz.Run{Bin: bin, Work: dir, MaxLen: 3}
	out, err := r.Merge("keep", 0)
	if want := "-merge=1 -max_len=3 -timeout=10 -rss_limit_mb=2048 keep " + r.Corpus() + "\n"; err != nil || string(out) != want {
		t.Errorf("merge printed %q, %v, want %q", out, err, want)
	}
	r.MaxLen = 7
	if _, err := r.Merge("keep", 100*time.Millisecond); err == nil {
		t.Error("a merge past its limit is not killed")
	}
	got := r.Failure(errors.New("boom"))
	if !strings.HasPrefix(got, "libFuzzer: boom\n--- fuzz-0.log\n") || !strings.HasSuffix(got, "the end\n") || len(got) > 4200 {
		t.Errorf("failure of %d bytes: %.60q", len(got), got)
	}
}
