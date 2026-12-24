package golden

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// undrivenEverywhere reports whether value is in every reader target's list of undriven values: a value some driver reads may have tie files.
func undrivenEverywhere(lists map[ir.Target]map[string]string, value string) bool {
	for _, target := range readerTargets {
		if _, ok := lists[target][value]; !ok {
			return false
		}
	}
	return true
}

// ADR-0028 §9.6, §9.8: a value is alone, and has no tie file, when every reader target lists it as undriven, not when Go's list alone does (it fails when only the Go list is read).
func TestUndrivenEverywhere(t *testing.T) {
	t.Parallel()
	lists := map[ir.Target]map[string]string{
		ir.TargetGo:  {"a.all": "r", "a.go": "r", "a.goTS": "r"},
		ir.TargetCpp: {"a.all": "r"},
		ir.TargetTS:  {"a.all": "r", "a.goTS": "r", "a.ts": "r"},
		ir.TargetC:   {"a.all": "r"},
	}
	for value, want := range map[string]bool{"a.all": true, "a.go": false, "a.goTS": false, "a.ts": false, "a.none": false} {
		if got := undrivenEverywhere(lists, value); got != want {
			t.Errorf("%s: undrivenEverywhere %v, want %v", value, got, want)
		}
	}
}
