package progen_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// silenced is W4001, which any static error breaking a record or variant brings along (DECISIONS 331).
var silenced = diag.W4001.Def().Code

// operator is one rule-targeted mutation (DECISIONS 200): applied at a site of an example, it
// must make the compiler report code, at the site, and nothing else but the also codes the
// spec expects there too.
type operator struct {
	code  diag.Code
	rule  string // the owning document's rule the operator targets
	build bool   // a build meets the code, not a check
	many  bool   // the code may be reported more than once in the region, once per use
	loose bool   // the owning rule fixes no location: the finding may be anywhere
	also  []diag.Code
	// cascade are the shapes (code/variant) verification may still report anywhere after the case's soft finding (EVALUATION.md §7.1).
	cascade []string
	sites   func(tg target) []progen.Site
}

func op(code diag.Code, rule string, sites func(tg target) []progen.Site) operator {
	return operator{code: code, rule: rule, sites: sites}
}

// name is how counterexamples name an operator: its code and rule.
func (o operator) name() string { return string(o.code) + " " + o.rule }

// run is what one case checks: the selected packages and the active layers.
type run struct {
	pkgs   []string
	layers []string
}

// placed is a site with the run whose check must report its finding.
type placed struct {
	run
	site progen.Site
}

// placements are every site of o in the corpus.
func (o operator) placements(c *corpus) []placed {
	var out []placed
	for _, tg := range c.targets {
		for _, s := range o.sites(tg) {
			if s.Path == "" {
				s.Path = tg.path
			}
			r := run{pkgs: []string{tg.pkg}, layers: s.Layers}
			if len(s.Packages) > 0 {
				r.pkgs = s.Packages
			}
			out = append(out, placed{run: r, site: s})
		}
	}
	return out
}

// everySite judges the mutant of every site of o that keep accepts (nil accepts all) and reports each whose verdict is not o's code at the site and nothing else; it returns how many it judged.
func everySite(t *testing.T, c *corpus, o operator, keep func(placed) bool) int {
	t.Helper()
	n := 0
	for _, p := range o.placements(c) {
		if keep != nil && !keep(p) {
			continue
		}
		n++
		m, err := p.site.Mutate(c.project)
		if err != nil {
			t.Fatalf("%s: %v", p.site.Path, err)
		}
		if v := judge(o, p.run, m.At, m.Project, c.baselineOf(p.run.pkgs)); v.Kind != "" {
			t.Errorf("%s %v %q: %s", p.site.Path, p.run.pkgs, p.site.Edits[0].Text, v.Text)
		}
	}
	return n
}

// TestMutations applies every operator of the catalogue to the examples, at one seeded site in
// the short run, at -progen.n seeded sites round the catalogue in the nightly one (DECISIONS
// 200). Each case must report its operator's code at its site and nothing else.
func TestMutations(t *testing.T) {
	t.Parallel()
	ops := catalogue()
	if supervise(t, testMutations, total(len(ops))) {
		return
	}
	c := examples(t)
	kept := make([][]placed, len(ops)) // each operator's sites, which every case of it picks from
	from, to := cases(len(ops))
	for i := from; i < to; i++ {
		o := ops[i%len(ops)]
		t.Run(fmt.Sprintf("%s_%d", o.code, i), func(t *testing.T) {
			announce(suiteMutation, o.name(), i, caseSeed(suiteMutation, i))
			sites := &kept[i%len(ops)]
			if *sites == nil {
				*sites = o.placements(c)
			}
			runOperator(t, c, o, *sites, i)
		})
	}
}

// runOperator judges case k of o, at one of its sites.
func runOperator(t *testing.T, c *corpus, o operator, sites []placed, k int) {
	t.Helper()
	seed := caseSeed(suiteMutation, k)
	if len(sites) == 0 {
		fail(t, "%s (%s): no site in the examples%s", o.code, o.rule, refsTrouble())
		return
	}
	p := progen.Pick(progen.NewRand(seed), sites)
	m, err := p.site.Mutate(c.project)
	if err != nil {
		fail(t, "%s seed %d: %v", o.name(), seed, err)
		return
	}
	base := c.baselineOf(p.run.pkgs)
	v := judge(o, p.run, m.At, m.Project, base)
	if v.Kind == "" || reported(t, suiteMutation, o.name(), seed, v) {
		return
	}
	report(t, shrinkMutation(failure{o: o, run: p.run, m: m, v: v, k: k, seed: seed, base: base}), v)
}

// verdict is how a case failed its property: Kind is the kind of failure ("" for none), Sig its
// signature, free of the names and places a site or shrinking changes, Text the whole story,
// Detail a stack if any.
type verdict struct {
	Kind, Sig, Text, Detail string
}

// judge runs the mutated project and compares its findings with the one o expects at the site;
// base is the run's packages' own unmutated findings (DECISIONS 200), neither hit nor extra.
func judge(o operator, r run, at progen.Place, p *progen.Project, base map[baselineKey]bool) verdict {
	return sorted(o, r, at, p, base).verdict(o.code, at.Region)
}

