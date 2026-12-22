package cppgen_test

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The kept corpus of make fuzz-bin-reader, a contract for make fuzz-binary (PROGEN-BIN): byte 0 of each file indexes the
// sorted value names of features.binary modulo their count, then the file, read as it is and resealed (entry.txt).
// Each run starts from the seeds only and merges its new units into the kept directory with libFuzzer's -merge=1.
const (
	// binFuzzProbe is the probe main's template under testdata/binfuzz.
	binFuzzProbe = "probe.txt"
	// binFuzzResealed prefixes a value of the probe's input that is read after the reseal.
	binFuzzResealed = "reseal:"
	// binFuzzHeadSizeAt and binFuzzRowCountAt are the head size's and the row count's places (BINARY.md section 5.2); binFuzzChecksum the word of a checksum refusal.
	binFuzzHeadSizeAt, binFuzzRowCountAt, binFuzzChecksum = 16, 20, "checksum"
	// binFuzzBin is the fuzz binary's name.
	binFuzzBin = "bin_fuzz"
	// binFuzzCheck is the head checksum comparison of the runtime's reader (canon_runtime_bin.h), which the planted replay test removes.
	binFuzzCheck = "Crc32c(b, hs - kHeadCrc) != Le32(b + hs - kHeadCrc)"
	// binFuzzMergeFlag is libFuzzer's merge mode: the first directory keeps the units of the others that add coverage.
	binFuzzMergeFlag = "-merge=1"
	// binFuzzPastCrc is the least head size past a file's length whose checksum read passes its end (the head CRC's 8 bytes, plus one).
	binFuzzPastCrc = 9
)

var (
	// binFuzzTime is how long make fuzz-bin-reader fuzzes; empty skips the test.
	binFuzzTime = flag.String("binfuzz.libfuzz", "", "run TestBinReaderLibFuzzer for this duration (a Go duration, as 10m)")
	// binFuzzWorkers is the -jobs and -workers count; the Makefile's judge expects as many logs.
	binFuzzWorkers = flag.Int("binfuzz.jobs", readerFuzzJobs, "the number of libFuzzer jobs and workers")
	// binFuzzDir is where the run keeps its seeds, corpus, artifacts and fuzz-<n>.log, for the Makefile's judge.
	binFuzzDir = flag.String("binfuzz.dir", "", "the directory TestBinReaderLibFuzzer works in (default: a temporary one)")
	// binFuzzKeep is the kept corpus: the run's new units are merged into it when it ends.
	binFuzzKeep = flag.String("binfuzz.keep", "", "the kept corpus directory TestBinReaderLibFuzzer merges its new units into")
	// binFuzzReplay is a corpus directory TestBinReaderReplay reads besides its seeds.
	binFuzzReplay = flag.String("binfuzz.replay", "", "a libFuzzer corpus directory TestBinReaderReplay replays through binwire.Verdict")
	// binFuzzMergeLine matches libFuzzer's merge summary.
	binFuzzMergeLine = regexp.MustCompile(`MERGE-OUTER: [^\n]*`)
)

// binFuzzSource is the generated driver's source with its main renamed and libFuzzer's entry appended (entry.txt); with probe, a main that prints the verdicts of the entry's reseal (probe.txt).
func binFuzzSource(t *testing.T, values []string, probe bool) (name, text string) {
	t.Helper()
	b := bdProjectOf(t, binFuzzProject(t))
	name, text, err := bdDriverOf(bdPackage(t, b, binFuzzPkg))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, binFuzzMainOld) {
		t.Fatalf("the driver has no %q to rename", binFuzzMainOld)
	}
	entry := readFile(t, filepath.Join("testdata", "binfuzz", binFuzzEntry))
	text = strings.Replace(text, binFuzzMainOld, binFuzzMainNew, 1) + fmt.Sprintf(entry, binFuzzValuesText(values), strconv.Quote(cppgen.DriverAddrText))
	if probe {
		text += fmt.Sprintf(readFile(t, filepath.Join("testdata", "binfuzz", binFuzzProbe)), strconv.Quote(binFuzzResealed), len(binFuzzResealed))
	}
	return name, text
}

// binFuzzTree writes the project's C++ and the fuzz driver in a new directory and returns it with its .cpp files.
func binFuzzTree(t *testing.T, probe bool) (dir string, sources []string) {
	t.Helper()
	values := binFuzzValues(t)
	files := maps.Clone(bdProjectOf(t, binFuzzProject(t)).cpp)
	name, text := binFuzzSource(t, values, probe)
	header := ""
	for _, k := range slices.Sorted(maps.Keys(files)) {
		if path.Base(k) == lastSegment(binFuzzPkg)+".gen.h" {
			header = path.Dir(k)
		}
	}
	files[path.Join(header, name)] = []byte(text)
	dir = t.TempDir()
	for _, k := range slices.Sorted(maps.Keys(files)) {
		writeBytes(t, filepath.Join(dir, filepath.FromSlash(k)), files[k])
		if strings.HasSuffix(k, ".cpp") {
			sources = append(sources, k)
		}
	}
	return dir, sources
}

