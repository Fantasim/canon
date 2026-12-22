package binwire_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// plantExcluded are the variants TestPlantedCheck leaves out (ADR-0028 §9.6 Decision 4, B-14): noValue is CLI-DECODE's, attachLength and fetchLength are API misuse that §8's driver tests own, and scratch is C-only, which only a C reader meets (ADR-0031 §6.1).
var plantExcluded = []string{"noValue", "attachLength", "fetchLength", "scratch"}

// readingOf is s's reader reading a case as a driver opening it from bytes would, in the case's mode with its held set; a panic is a verdict of its own, which no reference gives.
func readingOf(s sample) bindiff.Reading {
	return func(c bindiff.Case) (r bindiff.Result) {
		defer func() {
			if p := recover(); p != nil {
				r = bindiff.Result{Err: fmt.Sprint("panic: ", p)}
			}
		}()
		r, err := bindiff.Reference(s.p, s.v, c.File, c.Mode, c.Held)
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

// ADR-0028 §9.6 Decision 4 (TestPlantedCheck; adjudication R24, finding B-14): for every E8154 variant but noValue, attachLength, fetchLength and the C-only scratch, the decoder with that variant's checks removed disagrees with the reference on some file of the vectors', fixtures' and verdict fixtures' hostile sets (bindiff.Hostile): cells, domain, domainOrder and the `$fns` block's checks against the reference's verdicts (what verdicts.txt holds), tsUnsafe, headShort, wholeFile and notAttached in TypeScript mode, the rest in strict mode.
func TestPlantedCheck(t *testing.T) {
	var left []string
	for _, v := range diag.E8154.Def().Variants {
		if !slices.Contains(plantExcluded, v.Name) {
			left = append(left, v.Name)
		}
	}
	all := verdictSamples(t)
	for _, name := range sortedNames(all) {
		s := all[name]
		cases, err := bindiff.Hostile(s.file, s.p, s.v, binwire.RemoveCheck)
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

// tiePairs are TestFirstErrorOrder's pairs: each case's variant, then its other fault's.
func tiePairs() []bindiff.Tie {
	var out []bindiff.Tie
	for _, c := range firstErrorCases {
		out = append(out, bindiff.Tie{First: c.variant, Second: c.then})
	}
	return out
}

// BINARY.md §6 (BIN-24; ADR-0028 §9.6, review finding 4): each of TestFirstErrorOrder's files of two faults is refused, once its first fault's checks are removed, with its other fault's variant, so both faults are real; noTieFile's pairs excepted.
func TestFirstErrorOrderSecond(t *testing.T) {
	all := samples(t)
	for _, c := range firstErrorCases {
		if slices.Contains(noTieFile, bindiff.Tie{First: c.variant, Second: c.then}) {
			continue
		}
		file, s := c.fileOf(t, all)
		restore := binwire.RemoveCheck(c.variant)
		_, err := binwire.Verdict(s.p, s.v, file, binwire.Reader{Label: s.v.Name + ".cbin"})
		restore()
		if r, ok := err.(*binwire.RefusalError); !ok || r.Variant != c.then {
			t.Errorf("%s: without %s, %v; want %s", c.name, c.variant, err, c.then)
		}
	}
}

// noTieFile are the pairs no file can tie: a size past 2^30 is a claimed length, not a file (the Load and canon decode tests own it); a lookup's cell count past 8,192 changes a domain's count, which §6.3 judges before the cells are read, so removed, cells gives domain, never truncated.
var noTieFile = []bindiff.Tie{{First: "length", Second: "notData"}, {First: "cells", Second: "truncated"}}

// BINARY.md §6 (the total order), ADR-0028 §9.6 (review findings 3, 4): bindiff.Ties are TestFirstErrorOrder's pairs, in its order; each tie file Hostile builds is refused with its pair's first and, the first's checks removed, with its second; every pair but noTieFile's has one.
func TestHostileTies(t *testing.T) {
	all := verdictSamples(t)
	pairs := tiePairs()
	if !slices.Equal(bindiff.Ties(), pairs) {
		t.Fatalf("bindiff.Ties() = %v, TestFirstErrorOrder's pairs %v", bindiff.Ties(), pairs)
	}
	seen := map[string]bool{}
	for _, name := range sortedNames(all) {
		s := all[name]
		cases, err := bindiff.Hostile(s.file, s.p, s.v, binwire.RemoveCheck)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, c := range cases {
			checkTie(t, s, c, pairs, seen)
		}
	}
	for _, p := range pairs {
		if !seen["tie."+p.First+"."+p.Second] && !slices.Contains(noTieFile, p) {
			t.Errorf("no tie file for %s before %s", p.First, p.Second)
		}
	}
}

// checkTie checks a tie case: a pair of Ties, refused with its first and, without the first's checks, with its second.
func checkTie(t *testing.T, s sample, c bindiff.Case, pairs []bindiff.Tie, seen map[string]bool) {
	t.Helper()
	i := slices.IndexFunc(pairs, func(p bindiff.Tie) bool { return c.Name == "tie."+p.First+"."+p.Second })
	if !strings.HasPrefix(c.Name, "tie.") {
		return
	}
	if i < 0 {
		t.Errorf("%s: %s is no pair of TestFirstErrorOrder", s.v.Name, c.Name)
		return
	}
	seen[c.Name] = true
	first := variantIn(s, c)
	restore := binwire.RemoveCheck(pairs[i].First)
	second := variantIn(s, c)
	restore()
	if first != pairs[i].First || second != pairs[i].Second {
		t.Errorf("%s %s: refused with %s, then %s", s.v.Name, c.Name, first, second)
	}
}

// variantIn is the reference's first refusal of a case in its mode with its held set, "" when it accepts it.
func variantIn(s sample, c bindiff.Case) string {
	_, err := binwire.Verdict(s.p, s.v, c.File, binwire.Reader{Label: s.v.Name + ".cbin", Mode: c.Mode, Held: c.Held})
	if r, ok := err.(*binwire.RefusalError); ok {
		return r.Variant
	}
	return ""
}