// judged is a mutated project's outcome, its findings sorted: hit, the operator's code at the
// site; other, every finding the operator does not expect.
type judged struct {
	out        progen.Outcome
	hit, other []progen.Finding
}

// sorted runs the mutated project and sorts its findings against the one o expects at the site.
func sorted(o operator, r run, at progen.Place, p *progen.Project, base map[baselineKey]bool) judged {
	j := judged{out: progen.Run(context.Background(), p, progen.RunOptions{
		Packages: r.pkgs, Roots: exampleRoots(), Layers: r.layers, Build: o.build, Targets: goAndJSON,
	})}
	consequence := disqualifies(j.out.Findings) // W4001 never stands alone (DECISIONS 331)
	for _, f := range j.out.Findings {
		inside := o.loose || f.Path == at.Path && at.Start <= f.Start && f.Start <= at.End
		switch {
		case f.Code == o.code && inside:
			j.hit = append(j.hit, f)
		case f.Code == silenced && consequence:
			// a broken type's silence, a consequence of the case's error.
		case base[keyOf(f)]:
			// the run's own unmutated finding, same code and position: neither hit nor extra.
		case slices.Contains(o.cascade, shapeOf(f.Code, f.Message)):
			// verification of a value the soft finding left valid (EVALUATION.md §7.1).
		case !inside || !slices.Contains(o.also, f.Code):
			j.other = append(j.other, f)
		}
	}
	if o.many && len(j.hit) > 1 {
		j.hit = j.hit[:1]
	}
	return j
}

// verdict is the case's verdict: "" when it reports code at the site and nothing else.
func (j judged) verdict(code diag.Code, at progen.Region) verdict {
	if v, bad := broken(j.out); bad {
		return v
	}
	return classify(code, j.hit, j.other, j.out.Err, at)
}

// broken is the verdict of a run that panicked or met an internal error: never acceptable,
// whatever it reported.
func broken(out progen.Outcome) (verdict, bool) {
	if out.Panic != "" {
		first, _, _ := strings.Cut(out.Panic, "\n")
		sig := kindPanic + " " + unplaced(first) + " in " + compilerFrames(out.Panic)
		return verdict{Kind: kindPanic, Sig: sig, Text: "panic " + first, Detail: out.Panic}, true
	}
	if errors.Is(out.Err, build.ErrInternal) {
		return verdict{Kind: kindInternal, Sig: kindInternal + " " + unplaced(out.Err.Error()), Text: "internal " + out.Err.Error()}, true
	}
	return verdict{}, false
}

func classify(code diag.Code, hit, other []progen.Finding, err error, at progen.Region) verdict {
	sig := shapes(other)
	switch {
	case len(hit) == 0 && slices.ContainsFunc(other, func(f progen.Finding) bool { return f.Code == code }):
		return verdict{Kind: kindMisplaced, Sig: kindMisplaced + " " + sig, Text: fmt.Sprintf("misplaced %s, want bytes %d..%d", describe(other), at.Start, at.End)}
	case len(hit) == 0 && err != nil && len(other) == 0:
		return verdict{Kind: kindError, Sig: kindError + " " + unplaced(err.Error()), Text: fmt.Sprintf("error %v", err)}
	case len(hit) == 0:
		return verdict{Kind: kindMissing, Sig: kindMissing + " " + sig, Text: fmt.Sprintf("missing %s, got %s", code, describe(other))}
	case len(other) > 0:
		return verdict{Kind: kindExtra, Sig: kindExtra + " " + sig, Text: fmt.Sprintf("extra %s besides %s", describe(other), describe(hit))}
	case len(hit) > 1:
		return verdict{Kind: kindRepeated, Sig: kindRepeated + " " + shapes(hit), Text: fmt.Sprintf("repeated %s", describe(hit))}
	}
	return verdict{}
}

