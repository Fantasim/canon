package ir

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// familyScanPlan is a baked plan whose package holds consts constants of a nested-array type, so it writes about consts+4 numbered families.
func familyScanPlan(consts int) *CppNamePlan {
	scalar := TypeRef{Kind: types.Int}
	row := TypeRef{Kind: types.List, Elem: &scalar}
	grid := TypeRef{Kind: types.List, Elem: &row}
	p := &Package{Name: "p"}
	for i := range consts {
		p.Consts = append(p.Consts, &Const{Name: "c" + strconv.Itoa(i), Type: grid})
	}
	return &CppNamePlan{p: p, foreign: &ForeignUse{}, e: &Emit{Target: TargetCpp, Mode: ModeBaked}}
}

// fullFamilyScan is the scan familyDeclared did before IR-FAMILYSCAN: every family against every define name.
func fullFamilyScan(s *stage, pl *CppNamePlan) []declaredName {
	var out []declaredName
	for _, f := range pl.families() {
		for _, name := range s.sortedDefines() {
			if numbered(name, f.prefix) && !belowFirst(name, f) {
				out = append(out, declaredName{name: name, origin: f.origin, item: f.item, note: f.note})
			}
		}
	}
	return out
}

func stageOf(names []string) *stage {
	defs := map[string]defineSource{}
	for _, n := range names {
		defs[n] = defineSource{Pkg: "q", Origin: n}
	}
	return &stage{projDefines: defs}
}

// TestFamilyScanAllocs is ADR-0028 §13.1, DECISIONS 566: familyDeclared over defines none of which carries a family's prefix allocates what pl.families() does, not one error per family and define.
func TestFamilyScanAllocs(t *testing.T) {
	const families, defines, slack = 2000, 30000, 4
	pl := familyScanPlan(families)
	names := make([]string, defines)
	for i := range names {
		names[i] = "Z_define_" + strconv.Itoa(i)
	}
	s := stageOf(names)
	s.sortedDefines()
	base := testing.AllocsPerRun(1, func() { pl.families() })
	got := testing.AllocsPerRun(1, func() { s.familyDeclared(pl) })
	if got > base+slack {
		t.Errorf("familyDeclared allocates %.0f, want at most families %.0f + %d", got, base, slack)
	}
}

// TestFamilyDeclaredEqualsTheFullScan is ADR-0028 §13.1, DECISIONS 566: 200 random plans over 5,000 random names, one in five carrying a family's prefix, some with a leading 0, + or a non-digit, give the full scan's findings in its order.
func TestFamilyDeclaredEqualsTheFullScan(t *testing.T) {
	const plans, count, spread, maxConsts = 200, 5000, 20, 6
	rng := rand.New(rand.NewPCG(566, 1))
	temps := 0
	for i := range plans {
		pl := familyScanPlan(rng.IntN(maxConsts))
		pl.e.Mode = []Mode{ModeBaked, ModeTypes}[rng.IntN(2)]
		if rng.IntN(2) == 0 {
			pl.p.Fns = append(pl.p.Fns, &ExportFn{Kind: FnTranslated})
		}
		prefixes := []string{cppBuild, cppBulkPrefix, cppNestedIndex, cppTempPrefix, "x"}
		for _, f := range pl.families() {
			prefixes = append(prefixes, f.prefix)
		}
		names := make([]string, count)
		for j := range names {
			names[j] = "Z" + strconv.Itoa(rng.IntN(count))
			if rng.IntN(5) == 0 {
				names[j] = prefixes[rng.IntN(len(prefixes))] + []string{"", "0", "00", "+1", "x", "1x", "9", strconv.Itoa(rng.IntN(spread))}[rng.IntN(8)]
			}
		}
		s := stageOf(names)
		got, want := s.familyDeclared(pl), fullFamilyScan(s, pl)
		if !slices.Equal(got, want) {
			t.Fatalf("plan %d: familyDeclared = %v, want %v", i, got, want)
		}
		for _, d := range got {
			if strings.HasPrefix(d.name, cppTempPrefix) && numbered(d.name, cppTempPrefix) {
				temps++
			}
		}
	}
	if temps == 0 {
		t.Error("no random plan found a t<N> temporary among the declared names")
	}
	t.Logf("t<N> matches over the %d plans: %d", plans, temps)
}

// TestPrefixedIsTheRunOfThePrefix is DECISIONS 566, ADR-0028 §13.1: prefixed returns exactly the names carrying the prefix, as a sub-slice of the sorted names, for prefixes of one another, a prefix ending in a digit, the empty prefix and a prefix above every name.
func TestPrefixedIsTheRunOfThePrefix(t *testing.T) {
	const total = 34631
	names := []string{"kBulk", "kBulk0", "kBulk00", "kBulk1x", "kBulk9", "kBulkA", "Build", "Build12", "Buil", "kBul", "kBulj"}
	for i := 0; len(names) < total; i++ {
		names = append(names, "Z_"+strconv.Itoa(i))
	}
	slices.Sort(names)
	for _, prefix := range []string{"kBulk", "kBulk0", "kBulk1", "Build", "Buil", "B", "", "Z_1", "nothing", "zzzz", "\xff"} {
		var want []string
		for _, n := range names {
			if strings.HasPrefix(n, prefix) {
				want = append(want, n)
			}
		}
		got := prefixed(names, prefix)
		if !slices.Equal(got, want) {
			t.Errorf("prefixed(%q) has %d names, want %d", prefix, len(got), len(want))
		}
		if len(got) > 0 && &got[0] != &names[slices.Index(names, got[0])] {
			t.Errorf("prefixed(%q) is not a sub-slice of the names", prefix)
		}
	}
}
