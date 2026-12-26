package cppgen_test

import (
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
	"github.com/fantasim/canonlang/internal/testkit/libfuzz"
)

const (
	// readerLibFuzzDefine selects reader_diff_main.cpp's LLVMFuzzerTestOneInput in place of its main.
	readerLibFuzzDefine = "-DCANON_READER_LIBFUZZER"
	// readerSanitizers are the sanitizers the fuzz target runs under (ADR-0027 section 15.2).
	readerSanitizers = "address,undefined"
	// readerFuzzDict is the dictionary of the fuzz target, under testdata/reader.
	readerFuzzDict = "json.dict"
	// readerNoRecover makes a sanitizer report fatal: UBSan prints and carries on unless told otherwise.
	readerNoRecover = "-fno-sanitize-recover=all"
	// readerFuzzMaxLen is -max_len.
	readerFuzzMaxLen = 4096
)

var (
	// readerLibFuzz is how long make fuzz-reader fuzzes; empty skips the test.
	readerLibFuzz = flag.String("reader.libfuzz", "", "run TestReaderLibFuzzer for this duration (a Go duration, as 10m)")
	// readerFuzzWorkers is the -jobs and -workers count; the Makefile's judge expects as many logs.
	readerFuzzWorkers = flag.Int("reader.jobs", libfuzz.Jobs, "the number of libFuzzer jobs and workers")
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
	libfuzz.Run{Bin: bin, Work: work, Dict: dict, Total: total, Jobs: *readerFuzzWorkers, MaxLen: readerFuzzMaxLen}.Fuzz(t)
}
