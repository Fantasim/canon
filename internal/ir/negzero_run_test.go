package ir_test

import "testing"

const goRunNegZero = "testdata/e2e/gorun/negzero_bounds.txtar"

// TestGoNegZeroBoundsRun is CODEGEN.md §2.8 and CONFORMANCE.md §2.3 built and run: a -0.0 range bound of a translated fn's parameter or result, written through math.Copysign, imports math even when an earlier Float parameter already marked rt.
func TestGoNegZeroBoundsRun(t *testing.T) {
	t.Parallel()
	goRunCheck(t, goRunNegZero)
}
