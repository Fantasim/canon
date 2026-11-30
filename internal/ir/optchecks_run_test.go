package ir_test

import "testing"

const optChecksProject = "testdata/e2e/optchecks/project.txtar"

// optChecksRun is optChecksProject's package: each fn signals E3201 from a written optional type's check.
var optChecksRun = conformRun{
	pkg: "oc", fns: []string{"initDuration", "initInt8", "assignDuration", "assignInt8"},
	signals: []fnSignal{{"initDuration", "E3201"}, {"initInt8", "E3201"}, {"assignDuration", "E3201"}, {"assignInt8", "E3201"}},
}

// TestWrittenOptionalChecksRun is EVALUATION.md §4.3 and CONFORMANCE.md §2.3 built and run: a var or let of a written
// optional Duration or Int8 type, initialised or assigned, checks its value when present, so a value past the range is
// E3201 in Go, C++ and TypeScript, as in the evaluator.
func TestWrittenOptionalChecksRun(t *testing.T) {
	optChecksRun.check(t, optChecksProject)
}
