package edit

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// vagueTree is a package whose list names its table's entry solo refs times, and whose functions' parameter makes the word
// ambiguous vague times.
func vagueTree(refs, vague int) rowsFS {
	var b strings.Builder
	b.WriteString("/// D.\npackage d\n\n/// Wave.\nrecord Wave {}\n\n/// Waves.\nlet waves: table Wave = {\n  solo {}\n}\n\n/// Uses.\nlet uses: [ref waves] = [\n")
	b.WriteString(strings.Repeat("  solo,\n", refs) + "]\n")
	for i := range vague {
		fmt.Fprintf(&b, "\n/// F.\nfn f%d(solo: ref waves) -> ref waves {\n  return solo\n}\n", i)
	}
	return rowsFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")},
		"law/d/d.canon":     {Data: []byte(b.String())},
	}
}

// vagueTime is the fastest of wordRuns first reads of the ambiguous words of vagueTree(refs, vague) among the refs to its entry,
// each on a snapshot of its own, and how many refs a Rename leaves out.
func vagueTime(t *testing.T, refs, vague int) (time.Duration, int) {
	t.Helper()
	s := graphSnapshot(t, vagueTree(refs, vague))
	p, err := Parse("d:waves.solo")
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.open(p)
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.refsOf(context.Background(), res.Resolved)
	if err != nil {
		t.Fatal(err)
	}
	best, left := time.Duration(0), 0
	for i := range wordRuns {
		fresh := NewSnapshot(s.a)
		start := time.Now()
		kept := fresh.named(l)
		if took := time.Since(start); i == 0 || took < best {
			best = took
		}
		left = len(l.refs) - len(kept.refs)
	}
	return best, left
}

// DECISIONS 800, NFR-01: a Rename finds the ambiguous words of a state once, not for each ref: with a hundred times as many ambiguous
// words, the same refs cost about the same.
func TestVagueWordsReadOnce(t *testing.T) {
	const fewVague, manyVague = 10, 1000
	short, left := vagueTime(t, manyWords, fewVague)
	long, all := vagueTime(t, manyWords, manyVague)
	if left != fewVague || all != manyVague {
		t.Fatalf("DECISIONS 800: %d and %d words left as written, want %d and %d", left, all, fewVague, manyVague)
	}
	if long > wordRatio*short {
		t.Errorf("NFR-01: %v beside %d ambiguous words, %v beside %d: more than %d times", short, fewVague, long, manyVague, wordRatio)
	}
	t.Logf("%d refs: %v beside %d ambiguous words, %v beside %d", manyWords, short, fewVague, long, manyVague)
}
