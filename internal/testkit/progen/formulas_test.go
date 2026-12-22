package progen_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// rePkgName finds a generated package's name where an output names it: before /, ., _, :, a
// space or the end.
var rePkgName = regexp.MustCompile(`(?:^|[^\w])(` + formulaPkgPrefix + `\d+)(?:[/._:\s]|$)`)

// TestFormulas is DECISIONS 546 (D-FUZZFORMULAS), IMPLEMENTATION-PLAN.md §7.7 item 5: Go, C++ and TypeScript pass generated packages' vectors.
func TestFormulas(t *testing.T) {
	targets := formulaTargets(t) // gates the supervising test too: a run that does not fuzz is not a pass
	n := total(shortFormulas)
	judges := judgesCoverage()
	end := takeShard(t, n)
	if supervise(t, testFormulas, end) {
		if judges {
			judgeCoverage(t, n)
		}
		return
	}
	for _, b := range formulaBatches(*flagFrom, end) {
		runFormulaBatch(t, targets, b[0], b[1])
	}
}

// runFormulaBatch generates cases from..to, builds each alone first (a crash is then its
// own), and judges the clean ones together: one build, one run per target.
func runFormulaBatch(t *testing.T, targets []ftarget, from, to int) {
	t.Helper()
	var batch []*fpkg
	for i := from; i < to; i++ {
		seed := caseSeed(suiteFormulas, i)
		announce(suiteFormulas, propFormulas, i, seed)
		p := genFormulaPkg(seed, i)
		one := fcase{pkgs: []*fpkg{p}}
		if v := judgeFormulas(one.files(), nil, nil); v.Kind != "" {
			failFormula(t, one, v)
			continue
		}
		batch = append(batch, p)
	}
	if len(batch) == 0 {
		return
	}
	files := formulaFiles(batch, nil, nil)
	for _, v := range judgeAll(files, targets, nil) {
		failFormula(t, fcase{pkgs: batch, tg: targetNamed(targets, v.Sig)}, v)
	}
}

// shrunkKeys are the failure keys this process shrank, with the seed it shrank for each: a
// later case failing the same way is reported against it, not shrunk again.
var shrunkKeys = map[string]uint64{}

// failFormula reports each failure of a case as the other suites report theirs: plainly, by
// its key, unless -progen.keep shrinks it, signs it with the operations it keeps and keeps it
// (reported, report). A key this process already shrank names the case that showed it.
func failFormula(t *testing.T, c fcase, v fverdict) {
	t.Helper()
	seed := failingPkg(c.pkgs, v.Detail).seed
	for _, key := range v.keys {
		one := v.verdict
		one.Sig, one.Detail = key, clip(v.Detail)
		first, met := shrunkKeys[key]
		switch {
		case !*flagKeep:
			reported(t, suiteFormulas, propFormulas, seed, one)
		case met:
			fail(t, "%s %s seed %d: fails as seed %d did (%s): %s", suiteFormulas, propFormulas, seed, first, key, v.Text)
		default:
			keepFormula(t, c, key, one)
		}
	}
}

// keepFormula shrinks a failure for key and reports it, kept under its full signature.
func keepFormula(t *testing.T, c fcase, key string, v verdict) {
	t.Helper()
	small := shrinkFormula(c, key)
	fv := finalVerdict(small, key)
	if fv.Kind == "" {
		small, fv.verdict = c, v
		fv.Sig = formulaSig(key, c.files())
	}
	seed := small.pkgs[0].seed
	shrunkKeys[key] = seed
	fv.Detail = clip(fv.Detail)
	if !reported(t, suiteFormulas, propFormulas, seed, fv.verdict) {
		report(t, formulaArchive(small, fv), fv.verdict)
	}
}

// failingPkg is the package of pkgs a failed run's output names first on a line that fails (a
// FAIL or --- line, a mismatch, an error), else on any line but go test's `ok` and `?` lines of
// packages that passed, else the first package.
func failingPkg(pkgs []*fpkg, out string) *fpkg {
	var fallback *fpkg
	for line := range strings.Lines(out) {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, goOKLine) || strings.HasPrefix(trimmed, goNoTestLine) {
			continue
		}
		p := pkgNamed(pkgs, line)
		if p != nil && slices.ContainsFunc(failMarks, func(m string) bool { return strings.Contains(line, m) }) {
			return p
		}
		if fallback == nil {
			fallback = p
		}
	}
	if fallback == nil {
		return pkgs[0]
	}
	return fallback
}

