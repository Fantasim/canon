package verify_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/verify"
	"golang.org/x/tools/txtar"
)

// The applied record scale case: the tries a depth's time is the least of, the growth allowed from
// the first depth to the last, the least time a growth is measured from, and the package's file.
const (
	appliedTries  = 3
	appliedGrowth = 16
	appliedFloor  = 5 * time.Millisecond
	appliedFile   = "p/p.canon"
	diffQFile     = "q/q.canon"
)

// appliedDepths are the depths the scale case checks, smallest first: each level doubles the
// places of the leaf, 2^14 more from the first to the last.
var appliedDepths = []int{12, 19, 26}

// appliedHead is package p: the enum, T(k) holding itself at l and r, and B holding k and a T(k).
const appliedHead = "/// P.\npackage p\n\n/// K.\nenum K { one, two }\n\n" +
	"/// T.\nrecord T(k: K) {\n  /// L.\n  l: T(k)?\n  /// R.\n  r: T(k)?\n}\n\n" +
	"/// B.\nrecord B {\n  /// K.\n  k: K\n  /// T.\n  t: T(k)\n}\n\n"

// appliedChain is package p: w0's t is {}, w_i's holds w_{i-1}'s at both l and r, each under
// k = one, and b holds the top. No emit.
func appliedChain(depth int) string {
	return appliedChainOf(appliedHead, "{}", depth)
}

// appliedChainOf is appliedChain over head, w0's t being leaf.
func appliedChainOf(head, leaf string, depth int) string {
	var src strings.Builder
	src.WriteString(head + "local let w0: B = { k: one, t: " + leaf + " }\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&src, "local let w%d: B = { k: one, t: { l: w%d.t, r: w%d.t } }\n", i, i-1, i-1)
	}
	fmt.Fprintf(&src, "\n/// Top.\nlet b: B = w%d\n", depth)
	return src.String()
}

// appliedArchive is src as package p, with no project file.
func appliedArchive(src string) *txtar.Archive {
	return &txtar.Archive{Files: []txtar.File{{Name: appliedFile, Data: []byte(src)}}}
}

// appliedProject writes a's packages under a new directory, with a project file.
func appliedProject(t *testing.T, a *txtar.Archive) string {
	t.Helper()
	b := *a
	b.Files = append([]txtar.File{{Name: projectFile, Data: []byte(projectOpen + "}\n")}}, a.Files...)
	return writeArchive(t, &b)
}

// appliedCheck checks src and is the time the check took; any finding fails the test.
func appliedCheck(t *testing.T, src string) time.Duration {
	t.Helper()
	p, err := build.Open(build.OS(), filepath.ToSlash(appliedProject(t, appliedArchive(src))), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := p.Check(context.Background(), nil)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings.List) > 0 {
		t.Fatalf("findings:\n%s", rendered(t, res.Findings))
	}
	return took
}

// appliedFastest is the least of appliedTries checks' times of src.
func appliedFastest(t *testing.T, src string) time.Duration {
	best := appliedCheck(t, src)
	for range appliedTries - 1 {
		best = min(best, appliedCheck(t, src))
	}
	return best
}

// EVALUATION.md §5, DECISIONS 687: a value shared under an applied record checks in linear time with no emit.
func TestSharedAppliedScale(t *testing.T) {
	first := appliedDepths[0]
	small := appliedFastest(t, appliedChain(first))
	for _, d := range appliedDepths[1:] {
		if took := appliedFastest(t, appliedChain(d)); took > appliedGrowth*max(small, appliedFloor) {
			t.Fatalf("depth %d: %v, depth %d: %v, more than %dx", first, small, d, took, appliedGrowth)
		}
	}
}

// limitDepths are the depths the known-limit shapes are timed at: each level doubles their walk.
var limitDepths = []int{8, 11, 14}

// limitShapes are the shapes DECISIONS 687 leaves to per-place walks (owed 117): T(k) holding, besides l and r, a
// non-empty map, whose walk reads its keys' marks, or an Int under a where, which runs at each place; each its head and leaf.
var limitShapes = []struct{ name, head, leaf string }{
	{"map", strings.Replace(appliedHead, "  /// L.\n", "  /// M.\n  m: {String: Int} = {}\n  /// L.\n", 1), `{ m: { "a": 1 } }`},
	{"where", strings.Replace(appliedHead, "  /// L.\n", "  /// N.\n  n: Int where it >= 0 = 0\n  /// L.\n", 1), "{ n: 1 }"},
}

// DECISIONS 687 (owed 117): the known-limit shapes' check times per depth, logged for the bench that starts from them.
func TestSharedAppliedLimits(t *testing.T) {
	for _, s := range limitShapes {
		for _, d := range limitDepths {
			t.Logf("%s depth %d: %v", s.name, d, appliedFastest(t, appliedChainOf(s.head, s.leaf, d)))
		}
	}
}

