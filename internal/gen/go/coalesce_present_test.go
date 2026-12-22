package gogen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const coalescePresentSrc = "testdata/coalpresent/src"

// CONFORMANCE.md §2.2, TYPES.md §6.5 (DECISIONS 525 (D-OPTPARAM), 657): a `??` whose left the checker knows present (W3401, the fixture's only findings) and whose fallback is `none` or an optional, bound to an untyped or a typed local, returned, held by a var or widened, generates, and the module builds, vets and runs every vector, the evaluator's.
func TestCoalescePresentRuns(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, coalescePresentSrc, diag.W3401.Def().Code)
	files["go.mod"] = []byte("module example.com/coalpresent\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
