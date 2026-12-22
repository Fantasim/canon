package tsgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const letPathCase = "letpath_foreign"

// CODEGEN.md §5.8 (a collection a `let` path reaches, in any mode: no resolved getter, the key alone; the ruling of log-2026-11-22, DECISIONS 315, 481, 567): a ref through a let path into a table field is its string key in the owner's baked file and in a data and a types file of another package; the three type-check strict under both compilers.
func TestLetPathRefsAreStringKeys(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := writeOutputs(t, src, rangeWorld(t, letPathCase).generate(t))
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, src, paths...))
}

// CODEGEN.md §4.1, CONFORMANCE.md §4 (DECISIONS 540, 597): a conditional list crossing the bigint edge is one operand of .map (the only form reachable: .len() of an `if` is E9001); the module type-checks strict.
func TestBigintConditionalList(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := writeOutputs(t, src, rangeWorld(t, "bigint_listif").generate(t))
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, src, paths...))
}

// CODEGEN.md §6, DECISIONS 320 (what check accepts, build must not break): a condition holding a Bool literal is cast to boolean, so strict tsc does not type the code after `if true { return … }` as never (TS2339 on type never); the module type-checks under both compilers and runs.
func TestConstantConditionKeepsCodeReachable(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := writeOutputs(t, src, rangeWorld(t, "const_cond").generate(t))
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, src, paths...))
}
