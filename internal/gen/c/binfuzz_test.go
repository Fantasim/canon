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
	// fuzzLenControl is libFuzzer's default -len_control, which a custom mutator turns off: kept, small inputs are tried first, which is most of the rate.
	fuzzLenControl = 100
	// fuzzTail is how much of a worker log a failing run shows.
	fuzzTail = 4096
	// fuzzFloor is the share of a worker's inputs that must be accepted: a fifth of the 0.286% one job accepted in 180 s on 2026-12-25 (3,021 of 1,057,878).
	fuzzFloor = 0.0005
	// fuzzDirPerm is the permission of the directories a run makes.
	fuzzDirPerm = 0o755
	// percent turns a share into a percentage for a log.
	percent = 100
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

// fuzzAcceptedLine and fuzzRefusedLine are the counts a worker prints at its end, fuzzMergedLine libFuzzer's count of the files a merge adds.
var (
	fuzzAcceptedLine = regexp.MustCompile(`(?m)^fuzz-accepted (\w+) (\d+)$`)
	fuzzRefusedLine  = regexp.MustCompile(`(?m)^fuzz-refused (\d+)$`)
	fuzzMergedLine   = regexp.MustCompile(`MERGE-OUTER: (\d+) new files`)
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

// ADR-0031 §5.3 (FUZZ-C-READER), BINARY.md §5 to §7: the fuzz entry, built under AddressSanitizer and UndefinedBehaviorSanitizer without libFuzzer: it reads every seed, and its reseal and its mending, which libFuzzer's run depends on, are proven on every value.
func TestCBinReaderFuzzEntry(t *testing.T) {
	t.Parallel()
	files, sources := fuzzSources(t, fuzzEntrySource(t))
	flags := []string{"-O1", "-fsanitize=" + fuzzSanitize, fuzzNoRecover, "-DCANON_FUZZ_REPLAY"}
	prog := cProgram{t.TempDir(), flags, files, sources}.linked(t)
	t.Run("seeds", func(t *testing.T) { fuzzReadsSeeds(t, prog) })
	t.Run("reseal", func(t *testing.T) { fuzzResealPasses(t, prog) })
	t.Run("bounds", func(t *testing.T) { fuzzResealBounds(t, prog) })
	t.Run("mend", func(t *testing.T) { fuzzMends(t, prog) })
}

// fuzzRun runs the entry's program over the files named after args, and gives what it prints; a failed check or a sanitizer report fails t.
func fuzzRun(t *testing.T, prog string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	cmd := exec.Command(prog, args...)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, tail(stderr.Bytes()))
	}
	return out.String()
}

// fuzzReadsSeeds reads every seed: no report, and each value has an accepted file while others are refused.
func fuzzReadsSeeds(t *testing.T, prog string) {
	t.Helper()
	paths := writeSeeds(t, t.TempDir(), fuzzSeeds(t, true))
	counts := map[string]int{}
	for line := range strings.Lines(fuzzRun(t, prog, paths...)) {
		name, n, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		counts[name], _ = strconv.Atoi(n)
	}
	for _, name := range append(fuzzValues(t), "refused") {
		if counts[name] == 0 {
			t.Errorf("no seed is %s", name)
		}
	}
	t.Logf("%d seeds", len(paths))
}

// tail is the end of a report.
func tail(b []byte) []byte { return b[max(0, len(b)-fuzzTail):] }

