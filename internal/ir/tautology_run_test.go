package ir_test

import "testing"

const tautologyProject = "testdata/e2e/tautology/project.txtar"

// tautologyRun is tautologyProject's package.
var tautologyRun = conformRun{pkg: "tt", fns: []string{"Probe.sameLevel", "selfOps", "selfKinds", "floats", "repeated", "suspect", "nested", "branches", "compared", "chains", "overlaps", "literals", "assigns", "round3", "Holder.presences", "shapes", "narrowedAssign", "pmReads", "checkedAssigns", "optionalAssigns", "narrowedChecked"}, signals: []fnSignal{{"checkedAssigns", e3201}, {"optionalAssigns", e3201}, {"narrowedChecked", e3201}}}

// TestSelfEvidentConformanceRun is CODEGEN.md §5.10 (GEN-TAUTOLOGY) and §9 built and run: a body holding self-evident conditions, chains, deciding pairs, literal operands, precomputed method reads and self-assignments writes what they decide, a self-assignment whose store checks as that check (a Duration var past its range, optional or not, narrowed or not, signals E3201 there, in every target), so the Go vets, the C++ compiles under -Werror with every compiler, the TypeScript compiles under --strict, and each target's conformance file passes.
func TestSelfEvidentConformanceRun(t *testing.T) {
	t.Parallel()
	tautologyRun.check(t, tautologyProject)
}
