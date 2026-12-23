package format_test

import (
	"bytes"
	"errors"
	"flag"
	"hash/fnv"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// items are the nodes of f a Change may remove: the ones Rewrite accepts as items.
func items(f *syntax.File) []syntax.Node {
	var out []syntax.Node
	syntax.Inspect(f, func(n syntax.Node) bool {
		if n != nil && n != syntax.Node(f) && n.Kind() != syntax.KindDocComment && n.First() <= n.Last() {
			out = append(out, n)
		}
		return true
	})
	return out
}

// topOf is the byte range a change to n may touch: n's top-level declaration, with the blank
// line and the comments before it, the comment ending its last line, which a Remove takes with
// it, and the blank line after it (API.md M4, M6).
func topOf(f *syntax.File, n syntax.Node) (lo, hi int) {
	tops := slices.Concat(nodes(f.Decls), nodes(f.Amends), nodes(f.Entries))
	if f.Project != nil {
		tops = append(tops, f.Project)
	}
	at := f.Span(n).Start
	for _, d := range tops {
		s := f.Span(d)
		if s.Start <= at && at < s.End {
			lo = int(s.Start)
			for _, tr := range f.AppendLeading(nil, d.First()) {
				lo = min(lo, int(tr.Start))
			}
			return max(lo-1, 0), trailEnd(f, d.Last()) + len("\n\n")
		}
	}
	return 0, len(f.Src.Content)
}

// trailEnd is the end of token t and of the comments trailing it.
func trailEnd(f *syntax.File, t syntax.Tok) int {
	// FORMATTER.md §13 step 5
	hi := int(f.Tokens[t].End)
	for _, tr := range f.AppendTrailing(nil, t) {
		if _, ok := commentOf(f, tr); ok {
			hi = max(hi, int(tr.End))
		}
	}
	return hi
}

func nodes[N syntax.Node](ns []N) []syntax.Node {
	out := make([]syntax.Node, len(ns))
	for i, n := range ns {
		out[i] = n
	}
	return out
}

// checkRewrite checks API.md M5 and M6 on one Rewrite of an example: a fixed point, which
// differs from the example only inside the declaration holding n. It returns ErrChange and
// ErrText, which the caller judges; any other error fails the test.
func checkRewrite(t *testing.T, ex example, f *syntax.File, n syntax.Node, c format.Change) error {
	t.Helper()
	out, err := rewriteChecked(t, ex.path, f, []format.Change{c})
	if errors.Is(err, format.ErrChange) || errors.Is(err, format.ErrText) {
		return err
	}
	if err != nil {
		t.Fatalf("%s: change %d at %v: %v", ex.path, c.Kind, f.Span(n), err)
	}
	if again, err := formatText(t, ex.path, out); err != nil || !bytes.Equal(again, out) {
		t.Fatalf("%s: change %d at %v: not a fixed point: %v\n%s", ex.path, c.Kind, f.Span(n), err, lineDiff(out, again))
	}
	lo, hi := topOf(f, n)
	before := ex.data
	hi = min(hi, len(before))
	if !bytes.HasPrefix(out, before[:lo]) || !bytes.HasSuffix(out[lo:], before[hi:]) {
		t.Fatalf("%s: change %d at %v touched bytes outside %d to %d:\n%s", ex.path, c.Kind, f.Span(n), lo, hi, lineDiff(before, out))
	}
	var gone []syntax.Tok
	if c.Kind == format.Remove {
		gone = []syntax.Tok{n.First(), separatorOf(f, n)}
	}
	g := parse(t, ex.path, out).file
	if lost := lostComments(f, g, gone); len(lost) > 0 {
		t.Fatalf("%s: change %d at %v lost comments, or moved them to another token: %q (API.md M6)", ex.path, c.Kind, f.Span(n), lost)
	}
	if extra := extraComments(f, g, gone); c.Kind != format.Insert && extra != 0 {
		t.Fatalf("%s: change %d at %v left %d comments more than it kept (API.md M4):\n%s", ex.path, c.Kind, f.Span(n), extra, lineDiff(before, out))
	}
	return nil
}

// separatorOf is the last token of item n, or the comma after it.
func separatorOf(f *syntax.File, n syntax.Node) syntax.Tok {
	next := int(n.Last()) + 1
	for next < len(f.Tokens)-1 && f.Tokens[next].Kind == syntax.TokNL {
		next++
	}
	if f.Tokens[next].Kind == syntax.TokComma {
		return syntax.Tok(next)
	}
	return n.Last()
}

// lostComments are the comments of before that after lacks, each with the text of the token the
// formatter attaches it to, but for the ones attached to a token of gone, a removed item's
// (log-2026-09-29 M4 U1r).
func lostComments(before, after *syntax.File, gone []syntax.Tok) []string {
	have := map[string]int{}
	for _, c := range hostedComments(after, nil, true) {
		have[c]++
	}
	var lost []string
	for _, c := range hostedComments(before, gone, false) {
		if have[c] == 0 {
			lost = append(lost, c)
		}
		have[c]--
	}
	return lost
}

// extraComments is how many more comments after holds than the ones of before lostComments
// requires: a removed item's own comments leave with it, and no change adds one.
func extraComments(before, after *syntax.File, gone []syntax.Tok) int {
	// FORMATTER.md §13 step 5
	return len(format.CommentHosts(after)) - len(hostedComments(before, gone, false))
}

// hostedComments are f's comments as "token => comment", but for those attached to gone[0]
// to gone[1]; after, each also as " => comment", which one a kept comma holds is alone: a
// DECISIONS 216 comma is kept for the item after it, and removing that item frees it.
func hostedComments(f *syntax.File, gone []syntax.Tok, after bool) []string {
	hosts, kept := format.CommentHosts(f), format.KeptCommas(f)
	var out []string
	for i := range f.Tokens {
		for _, tr := range f.AppendTrailing(f.AppendLeading(nil, syntax.Tok(i)), syntax.Tok(i)) {
			s, ok := commentOf(f, tr)
			host, attached := hosts[int(tr.Start)]
			if !ok || !attached || len(gone) > 0 && gone[0] <= host && host <= gone[1] {
				continue
			}
			ht := f.Tokens[host]
			switch {
			case after:
				out = append(out, string(f.Src.Content[ht.Start:ht.End])+" => "+s, " => "+s)
			case kept[host]: // a DECISIONS 216 comma the settle may drop: its comment by text only
				out = append(out, " => "+s)
			default:
				out = append(out, string(f.Src.Content[ht.Start:ht.End])+" => "+s)
			}
		}
	}
	return out
}

// full runs the property tests on every node and position rather than on a sample.
var full = flag.Bool("format.full", false, "run the format property tests unsampled")

// every is the sampling step of a property test: step by default, 1 with -format.full.
func every(step int) int {
	if *full {
		return 1
	}
	return step
}

// sampled is whether node i of the input named key is in the 1-in-step sample: the index, moved by
// a stable hash of the key alone, is a multiple of step, so adding an example moves no sample.
func sampled(key string, i, step int) bool {
	step = every(step)
	h := fnv.New32a()
	h.Write([]byte(key))
	return (uint32(i)+h.Sum32())%uint32(step) == 0
}

// The sampling steps of TestRewriteExamples, and the least it must rewrite with them: a Remove
// of every item sampled, a Replace of every sampled node an item holds, an Insert and two Moves
// in every sampled list literal, Moves needing minMoved items (log-2026-09-29 M4 U1r, U1b).
const (
	removeEvery, insertEvery                   = 43, 5
	floorRemoved, floorReplaced, floorInserted = 55, 250, 80
	floorMoved, minMoved                       = 60, 2
	partLen                                    = 100 // the items of one part
)

// part is the items lo to hi of input k: a row of the examples' tests, so that the largest example, cut in many, does
// not run on alone after every other.
type part struct{ k, lo, hi int }

// partsOf cuts the n(k) items of each of the inputs, in order, into parts of partLen.
func partsOf(inputs int, n func(k int) int) []part {
	var out []part
	for k := range inputs {
		for lo := 0; lo < n(k); lo += partLen {
			out = append(out, part{k, lo, min(lo+partLen, n(k))})
		}
	}
	return out
}

// rewrites counts the Rewrites TestRewriteExamples checked.
type rewrites struct{ removed, replaced, inserted, moved int }

// FORMATTER.md §13, API.md M5, M6 on the examples and the corpus: checkNode, insert/moveCopies.
func TestRewriteExamples(t *testing.T) {
	t.Parallel()
	inputs := append(exampleFiles(t), corpusWants(t)...)
	trees, nodes := make([]*syntax.File, len(inputs)), make([][]syntax.Node, len(inputs))
	for k, ex := range inputs {
		trees[k] = parse(t, ex.path, ex.data).file
		nodes[k] = items(trees[k])
	}
	parts := partsOf(len(inputs), func(k int) int { return len(nodes[k]) })
	counts := make([]rewrites, len(parts))
	each.Row(t, parts, func(p part) string { return inputs[p.k].key() }, func(t *testing.T, i int, p part) {
		counts[i] = rewritePart(t, inputs[p.k], trees[p.k], nodes[p.k], p)
	})
	var got rewrites
	for _, c := range counts {
		got.removed += c.removed
		got.replaced += c.replaced
		got.inserted += c.inserted
		got.moved += c.moved
	}
	t.Logf("%+v", got)
	floor := rewrites{floorRemoved, floorReplaced, floorInserted, floorMoved}
	if !*full && (got.removed < floor.removed || got.replaced < floor.replaced || got.inserted < floor.inserted || got.moved < floor.moved) {
		t.Errorf("%+v: fewer rewrites than %+v", got, floor)
	}
}

// rewritePart is TestRewriteExamples on the sampled nodes among p of f, whose nodes are nodes.
func rewritePart(t *testing.T, ex example, f *syntax.File, nodes []syntax.Node, p part) rewrites {
	t.Helper()
	var got rewrites
	for i := p.lo; i < p.hi; i++ {
		n := nodes[i]
		if sampled(ex.key(), i, insertEvery) {
			got.inserted += insertCopies(t, ex, f, n)
			got.moved += moveCopies(t, ex, f, n)
		}
		if !sampled(ex.key(), i, removeEvery) {
			continue
		}
		removed, replaced := checkNode(t, ex, f, n)
		got.removed += removed
		got.replaced += replaced
	}
	return got
}

// checkNode removes n, then writes its single-line text over it, and counts the Rewrites made:
// a Remove is refused for a node no list or file holds (ErrChange) or one the grammar needs, as
// the only argument of @codes(T) (ErrText); a Replace only in the header.
func checkNode(t *testing.T, ex example, f *syntax.File, n syntax.Node) (removed, replaced int) {
	t.Helper()
	if checkRewrite(t, ex, f, n, format.Change{Kind: format.Remove, Node: n}) == nil {
		removed = 1
	}
	flat, err := format.Flat(f, n)
	if err != nil {
		return removed, 0
	}
	lo, hi := topOf(f, n)
	err = checkRewrite(t, ex, f, n, format.Change{Kind: format.Replace, Node: n, Text: string(flat)})
	if err != nil && (lo != 0 || hi != len(f.Src.Content)) {
		t.Fatalf("%s: a Replace at %v inside a declaration was refused: %v", ex.path, f.Span(n), err)
	}
	if err == nil {
		replaced = 1
	}
	return removed, replaced
}

// insertCopies inserts the single-line text of the first item of list literal n first and
// last in it, and reports how many of these Rewrites were checked; each must be. A list inside
// an interpolation, part of its string, takes none.
func insertCopies(t *testing.T, ex example, f *syntax.File, n syntax.Node) int {
	t.Helper()
	var first syntax.Node
	count := 0
	switch l := n.(type) {
	case *syntax.BraceLit:
		if len(l.Items) == 0 || len(l.Clauses) > 0 {
			return 0
		}
		first, count = l.Items[0], len(l.Items)
	case *syntax.ListLit:
		if len(l.Elems) == 0 {
			return 0
		}
		first, count = l.Elems[0], len(l.Elems)
	default:
		return 0
	}
	flat, err := format.Flat(f, first)
	if err != nil || interpolated(f, n) {
		return 0
	}
	positions := []int{0, count}
	for _, at := range positions {
		if err := checkRewrite(t, ex, f, n, format.Change{Kind: format.Insert, List: n.First(), At: at, Text: string(flat)}); err != nil {
			t.Fatalf("%s: an Insert in the list at %v was refused: %v", ex.path, f.Span(n), err)
		}
	}
	return len(positions)
}

// moveCopies moves the first item of list literal n last and its last item first, and reports
// how many of these Rewrites were checked, every comment kept on its token (log-2026-09-29 M4
// U1b); each must be. A list inside an interpolation takes none, as for insertCopies.
func moveCopies(t *testing.T, ex example, f *syntax.File, n syntax.Node) int {
	t.Helper()
	var ns []syntax.Node
	switch l := n.(type) {
	case *syntax.BraceLit:
		if len(l.Clauses) == 0 {
			ns = nodes(l.Items)
		}
	case *syntax.ListLit:
		ns = nodes(l.Elems)
	}
	if len(ns) < minMoved || interpolated(f, n) {
		return 0
	}
	moves := []format.Change{
		{Kind: format.Move, Node: ns[0], List: n.First(), At: len(ns)},
		{Kind: format.Move, Node: ns[len(ns)-1], List: n.First(), At: 0},
	}
	for _, c := range moves {
		if err := checkRewrite(t, ex, f, n, c); err != nil {
			t.Fatalf("%s: a Move in the list at %v was refused: %v", ex.path, f.Span(n), err)
		}
	}
	return len(moves)
}

// interpolated reports n inside an interpolation of f, which the formatter keeps byte for byte
// with its string.
func interpolated(f *syntax.File, n syntax.Node) bool {
	// FORMATTER.md §5, §10
	in := false
	syntax.Inspect(f, func(c syntax.Node) bool {
		if q, ok := c.(*syntax.Interp); ok && q.First() <= n.First() && n.Last() <= q.Last() {
			in = true
		}
		return !in
	})
	return in
}

// corpusWants are the expected outputs of the corpus, fixed points (FORMATTER.md §12).
func corpusWants(t testing.TB) []example {
	t.Helper()
	cases, err := golden.Load("testdata/fmt/*.txtar")
	if err != nil {
		t.Fatal(err)
	}
	out := make([]example, 0, len(cases))
	for _, c := range cases {
		want, err := c.Want()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, example{path: c.Archive.Files[0].Name, data: want, from: c.Path})
	}
	return out
}
