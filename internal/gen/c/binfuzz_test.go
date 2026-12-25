package cgen_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	// fuzzPkg is the acceptance package whose generated C reader is fuzzed, idsPkg the coded package it imports.
	fuzzPkg, idsPkg = "features.binary", "features.binary.ids"
	// fuzzCAt and fuzzBinAt are where the acceptance package's emits write; fuzzData starts the names of its data files there.
	fuzzCAt, fuzzBinAt, fuzzData = "features/binary/out/c/", "features/binary/out/", "data."
	// fuzzDriver is the generated driver's file, which the entry ends.
	fuzzDriver = "binary/fuzz_driver.c"
	// fuzzSanitize are the sanitizers; fuzzRuntime the runtime's source, linked once.
	fuzzSanitize, fuzzNoRecover = "address,undefined", "-fno-sanitize-recover=all"
	// fuzzJobs is the default job count; fuzzTimeout (seconds) and fuzzRSS (MB) are libFuzzer's, fuzzMargin how long past its time it may take.
	fuzzJobs, fuzzTimeout, fuzzRSS = 2, 10, 2048
	fuzzMargin                     = 2 * time.Minute
	// fuzzTail is how much of a worker log a failing run shows.
	fuzzTail = 4096
)

var (
	// fuzzTime is how long make fuzz-c-reader fuzzes; empty skips the test.
	fuzzTime = flag.String("binfuzz.libfuzz", "", "run TestCBinReaderLibFuzzer for this duration (a Go duration, as 10m)")
	// fuzzWorkers is the -jobs and -workers count; the Makefile's judge expects as many logs.
	fuzzWorkers = flag.Int("binfuzz.jobs", fuzzJobs, "the number of libFuzzer jobs and workers")
	// fuzzDir is where the run keeps its seeds, corpus, artifacts and fuzz-<n>.log, for the Makefile's judge.
	fuzzDir = flag.String("binfuzz.dir", "", "the directory TestCBinReaderLibFuzzer works in (default: a temporary one)")
	// fuzzKeep is the kept corpus: the run's new units are merged into it when it ends.
	fuzzKeep = flag.String("binfuzz.keep", "", "the kept corpus directory TestCBinReaderLibFuzzer merges its new units into")
	// fuzzReplay is a corpus directory TestCBinReaderReplay reads.
	fuzzReplay = flag.String("binfuzz.replay", "", "a libFuzzer corpus directory TestCBinReaderReplay replays through binwire.Verdict")
)

// fuzzOpen is a driver's open of a value with a scratch, after which the entry opens it again four bytes short.
var fuzzOpen = regexp.MustCompile(`ok = (\w+)\(c, f->bytes, f->len, scratch\(need\), need, err\);\n`)

var fuzzBuilt memo.Memo[*dataBuild]

// fuzzProject is the acceptance package, and the one it imports, built from the examples: its C, and its data files by `<package>.<value>`.
func fuzzProject(t *testing.T) *dataBuild {
	t.Helper()
	return fuzzBuilt.Get(t, "the acceptance package's build", func() *dataBuild {
		return fuzzBuild(t, fixture.Project(t, examplesDir), ir.TargetC, ir.TargetBin)
	})
}

// fuzzBuild is the acceptance package of the examples' copy at dir, its targets written.
func fuzzBuild(t *testing.T, dir string, targets ...ir.Target) *dataBuild {
	t.Helper()
	return builtBy(t, dir, buildAsk{roots: exampleRoots(t, dir), packages: []string{fuzzPkg, idsPkg}, targets: targets, cAt: fuzzCAt, binAt: fuzzBinAt})
}

