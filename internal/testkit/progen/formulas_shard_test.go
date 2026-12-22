package progen_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// -progen.shard and -progen.shards split TestFormulas's cases between processes (make
// fuzz-formulas). The shards of one seed run, between them, the cases of the unsharded run.
var (
	flagShard  = flag.Int("progen.shard", 0, "TestFormulas: which of -progen.shards this process runs, from 0")
	flagShards = flag.Int("progen.shards", 1, "TestFormulas: shards the cases are split into")
)

// formulaShard is the cases [from, to) of shard k of shards over n cases. It cuts between
// batches, so every batch a shard builds is a batch of the unsharded run, unless a case crashes
// (the batches then restart after it).
func formulaShard(n, k, shards int) (int, int) {
	batches := (n + formulasBatch - 1) / formulasBatch
	return batches * k / shards * formulasBatch, min(n, batches*(k+1)/shards*formulasBatch)
}

// formulaBatches are the case ranges cases from..to are built in.
func formulaBatches(from, to int) [][2]int {
	var out [][2]int
	for ; from < to; from += formulasBatch {
		out = append(out, [2]int{from, min(from+formulasBatch, to)})
	}
	return out
}

// judgesCoverage tells the one process of a seed's run that judges coverage over all its cases:
// the unsharded run or shard 0, and never a replay from -progen.from. Read it before takeShard.
func judgesCoverage() bool { return *flagFrom == 0 && *flagShard == 0 }

// takeShard limits this process to its shard of n cases: it sets -progen.from, which the
// supervising loop starts at and hands its children, and returns the case to stop before.
func takeShard(t testing.TB, n int) int {
	t.Helper()
	if *flagShards == 1 && *flagShard == 0 {
		return n
	}
	if *flagShard < 0 || *flagShard >= *flagShards || *flagFrom != 0 {
		t.Fatalf(badShardFormat, *flagShard, *flagShards, *flagFrom)
	}
	from, to := formulaShard(n, *flagShard, *flagShards)
	t.Cleanup(func() { *flagFrom = 0 })
	*flagFrom = from
	t.Logf(shardFormat, *flagShard, *flagShards, from, to)
	return to
}

// shardTB is the testing.TB takeShard is given by a test: it records a refusal and the cleanups.
type shardTB struct {
	testing.TB
	refused  string
	cleanups []func()
}

