package cppgen_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sums "github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

const (
	// readerLibFuzzDefine selects reader_diff_main.cpp's LLVMFuzzerTestOneInput in place of its main.
	readerLibFuzzDefine = "-DCANON_READER_LIBFUZZER"
	// readerSanitizers are the sanitizers the fuzz target runs under (ADR-0027 section 15.2).
	readerSanitizers = "address,undefined"
	// readerFuzzDict is the dictionary of the fuzz target, under testdata/reader.
	readerFuzzDict = "json.dict"
	// readerFuzzJobs is the default worker count (ADR-0027 section 15.2: 2 workers; libFuzzer reads -workers only with -jobs).
	readerFuzzJobs = 2
	// readerFuzzMargin is how long past -max_total_time the fuzzer may take to wind down before it is killed.
	readerFuzzMargin = 2 * time.Minute
	// readerNoRecover makes a sanitizer report fatal: UBSan prints and carries on unless told otherwise.
	readerNoRecover = "-fno-sanitize-recover=all"
	// readerFuzzMaxLen, readerFuzzTimeout and readerFuzzRSS are -max_len, -timeout (seconds) and -rss_limit_mb.
	readerFuzzMaxLen, readerFuzzTimeout, readerFuzzRSS = 4096, 10, 2048
	// readerFuzzTail is how many bytes of a worker log a failing run shows.
	readerFuzzTail = 4096
)

var (
	// readerLibFuzz is how long make fuzz-reader fuzzes; empty skips the test.
	readerLibFuzz = flag.String("reader.libfuzz", "", "run TestReaderLibFuzzer for this duration (a Go duration, as 10m)")
	// readerFuzzWorkers is the -jobs and -workers count; the Makefile's judge expects as many logs.
	readerFuzzWorkers = flag.Int("reader.jobs", readerFuzzJobs, "the number of libFuzzer jobs and workers")
	// readerFuzzDir is where the run keeps its seeds, corpus, artifacts and fuzz-<n>.log, for the Makefile's judge.
	readerFuzzDir = flag.String("reader.dir", "", "the directory TestReaderLibFuzzer works in (default: a temporary one)")
)

// libFuzzerFlags are the flags the objects and the link share: libFuzzer's instrumentation needs sanitizers on both.
func libFuzzerFlags(link bool) []string {
	mode := "fuzzer-no-link"
	if link {
		mode = "fuzzer"
	}
	return []string{"-std=c++17", "-g", "-O1", "-fsanitize=" + mode + "," + readerSanitizers, readerNoRecover, readerLibFuzzDefine}
}

