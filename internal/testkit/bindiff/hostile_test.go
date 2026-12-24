package bindiff_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// exempt are the variants with tests of their own (ADR-0028 §9.6 Decision 3): noValue (CLI-DECODE), tsUnsafe, the five TypeScript API variants (§8's driver tests); and scratch, which only a C reader meets (ADR-0031 §6.1): gen/c's TestCBinReadShort (GEN-C-BINCOLL) and TestCBinSnapshotScratch, and the C runtime's TestCBinScratchLevels.
var exempt = []string{"noValue", "tsUnsafe", "headShort", "wholeFile", "notAttached", "attachLength", "fetchLength", "scratch"}

var (
	hostileOnce sync.Once
	hostileSets map[string][]bindiff.Case
	hostileErr  error
)

// hostileOf is Hostile's set for every sample, by sample, computed once.
func hostileOf(t *testing.T) map[string][]bindiff.Case {
	t.Helper()
	all := samples(t)
	hostileOnce.Do(func() {
		hostileSets = map[string][]bindiff.Case{}
		for _, s := range all {
			cases, err := bindiff.Hostile(s.file, s.p, s.v, nil)
			if err != nil {
				hostileErr = fmt.Errorf("%s: %w", s.name, err)
				return
			}
			hostileSets[s.name] = cases
		}
	})
	if hostileErr != nil {
		t.Fatal(hostileErr)
	}
	return hostileSets
}

// ADR-0028 §9.6 Decision 3 (D-BINDIFF), TestHostileCoverage: every E8154 variant (neverPresent included, DECISIONS 690: fix.nev's flipped presence bit) but noValue, tsUnsafe, the five TypeScript API variants and the C-only scratch is the first failure, under binwire.Verdict, of some file of Hostile's set for the vectors and fixtures; each case's Want is that verdict, in its mode.
func TestHostileCoverage(t *testing.T) {
	all := hostileOf(t)
	cov := bindiff.Coverage{}
	for _, s := range samples(t) {
		for _, c := range all[s.name] {
			got := variantOf(t, s, c)
			if got != c.Want {
				t.Errorf("%s %s: Verdict gives %q, the case says %q", s.name, c.Name, got, c.Want)
			}
			if c.Mode == binwire.Strict {
				cov.Add(got)
			}
		}
	}
	if missing := cov.Missing(exempt...); len(missing) > 0 {
		t.Errorf("no hostile file gives %s first", strings.Join(missing, ", "))
	}
}

// DOCTRINE §5, ADR-0028 §9.6: Hostile is a function of the file: two calls give the same cases, names and bytes.
func TestHostileDeterministic(t *testing.T) {
	for _, name := range []string{"vec.scalars", "coded.badges", "flow.statuses", "fix.probe"} {
		s := sampleNamed(t, name)
		a, errA := bindiff.Hostile(s.file, s.p, s.v, nil)
		b, errB := bindiff.Hostile(s.file, s.p, s.v, nil)
		if errA != nil || errB != nil || len(a) != len(b) {
			t.Fatalf("%s: %d and %d cases (%v, %v)", name, len(a), len(b), errA, errB)
		}
		for i := range a {
			if a[i].Name != b[i].Name || !bytes.Equal(a[i].File, b[i].File) {
				t.Errorf("%s: case %d is %s, then %s", name, i, a[i].Name, b[i].Name)
			}
		}
	}
}

// ADR-0028 §9.6 (review finding 4): a tie is kept only once binwire, its first fault's check removed, gives its second, so without that hook (RemoveCheck, binwire's tests) Hostile builds none; binwire's TestHostileTies checks the ties themselves.
func TestHostileNoTieWithoutTheHook(t *testing.T) {
	for name, cases := range hostileOf(t) {
		for _, c := range cases {
			if strings.HasPrefix(c.Name, "tie.") {
				t.Errorf("%s: %s built without the hook", name, c.Name)
			}
		}
	}
}

// BINARY.md §6.4, ADR-0028 §9.2 (tsUnsafe, headShort, wholeFile, notAttached): Hostile's TypeScript cases are each refused in TypeScript mode with a TypeScript-only variant, and every such variant has one.
func TestHostileTypeScript(t *testing.T) {
	seen := map[string]bool{}
	for _, cases := range hostileOf(t) {
		for _, c := range cases {
			if c.Mode == binwire.TypeScript {
				seen[c.Want] = true
			}
		}
	}
	for _, v := range []string{"tsUnsafe", "headShort", "wholeFile", "notAttached"} {
		if !seen[v] {
			t.Errorf("no TypeScript case gives %s", v)
		}
	}
}

// ADR-0028 §9.6: Hostile starts from a good file; a file binwire refuses, its framing whole and its checksums right, is ErrNotGood.
func TestHostileNeedsAGoodFile(t *testing.T) {
	s := sampleNamed(t, "vec.scalars")
	bad := slices.Clone(s.file)
	bad[1] ^= 0xff
	if _, err := bindiff.Hostile(bindiff.Reseal(bad), s.p, s.v, nil); !errors.Is(err, bindiff.ErrNotGood) {
		t.Errorf("a refused file: %v, want ErrNotGood", err)
	}
}