func (s *shardTB) Helper()             {}
func (s *shardTB) Logf(string, ...any) {}
func (s *shardTB) Cleanup(f func())    { s.cleanups = append(s.cleanups, f) }
func (s *shardTB) Fatalf(format string, args ...any) {
	s.refused = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// shardRun is what takeShard did: the cases it limits the process to, its refusal, and
// -progen.from after its cleanups.
type shardRun struct {
	start, end, after int
	refused           string
}

// takeShardAs runs takeShard over n cases as a process given these flags would.
func takeShardAs(n, k, shards, from int) shardRun {
	*flagShard, *flagShards, *flagFrom = k, shards, from
	tb, r, done := &shardTB{}, shardRun{}, make(chan struct{})
	go func() {
		defer close(done)
		r.end = takeShard(tb, n)
	}()
	<-done
	r.start, r.refused = *flagFrom, tb.refused
	for _, f := range tb.cleanups {
		f()
	}
	r.after = *flagFrom
	return r
}

// restoreShardFlags puts the flags the shard tests set back when t ends.
func restoreShardFlags(t *testing.T) {
	t.Helper()
	k, shards, from := *flagShard, *flagShards, *flagFrom
	t.Cleanup(func() { *flagShard, *flagShards, *flagFrom = k, shards, from })
}

// TestFormulaShards (DECISIONS 546: every seed's cases are tested): the shards takeShard gives
// build, in order, exactly the unsharded run's batches, so no case is missing or run twice,
// whether or not the cases divide evenly into batches and shards.
func TestFormulaShards(t *testing.T) {
	restoreShardFlags(t)
	for _, n := range shardCaseCounts {
		whole := formulaBatches(0, n)
		for _, shards := range shardCounts {
			if got := shardedBatches(t, n, shards); !slices.Equal(got, whole) {
				t.Errorf("n=%d, %d shards: batches %v, the whole run's %v", n, shards, got, whole)
			}
		}
	}
}

// shardedBatches are the batches the shards of n cases build, shard after shard.
func shardedBatches(t *testing.T, n, shards int) [][2]int {
	t.Helper()
	var got [][2]int
	for k := range shards {
		r := takeShardAs(n, k, shards, 0)
		if r.refused != "" || r.after != 0 {
			t.Errorf("n=%d, shard %d of %d: refused %q, -progen.from left at %d", n, k, shards, r.refused, r.after)
		}
		got = append(got, formulaBatches(r.start, r.end)...)
	}
	return got
}

// TestFormulaShardRefused (DECISIONS 546): a shard out of range, or with -progen.from, which
// would test other cases than the seed's, fails the run.
func TestFormulaShardRefused(t *testing.T) {
	restoreShardFlags(t)
	for _, c := range shardRefusals {
		if r := takeShardAs(shortFormulas, c.shard, c.shards, c.from); r.refused == "" {
			t.Errorf("shard %d of %d from %d: taken as cases [%d, %d)", c.shard, c.shards, c.from, r.start, r.end)
		}
	}
	if r := takeShardAs(shortFormulas, 0, 1, 1); r.refused != "" || r.start != 1 || r.end != shortFormulas {
		t.Errorf("an unsharded replay from case 1: %+v", r)
	}
}

// TestFormulaShardCoverage (DECISIONS 546, DECISIONS 261's judge): of a seed's shards exactly
// shard 0 judges coverage, and a replay from -progen.from does not.
func TestFormulaShardCoverage(t *testing.T) {
	restoreShardFlags(t)
	for _, shards := range shardCounts {
		for k := range shards {
			*flagShard, *flagShards, *flagFrom = k, shards, 0
			if got := judgesCoverage(); got != (k == 0) {
				t.Errorf("shard %d of %d judges coverage: %v", k, shards, got)
			}
		}
	}
	*flagShard, *flagShards, *flagFrom = 0, 1, 1
	if judgesCoverage() {
		t.Error("a replay from case 1 judges coverage")
	}
}

// inTempDir runs the rest of the test in an empty directory. It returns by os.Chdir, which the
// test log records: t.Chdir's own way back is not in it, and go test would then resolve every
// later open of the package there and miss a changed example.
func inTempDir(t *testing.T) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Error(err)
		}
	})
	t.Chdir(t.TempDir())
}

// TestFormulaKeptSeenLate (DECISIONS 546's kept counterexample): an archive another shard wrote
// after this process started stands for its failure.
func TestFormulaKeptSeenLate(t *testing.T) {
	keptArchives() // the snapshot a process takes before another shard writes
	inTempDir(t)
	c := &progen.Counterexample{Suite: suiteFormulas, Name: propFormulas, Sig: lateSig, Files: progen.NewProject()}
	if err := os.MkdirAll(keptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keptDir, lateSig+txtarExt), c.Format(), 0o644); err != nil {
		t.Fatal(err)
	}
	if !alreadyKept(c.Suite, c.Name, c.Sig) {
		t.Error("an archive written after the start is not seen")
	}
}

// TestFormulaKeptVariants (DECISIONS 546's kept counterexample, 200's mutation suite): the two
// message variants one process meets are both kept, its own archives matching by exact signature.
func TestFormulaKeptVariants(t *testing.T) {
	keptArchives() // the earlier runs' snapshot, which holds neither variant
	inTempDir(t)
	if err := os.MkdirAll(keptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, sig := range []string{variantSigA, variantSigB} {
		if alreadyKept(suiteMutation, variantName, sig) {
			t.Fatalf("%s counts as already kept", sig)
		}
		c := &progen.Counterexample{Suite: suiteMutation, Name: variantName, Sig: sig, Born: bornOf(suiteMutation, sig), Files: progen.NewProject()}
		if err := os.WriteFile(freeName(filepath.Join(keptDir, variantName)), c.Format(), 0o644); err != nil {
			t.Fatal(err)
		}
		if !alreadyKept(c.Suite, c.Name, sig) {
			t.Errorf("%s, just kept, does not count as kept", sig)
		}
	}
}
