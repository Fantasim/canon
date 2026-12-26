package libfuzz

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Run is one fuzzer: its binary, the directory it works in, -max_len, an optional dictionary, how many jobs and workers
// and for how long.
type Run struct {
	Bin, Work, Dict string
	MaxLen, Jobs    int
	Total           time.Duration
}

// Corpus is where the run's new units land.
func (r Run) Corpus() string { return filepath.Join(r.Work, corpusName) }

// Seeds is where the run's seeds are read from.
func (r Run) Seeds() string { return filepath.Join(r.Work, seedsName) }

// limits are the bounds on one input, the run's and the merge's.
func (r Run) limits() []string {
	return []string{maxLenFlag + strconv.Itoa(r.MaxLen), timeoutFlag + strconv.Itoa(timeoutSeconds), rssFlag + strconv.Itoa(rssLimitMB)}
}

// args are the fuzzer's flags and directories: the corpus, then the seeds.
func (r Run) args() []string {
	out := append(r.limits(),
		jobsFlag+strconv.Itoa(r.Jobs), workersFlag+strconv.Itoa(r.Jobs), totalFlag+strconv.Itoa(int(r.Total.Seconds())),
		statsFlag, artifactFlag+r.Work+string(filepath.Separator))
	if r.Dict != "" {
		out = append(out, dictFlag+r.Dict)
	}
	return append(out, r.Corpus(), r.Seeds())
}

// Fuzz runs the fuzzer, logs what it prints and fails t with Failure when it exits with an error or runs Margin past
// its time.
func (r Run) Fuzz(t testing.TB) {
	t.Helper()
	out, err := r.execute(r.Total+Margin, r.args())
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(r.Failure(err))
	}
}

// Merge adds to the directory keep the units of the run's corpus that add coverage, and gives what libFuzzer prints;
// it is killed past limit, when one is set.
func (r Run) Merge(keep string, limit time.Duration) ([]byte, error) {
	return r.execute(limit, append([]string{mergeFlag}, append(r.limits(), keep, r.Corpus())...))
}

// execute runs the fuzzer in Work and gives all it prints; a limit above 0 kills it then.
func (r Run) execute(limit time.Duration, args []string) ([]byte, error) {
	var out bytes.Buffer
	// Not exec.CommandContext: gosec G204 reads its variable path as a tainted launch (as testkit/shell does).
	cmd := &exec.Cmd{Path: r.Bin, Args: append([]string{r.Bin}, args...), Dir: r.Work, Stdout: &out, Stderr: &out, WaitDelay: Margin}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf(runFmt, r.Bin, err)
	}
	if limit > 0 {
		timer := time.AfterFunc(limit, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
	}
	if err := cmd.Wait(); err != nil {
		return out.Bytes(), fmt.Errorf(runFmt, r.Bin, err)
	}
	return out.Bytes(), nil
}

// Failure is the message of a fuzzer that failed with err: the end of each worker log under Work.
func (r Run) Failure(err error) string {
	logs, _ := filepath.Glob(filepath.Join(r.Work, logGlob))
	var tails strings.Builder
	for _, path := range logs {
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			continue
		}
		fmt.Fprintf(&tails, logHeadFmt, filepath.Base(path), Tail(b))
	}
	return fmt.Sprintf(failureFmt, err, tails.String())
}

// Tail is the end of a report.
func Tail(b []byte) []byte { return b[max(0, len(b)-tailBytes):] }
