package edit

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/build"
)

// The sizes the word read is timed at, how many runs each takes the fastest of, and the bound on their ratio: far above the
// step between the sizes, far below its square. A run of the many is shorter than the slice a loaded host gives a process.
const (
	fewWords, manyWords = 125, 1000
	wordRuns            = 50
	wordRatio           = 22
)

// fastest is the least time a run of few takes, and one of many, by turns: on a loaded host some run of each is not
// interrupted, where a mean holds the waits too. The clock is a benchmark's: time.Now on Windows steps by up to 15.6 ms.
func fastest(few, many func()) (short, long time.Duration) {
	best := [...]time.Duration{math.MaxInt64, math.MaxInt64}
	for range wordRuns {
		for i, f := range []func(){few, many} {
			var clock testing.B
			clock.StartTimer()
			f()
			clock.StopTimer()
			best[i] = min(best[i], clock.Elapsed())
		}
	}
	return best[0], best[1]
}

// timed skips a test that bounds what fastest returns under the race detector: a run is then longer than the slice a loaded
// host gives a process, so that none may go uninterrupted. The same test runs without the detector.
func timed(t *testing.T) {
	t.Helper()
	if raceOn {
		t.Skip("the race detector's own time is counted as the program's")
	}
}

// scoreTree is a table d:waves and a package e importing it, whose own table and maps spell score n times each: a field, a key.
func scoreTree(n int) rowsFS {
	var b strings.Builder
	b.WriteString("/// E.\npackage e\n\nimport d\n\n/// Row.\nrecord Row {\n  /// Score.\n  score: Int = 0\n}\n\n/// Rows.\nlet rows: table Row = {\n")
	for i := range n {
		fmt.Fprintf(&b, "  r%d { score: %d }\n", i, i)
	}
	b.WriteString("}\n\n/// Maps.\nlet maps: [{ref d.waves: Int}] = [\n")
	for i := range n {
		fmt.Fprintf(&b, "  { score: %d },\n", i)
	}
	b.WriteString("]\n")
	return rowsFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")},
		"law/d/d.canon":     {Data: []byte("/// D.\npackage d\n\n/// Wave.\nrecord Wave {}\n\n/// Waves.\nlet waves: table Wave = {\n  score {}\n}\n")},
		"law/e/e.canon":     {Data: []byte(b.String())},
	}
}

// wavesOf is the root d:waves of s.
func wavesOf(t *testing.T, s *Snapshot) rootRef {
	t.Helper()
	root, err := s.lookup(Path{Package: "d", Root: "waves"})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// searchOf is a search of the snapshot of scoreTree(n) for the words near the last score of the tree, which must find n.
func searchOf(t *testing.T, n int) func() {
	t.Helper()
	s := graphSnapshot(t, scoreTree(n))
	words, _ := s.spelling(wavesOf(t, s), []string{"score"})
	return func() {
		if found := len(s.alike(words[len(words)-1], true)); found != n {
			t.Fatalf("API.md E22: %d words of one let, want %d", found, n)
		}
	}
}

// API.md E22, NFR-01: what a refused Undo reads to name its word's place grows as the text does.
func TestFoundWordLinear(t *testing.T) {
	timed(t)
	short, long := fastest(searchOf(t, fewWords), searchOf(t, manyWords))
	if long > wordRatio*short {
		t.Errorf("NFR-01: %v at %d entries, %v at %d: more than %d times", short, fewWords, long, manyWords, wordRatio)
	}
	t.Logf("%v at %d entries, %v at %d", short, fewWords, long, manyWords)
}

// packageSnapshot is the snapshot of tree, package pkg alone analyzed.
func packageSnapshot(t *testing.T, tree rowsFS, pkg string) *Snapshot {
	t.Helper()
	p, err := build.Open(tree, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), []string{pkg})
	if err != nil {
		t.Fatal(err)
	}
	return NewSnapshot(a)
}

// readOf is a read of the words spelling score in s, each judged as an edit bringing or taking the key judges it, which must
// be want.
func readOf(t *testing.T, s *Snapshot, want int) func() {
	t.Helper()
	root := wavesOf(t, s)
	return func() {
		read, _ := s.spelling(root, []string{"score"})
		for _, w := range read {
			_, _ = w.namesValue(), w.hidesName()
		}
		if len(read) != want {
			t.Fatalf("DECISIONS 798: %d words read, want %d", len(read), want)
		}
	}
}

// DECISIONS 798, NFR-01: what an edit reads to judge a key grows as the text does: eight times the entries of an importer whose
// field has the key's name cost about eight times as much, whether the edit's analysis holds the importer or not.
func TestBareWordsReadLinear(t *testing.T) {
	timed(t)
	few, many := scoreTree(fewWords), scoreTree(manyWords)
	for _, c := range []struct {
		name      string
		few, many func()
	}{
		{"the importer analyzed", readOf(t, graphSnapshot(t, few), 2*fewWords), readOf(t, graphSnapshot(t, many), 2*manyWords)},
		{"the importer not analyzed", readOf(t, packageSnapshot(t, few, "d"), 0), readOf(t, packageSnapshot(t, many, "d"), 0)},
	} {
		short, long := fastest(c.few, c.many)
		if long > wordRatio*short {
			t.Errorf("NFR-01, %s: %v at %d entries, %v at %d: more than %d times", c.name, short, fewWords, long, manyWords, wordRatio)
		}
		t.Logf("%s: %v at %d entries, %v at %d", c.name, short, fewWords, long, manyWords)
	}
}
