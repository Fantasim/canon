package edit

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// The refs and the ambiguous words a Rename's read of them is timed at, and the bound on its ratio: read once, a hundred times
// as many words take about twice as long, read for each ref about sixty times.
const (
	vagueRefs           = 8000
	fewVague, manyVague = 10, 1000
	vagueRatio          = 11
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

// namedOf is the first read of the ambiguous words of vagueTree(vagueRefs, vague) among the refs to its entry, on a snapshot of
// its own, by a Rename, which must leave those refs out.
func namedOf(t *testing.T, vague int) func() {
	t.Helper()
	s := graphSnapshot(t, vagueTree(vagueRefs, vague))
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
	return func() {
		if left := len(l.refs) - len(NewSnapshot(s.a).named(l).refs); left != vague {
			t.Fatalf("DECISIONS 800: %d words left as written, want %d", left, vague)
		}
	}
}

// DECISIONS 800, NFR-01: a Rename finds the ambiguous words of a state once, not for each ref: with a hundred times as many ambiguous
// words, the same refs cost about the same.
func TestVagueWordsReadOnce(t *testing.T) {
	timed(t)
	short, long := fastest(namedOf(t, fewVague), namedOf(t, manyVague))
	if long > vagueRatio*short {
		t.Errorf("NFR-01: %v beside %d ambiguous words, %v beside %d: more than %d times", short, fewVague, long, manyVague, vagueRatio)
	}
	t.Logf("%d refs: %v beside %d ambiguous words, %v beside %d", vagueRefs, short, fewVague, long, manyVague)
}