// binFuzzSeeds writes each seed file of the package, as the entry reads it, into dir: libFuzzer's initial corpus, the goldens included. It returns -max_len: the largest seed, rounded up to a multiple of binFuzzRound.
func binFuzzSeeds(t *testing.T, dir string) (maxLen int) {
	t.Helper()
	values := binFuzzValues(t)
	for i, f := range binFuzzFiles(t) {
		in := binFuzzSelect(values, f)
		writeBytes(t, filepath.Join(dir, "seed"+strconv.Itoa(i)), in)
		maxLen = max(maxLen, len(in))
	}
	return (maxLen + binFuzzRound - 1) / binFuzzRound * binFuzzRound
}

// binFuzzMerge merges the new units of the run's corpus into keep with libFuzzer's -merge=1 and logs how many files keep held before and after.
func binFuzzMerge(t *testing.T, f libFuzz, keep string) {
	t.Helper()
	before := len(binFuzzList(t, keep))
	args := []string{binFuzzMergeFlag, "-max_len=" + strconv.Itoa(f.maxLen), "-timeout=" + strconv.Itoa(readerFuzzTimeout), "-rss_limit_mb=" + strconv.Itoa(readerFuzzRSS), keep, filepath.Join(f.work, "corpus")}
	cmd := exec.Command(f.bin, args...)
	cmd.Dir = f.work
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("merge: %v\n%s", err, out)
	}
	t.Logf("merge into %s: %d files before, %d after; %s", keep, before, len(binFuzzList(t, keep)), bytes.Join(binFuzzMergeLine.FindAll(out, -1), []byte(" | ")))
}

