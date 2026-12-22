package ir_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	sizedJoinProject = "testdata/e2e/sizedjoin/project.txtar"
	sizedJoinVectors = "vectors.txt"
)

// sizedJoinRun is sizedJoinProject's package.
var sizedJoinRun = conformRun{pkg: "sj", fns: []string{"minLit", "coal", "mixed", "lists", "listsMatch", "opts"}, signals: []fnSignal{{"mixed", e3201}}}

// TestSizedJoinConformanceRun is DECISIONS 704 built and run: Go, C++ and TypeScript give the evaluator's results, pinned by vectors.txt; only mixed signals E3201.
func TestSizedJoinConformanceRun(t *testing.T) {
	t.Parallel()
	golden.Run(t, sizedJoinProject, func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		if testing.Short() {
			t.Skip("compiles and runs generated code")
		}
		dir := cppRunBuild(t, c.Path)
		gen := filepath.Join(dir, e2eGenRoot)
		t.Run("go", func(t *testing.T) { sizedJoinRun.goRun(t, gen) })
		t.Run("cpp", func(t *testing.T) { sizedJoinRun.cppRun(t, dir) })
		t.Run("ts", func(t *testing.T) { sizedJoinRun.tsRun(t, gen) })
		src, err := os.ReadFile(filepath.Join(gen, sizedJoinRun.pkg, sizedJoinRun.pkg+conformanceSuffix))
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, fn := range sizedJoinRun.fns {
			head := keyInGoFunc + goTestStem(fn) + keyInConform
			_, body, found := strings.Cut(string(src), head)
			if !found {
				t.Fatalf("no %s in the Go conformance file", head)
			}
			body, _, _ = strings.Cut(body, keyInGoEnd)
			if !sizedJoinRun.signalling(fn) && strings.Contains(body, strconv.Quote(e3201)) {
				t.Errorf("%s: a vector signals %s:\n%s", fn, e3201, body)
			}
			b.WriteString(head + body + keyInGoEnd)
		}
		return []byte(b.String())
	}, golden.Expected(sizedJoinVectors))
}

// signalling reports a fn whose vectors may expect a code: one of r's signals.
func (r conformRun) signalling(fn string) bool {
	for _, s := range r.signals {
		if s.fn == fn {
			return true
		}
	}
	return false
}
