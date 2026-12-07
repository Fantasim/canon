package binwire_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// plantExcluded are the variants TestPlantedCheck leaves out (ADR-0028 §9.6 Decision 4, B-14): noValue is CLI-DECODE's, attachLength and fetchLength are API misuse that §8's driver tests own.
var plantExcluded = []string{"noValue", "attachLength", "fetchLength"}

// readingOf is s's reader reading a case as a driver opening it from bytes would, in the case's mode; a panic is a verdict of its own, which no reference gives.
func readingOf(s sample) bindiff.Reading {
	return func(c bindiff.Case) (r bindiff.Result) {
		defer func() {
			if p := recover(); p != nil {
				r = bindiff.Result{Err: fmt.Sprint("panic: ", p)}
			}
		}()
		r, err := bindiff.Reference(s.p, s.v, c.File, c.Mode, nil)
		if err != nil {
			return bindiff.Result{Err: "error: " + err.Error()}
		}
		return r
	}
}

// plantedOf is s's reader with variant's checks removed (RemoveCheck).
func plantedOf(s sample) func(variant string) bindiff.Reading {
	return func(variant string) bindiff.Reading {
		return func(c bindiff.Case) bindiff.Result {
			restore := binwire.RemoveCheck(variant)
			defer restore()
			return readingOf(s)(c)
		}
	}
}

// ADR-0028 §9.6 Decision 4 (TestPlantedCheck; adjudication R24, finding B-14): for every E8154 variant but noValue, attachLength and fetchLength, the decoder with that variant's checks removed disagrees with the reference on some file of the vectors' and fixtures' hostile sets (bindiff.Hostile): cells, domain, domainOrder and the `$fns` block's checks against the reference's verdicts (what verdicts.txt holds), tsUnsafe, headShort, wholeFile and notAttached in TypeScript mode, the rest in strict mode.
func TestPlantedCheck(t *testing.T) {
	var left []string
	for _, v := range diag.E8154.Def().Variants {
		if !slices.Contains(plantExcluded, v.Name) {
			left = append(left, v.Name)
		}
	}
	all := samples(t)
	for _, name := range sortedNames(all) {
		s := all[name]
		cases, err := bindiff.Hostile(s.file, s.p, s.v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		still := bindiff.Unexposed(cases, left, readingOf(s), plantedOf(s))
		for _, v := range left {
			if !slices.Contains(still, v) {
				t.Logf("%-14s exposed by %s", v, name)
			}
		}
		left = still
	}
	if len(left) > 0 {
		t.Errorf("no hostile file exposes a decoder without the checks of %v", left)
	}
}
