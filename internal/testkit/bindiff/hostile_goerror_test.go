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

// ADR-0028 §9.6 (owed 158, review): a Go error inside variantWithout, its first's checks removed, is treated as its recovered panic: the tie is skipped ("" and no kept error), so a removed check cannot fail the whole Hostile call. It fails when the error is kept.
func TestVariantWithoutSkipsGoError(t *testing.T) {
	t.Parallel()
	s := samples(t)[0]
	removed := 0
	without := func(string) func() { removed++; return func() { removed-- } }
	got, err := bindiff.VariantWithoutOf(nil, s.v, s.file, without)
	if got != "" || err != nil || removed != 0 {
		t.Errorf("variantWithout with a Go error: variant %q, kept error %v, checks still removed %d; want none, nil, 0", got, err, removed)
	}
}
