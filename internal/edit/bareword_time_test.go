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

// The sizes the word read is timed at, how many samples each takes the least of and how long one lasts, and the bound on
// their ratio: far above the step between the sizes, far below its square.
const (
	fewWords, manyWords = 1000, 8000
	wordSamples         = 3
	wordSample          = 50 * time.Millisecond
	wordRatio           = 28
)

// perRun is what one run of f takes, the least of wordSamples samples. A sample runs f until wordSample has gone by: one run
// may be shorter than a step of the host's clock, which Windows moves by up to 15.6 ms at a time.
func perRun(f func()) time.Duration {
	best := time.Duration(math.MaxInt64)
	for range wordSamples {
		start, took, runs := time.Now(), time.Duration(0), 0
		for took < wordSample {
			f()
			runs++
			took = time.Since(start)
		}
		best = min(best, took/time.Duration(runs))
	}
	return best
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

// foundTime is what a search of s for the words near the last score of the tree takes (perRun), and how many it finds.
func foundTime(t *testing.T, s *Snapshot) (time.Duration, int) {
	t.Helper()
	root, err := s.lookup(Path{Package: "d", Root: "waves"})
	if err != nil {
		t.Fatal(err)
	}
	words, _ := s.spelling(root, []string{"score"})
	found := 0
	took := perRun(func() { found = len(s.alike(words[len(words)-1], true)) })
	return took, found
}

// API.md E22, NFR-01: what a refused Undo reads to name its word's place grows as the text does.
func TestFoundWordLinear(t *testing.T) {
	short, few := foundTime(t, graphSnapshot(t, scoreTree(fewWords)))
	long, many := foundTime(t, graphSnapshot(t, scoreTree(manyWords)))
	if few != fewWords || many != manyWords {
		t.Fatalf("API.md E22: %d and %d words of one let, want %d and %d", few, many, fewWords, manyWords)
	}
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

// wordTime is what a read of the words spelling score in s takes (perRun), each judged as an edit bringing or taking the key
// judges it, and how many it judges.
func wordTime(t *testing.T, s *Snapshot) (time.Duration, int) {
	t.Helper()
	root, err := s.lookup(Path{Package: "d", Root: "waves"})
	if err != nil {
		t.Fatal(err)
	}
	words := 0
	took := perRun(func() {
		read, _ := s.spelling(root, []string{"score"})
		for _, w := range read {
			_, _ = w.namesValue(), w.hidesName()
		}
		words = len(read)
	})
	return took, words
}

// DECISIONS 798, NFR-01: what an edit reads to judge a key grows as the text does: eight times the entries of an importer whose
// field has the key's name cost about eight times as much, whether the edit's analysis holds the importer or not.
func TestBareWordsReadLinear(t *testing.T) {
	few, many := graphSnapshot(t, scoreTree(fewWords)), graphSnapshot(t, scoreTree(manyWords))
	short, words := wordTime(t, few)
	long, all := wordTime(t, many)
	if words != 2*fewWords || all != 2*manyWords {
		t.Fatalf("%d and %d words read, want %d and %d", words, all, 2*fewWords, 2*manyWords)
	}
	if long > wordRatio*short {
		t.Errorf("NFR-01: %d words in %v, %d in %v: more than %d times", words, short, all, long, wordRatio)
	}
	unread := packageSnapshot(t, scoreTree(fewWords), "d")
	short, _ = wordTime(t, unread)
	long, _ = wordTime(t, packageSnapshot(t, scoreTree(manyWords), "d"))
	if long > wordRatio*short {
		t.Errorf("NFR-01, the importer not analyzed: %v at %d entries, %v at %d: more than %d times", short, fewWords, long, manyWords, wordRatio)
	}
}
