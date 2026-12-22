package ir_test

import "testing"

const coalescePresentProject = "testdata/e2e/coalpresent/project.txtar"

// coalescePresentRun is coalescePresentProject's package.
var coalescePresentRun = conformRun{pkg: "cp", fns: []string{"bound", "plain2", "typed", "back", "kept", "wide", "sameOr", "literal", "plain"}}

// TestCoalescePresentConformanceRun is CONFORMANCE.md §2.2 and TYPES.md §6.5 (DECISIONS 525 (D-OPTPARAM), 657) built and run: a `??` whose left the checker knows present (W3401) and whose fallback is `none` or an optional, bound to an untyped or a typed local, returned, held by a var or widened, is the optional it is typed, so each later `??` reads an optional; the Go vets, the C++ compiles and the TypeScript compiles, and each target's conformance file passes with the evaluator's vectors. Optional lefts and a present left typed its element are the pins beside them.
func TestCoalescePresentConformanceRun(t *testing.T) {
	t.Parallel()
	coalescePresentRun.check(t, coalescePresentProject)
}
