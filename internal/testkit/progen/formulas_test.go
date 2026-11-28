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
	if supervise(t, testFormulas, n) {
		if *flagFrom == 0 {
			judgeCoverage(t, n)
		}
		return
	}
	for from := *flagFrom; from < n; from += formulasBatch {
		runFormulaBatch(t, targets, from, min(from+formulasBatch, n))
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

// judgeCoverage fails a run none of whose cases holds one of formulaConstructs (DECISIONS 261's
// judge): the generator draws every construct of its table.
func judgeCoverage(t *testing.T, n int) {
	t.Helper()
	got := map[string]int{}
	for i := range n {
		for tag, k := range genFormulaPkg(caseSeed(suiteFormulas, i), i).constructs() { //canon:unordered sums
			got[tag] += k
		}
	}
	for _, c := range formulaConstructs {
		if got[c] == 0 {
			t.Errorf("coverage: no case of this run generates %s", c)
		}
	}
}

// formulaCrashCase is case k rebuilt for keepCrash: its package alone, kept whole.
func formulaCrashCase(k int, seed uint64) crashCase {
	c := fcase{pkgs: []*fpkg{genFormulaPkg(seed, k)}}
	return crashCase{c: formulaArchive(c, fverdict{})}
}