// The differential case: the programs drawn, the nodes of each, the most children a node holds in
// its list, the range a node's n is drawn in (its type allows less), the public lets holding a
// node, and one in how many draws gives a node's optional part.
const (
	diffSeeds    = 48
	diffMinNodes = 4
	diffMaxNodes = 14
	diffMaxList  = 3
	diffNMax     = 5
	diffRoots    = 3
	diffOneIn    = 4
)

// diffHead is package p of a drawn program: an enum with a retired member, a table with a retired
// entry, a type function, Q(k) holding a dependent field, T(k) holding a range-refined Int, a
// member, a ref, a Q(k) and itself at l, r and in a list, and B holding k and a T(k).
const diffHead = `/// P.
package p

/// K.
enum K { one, two, retired old }

/// It.
record It {
  /// N.
  n: Int
}

/// Items.
let items: table It = {
  a { n: 1 }
  retired b { n: 2 }
}

/// P.
type P(k: K) = match k { one => Int, two => String, old => Int }

/// Q.
record Q(k: K) {
  /// P.
  p: P(k)
}

/// T.
record T(k: K) {
  /// N.
  n: Int(0..3)
  /// E.
  e: K = one
  /// It.
  it: ref items?
  /// Q.
  q: Q(k)?
  /// L.
  l: T(k)?
  /// R.
  r: T(k)?
  /// Xs.
  xs: [T(k)] = []

  check n != 2 else "two"
}

/// B.
record B {
  /// K.
  k: K
  /// T.
  t: T(k)
}

`

// diffKeys, diffMembers, diffItems and diffP are what a node's k, e, it and q's p are drawn from: a
// live member mostly, sometimes a retired one, an entry or a retired one, a literal of either branch.
var (
	diffKeys    = []string{"one", "one", "two"}
	diffMembers = []string{"one", "two", "old"}
	diffItems   = []string{"a", "b"}
	diffP       = []string{"1", `"s"`}
)

// diffPick is one of xs.
func diffPick(r *rand.Rand, xs []string) string {
	return xs[r.IntN(len(xs))]
}

// diffNode is node i's B literal: its own k, and t holding earlier nodes' t at l, r and in xs.
func diffNode(r *rand.Rand, i int) string {
	parts := []string{fmt.Sprintf("n: 1 + %d", r.IntN(diffNMax)-1)}
	if r.IntN(diffOneIn) == 0 {
		parts = append(parts, "e: "+diffPick(r, diffMembers))
	}
	if r.IntN(diffOneIn) == 0 {
		parts = append(parts, "it: "+diffPick(r, diffItems))
	}
	if r.IntN(diffOneIn) == 0 {
		parts = append(parts, "q: { p: "+diffPick(r, diffP)+" }")
	}
	if i > 0 {
		parts = append(parts, fmt.Sprintf("l: w%d.t", r.IntN(i)), fmt.Sprintf("r: w%d.t", r.IntN(i)))
		xs := make([]string, 1+r.IntN(diffMaxList))
		for x := range xs {
			xs[x] = diffElem(r, i)
		}
		parts = append(parts, "xs: ["+strings.Join(xs, ", ")+"]")
	}
	return fmt.Sprintf("{ k: %s, t: { %s } }", diffPick(r, diffKeys), strings.Join(parts, ", "))
}

// diffElem is an element of node i's xs: an earlier node's t, or a T of its own holding one at l, remembered as its q converts.
func diffElem(r *rand.Rand, i int) string {
	if r.IntN(diffOneIn) > 0 {
		return fmt.Sprintf("w%d.t", r.IntN(i))
	}
	return fmt.Sprintf("{ n: 1, q: { p: %s }, l: w%d.t }", diffPick(r, diffP), r.IntN(i))
}

// diffSrc is package p as r draws it: nodes sharing earlier ones, public lets holding
// some, a table with a live and a retired entry holding others, and a package check; n is the nodes.
func diffSrc(r *rand.Rand) (src string, n int) {
	n = diffMinNodes + r.IntN(diffMaxNodes-diffMinNodes+1)
	var b strings.Builder
	b.WriteString(diffHead)
	for i := range n {
		fmt.Fprintf(&b, "local let w%d: B = %s\n", i, diffNode(r, i))
	}
	for j := range diffRoots {
		fmt.Fprintf(&b, "\n/// Top.\nlet top%d: B = w%d\n", j, n-1-r.IntN(n))
	}
	fmt.Fprintf(&b, "\n/// Tops.\nlet tops: table B = {\n  x { k: %s, t: w%d.t }\n  retired y { k: %s, t: w%d.t }\n}\n",
		diffPick(r, diffKeys), r.IntN(n), diffPick(r, diffKeys), r.IntN(n))
	b.WriteString(diffCheck)
	return b.String(), n
}

