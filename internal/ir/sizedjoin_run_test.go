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
var sizedJoinRun = conformRun{pkg: "sj", fns: []string{"minLit", "coal", "mixed", "lists", "listsMatch", "opts"}}

// TestSizedJoinConformanceRun is DECISIONS 702 built and run: Go, C++ and TypeScript give the evaluator's results, pinned by vectors.txt.
func TestSizedJoinConformanceRun(t *testing.T) {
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
		if strings.Contains(string(src), strconv.Quote(e3201)) {
			t.Errorf("a vector signals %s:\n%s", e3201, src)
		}
		var b strings.Builder
		for _, fn := range sizedJoinRun.fns {
			head := keyInGoFunc + goTestStem(fn) + keyInConform
			_, body, found := strings.Cut(string(src), head)
			if !found {
				t.Fatalf("no %s in the Go conformance file", head)
			}
			body, _, _ = strings.Cut(body, keyInGoEnd)
			b.WriteString(head + body + keyInGoEnd)
		}
		return []byte(b.String())
	}, golden.Expected(sizedJoinVectors))
}
