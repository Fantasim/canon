package tsgen

import (
	"errors"
	"testing"
)

// ERRORS.md E8154, D-BINTEXTS (TS-BINREAD review, item 10): a refusal's template is E8154's variant as diag holds it; a variant the catalogue lacks is malformed IR, never an empty template written into the reader.
func TestBinTemplateUnknownVariant(t *testing.T) {
	g := &gen{}
	if got := g.binTemplate(binTsUnsafe); got == "" || g.err != nil {
		t.Fatalf("tsUnsafe: %q, %v", got, g.err)
	}
	g.binTemplate("noSuchVariant")
	if !errors.Is(g.err, ErrMalformed) {
		t.Errorf("an unknown variant: %v, want ErrMalformed", g.err)
	}
}