// pkgNamed is the first package of pkgs line names, or nil.
func pkgNamed(pkgs []*fpkg, line string) *fpkg {
	for _, m := range rePkgName.FindAllStringSubmatch(line, -1) {
		if i := slices.IndexFunc(pkgs, func(p *fpkg) bool { return p.name == m[1] }); i >= 0 {
			return pkgs[i]
		}
	}
	return nil
}

// clip keeps the head of a toolchain's output.
func clip(s string) string {
	if len(s) <= detailLimit {
		return s
	}
	return s[:detailLimit] + "…\n"
}

// judgeCoverage fails a run none of whose cases holds one of formulaCoverage (DECISIONS 261's
// judge): the generator draws every construct of its table.
func judgeCoverage(t *testing.T, n int) {
	t.Helper()
	for _, c := range missingConstructs(caseSeed(suiteFormulas, 0), n) {
		t.Errorf("coverage: no case of this run generates %s", c)
	}
	excluded := constructsOf(caseSeed(suiteFormulas, 0), n)[tagPreNoCpp]
	t.Logf("coverage: %d of %d cases have no cpp emit (%s: a method reads a precomputed method)", excluded, n, tagPreNoCpp)
}

// missingConstructs are the rows of formulaCoverage that none of cases 0..n-1 holds, case 0's
// seed being first.
func missingConstructs(first uint64, n int) []string {
	got := constructsOf(first, n)
	var missing []string
	for _, c := range formulaCoverage {
		if got[c] == 0 {
			missing = append(missing, c)
		}
	}
	return missing
}

// constructsOf counts the constructs cases 0..n-1 hold, case 0's seed being first.
func constructsOf(first uint64, n int) map[string]int {
	got := map[string]int{}
	for i := range n {
		for tag, k := range genFormulaPkg(first+uint64(i), i).constructs() { //canon:unordered sums
			got[tag] += k
		}
	}
	return got
}

// formulaSeeds are the seeds the coverage tests run: this run's, then the gate's that it is not one of.
func formulaSeeds() []uint64 {
	if slices.Contains(formulaGateSeeds, *flagSeed) {
		return formulaGateSeeds
	}
	return append([]uint64{*flagSeed}, formulaGateSeeds...)
}

// TestFormulaSeedsDistinct: formulaSeeds lists a seed once whether -progen.seed is a gate seed (the default 1 is) or
// not, and holds every gate seed. It fails when the run's seed is listed beside the gate's own.
func TestFormulaSeedsDistinct(t *testing.T) {
	saved := *flagSeed
	defer func() { *flagSeed = saved }()
	for _, seed := range []uint64{formulaGateSeeds[0], formulaGateSeeds[len(formulaGateSeeds)-1] + 1} {
		*flagSeed = seed
		got := formulaSeeds()
		if len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
			t.Errorf("-progen.seed %d: formulaSeeds %v lists a seed twice", seed, got)
		}
		for _, g := range formulaGateSeeds {
			if !slices.Contains(got, g) {
				t.Errorf("-progen.seed %d: formulaSeeds %v lacks the gate seed %d", seed, got, g)
			}
		}
	}
}

// TestFormulaCoverage is DECISIONS 261's judge on the short run of this seed and of the release
// gate's, toolchains or not: its cases hold every row of the coverage table, the v0.4 constructs of
// DECISIONS 546 (D-FUZZFORMULAS) included, and no row is listed twice.
func TestFormulaCoverage(t *testing.T) {
	for _, seed := range formulaSeeds() {
		first := caseSeed(suiteFormulas, 0) - *flagSeed + seed
		if missing := missingConstructs(first, shortFormulas); len(missing) > 0 {
			t.Errorf("seed %d: the first %d cases generate none of %v", seed, shortFormulas, missing)
		}
	}
	sorted := slices.Sorted(slices.Values(formulaCoverage))
	if len(slices.Compact(sorted)) != len(formulaCoverage) {
		t.Errorf("the coverage table lists a row twice: %v", formulaCoverage)
	}
}

// formulaCrashCase is case k rebuilt for keepCrash: its package alone, kept whole.
func formulaCrashCase(k int, seed uint64) crashCase {
	c := fcase{pkgs: []*fpkg{genFormulaPkg(seed, k)}}
	return crashCase{c: formulaArchive(c, fverdict{})}
}

