package ir_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	boolMatchProject = "testdata/e2e/boolmatch/project.txtar"
	boolMatchVectors = "vectors.txt"
)

// boolMatchRun is boolMatchProject's package: every lowering row of a Bool and an optional-Bool match, as an expression and a statement.
var boolMatchRun = conformRun{pkg: "bm", fns: []string{
	"eAll", "eBoth", "eTwo", "eThree", "eNoneFalse", "eNoneTrue", "ePresent", "eOptAll", "eFault", "eOptFault", "eOptAllFault",
	"sAll", "sTwo", "sThree", "sNoneFalse", "sNoneTrue", "sPresent", "sOptAll", "sFault", "sOptFault", "sOptAllFault", "sLet", "sParam", "sOptParam",
	"boolDeep", "optDeep",
}}

// boolMatchPinned are the depth-4 nests whose conformance vectors the equivalence pin holds.
var boolMatchPinned = []string{"boolDeep", "optDeep"}

// TestBoolMatchConformanceRun is CODEGEN.md §5.10 (DECISIONS 653) built and run: every lowering of a `match` on a Bool or a Bool?, statement and expression, a scrutinee no leaf holds signalling before any arm included, gives the evaluator's results in Go, C++ and TypeScript. It is also the equivalence pin: the Go conformance vectors of the depth-4 nests boolDeep and optDeep are the archive's vectors.txt, taken from the translation before each arm was written once, so a lowering that changed what a nest computes or refused it fails here (shown by substituting one expected value in vectors.txt).
func TestBoolMatchConformanceRun(t *testing.T) {
	t.Parallel()
	golden.Run(t, boolMatchProject, func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		if testing.Short() {
			t.Skip("compiles and runs generated code")
		}
		dir := cppRunBuild(t, c.Path)
		gen := filepath.Join(dir, e2eGenRoot)
		t.Run("go", func(t *testing.T) { boolMatchRun.goRun(t, gen) })
		t.Run("cpp", func(t *testing.T) { boolMatchRun.cppRun(t, dir) })
		t.Run("ts", func(t *testing.T) { boolMatchRun.tsRun(t, gen) })
		return pinnedVectors(t, gen)
	}, golden.Expected(boolMatchVectors))
}

// pinnedVectors are the Go conformance tests of boolMatchPinned, their vector tables included, in order.
func pinnedVectors(t *testing.T, gen string) []byte {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(gen, boolMatchRun.pkg, boolMatchRun.pkg+conformanceSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, fn := range boolMatchPinned {
		head := keyInGoFunc + goTestStem(fn) + keyInConform
		_, body, found := strings.Cut(string(src), head)
		body, _, _ = strings.Cut(body, keyInGoEnd)
		if !found {
			t.Fatalf("no %s in the Go conformance file", head)
		}
		b.WriteString(head + body + keyInGoEnd)
	}
	return []byte(b.String())
}