// writeSeeds writes each of seeds as a file of dir, and gives their paths.
func writeSeeds(t *testing.T, dir string, seeds [][]byte) []string {
	t.Helper()
	if err := os.MkdirAll(dir, fuzzDirPerm); err != nil {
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
	if err := os.MkdirAll(filepath.Join(work, "corpus"), fuzzDirPerm); err != nil {
		t.Fatal(err)
	}
	limits := []string{"-max_len=" + strconv.Itoa(maxLen), "-len_control=" + strconv.Itoa(fuzzLenControl), "-timeout=" + strconv.Itoa(fuzzTimeout), "-rss_limit_mb=" + strconv.Itoa(fuzzRSS)}
	t.Logf("%d seeds, -max_len=%d", len(seeds), maxLen)
	fuzzExec(t, bin, work, total+fuzzMargin, append(slices.Clone(limits), "-jobs="+strconv.Itoa(*fuzzWorkers), "-workers="+strconv.Itoa(*fuzzWorkers),
		"-max_total_time="+strconv.Itoa(int(total.Seconds())), "-print_final_stats=1", "-artifact_prefix="+work+string(filepath.Separator),
		filepath.Join(work, "corpus"), filepath.Join(work, "seeds")))
	fuzzCounted(t, work)
	if *fuzzKeep != "" {
		fuzzMerge(t, bin, work, limits)
	}
}

// fuzzCounted judges what each worker's log says it accepted: every value something, and the whole a share not under fuzzFloor.
func fuzzCounted(t *testing.T, work string) {
	t.Helper()
	logs, err := filepath.Glob(filepath.Join(work, "fuzz-*.log"))
	if err != nil || len(logs) != *fuzzWorkers {
		t.Fatalf("%d worker logs in %s, want %d: %v", len(logs), work, *fuzzWorkers, err)
	}
	for _, path := range logs {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		accepted, total := map[string]int{}, 0
		for _, m := range fuzzAcceptedLine.FindAllSubmatch(b, -1) {
			n, _ := strconv.Atoi(string(m[2]))
			accepted[string(m[1])] = n
			total += n
		}
		m := fuzzRefusedLine.FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s counts nothing", filepath.Base(path))
		}
		refused, _ := strconv.Atoi(string(m[1]))
		for _, name := range fuzzValues(t) {
			if accepted[name] == 0 {
				t.Errorf("%s: no input of %s was accepted", filepath.Base(path), name)
			}
		}
		share := float64(total) / float64(max(total+refused, 1))
		t.Logf("%s: %d inputs, %d accepted (%.3f%%, floor %.3f%%): %v", filepath.Base(path), total+refused, total, share*percent, fuzzFloor*percent, accepted)
		if share < fuzzFloor {
			t.Errorf("%s: the accepted share %.3f%% is under the floor %.3f%%", filepath.Base(path), share*percent, fuzzFloor*percent)
		}
	}
}

// fuzzMerge merges the run's corpus into the kept one; a merge that reports new files and writes none fails.
func fuzzMerge(t *testing.T, bin, work string, limits []string) {
	t.Helper()
	if err := os.MkdirAll(*fuzzKeep, fuzzDirPerm); err != nil {
		t.Fatal(err)
	}
	before := fuzzKept(t)
	out := fuzzExec(t, bin, work, fuzzMargin, append(limits, "-merge=1", *fuzzKeep, filepath.Join(work, "corpus")))
	m := fuzzMergedLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatal("the merge does not say how many files are new")
	}
	added, _ := strconv.Atoi(m[1])
	after := fuzzKept(t)
	t.Logf("kept corpus: %d files before, %d after; the merge reports %d new", before, after, added)
	if added > 0 && after <= before {
		t.Fatalf("the merge reports %d new files and wrote none into %s", added, *fuzzKeep)
	}
}

// fuzzKept is how many files the kept corpus holds.
func fuzzKept(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(*fuzzKeep)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// fuzzExec runs libFuzzer in work, killed past limit, and fails t with its output and the end of each worker log.
func fuzzExec(t *testing.T, bin, work string, limit time.Duration, args []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = work, fuzzMargin
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err == nil {
		return string(out)
	}
	logs, _ := filepath.Glob(filepath.Join(work, "fuzz-*.log"))
	var tails strings.Builder
	for _, path := range logs {
		b, _ := os.ReadFile(path)
		fmt.Fprintf(&tails, "--- %s\n%s\n", filepath.Base(path), tail(b))
	}
	t.Fatalf("libFuzzer: %v\n%s", err, tails.String())
	return ""
}
