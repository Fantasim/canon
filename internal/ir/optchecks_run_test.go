package ir_test

import "testing"

const optChecksProject = "testdata/e2e/optchecks/project.txtar"

// optChecksRun is optChecksProject's package: each fn signals E3201 from a written optional type's check.
var optChecksRun = conformRun{
	pkg: "oc", fns: []string{"initDuration", "initInt8", "assignDuration", "assignInt8"},
	signals: []fnSignal{{"initDuration", e3201}, {"initInt8", e3201}, {"assignDuration", e3201}, {"assignInt8", e3201}},
}

// TestWrittenOptionalChecksRun pins EVALUATION.md §4.3 and CONFORMANCE.md §2.3 for written optional locals.
func TestWrittenOptionalChecksRun(t *testing.T) {
	t.Parallel()
	optChecksRun.check(t, optChecksProject)
}
