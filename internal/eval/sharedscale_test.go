package eval_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/eval"
)

// The scale case: each level doubles the paths to the leaf, so a re-visit allocates 2^depth times
// (about 1.4x from depth 10 to 14 with the guards on, 10x or more with one off).
const (
	sharedLayer  = "deep"
	sharedRuns   = 3
	sharedFactor = 3
)

// sharedDepths are the depths the scale case builds, smallest first.
var sharedDepths = []int{10, 14}

// sharedSource is a chain of lists, each level holding the level below twice, over a leaf: a scalar
// of type scalar when rec is false, a record a layer amends when it is true.
func sharedSource(depth int, rec bool, scalar string) ([]string, [][]byte) {
	var src strings.Builder
	src.WriteString("/// A.\npackage a\n\n")
	elem, leaf := scalar, "local let w0: ["+scalar+"] = [1]\n"
	if rec {
		elem = "Leaf"
		src.WriteString("/// Leaf.\nrecord Leaf {\n  /// N.\n  n: Int = 1\n}\n\n/// Leaf.\nlet leaf: Leaf = {}\n\n")
		leaf = "local let w0: [Leaf] = [leaf]\n"
	}
	src.WriteString(leaf)
	typ := "[" + elem + "]"
	for i := 1; i <= depth; i++ {
		typ = "[" + typ + "]"
		fmt.Fprintf(&src, "local let w%d: %s = [w%d, w%d]\n", i, typ, i-1, i-1)
	}
	read := fmt.Sprintf("w%d", depth) + strings.Repeat("[1]", depth) + "[0]"
	if rec {
		read += ".n"
	}
	ntype := scalar
	if rec {
		ntype = "Int"
	}
	fmt.Fprintf(&src, "\n/// N.\nlet n: %s = %s\n", ntype, read)
	names, files := []string{"a/a.canon"}, [][]byte{[]byte(src.String())}
	if rec {
		names = append(names, "a/"+sharedLayer+".canon")
		files = append(files, []byte("package a\nlayer "+sharedLayer+"\n\namend leaf {\n  n: 2\n}\n"))
	}
	return names, files
}

// sharedCases are the scale case's variants: the leaf's type, and the layers active. The Int8 leaf
// is a range the storage check walks at every level (DECISIONS 513).
var sharedCases = []struct {
	name   string
	rec    bool
	scalar string
	layers []string
	want   string
}{
	{"int", false, "Int", nil, "1"},
	{"int8", false, "Int8", nil, "1"},
	{"record", true, "", nil, "1"},
	{"record/layer", true, "", []string{sharedLayer}, "2"},
}

// sharedBuild builds the scale case at depth and checks n's value.
func sharedBuild(t testing.TB, depth int, c int) {
	t.Helper()
	k := sharedCases[c]
	names, files := sharedSource(depth, k.rec, k.scalar)
	b := runBuild(t, parseFiles(t, names, files), eval.Options{Layers: k.layers})
	if v, ok := b.values[eval.Root{Pkg: "a", Name: "n"}]; !ok || v.CanonText() != k.want {
		t.Fatalf("depth %d, layers %v: got %v, want %s\n%s", depth, k.layers, v, k.want, b.findings(t))
	}
}

// EVALUATION.md §12.1 (stages A to C charge no step), DECISIONS 504, 507, 509, 513: allocations grow linearly with depth.
func TestSharedNestingScale(t *testing.T) {
	for i, c := range sharedCases {
		t.Run(c.name, func(t *testing.T) {
			small, large := sharedDepths[0], sharedDepths[1]
			a0 := testing.AllocsPerRun(sharedRuns, func() { sharedBuild(t, small, i) })
			a1 := testing.AllocsPerRun(sharedRuns, func() { sharedBuild(t, large, i) })
			if a1 >= sharedFactor*a0 {
				t.Errorf("allocations at depth %d: %.0f, at depth %d: %.0f, %.1fx, want under %dx", small, a0, large, a1, a1/a0, sharedFactor)
			}
		})
	}
}

// BenchmarkSharedNestingScale times each variant's build at each depth.
func BenchmarkSharedNestingScale(b *testing.B) {
	for i, c := range sharedCases {
		for _, d := range sharedDepths {
			b.Run(fmt.Sprintf("%s/%d", c.name, d), func(b *testing.B) {
				for b.Loop() {
					sharedBuild(b, d, i)
				}
			})
		}
	}
}
