package bindiff_test

import (
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// ADR-0028 §9.6 (owed 158): a Go error of binwire.Verdict that is no refusal (here, no package to read the value of) is neither a variant nor an accepted file: the variant is "" and the error is kept for Hostile to return. It fails when the error is dropped.
func TestVariantKeepsGoError(t *testing.T) {
	t.Parallel()
	s := samples(t)[0]
	if got, err := bindiff.VariantOf(s.p, s.v, s.file); got != "" || err != nil {
		t.Fatalf("the good file of %s: variant %q, error %v", s.name, got, err)
	}
	got, err := bindiff.VariantOf(nil, s.v, s.file)
	if got != "" || !errors.Is(err, binwire.ErrInternal) {
		t.Errorf("a file read with no package: variant %q, error %v, want none and ErrInternal", got, err)
	}
}