// diffCheck is a package check reading each public value, tainted when one is invalid.
const diffCheck = "\ncheck top0.t.n + top1.t.n + top2.t.n + tops.x.t.n >= 0 else \"pkg\"\n"

// diffReads are what a let of package q reads of a public value's t: t, or the first of its xs,
// which may be a T of its own that only q's let then reaches.
var diffReads = []string{"", ".xs[0]"}

// diffImporter is package q, importing p: each of its lets holds one of p's public values, or
// its t or its t's first element under a k of its own, so p's values are verified again, or
// replayed, into q's findings.
func diffImporter(r *rand.Rand) string {
	var b strings.Builder
	b.WriteString(diffQHead)
	for j := range diffRoots {
		top := fmt.Sprintf("p.top%d", r.IntN(diffRoots))
		if r.IntN(diffOneIn) > 0 {
			top = fmt.Sprintf("{ k: %s, t: %s.t%s }", diffPick(r, diffKeys), top, diffPick(r, diffReads))
		}
		fmt.Fprintf(&b, "\n/// Q.\nlet q%d: p.B = %s\n", j, top)
	}
	return b.String()
}

// diffQHead is package q's head.
const diffQHead = "/// Q.\npackage q\n\nimport p\n"

// diffArchive is the program seed draws: package p, and package q importing it.
func diffArchive(seed uint64) *txtar.Archive {
	r := rand.New(rand.NewPCG(seed, seed))
	src, _ := diffSrc(r)
	a := appliedArchive(src)
	a.Files = append(a.Files, txtar.File{Name: diffQFile, Data: []byte(diffImporter(r))})
	return a
}

// diffFindings is a's findings, rendered, at the default budget, then the largest budget it
// exhausts and that budget's findings and the next's, the applied walk memo on or off.
func diffFindings(t *testing.T, a *txtar.Archive, memo bool) string {
	t.Helper()
	defer verify.SetAppliedMemo(memo)()
	var out strings.Builder
	out.Write(rendered(t, checked(t, appliedProject(t, a))))
	b := threshold(t, a)
	fmt.Fprintf(&out, "threshold %d\n", b)
	for _, budget := range []int{b, b + 1} {
		f, _ := withBudget(t, a, budget)
		out.Write(rendered(t, f))
	}
	return out.String()
}

// EVALUATION.md §5, DECISIONS 687: drawn programs sharing applied records find the same with the memo on and off.
func TestSharedAppliedDifferential(t *testing.T) {
	found := 0
	for seed := range uint64(diffSeeds) {
		found += diffSame(t, fmt.Sprintf("seed %d", seed), diffArchive(seed))
	}
	if found == 0 {
		t.Fatal("no drawn program had a finding")
	}
	diffSame(t, "pinned", diffPinned())
}

// diffSame fails the test when a's findings differ with the memo on and off, and is how many
// errors it has.
func diffSame(t *testing.T, name string, a *txtar.Archive) int {
	t.Helper()
	off, on := diffFindings(t, a, false), diffFindings(t, a, true)
	if on != off {
		t.Fatalf("%s: findings differ\nmemo on:\n%s\nmemo off:\n%s\nprogram:\n%s", name, on, off, txtar.Format(a))
	}
	return strings.Count(off, "error[")
}

// diffPinnedNodes are the nodes of the pinned program: w0 holds a retired member; w2 holds w0 at
// l, then a T of its own, converted by its q, holding w0 at l too, so the walk that remembers that
// T meets w0 a second time; q0 reaches that T alone, its findings replayed into q's.
const diffPinnedNodes = `local let w0: B = { k: one, t: { n: 1, e: old } }
local let w1: B = { k: one, t: { n: 1 } }
local let w2: B = { k: one, t: { n: 1, l: w0.t, xs: [{ n: 1, q: { p: 1 }, l: w0.t }] } }

/// Top.
let top0: B = w2

/// Top.
let top1: B = w1

/// Top.
let top2: B = w1

/// Tops.
let tops: table B = {
  x { k: one, t: w1.t }
  retired y { k: one, t: w1.t }
}
`

// diffPinned is the pinned program: a remembered instance keeps what its own walk found (EVALUATION.md §4.2).
func diffPinned() *txtar.Archive {
	a := appliedArchive(diffHead + diffPinnedNodes + diffCheck)
	q := diffQHead + "\n/// Q.\nlet q0: p.B = { k: one, t: p.top0.t.xs[0] }\n"
	a.Files = append(a.Files, txtar.File{Name: diffQFile, Data: []byte(q)})
	return a
}
