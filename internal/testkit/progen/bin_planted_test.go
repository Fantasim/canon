package progen_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/ir"
)

// bplant is a fault planted in the generated readers of one target: the outputs whose path ends with suffix have site
// replaced by with; the run must then fail with want, its drivers bounded by limit (0: -progen.binlimit).
type bplant struct {
	name         string
	target       ir.Target
	suffix, site string
	with, want   string
	limit        time.Duration
}

// bplants are the checks TestBinReadersPlanted removes, one a target: each reader must then disagree with binwire.
var bplants = []bplant{
	{"go chunk checksum", ir.TargetGo, binGoRuntime, binPlantSite, binPlantWith, binDisagrees, 0},
	{"cpp Bool byte", ir.TargetCpp, binCppRuntime, binCppSite, binCppWith, binDisagrees, 0},
	{"ts padded varint", ir.TargetTS, binTSExt, binTSSite, binTSWith, binDisagrees, 0},
	{"c chunk checksum", ir.TargetC, binCBinRuntime, binCChunkSite, binCChunkWith, binDisagrees, 0},
}

// bhangs are the endless loops TestBinReadersTimeout plants in the Go and C readers' chunk reads.
var bhangs = []bplant{
	{"go endless loop", ir.TargetGo, binGoRuntime, binPlantSite, binHangWith + binPlantSite, binNoEnd, binHangLimit},
	{"c endless loop", ir.TargetC, binCBinRuntime, binCChunkSite, binCHangWith + binCChunkSite, binNoEnd, binHangLimit},
}

// bdriversOf builds the drivers of one target.
var bdriversOf = map[ir.Target]func(b *bbuilt, t *testing.T, work string) ([]*bdriver, error){
	ir.TargetGo: func(b *bbuilt, _ *testing.T, work string) ([]*bdriver, error) { return b.goDrivers(work) },
	ir.TargetCpp: func(b *bbuilt, t *testing.T, work string) ([]*bdriver, error) {
		ds, errs := b.cppDrivers(t, work)
		return ds, errors.Join(errs...)
	},
	ir.TargetTS: func(b *bbuilt, t *testing.T, work string) ([]*bdriver, error) { return b.tsDrivers(t, work) },
	ir.TargetC: func(b *bbuilt, t *testing.T, work string) ([]*bdriver, error) {
		ds, errs := b.cDrivers(work, cBuildsAll(t)[:1])
		return ds, errors.Join(errs...)
	},
}

// TestBinReadersPlanted proves TestBinReaders can fail in every target: with one check removed from the generated Go,
// C++, C or TypeScript reader of one program, that reader disagrees with binwire.Verdict on some mutant.
func TestBinReadersPlanted(t *testing.T) {
	t.Parallel()
	b, progs := plantBase(t)
	for _, pl := range hosted(bplants) {
		runPlant(t, b, progs, pl)
	}
}

// TestBinReadersTimeout proves a reader that never ends fails the run instead of hanging it (SPEC §1, always finishes).
func TestBinReadersTimeout(t *testing.T) {
	b, progs := plantBase(t)
	for _, pl := range hosted(bhangs) {
		runPlant(t, b, progs, pl)
	}
}

// hosted are the plants of a target whose readers this host judges.
func hosted(plants []bplant) []bplant {
	targets := readerTargets(hostOS)
	return slices.DeleteFunc(slices.Clone(plants), func(pl bplant) bool { return !slices.Contains(targets, pl.target) })
}

// TestBinReadersHosts: off Linux the C readers alone are left out.
func TestBinReadersHosts(t *testing.T) {
	for goos, want := range binHostTargets { //canon:unordered each host alone
		if got := readerTargets(goos); len(got) != want || slices.Contains(got, ir.TargetC) != readsC(goos) {
			t.Errorf("%s: reader targets %v", goos, got)
		}
	}
}

// plantBase builds case 0 of TestBinReaders, its outputs the plants edit.
func plantBase(t *testing.T) (*bbuilt, []*bprog) {
	t.Helper()
	progs := binBatchProgs(t, 0, 1)
	if len(progs) == 0 {
		t.Fatalf("case 0 seed %d does not build", caseSeed(suiteBinReaders, 0))
	}
	dir, err := writeBinProgs(progs)
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildBin(dir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return b, progs
}

// runPlant builds pl's target's drivers over a copy of b's outputs with pl planted, runs them on case 0's files and
// mutants, and fails unless some failure holds pl.want.
func runPlant(t *testing.T, b *bbuilt, progs []*bprog, pl bplant) {
	t.Helper()
	planted := *b
	planted.out = maps.Clone(b.out)
	n := 0
	for q, body := range planted.out { //canon:unordered each file alone
		if strings.HasSuffix(q, pl.suffix) && strings.Contains(string(body), pl.site) {
			planted.out[q] = []byte(strings.Replace(string(body), pl.site, pl.with, 1))
			n++
		}
	}
	if n == 0 {
		t.Fatalf("%s: no generated *%s holds %q", pl.name, pl.suffix, pl.site)
	}
	work := filepath.Join(t.TempDir(), binWorkDir)
	drivers, err := bdriversOf[pl.target](&planted, t, work)
	if err != nil || len(drivers) == 0 {
		t.Fatalf("%s: %d drivers: %v", pl.name, len(drivers), err)
	}
	for _, d := range drivers {
		d.limit = orLimit(pl.limit, d.limit)
	}
	d := diffAll(drivers, work, func(d *bdriver) ([]bcase, error) { return planted.readerCases(d, progs) })
	i := slices.IndexFunc(d.failures, func(f string) bool { return strings.Contains(f, pl.want) })
	if i < 0 {
		t.Fatalf("%s: no failure holds %q on %d files (failures: %q)", pl.name, pl.want, d.read, d.failures)
	}
	t.Logf("%s: %d failures on %d files, the first: %s", pl.name, len(d.failures), d.read, clip(d.failures[i]))
}

// orLimit is limit, or def when limit is 0.
func orLimit(limit, def time.Duration) time.Duration {
	if limit == 0 {
		return def
	}
	return limit
}
