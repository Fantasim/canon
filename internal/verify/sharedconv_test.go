package verify_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/value"
	"golang.org/x/tools/txtar"
)

// The sharing case's chains: w0 a leaf, w_i = [w_{i-1}, w_{i-1}] to depth 3, and the lets and records around them.
const (
	sharedConvDepth = 3
	sharedConvWidth = 2 // each level holds the one below twice
	sharedConvPaths = 2 // the first path down's copies and the ones every other place shares
	sharedConvHead  = "/// C.\npackage c\n\n/// K.\nenum K { one, two }\n\n/// P.\ntype P(k: K) = match k { one => Int, two => Int }\n\n"
	sharedConvChain = "local let w1: [[Int]] = [w0, w0]\nlocal let w2: [[[Int]]] = [w1, w1]\nlocal let w3: [[[[Int]]]] = [w2, w2]\n\n"
	sharedConvEmpty = "local let w0: [Int] = []\n" + sharedConvChain
	sharedConvThing = "/// Thing.\nrecord Thing {\n  /// K.\n  k: K\n"
)

// sharedConvCases are a chain stored where its declared type holds an application, and the
// field path from the root full to the chain's verified value.
var sharedConvCases = []struct {
	name   string
	src    string
	path   []int // the field, or for a map the value, taken at each step from full
	copies int   // the values at each level below the chain's top
}{
	{"applied", sharedConvHead + "/// L.\nrecord L(k: K) {\n  /// P.\n  p: [[[[P(k)]]]]\n}\n\n" + sharedConvThing +
		"  /// L.\n  l: L(k)\n}\n\n" + sharedConvEmpty + "/// Full.\nlet full: Thing = { k: one, l: { p: w3 } }\n", []int{1, 0}, sharedConvPaths},
	{"direct", sharedConvHead + sharedConvThing + "  /// P.\n  p: [[[[P(k)]]]]\n}\n\n" +
		"local let w0: [Int] = [1]\n" + sharedConvChain + "/// Full.\nlet full: Thing = { k: one, p: w3 }\n", []int{1}, sharedConvPaths},
	{"branch", "/// C.\npackage c\n\n/// K.\nenum K { one, two }\n\n/// B.\ntype B(k: K) = match k { one => [[[[Int]]]], two => Int }\n\n" +
		sharedConvThing + "  /// P.\n  p: B(k)\n}\n\n" + sharedConvEmpty + "/// Full.\nlet full: Thing = { k: one, p: w3 }\n", []int{1}, 1},
	{"depmap", "/// C.\npackage c\n\n/// K.\nenum K { one, two }\n\n/// Item.\nrecord Item {\n  /// K.\n  k: K\n}\n\n" +
		"/// Items.\nlet items: table Item = {\n  i1 { k: one }\n}\n\n/// Q.\ntype Q(e: ref items) = match e.k { one => Int, two => Int }\n\n" +
		sharedConvEmpty + "/// Full.\nlet full: {e in items: [[[[Q(e)]]]]} = { i1: w3 }\n", []int{0}, sharedConvPaths},
}

// verifiedFull is the verified value of c's full, checked with no error.
func verifiedFull(t *testing.T, src string) value.Value {
	t.Helper()
	dir := writeArchive(t, &txtar.Archive{Files: []txtar.File{
		{Name: projectFile, Data: []byte(projectOpen + "}\n")},
		{Name: "c/c.canon", Data: []byte(src)},
	}})
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), []string{"c"})
	if err != nil {
		t.Fatal(err)
	}
	if n := a.Result().Summary.Errors; n != 0 {
		t.Fatalf("%d errors", n)
	}
	full, ok := a.Force(eval.Root{Pkg: "c", Name: "full"})
	if !ok {
		t.Fatal("full did not force")
	}
	return full
}

// DECISIONS 509, 577: a shared chain's findings, its invalid leaf's and those of a place whose
// env computes another type, are the ones a walk of every place reports, at the same paths.
func TestSharedChainFindings(t *testing.T) {
	golden.Run(t, "testdata/dependent/chain_*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		return rendered(t, checked(t, writeArchive(t, c.Archive)))
	}, golden.Expected(findingsFile))
}

// partAt is v's field i, or a map's value i.
func partAt(v value.Value, i int) value.Value {
	switch x := v.(type) {
	case *value.Record:
		return x.Fields[i]
	case *value.Map:
		return x.Vals[i]
	}
	return nil
}

// DECISIONS 509, 577: a shared chain under an application holds two values per level, not 2^level:
// the first path down, whose leaf charges the type function, and the one copy every later place
// reuses; one value when the branch (B(k)) is charged above the chain, a dependent map's included.
func TestSharedConversionKeepsSharing(t *testing.T) {
	for _, c := range sharedConvCases {
		t.Run(c.name, func(t *testing.T) {
			v := verifiedFull(t, c.src)
			for _, i := range c.path {
				v = partAt(v, i)
			}
			level := []value.Value{v}
			for depth := range sharedConvDepth {
				level = below(t, level)
				if len(level) != c.copies {
					t.Fatalf("level %d: %d values, want %d", depth+1, len(level), c.copies)
				}
			}
		})
	}
}

// below is the distinct elements of the lists of two in level, in order.
func below(t *testing.T, level []value.Value) []value.Value {
	t.Helper()
	var out []value.Value
	for _, v := range level {
		l, ok := v.(*value.List)
		if !ok || len(l.Elems) != sharedConvWidth {
			t.Fatalf("%T %v, want a list of two", v, v)
		}
		for _, e := range l.Elems {
			if !slices.Contains(out, e) {
				out = append(out, e)
			}
		}
	}
	return out
}