// describe lists findings with their messages.
func describe(fs []progen.Finding) string {
	parts := make([]string, 0, len(fs))
	for _, f := range fs {
		parts = append(parts, fmt.Sprintf("%v %q", f, f.Message))
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

// failure is a mutation case that failed: its operator, run, mutated project, verdict, number,
// seed and the run's baseline (DECISIONS 200).
type failure struct {
	o    operator
	run  run
	m    progen.Mutated
	v    verdict
	k    int
	seed uint64
	base map[baselineKey]bool
}

// shrinkMutation shrinks a failing mutation, keeping every region and file the site wrote, the
// verdict's signature, no finding the unshrunk case did not report, a missing or broken case's
// site precondition, and an extra case's extras caused by the site.
func shrinkMutation(f failure) *progen.Counterexample {
	pins := append([]progen.Place{f.m.At}, f.m.Written...)
	base := reportedBy(sorted(f.o, f.run, f.m.At, f.m.Project, f.base).out.Findings)
	placed := f.v.Kind == kindMissing || slices.Contains(crashKinds, f.v.Kind)
	small, pins := shrinkProject(f.m.Project, pins, func(q *progen.Project, pins []progen.Place) bool {
		heartbeat()
		j := sorted(f.o, f.run, pins[0], q, f.base)
		if j.verdict(f.o.code, pins[0].Region).Sig != f.v.Sig || !base.covers(j.other) {
			return false
		}
		return (!placed || stillPlaced(f, q, pins[1:])) && causedBySite(f, q, pins, j)
	}, shrinkTries)
	at := pins[0]
	v := judge(f.o, f.run, at, small, f.base)
	return &progen.Counterexample{
		Suite: suiteMutation, Name: f.o.name(), Case: f.k, Seed: f.seed, Sig: v.Sig,
		Packages: f.run.pkgs, Layers: f.run.layers, Want: wantOf(f.o, at), Note: v.Text, Files: small,
	}
}

// causedBySite tells that no extra finding of j stays once q's site is undone: else shrinking cut
// the program into one where the finding is no consequence of the site.
func causedBySite(f failure, q *progen.Project, pins []progen.Place, j judged) bool {
	if f.v.Kind != kindExtra {
		return true
	}
	left := reportedBy(sorted(f.o, f.run, pins[0], undo(q, pins[1:], f.m.Was), f.base).other)
	return !slices.ContainsFunc(j.other, func(x progen.Finding) bool { return left[findingKey(x)] > 0 })
}

// wantOf is the want header of a mutation case: the code, where it is expected, the mode.
func wantOf(o operator, at progen.Place) string {
	mode := modeCheck
	if o.build {
		mode = modeBuild
	}
	return fmt.Sprintf("%s %s %d %d %s", o.code, at.Path, at.Start, at.End, mode)
}

// shrinkProject drops the files a failure does not need, then lines and tokens of every kept
// file, never project.canon, a pinned file or a pinned region; still sees where the pins lie.
func shrinkProject(p *progen.Project, pins []progen.Place, still func(*progen.Project, []progen.Place) bool, tries int) (*progen.Project, []progen.Place) {
	pinned := func(n string) bool {
		return n == projectFile || slices.ContainsFunc(pins, func(pl progen.Place) bool { return pl.Path == n })
	}
	small := trimFiles(p, pinned, func(q *progen.Project) bool { return still(q, pins) }, tries)
	for _, name := range small.Names() {
		pins = shrinkFile(small, name, pins, still, tries)
	}
	return small, pins
}

// shrinkFile shrinks one file of p in place, keeping its pins, and returns where all pins lie.
func shrinkFile(p *progen.Project, name string, pins []progen.Place, still func(*progen.Project, []progen.Place) bool, tries int) []progen.Place {
	var mine []int
	var regions []progen.Region
	for i, pl := range pins {
		if pl.Path == name {
			mine, regions = append(mine, i), append(regions, pl.Region)
		}
	}
	moved := func(rs []progen.Region) []progen.Place {
		out := slices.Clone(pins)
		for k, i := range mine {
			out[i].Region = rs[k]
		}
		return out
	}
	src, _ := p.Get(name)
	src, regions = progen.ShrinkText(src, regions, func(text []byte, rs []progen.Region) bool {
		q := p.Clone()
		q.Set(name, text)
		return still(q, moved(rs))
	}, tries)
	p.Set(name, src)
	return moved(regions)
}

func subset(p *progen.Project, names []string, keep []bool) *progen.Project {
	q := p.Clone()
	for i, n := range names {
		if !keep[i] {
			q.Remove(n)
		}
	}
	return q
}

// replayMutation re-runs a kept mutation counterexample with its catalogue operator, against
// corp's baseline for its packages (DECISIONS 200); Kind "" when the bug it was born with is
// gone, or, with no born line yet, when it passes.
func replayMutation(c *progen.Counterexample, corp *corpus) verdict {
	f := strings.Fields(c.Want)
	if len(f) != wantFields {
		return verdict{Kind: kindMalformed, Text: "malformed want " + c.Want}
	}
	start, err1 := strconv.Atoi(f[2])
	end, err2 := strconv.Atoi(f[3])
	if err1 != nil || err2 != nil {
		return verdict{Kind: kindMalformed, Text: "malformed want " + c.Want}
	}
	o := operator{code: diag.Code(f[0]), build: f[4] == modeBuild}
	if i := slices.IndexFunc(catalogue(), func(op operator) bool { return op.name() == c.Name }); i >= 0 {
		o = catalogue()[i]
	}
	at := progen.Place{Path: f[1], Region: progen.Region{Start: start, End: end}}
	j := sorted(o, run{pkgs: c.Packages, layers: c.Layers}, at, c.Files, corp.baselineOf(c.Packages))
	if c.Born == "" {
		return j.verdict(o.code, at.Region)
	}
	v := j.bornVerdict(o.code, at.Region, c.Born, c.Guard)
	if v.Kind == "" && c.Open == "" {
		return withinLeft(v, c.Left)
	}
	return v
}