// fuzzValues are the values the entry picks among by its first byte, by name: a contract with the corpora's replay (progen's TestBinCorpora).
func fuzzValues(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, key := range slices.Sorted(maps.Keys(fuzzProject(t).bins)) {
		if name, ok := strings.CutPrefix(key, fuzzData); ok {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no data file of %s: %v", fuzzPkg, slices.Collect(maps.Keys(fuzzProject(t).bins)))
	}
	return out
}

// fuzzValue is the value of the acceptance package named name, with its file.
func fuzzValue(t *testing.T, name string) asked {
	t.Helper()
	b := fuzzProject(t)
	p := b.pkg(t, fuzzPkg)
	return asked{name, p, valueOf(t, p, name), b.bins[fuzzData+name]}
}

// fuzzEntrySource is the generated driver with what the entry replaces renamed, then the entry; each text must be found.
func fuzzEntrySource(t *testing.T) []byte {
	t.Helper()
	p := fuzzProject(t).pkg(t, fuzzPkg)
	made, err := cgen.DriverSource(p, cEmit(p))
	if err != nil || len(made) != 1 {
		t.Fatalf("DriverSource wrote %d files: %v", len(made), err)
	}
	text := string(made[0].Content)
	for _, r := range [][2]string{
		{"#include \"binary.gen.h\"\n", "#include \"binary.gen.h\"\n" + driver(t, "data_fuzz_head.h")},
		{"int main(int argc, char **argv) {", "int CanonDriverMain(int argc, char **argv);\nint CanonDriverMain(int argc, char **argv) {"},
		{"static void load(struct file *f, const char *path) {", "static void load(struct file *f, const char *path);\n__attribute__((unused)) static void load_static(struct file *f, const char *path) {"},
		{"static uint32_t *scratch(size_t need) {", "static uint32_t *scratch(size_t need);\nstatic uint32_t *scratch_static(size_t need) {"},
		{"static void refuse(const canon_bin_error *err, const char *label) {", "static void refuse(const canon_bin_error *err, const char *label);\nstatic void refuse_static(const canon_bin_error *err, const char *label) {"},
	} {
		if !strings.Contains(text, r[0]) {
			t.Fatalf("the driver holds no %q", r[0])
		}
		text = strings.Replace(text, r[0], r[1], 1)
	}
	if !fuzzOpen.MatchString(text) {
		t.Fatal("the driver opens no value with a scratch")
	}
	text = fuzzOpen.ReplaceAllString(text, "${0}    FUZZ_SHORT(${1});\n")
	quoted := make([]string, 0, len(fuzzValues(t)))
	for _, v := range fuzzValues(t) {
		quoted = append(quoted, strconv.Quote(v))
	}
	return []byte(text + driver(t, "data_fuzz.c", strings.Join(quoted, ", ")))
}

// fuzzSources are the files of a program over the acceptance package, main the source of its driver at fuzzDriver, and the .c to compile: the driver, the readers, the runtime once.
func fuzzSources(t *testing.T, main []byte) (files map[string][]byte, sources []string) {
	t.Helper()
	files = maps.Clone(fuzzProject(t).c)
	files[fuzzDriver] = main
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if strings.HasSuffix(name, ".c") {
			sources = append(sources, name)
		}
	}
	return files, sources
}

// ADR-0031 §5.3 (FUZZ-C-READER), BINARY.md §5 to §7: the fuzz entry, built under AddressSanitizer and UndefinedBehaviorSanitizer without libFuzzer, reads every seed: no report, no check of the entry fails, and each value has an accepted file while others are refused.
func TestCBinReaderFuzzSeeds(t *testing.T) {
	t.Parallel()
	values := fuzzValues(t)
	files, sources := fuzzSources(t, fuzzEntrySource(t))
	flags := []string{"-O1", "-fsanitize=" + fuzzSanitize, fuzzNoRecover, "-DCANON_FUZZ_REPLAY"}
	prog := cProgram{t.TempDir(), flags, files, sources}.linked(t)
	dir := t.TempDir()
	paths := writeSeeds(t, dir, fuzzSeeds(t, true))
	var out, stderr bytes.Buffer
	cmd := exec.Command(prog, paths...)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, tail(stderr.Bytes()))
	}
	counts := map[string]int{}
	for line := range strings.Lines(out.String()) {
		name, n, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		counts[name], _ = strconv.Atoi(n)
	}
	for _, name := range append(values, "refused") {
		if counts[name] == 0 {
			t.Errorf("no seed is %s: %v", name, counts)
		}
	}
	t.Logf("%d seeds: %v", len(paths), counts)
}

// tail is the end of a report.
func tail(b []byte) []byte { return b[max(0, len(b)-fuzzTail):] }