// wellTypedCases are cases that once failed to build clean: (seed, case) pairs a test replays.
var wellTypedCases = []struct {
	seed uint64
	i    int
}{
	{wellTypedSeed, wellTypedCase}, // a loop bounded by a refined parameter its caller fed unchecked (E4401, then E9008)
	{optionalSeed, optionalCase},   // `self.f ?? d` over a field whose range misses the result's: no default fits both (E3204)
}

// TestFormulasWellTyped pins DECISIONS 546 (D-FUZZFORMULAS)'s "well-typed by construction" on cases
// that once broke it: each builds with no finding, its test block included, toolchains or not.
func TestFormulasWellTyped(t *testing.T) {
	for _, c := range wellTypedCases {
		p := genFormulaPkg(c.seed, c.i)
		if v := judgeFormulas(formulaFiles([]*fpkg{p}, nil, nil), nil, nil); v.Kind != "" {
			t.Errorf("seed %d case %d: %s\n%s", c.seed, c.i, v.Text, p.source(nil, p.all()))
		}
	}
}

// TestFormulaRangedArguments pins that every argument a translated fn passes to a range-refined
// parameter stays in its range, but at an unclamped call (row 100) to a callee with no for over one:
// a test-block call past a range reports and carries on, its out-of-range bound reaching a loop.
func TestFormulaRangedArguments(t *testing.T) {
	for i := range rangedCases {
		p := genFormulaPkg(caseSeed(suiteFormulas, i), i)
		for _, f := range p.fns {
			eachStmt(stmtsOf(f), func(s fstmt) {
				for _, n := range s.nodes() {
					n.walk(func(c *fnode) {
						if bad := unranged(c); bad != "" {
							t.Errorf("case %d %s: %s gets %s", i, f.name, c.callee.name, bad)
						}
					})
				}
			})
		}
	}
}

// unranged is the text of an argument of call c to a range-refined parameter that may leave its
// range, or "": an unclamped call's arguments may, unless its callee loops over one.
func unranged(c *fnode) string {
	switch {
	case c.callee == nil || c.callee.lookup:
		return ""
	case c.unclamped && c.callee.looped:
		return "its arguments unclamped, though it runs a for over a ranged parameter"
	case c.unclamped:
		return ""
	}
	for i, p := range c.callee.params {
		a := c.kids[i]
		inside := refined(a.decl) && a.decl.lo >= p.ty.lo && a.decl.hi <= p.ty.hi
		if p.ty.ranged && !inside && (len(a.kids) > 0 || a.anchored) {
			return a.format
		}
	}
	return ""
}

// walk calls visit on n and every node below it.
func (n *fnode) walk(visit func(*fnode)) {
	if n == nil {
		return
	}
	visit(n)
	for _, k := range n.kids {
		k.walk(visit)
	}
}

// TestFormulaWorkCap pins that fnWorkCap caps every fn's work (CONFORMANCE.md §2.5).
func TestFormulaWorkCap(t *testing.T) {
	for i := range rangedCases {
		for _, f := range genFormulaPkg(caseSeed(suiteFormulas, i), i).fns {
			if f.work > fnWorkCap {
				t.Errorf("case %d %s: work %d, cap %d", i, f.name, f.work, fnWorkCap)
			}
		}
	}
}

// TestFormulaFindingsShrink pins that shrinking a findings verdict never drops a test call or a fn
// (DECISIONS 546 (D-FUZZFORMULAS)): an E9008 then keeps the call it came from, not an empty method.
func TestFormulaFindingsShrink(t *testing.T) {
	p := genFormulaPkg(caseSeed(suiteFormulas, 0), 0)
	ids := p.unitsOf(nil, false)
	for _, c := range p.calls {
		if slices.Contains(ids, c.unit) {
			t.Errorf("a findings shrink may drop the call of fn %d", c.fn)
		}
	}
	for k, u := range p.fnUnits {
		if slices.Contains(ids, u) {
			t.Errorf("a findings shrink may drop fn %d", k)
		}
	}
	if all := p.unitsOf(nil, true); len(all) <= len(ids) {
		t.Errorf("a differential shrink keeps the calls and fns too: %d units of %d", len(all), len(ids))
	}
}
