package canon_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// sharedDepDepths are the depths the dependent scale case checks, smallest first: each level
// doubles the places of the shared chain's leaf, 2^14 more from the first to the last.
var sharedDepDepths = []int{12, 19, 26}

// The dependent scale case's source parts: every variant's head declaring an enum, the type
// function over it, the record holding k and a field, and a full holding the chain in that field.
const (
	sharedDepHead  = "/// P.\npackage p\n\n/// K.\nenum K { one, two }\n\n"
	sharedDepP     = "/// P.\ntype P(k: K) = match k { one => Int, two => Int }\n\n"
	sharedDepThing = "/// Thing.\nrecord Thing {\n  /// K.\n  k: K\n  /// P.\n  p: %s\n}\n\n"
	sharedDepFull  = "\n/// Full.\nlet full: Thing = { k: one, p: w%d }\n"
	sharedDepEmpty = "[]"
)

// sharedDepChain is the chain the variants store: w0 = leaf, w_i = [w_{i-1}, w_{i-1}], lists of Int.
func sharedDepChain(leaf string, depth int) string {
	var src strings.Builder
	fmt.Fprintf(&src, "local let w0: [Int] = %s\n", leaf)
	typ := "[Int]"
	for i := 1; i <= depth; i++ {
		typ = "[" + typ + "]"
		fmt.Fprintf(&src, "local let w%d: %s = [w%d, w%d]\n", i, typ, i-1, i-1)
	}
	return src.String()
}

// sharedDepNest is elem in depth+1 lists, the type a chain of that depth is stored as.
func sharedDepNest(elem string, depth int) string {
	return strings.Repeat("[", depth+1) + elem + strings.Repeat("]", depth+1)
}

// sharedDepApplied stores the chain of empty leaves in a field of an applied record, typed [..[P(k)]].
func sharedDepApplied(depth int) string {
	return sharedDepHead + sharedDepP +
		"/// L.\nrecord L(k: K) {\n  /// P.\n  p: " + sharedDepNest("P(k)", depth) + "\n}\n\n" +
		"/// Thing.\nrecord Thing {\n  /// K.\n  k: K\n  /// L.\n  l: L(k)\n}\n\n" +
		sharedDepChain(sharedDepEmpty, depth) + fmt.Sprintf("\n/// Full.\nlet full: Thing = { k: one, l: { p: w%d } }\n", depth)
}

// sharedDepDirect stores the chain of leaves [1] in a field typed [..[P(k)]].
func sharedDepDirect(depth int) string {
	return sharedDepHead + sharedDepP + fmt.Sprintf(sharedDepThing, sharedDepNest("P(k)", depth)) +
		sharedDepChain("[1]", depth) + fmt.Sprintf(sharedDepFull, depth)
}

// sharedDepBranch stores the chain of empty leaves in a field typed P(k), whose branch is the chain's type.
func sharedDepBranch(depth int) string {
	plain := sharedDepNest("Int", depth)
	return sharedDepHead + fmt.Sprintf("/// P.\ntype P(k: K) = match k { one => %s, two => %s }\n\n", plain, plain) +
		fmt.Sprintf(sharedDepThing, "P(k)") + sharedDepChain(sharedDepEmpty, depth) + fmt.Sprintf(sharedDepFull, depth)
}

// sharedDepMap stores the chain of empty leaves as the value of a dependent map, typed [..[Q(e)]] (TYPES.md §11.5).
func sharedDepMap(depth int) string {
	return sharedDepHead + "/// Item.\nrecord Item {\n  /// K.\n  k: K\n}\n\n/// Items.\nlet items: table Item = {\n  i1 { k: one }\n}\n\n" +
		"/// Q.\ntype Q(e: ref items) = match e.k { one => Int, two => Int }\n\n" +
		sharedDepChain(sharedDepEmpty, depth) + fmt.Sprintf("\n/// Full.\nlet full: {e in items: %s} = { i1: w%d }\n", sharedDepNest("Q(e)", depth), depth)
}

// sharedDepMapNest is elem in depth+1 maps of String keys.
func sharedDepMapNest(elem string, depth int) string {
	return strings.Repeat("{String: ", depth+1) + elem + strings.Repeat("}", depth+1)
}

// sharedDepMaps stores a chain of maps, m0 = {}, m_i = {"a": m_{i-1}, "b": m_{i-1}}, in a field
// typed {String: ..{String: P(k)}}: each visit reads its keys' marks (E3317's check).
func sharedDepMaps(depth int) string {
	var src strings.Builder
	src.WriteString(sharedDepHead + sharedDepP + fmt.Sprintf(sharedDepThing, sharedDepMapNest("P(k)", depth)))
	fmt.Fprintf(&src, "local let w0: %s = {}\n", sharedDepMapNest("Int", 0))
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&src, "local let w%d: %s = {\"a\": w%d, \"b\": w%d}\n", i, sharedDepMapNest("Int", i), i-1, i-1)
	}
	src.WriteString(fmt.Sprintf(sharedDepFull, depth))
	return src.String()
}

// sharedDepCases are the dependent scale case's variants, by name.
var sharedDepCases = []struct {
	name string
	src  func(int) string
}{
	{"applied", sharedDepApplied},
	{"direct", sharedDepDirect},
	{"branch", sharedDepBranch},
	{"depmap", sharedDepMap},
	{"maps", sharedDepMaps},
}

// sharedDepCheck checks src and is the time it took; any error fails the test.
func sharedDepCheck(t testing.TB, src string, depth int) time.Duration {
	t.Helper()
	p := openShared(t, src, false, nil)
	start := time.Now()
	res, err := p.Check(context.Background(), "p")
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if f.Severity == "error" {
			t.Fatalf("depth %d: %s %s %s", depth, f.Code, f.Path, f.Message)
		}
	}
	return took
}

// fastestDep is the least of sharedVerifyTries checks' times of src at depth.
func fastestDep(t *testing.T, src string, depth int) time.Duration {
	best := sharedDepCheck(t, src, depth)
	for range sharedVerifyTries - 1 {
		best = min(best, sharedDepCheck(t, src, depth))
	}
	return best
}

// EVALUATION.md §5, §12.1; DECISIONS 509, 577: a shared chain under an application checks in linear time.
func TestSharedDependentScale(t *testing.T) {
	for _, c := range sharedDepCases {
		t.Run(c.name, func(t *testing.T) {
			small := fastestDep(t, c.src(sharedDepDepths[0]), sharedDepDepths[0])
			for _, d := range sharedDepDepths[1:] {
				if took := fastestDep(t, c.src(d), d); took > sharedVerifyGrowth*max(small, time.Millisecond) {
					t.Fatalf("depth %d: %v, depth %d: %v, more than %dx", sharedDepDepths[0], small, d, took, sharedVerifyGrowth)
				}
			}
		})
	}
}
