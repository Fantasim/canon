//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// The bench's flags (ADR-0027 §13.4); make bench-conform sets them. A zero -vectorgen.n skips it.
var (
	flagBenchN     = flag.Int("vectorgen.n", 0, "run TestBenchConform with this many captured calls (make bench-conform)")
	flagBenchRecvs = flag.String("vectorgen.recvs", defaultRecvs, "the receiver counts to bench, space-separated")
)

// errBadRecvs is a -vectorgen.recvs entry that is no whole number.
var errBadRecvs = errors.New("-vectorgen.recvs must be whole numbers")

// The bench's names and constants.
const (
	defaultRecvs    = "0 200"
	megabyte        = 1e6
	kilobyte        = 1e3
	tailBytes       = 4000
	benchSeedValue  = 1
	optO1           = "-O1"
	optO2           = "-O2"
	binSuffix       = ".bin"
	compileSuffix   = " compile"
	runSuffix       = " run"
	stepGoTest      = "go test"
	stepNode        = "node --test"
	stepFmt         = "  %-22s %7.2f s %8.0f MB peak RSS of the largest process"
	rowFmt          = "probe n=%d recv=%d: %d vectors; go %.0f KB, cpp %.0f KB, ts %.0f KB"
	goOut           = "probe/out/go"
	cppOut          = "probe/out/cpp"
	mainCpp         = "main.cpp"
	genCpp          = "probe.gen.cpp"
	conformanceCpp  = "probe_conformance.gen.cpp"
	probeDir        = "probe/out"
	probeTS         = "probe/out/probe.ts"
	probeTSTest     = "probe/out/probe.conformance.test.ts"
	probeTSTestJS   = "probe.conformance.test.js"
	goConformance   = "probe/out/go/probe_conformance_test.go"
	tsBuild         = "tsbuild"
	packageJSON     = "package.json"
	packageJSONText = "{\"type\":\"module\"}\n"
	vectorRowPrefix = "    {"
	mainCppText     = "#include \"probe.gen.h\"\n\nint main() { return probe::conformance::RunProbeConformance() == 0 ? 0 : 1; }\n"
	benchTimeout    = 15 * time.Minute
	cacheDir        = ".canon" // canon's state directory in a project (CLI.md §2.7)
)

// recvCounts are the receiver counts of a -vectorgen.recvs list.
func recvCounts(list string) ([]int, error) {
	var counts []int
	for _, f := range strings.Fields(list) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q: %w", f, errBadRecvs)
		}
		counts = append(counts, n)
	}
	return counts, nil
}

// fileSize is the size of the file at dir/rel in bytes.
func fileSize(t *testing.T, dir, rel string) float64 {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return float64(info.Size())
}

// vectorRows counts the rows of the C++ conformance table: its lines opening a braced initializer.
func vectorRows(t *testing.T, dir string, n int) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, cppOut, conformanceCpp))
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Count(data, []byte("\n"+vectorRowPrefix))
	if rows < n {
		t.Fatalf("%d table rows for %d captured calls: every test call stays a vector (DECISIONS 542)", rows, n)
	}
	return rows
}

// benchRow writes the probe of n calls over recv receivers, runs it through canon and every
// target, and logs its figures; any failing compile or run fails the test.
func benchRow(ctx context.Context, t *testing.T, bin string, n, recv int) {
	t.Helper()
	dir := t.TempDir()
	if err := writeProject(dir, newProbe(benchSeedValue, n, recv)); err != nil {
		t.Fatal(err)
	}
	steps := canonSteps(ctx, t, bin, dir)
	t.Logf(rowFmt, n, recv, vectorRows(t, dir, n), fileSize(t, dir, goConformance)/kilobyte,
		fileSize(t, dir, cppOut+"/"+conformanceCpp)/kilobyte, fileSize(t, dir, probeTSTest)/kilobyte)
	steps = append(steps, runGo(ctx, t, dir)...)
	steps = append(steps, runCxx(ctx, t, dir)...)
	steps = append(steps, runTS(ctx, t, dir)...)
	for _, s := range steps {
		t.Log(s.String())
	}
}

// ADR-0027 §13.4(b), DECISIONS 542, DECISIONS 543: the scale bench; any failing target fails it.
func TestBenchConform(t *testing.T) {
	if *flagBenchN <= 0 {
		t.Skip("guarded by -vectorgen.n: run with `make bench-conform`")
	}
	recvs, err := recvCounts(*flagBenchRecvs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), benchTimeout)
	defer cancel()
	bin := benchkit.BuildCanon(ctx, t)
	t.Log(benchkit.Machine())
	for _, recv := range recvs {
		benchRow(ctx, t, bin, *flagBenchN, recv)
	}
}
