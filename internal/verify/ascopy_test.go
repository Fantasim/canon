package verify_test

import (
	"path"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// ascopyCodes is the codes each ascopy case must find, in order.
var ascopyCodes = map[string][]diag.Code{
	"ascopy_mark.txtar":  {diag.E3802.Def().Code},
	"ascopy_entry.txtar": {diag.E3802.Def().Code},
	"ascopy_own.txtar":   {diag.E3802.Def().Code, diag.E3802.Def().Code},
}

// EVALUATION.md §4.2, §7.3, §8.1 (ADR-0027 §20.3 row 62): a copy sharing a remembered instance's fields keeps its mark.
func TestRememberedMarkReplayed(t *testing.T) {
	golden.Run(t, "testdata/dependent/ascopy_*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		want, ok := ascopyCodes[path.Base(c.Path)]
		if !ok {
			t.Fatalf("%s: no expected codes", c.Path)
		}
		f := checked(t, writeArchive(t, c.Archive))
		codes := make([]diag.Code, 0, len(f.List))
		for _, x := range f.List {
			codes = append(codes, x.Code)
		}
		if !slices.Equal(codes, want) {
			t.Errorf("findings %v, want %v", codes, want)
		}
		return rendered(t, f)
	}, golden.Expected(findingsFile))
}