// binFuzzList are the files of dir, none when it does not exist.
func binFuzzList(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// ADR-0028 section 9.7 (FUZZ-BIN-READER): libFuzzer under ASan and UBSan on the acceptance package's generated reader, byte 0 of an input the value, the rest the file read as it is and resealed; it starts from the seeds only (the goldens, the hostile set, the mutants; -max_len their largest), a sanitizer report, a hang or the driver's address rule failing ends the run, the Makefile's fuzz-reader judge reads its logs, and the run's new units are merged into the kept corpus (-binfuzz.keep). Bare, it skips.
func TestBinReaderLibFuzzer(t *testing.T) {
	if *binFuzzTime == "" {
		t.Skip("make fuzz-bin-reader runs it: -binfuzz.libfuzz=<duration>")
	}
	total := libFuzzDuration(t, "binfuzz.libfuzz", *binFuzzTime, *binFuzzWorkers)
	cc := libFuzzerClang(t)
	dir, sources := binFuzzTree(t, false)
	bin := filepath.Join(dir, exe(binFuzzBin))
	buildLibFuzzer(t, libFuzzBuild{cc: cc, dir: dir, bin: bin, sources: sources, includes: []string{dir}})
	work := *binFuzzDir
	if work == "" {
		work = t.TempDir()
	}
	work, err := filepath.Abs(work)
	if err != nil {
		t.Fatal(err)
	}
	f := libFuzz{bin: bin, work: work, total: total, jobs: *binFuzzWorkers, maxLen: binFuzzSeeds(t, filepath.Join(work, "seeds"))}
	if err := os.MkdirAll(filepath.Join(work, "corpus"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if *binFuzzKeep != "" {
		if err := os.MkdirAll(*binFuzzKeep, 0o755); err != nil {
			t.Fatal(err)
		}
		binFuzzMerge(t, f, *binFuzzKeep)
	}
}

// binFuzzCorpus are the files of the corpus directory dir, each read as the entry reads it, with binwire's verdict; an empty dir names none.
func binFuzzCorpus(t *testing.T, dir string) []bdFile {
	t.Helper()
	if dir == "" {
		return nil
	}
	b, values := bdProjectOf(t, binFuzzProject(t)), binFuzzValues(t)
	var out []bdFile
	for _, p := range binFuzzList(t, dir) {
		in, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if value, data, ok := binFuzzSplit(values, in); ok {
			out = append(out, binFuzzFile(t, b, value, filepath.Base(p), data))
		}
	}
	return out
}

// binFuzzProbeOf builds the probe (the driver, the entry and probe.txt) with one compiler and the sanitizers, once per test binary: its binary and directory.
func binFuzzProbeOf(t *testing.T) (bin, dir string) {
	t.Helper()
	bdRows(t, bdBuildOpts{mode: bdSanitize, one: true}) // a caller after a skipped build skips with the rows' own reason
	binFuzzProbeMemo.Do(t, "the probe", func() {
		src, _ := binFuzzTree(t, true)
		files := map[string][]byte{}
		err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(src, p)
			if err == nil {
				files[filepath.ToSlash(rel)], err = os.ReadFile(p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		bins, built, err := bdBuildFiles(t, files, bdBuildOpts{mode: bdSanitize, one: true})
		if err != nil {
			t.Fatal(err)
		}
		binFuzzProbeBin, binFuzzProbeDir = bins[slices.Sorted(maps.Keys(bins))[0]], built
	})
	return binFuzzProbeBin, binFuzzProbeDir
}

// binFuzzProbeMemo, binFuzzProbeBin and binFuzzProbeDir memoise binFuzzProbeOf.
var (
	binFuzzProbeMemo memo.Memo[struct{}]
	binFuzzProbeBin  string
	binFuzzProbeDir  string
)

// binFuzzResealedFiles are files read after the entry's reseal: each with the probe's `reseal:` value, its bytes as they are, and binwire's verdict on bindiff.Reseal of them.
func binFuzzResealedFiles(t *testing.T, files []bdFile) []bdFile {
	t.Helper()
	b := bdProjectOf(t, binFuzzProject(t))
	out := make([]bdFile, len(files))
	for i, f := range files {
		sealed := binFuzzFile(t, b, f.value, f.name, bindiff.Reseal(slices.Clone(f.data)))
		out[i] = bdFile{f.name + " (resealed)", binFuzzResealed + f.value, f.data, sealed.want}
	}
	return out
}

// binFuzzReplayFiles are the seeds and the corpus directory's files (-binfuzz.replay), and how many of them are seeds.
func binFuzzReplayFiles(t *testing.T) (files []bdFile, seeds int) {
	t.Helper()
	seed := binFuzzFiles(t)
	return slices.Concat(seed, binFuzzCorpus(t, *binFuzzReplay)), len(seed)
}

// ADR-0028 section 9.7 (corpus replay through bindiff), 9.6 Decision 2, BINARY.md section 5: the probe (the generated driver's dispatch and dump, the entry's reseal) built with AddressSanitizer and UBSan reads every seed of the fuzz (each value's good file, its directed hostile files, its mutants, the package's hostile set) and every file of the kept corpus (-binfuzz.replay), each as it is and resealed (the entry's two readings), and gives binwire.Verdict's verdict in strict mode with the reader's held set, byte for byte, the resealed reading against Verdict on bindiff.Reseal of the file; a disagreement or a sanitizer report fails it, naming the file.
func TestBinReaderReplay(t *testing.T) {
	t.Parallel()
	bin, dir := binFuzzProbeOf(t)
	bins := map[string]string{"probe": bin}
	files, seeds := binFuzzReplayFiles(t)
	accepted, refused := bdCompare(t, bdRun(t, bins, dir, files), files)
	sealed := binFuzzResealedFiles(t, files)
	sealedAccepted, sealedRefused := bdCompare(t, bdRun(t, bins, dir, sealed), sealed)
	t.Logf("replayed %d files (%d seeds, the rest the corpus): as they are %d accepted, %d refused; resealed %d accepted, %d refused", len(files), seeds, accepted, refused, sealedAccepted, sealedRefused)
	if accepted+sealedAccepted == 0 || refused+sealedRefused == 0 {
		t.Fatalf("the replay holds %d accepted and %d refused files: it reaches no check on one side", accepted+sealedAccepted, refused+sealedRefused)
	}
}

// ADR-0028 section 9.7: the replay can fail. The head checksum's check removed from the reader, a stale-checksum file of the seeds gets another verdict than binwire's, and the replay sees it.
func TestBinReaderReplayPlanted(t *testing.T) {
	t.Parallel()
	bins, dir := bdPlanted(t, binFuzzProject(t), bdSanitize, binFuzzCheck, "false")
	files := binFuzzFiles(t)
	got := bdRun(t, bins, dir, files)
	found := 0
	for _, cc := range slices.Sorted(maps.Keys(got)) {
		for i, r := range got[cc] {
			if !bindiff.Agree(r, files[i].want) {
				found++
			}
		}
	}
	if found == 0 {
		t.Fatal("no seed file reaches the head checksum's check: the replay cannot see it removed")
	}
}

// binFuzzProbeRun is the verdict of the probe on data read as value, resealed when reseal is set.
func binFuzzProbeRun(t *testing.T, value string, data []byte, reseal bool) bindiff.Result {
	t.Helper()
	bin, dir := binFuzzProbeOf(t)
	p := filepath.Join(t.TempDir(), "in"+binExt)
	writeBytes(t, p, data)
	if reseal {
		value = binFuzzResealed + value
	}
	res, err := bindiff.Run(exec.Command(bin), []bindiff.Request{{Value: value, Path: p}})
	if err != nil {
		t.Fatalf("%v (in %s)", err, dir)
	}
	return res[0]
}

// BINARY.md section 5.2-5.4, ADR-0028 section 9.7 (the ruling of FuzzOpenBinary): the entry's reseal changes no byte of a good file, which is accepted; a one-byte change inside a chunk is refused at a checksum as it is, and resealed is judged past it, with binwire's verdict on the same file resealed (bindiff.Reseal) in full text.
func TestBinReaderResealPassesChecksums(t *testing.T) {
	b := bdProjectOf(t, binFuzzProject(t))
	for _, name := range binFuzzValues(t) {
		good := b.bins[name]
		if r := binFuzzProbeRun(t, name, good, true); !r.OK {
			t.Errorf("%s: a resealed good file is refused: %s", name, r.Text())
		}
		head := int(binary.LittleEndian.Uint32(good[binFuzzHeadSizeAt:]))
		changed := slices.Clone(good)
		changed[head+(len(good)-head)/2] ^= 1
		if r := binFuzzProbeRun(t, name, changed, false); r.OK || !strings.Contains(r.Err, binFuzzChecksum) {
			t.Errorf("%s: the changed file is not refused at a checksum: %s", name, r.Text())
		}
		got := binFuzzProbeRun(t, name, changed, true)
		if strings.Contains(got.Err, binFuzzChecksum) {
			t.Errorf("%s: the resealed file is still refused at a checksum: %s", name, got.Text())
		}
	}
}

// binFuzzBound is a file made of a good one whose framing the reseal must meet at its bounds.
type binFuzzBound struct {
	name   string
	change func(good []byte) []byte
}

// binFuzzBounds are the framing bounds of the entry's reseal (BINARY.md section 5.2-5.4): the head size at 0, 31, 32, the file's length, one past it, past its checksum and 2^32-1; the row count at 0, 1 and 2^32-1; a file cut inside its chunks.
func binFuzzBounds() []binFuzzBound {
	var out []binFuzzBound
	for _, h := range []func(n int) uint32{
		func(int) uint32 { return 0 }, func(int) uint32 { return binwire.MinHeadBytes - 1 }, func(int) uint32 { return binwire.MinHeadBytes },
		func(n int) uint32 { return uint32(n) }, func(n int) uint32 { return uint32(n) + 1 },
		func(n int) uint32 { return uint32(n) + binFuzzPastCrc }, func(int) uint32 { return math.MaxUint32 },
	} {
		out = append(out, binFuzzBound{"head size", func(good []byte) []byte {
			binary.LittleEndian.PutUint32(good[binFuzzHeadSizeAt:], h(len(good)))
			return good
		}})
	}
	for _, rows := range []uint32{0, 1, math.MaxUint32} {
		out = append(out, binFuzzBound{"row count", func(good []byte) []byte {
			binary.LittleEndian.PutUint32(good[binFuzzRowCountAt:], rows)
			return good
		}})
	}
	return append(out, binFuzzBound{"cut", func(good []byte) []byte {
		head := int(binary.LittleEndian.Uint32(good[binFuzzHeadSizeAt:]))
		return good[:head+(len(good)-head)/2]
	}})
}

// BINARY.md section 5.2-5.4: the entry's reseal meets each bound of the framing as bindiff.Reseal does, on every value's good file (a head size of 0, 31, 32, the length, one past it; a row count of 0, 1, 2^32-1; a file cut inside its chunks): the probe's verdict on the changed file resealed is binwire's on bindiff.Reseal of it, text and offset, and no sanitizer fires.
func TestBinReaderResealBounds(t *testing.T) {
	b := bdProjectOf(t, binFuzzProject(t))
	var files []bdFile
	for _, name := range binFuzzValues(t) {
		for i, bound := range binFuzzBounds() {
			changed := bound.change(slices.Clone(b.bins[name]))
			f := binFuzzFile(t, b, name, fmt.Sprintf("%s %d", bound.name, i), changed)
			files = append(files, f)
		}
	}
	bin, dir := binFuzzProbeOf(t)
	sealed := binFuzzResealedFiles(t, files)
	bdCompare(t, bdRun(t, map[string]string{"probe": bin}, dir, sealed), sealed)
}