// libFuzzerClang is clang++ once a probe of one input function links with libFuzzer; where it does not, it ends the
// test through libFuzzerMissing.
func libFuzzerClang(t *testing.T) string {
	t.Helper()
	_ = sums.Compilers()
	cc, err := exec.LookPath("clang++")
	if err != nil {
		libFuzzerMissing(t, "no clang++ on PATH")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.cpp")
	text := "#include <cstddef>\n#include <cstdint>\nextern \"C\" int LLVMFuzzerTestOneInput(const uint8_t*, size_t) { return 0; }\n"
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append(libFuzzerFlags(true), "-o", filepath.Join(dir, "probe"), src)
	if out, err := compile(cc, args, dir); err != nil {
		libFuzzerMissing(t, fmt.Sprintf("clang++ -fsanitize=fuzzer does not link: %v\n%s", err, out))
	}
	return cc
}

// libFuzzerMissing ends the test for a missing piece of the toolchain: a failure under make fuzz-reader (which sets
// CANON_REQUIRE_CXX), a skip otherwise.
func libFuzzerMissing(t *testing.T, why string) {
	t.Helper()
	if config.RequireCxx() {
		t.Fatal(why)
	}
	t.Skip(why)
}

// libFuzzBuild is what buildLibFuzzer builds: sources (paths under dir) with the include directories, linked as bin by the compiler cc.
type libFuzzBuild struct {
	cc, dir, bin      string
	sources, includes []string
}

// buildLibFuzzer compiles the sources with libFuzzer's instrumentation, concurrently, and links the binary.
func buildLibFuzzer(t *testing.T, o libFuzzBuild) {
	t.Helper()
	cc, dir, sources, includes, bin := o.cc, o.dir, o.sources, o.includes, o.bin
	objs, errs := make([]string, len(sources)), make([]error, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		objs[i] = filepath.Join(dir, strings.ReplaceAll(strings.TrimSuffix(src, ".cpp"), "/", "_")+".o")
		wg.Go(func() {
			args := libFuzzerFlags(false)
			for _, inc := range includes {
				args = append(args, "-I", inc)
			}
			args = append(args, "-c", "-o", objs[i], filepath.Join(dir, src))
			if out, err := compile(cc, args, dir); err != nil {
				errs[i] = fmt.Errorf("%s: %w\n%s", src, err, out)
			}
		})
	}
	wg.Wait()
	if err := joinErrs(errs); err != nil {
		t.Fatal(err)
	}
	args := slices.Concat(libFuzzerFlags(true), []string{"-o", bin}, objs)
	if out, err := compile(cc, args, dir); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
}

// writeReaderSeeds writes each seed of readerSeeds as a file of dir, libFuzzer's initial corpus.
func writeReaderSeeds(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, s := range readerSeeds(t) {
		if err := os.WriteFile(filepath.Join(dir, "seed"+strconv.Itoa(i)), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// failureTails is the end of every worker log under dir, for the report of a failing run.
func failureTails(dir string) string {
	logs, _ := filepath.Glob(filepath.Join(dir, "fuzz-*.log"))
	var out strings.Builder
	for _, path := range logs {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(b) > readerFuzzTail {
			b = b[len(b)-readerFuzzTail:]
		}
		fmt.Fprintf(&out, "--- %s\n%s\n", filepath.Base(path), b)
	}
	return out.String()
}

// libFuzz is one libFuzzer run: the binary, the directory it works in (corpus and seeds under it), how long, how many jobs and workers, -max_len and an optional dictionary.
type libFuzz struct {
	bin, work, dict string
	total           time.Duration
	jobs, maxLen    int
}

// args are the fuzzer's flags and directories: the corpus (new units land there) then the seeds.
func (f libFuzz) args() []string {
	out := []string{
		"-max_len=" + strconv.Itoa(f.maxLen), "-timeout=" + strconv.Itoa(readerFuzzTimeout),
		"-rss_limit_mb=" + strconv.Itoa(readerFuzzRSS), "-jobs=" + strconv.Itoa(f.jobs),
		"-workers=" + strconv.Itoa(f.jobs), "-max_total_time=" + strconv.Itoa(int(f.total.Seconds())),
		"-print_final_stats=1", "-artifact_prefix=" + f.work + string(filepath.Separator),
	}
	if f.dict != "" {
		out = append(out, "-dict="+f.dict)
	}
	return append(out, filepath.Join(f.work, "corpus"), filepath.Join(f.work, "seeds"))
}

// run runs the fuzzer in its work directory and fails the test, with the tails of the worker logs, when it exits with an error.
func (f libFuzz) run(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), f.total+readerFuzzMargin)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, f.args()...)
	cmd.Dir, cmd.WaitDelay = f.work, readerFuzzMargin
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("libFuzzer: %v\n%s", err, failureTails(f.work))
	}
}

// libFuzzDuration is the duration of the flag name's value v, at least a second, or fails the test; jobs must be at least 1.
func libFuzzDuration(t *testing.T, name, v string, jobs int) time.Duration {
	t.Helper()
	total, err := time.ParseDuration(v)
	if err != nil || total < time.Second {
		t.Fatalf("-%s=%q: want a duration of a second or more", name, v)
	}
	if jobs < 1 {
		t.Fatalf("-%s jobs=%d: want at least 1", name, jobs)
	}
	return total
}

// ADR-0027 section 15.2, DECISIONS 548 (D-ORDERNODE): libFuzzer under ASan and UBSan on the differential driver.
func TestReaderLibFuzzer(t *testing.T) {
	if *readerLibFuzz == "" {
		t.Skip("make fuzz-reader runs it: -reader.libfuzz=<duration>")
	}
	total := libFuzzDuration(t, "reader.libfuzz", *readerLibFuzz, *readerFuzzWorkers)
	cc := libFuzzerClang(t)
	include, ok := cxx.FindNlohmann()
	if !ok {
		libFuzzerMissing(t, "no nlohmann/json.hpp")
	}
	dir, work := readerTree(t), *readerFuzzDir
	if work == "" {
		work = t.TempDir()
	}
	work, err := filepath.Abs(work)
	if err != nil {
		t.Fatal(err)
	}
	dict, err := filepath.Abs(filepath.Join("testdata", "reader", readerFuzzDict))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, exe("reader_fuzz"))
	buildLibFuzzer(t, libFuzzBuild{cc: cc, dir: dir, bin: bin, sources: readerSources, includes: []string{dir, include}})
	writeReaderSeeds(t, filepath.Join(work, "seeds"))
	if err := os.MkdirAll(filepath.Join(work, "corpus"), 0o755); err != nil {
		t.Fatal(err)
	}
	libFuzz{bin: bin, work: work, dict: dict, total: total, jobs: *readerFuzzWorkers, maxLen: readerFuzzMaxLen}.run(t)
}