// writeSeeds writes each of seeds as a file of dir, and gives their paths.
func writeSeeds(t *testing.T, dir string, seeds [][]byte) []string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	paths := make([]string, len(seeds))
	for i, s := range seeds {
		paths[i] = filepath.Join(dir, "seed"+strconv.Itoa(i))
		if err := os.WriteFile(paths[i], s, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

// fuzzBinary is the entry built with libFuzzer by clang, which a missing piece fails.
func fuzzBinary(t *testing.T) string {
	t.Helper()
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Fatal("no clang on PATH")
	}
	files, sources := fuzzSources(t, fuzzEntrySource(t))
	common := []string{"-g", "-O1", fuzzNoRecover}
	compiled := append(slices.Clone(common), "-fsanitize=fuzzer-no-link,"+fuzzSanitize)
	links := append(slices.Clone(common), "-fsanitize=fuzzer,"+fuzzSanitize)
	row := cc.Row{Name: "libfuzzer", Compiler: clang, Flags: []string{"-std=c99"}}
	return cProgram{t.TempDir(), compiled, files, sources}.linkedBy(t, row, links)
}

// ADR-0031 §5.3 (FUZZ-C-READER): libFuzzer under ASan and UBSan on the acceptance package's generated C reader, from the seeds only (-max_len the largest); a report or a failed check of the entry ends the run, the Makefile's fuzz-reader judge reads its logs, and the new units are merged into the kept corpus (-binfuzz.keep). Bare, it skips.
func TestCBinReaderLibFuzzer(t *testing.T) {
	if *fuzzTime == "" {
		t.Skip("make fuzz-c-reader runs it: -binfuzz.libfuzz=<duration>")
	}
	total, err := time.ParseDuration(*fuzzTime)
	if err != nil || total < time.Second || *fuzzWorkers < 1 {
		t.Fatalf("-binfuzz.libfuzz=%q -binfuzz.jobs=%d: want a duration of a second or more, and a job or more", *fuzzTime, *fuzzWorkers)
	}
	work := *fuzzDir
	if work == "" {
		work = t.TempDir()
	}
	work, err = filepath.Abs(work)
	if err != nil {
		t.Fatal(err)
	}
	bin := fuzzBinary(t)
	seeds := fuzzSeeds(t, false)
	maxLen := 0
	for _, s := range seeds {
		maxLen = max(maxLen, len(s))
	}
	maxLen = (maxLen + fuzzRound - 1) / fuzzRound * fuzzRound
	writeSeeds(t, filepath.Join(work, "seeds"), seeds)
	if err := os.MkdirAll(filepath.Join(work, "corpus"), 0o755); err != nil {
		t.Fatal(err)
	}
	limits := []string{"-max_len=" + strconv.Itoa(maxLen), "-timeout=" + strconv.Itoa(fuzzTimeout), "-rss_limit_mb=" + strconv.Itoa(fuzzRSS)}
	t.Logf("%d seeds, -max_len=%d", len(seeds), maxLen)
	fuzzExec(t, bin, work, total+fuzzMargin, append(slices.Clone(limits), "-jobs="+strconv.Itoa(*fuzzWorkers), "-workers="+strconv.Itoa(*fuzzWorkers),
		"-max_total_time="+strconv.Itoa(int(total.Seconds())), "-print_final_stats=1", "-artifact_prefix="+work+string(filepath.Separator),
		filepath.Join(work, "corpus"), filepath.Join(work, "seeds")))
	if *fuzzKeep == "" {
		return
	}
	if err := os.MkdirAll(*fuzzKeep, 0o755); err != nil {
		t.Fatal(err)
	}
	fuzzExec(t, bin, work, fuzzMargin, append(limits, "-merge=1", *fuzzKeep, filepath.Join(work, "corpus")))
}

// fuzzExec runs libFuzzer in work, killed past limit, and fails t with its output and the end of each worker log.
func fuzzExec(t *testing.T, bin, work string, limit time.Duration, args []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = work, fuzzMargin
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err == nil {
		return
	}
	logs, _ := filepath.Glob(filepath.Join(work, "fuzz-*.log"))
	var tails strings.Builder
	for _, path := range logs {
		b, _ := os.ReadFile(path)
		fmt.Fprintf(&tails, "--- %s\n%s\n", filepath.Base(path), tail(b))
	}
	t.Fatalf("libFuzzer: %v\n%s", err, tails.String())
}
