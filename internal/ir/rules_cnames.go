package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// cHolder is a name a c emit of a package declares in the program's one scope, with that package and emit (CODEGEN.md §3.5 CN-08).
type cHolder struct {
	cShared
	u  *unit
	es *emitSite
}

// cJudged are what a c emit's names give stage E: its problems, the names it shares with every other C emit, and the FindBy<F> names whose meetings are E8005 finder.
type cJudged struct {
	problems []GoNameProblem
	shared   []cShared
	finders  map[string]bool
	idOf     func(*Record) string
}

// checkCNames reports each c emit's type-level names from the plan gen/c writes from (CODEGEN.md §3.3, §3.5 CN-08, CN-10; DECISIONS 722): E8011 override for an @c(name:) that is no C identifier, cReserved and cLibrary for a derived name, E8005 for two names of the program's one scope met in the package, at the item named second; the names it shares wait for crossPackage. An emit whose prefix check refused (E8009 cPrefix) names nothing (DECISIONS 213, 734). Each emit is judged by its own plan, through its first copy (§2.1, DECISIONS 612).
func (s *stage) checkCNames(u *unit) {
	refused := map[any]bool{}
	for _, es := range cJudgedEmits(u) {
		j := cEmitNames(s.view(u, es), es.e, s.cDataRun())
		reportCNames(u, nameReport{s.itemSpans(es), check.TargetC, j.idOf}, j, refused)
		u.cNames = append(u.cNames, cHoldersOf(u, es, j.shared)...)
	}
}

// cEmitNames judges c emit e of p: by its plan in a mode C builds; under a mode check refused, by what the plans of those modes have in common (DECISIONS 213, 429, 779 (5): §3.5's C row); an unbuilt mode (E8019) by its overrides alone.
func cEmitNames(p *Package, e *Emit, dataRun bool) cJudged {
	if unbuiltMode(e) {
		return cJudged{problems: cOverrideProblems(p)}
	}
	if e.Mode != ModeNone {
		pl := planCNames(p, e, dataRun)
		return cJudged{pl.Problems(), pl.names, pl.finders, pl.IDName}
	}
	plans, collisions := make([]*CNamePlan, len(cModes)), make([][]GoNameProblem, len(cModes))
	for i, m := range cModes {
		plans[i] = planCNames(p, inMode(e, m), dataRun)
		collisions[i] = plans[i].Problems()
	}
	problems := append(cOverrideProblems(p), commonInvalid(plans)...)
	return cJudged{append(problems, inEveryMode(collisions)...), commonCShared(plans), plans[0].finders, plans[0].IDName}
}

// cDataRun reports a package the run reads, selected or not, that has a c data emit, whose runtime header's names the program's scope then holds (CN-08; DECISIONS 779 (2)): every package's emits are read before any is judged (Build), so the answer is one for the run.
func (s *stage) cDataRun() bool {
	return slices.ContainsFunc(s.order, func(u *unit) bool {
		return anyEmit(u, TargetC, func(e *Emit) bool { return e.Mode == ModeData })
	})
}

// commonInvalid are the derived names every plan refuses (E8011 cReserved, cLibrary, derived), as the first plan finds them.
func commonInvalid(plans []*CNamePlan) []GoNameProblem {
	var out []GoNameProblem
	for _, pr := range plans[0].Problems() {
		if (pr.Kind == GoNotIdentifier || pr.Kind == cWrittenName) && !slices.ContainsFunc(plans[1:], func(pl *CNamePlan) bool { return !hasProblem(pl, pr) }) {
			out = append(out, pr)
		}
	}
	return out
}

// hasProblem reports pr's name refused for pr's origin in pl.
func hasProblem(pl *CNamePlan, pr GoNameProblem) bool {
	return slices.ContainsFunc(pl.Problems(), func(x GoNameProblem) bool { return x.Kind == pr.Kind && x.Name == pr.Name && x.Origin == pr.Origin })
}

// commonCShared are the shared names of plans[0] every plan declares for the same origin.
func commonCShared(plans []*CNamePlan) []cShared {
	var out []cShared
	for _, n := range plans[0].names {
		if !slices.ContainsFunc(plans[1:], func(pl *CNamePlan) bool { return !slices.Contains(pl.names, n) }) {
			out = append(out, n)
		}
	}
	return out
}

// reportCNames reports a c emit's problems: E8005 for a collision (finder for two @stable fields' FindBy<F>, else as every target's, DECISIONS 369, 458), E8011 once per declaration (decisions 202, 218).
func reportCNames(u *unit, r nameReport, j cJudged, refused map[any]bool) {
	found := finderPairs(j)
	for _, pr := range j.problems {
		switch {
		case pr.Kind == GoCollision && j.finders[pr.Name]:
			u.report(diag.E8005.AtFinder(r.span(pr.Item), r.target, pr.Name, pr.First, pr.Origin))
		case pr.Kind == GoCollision && found[itemPair{pr.FirstItem, pr.Item}]: // the finder pair's getters: reported at finder
		case pr.Kind == GoCollision:
			u.report(r.collisionFinding(pr))
		case pr.Item == nil || !refused[pr.Item]:
			refused[pr.Item] = true
			u.report(cNameFinding(r.span(pr.Item), pr))
		}
	}
}

// itemPair is the two items a collision meets.
type itemPair struct{ first, later any }

// finderPairs are the pairs of @stable fields whose FindBy<F> meet (E8005 finder): their getters meet too at the container's position, one cause reported once, at finder (DECISIONS 458).
func finderPairs(j cJudged) map[itemPair]bool {
	out := map[itemPair]bool{}
	for _, pr := range j.problems {
		if pr.Kind == GoCollision && j.finders[pr.Name] {
			out[itemPair{pr.FirstItem, pr.Item}] = true
		}
	}
	return out
}

// cNameFinding is the E8011 variant of a C name problem: override (target c) for an @c(name:) that is no C identifier; written (cWrittenName) for one a view writes bare that CN-06's escape would change (DECISIONS 742); cReserved for a derived name that is a keyword or a reserved shape; cLibrary for a name of the C library list; derived for one that is no identifier (CN-08, CN-10).
func cNameFinding(span source.Span, pr GoNameProblem) *diag.Builder {
	name := shownName(pr)
	switch {
	case pr.Kind == GoOverrideInvalid:
		return diag.E8011.AtOverride(span, name, check.TargetC)
	case pr.Kind == cWrittenName:
		return diag.E8011.AtWritten(span, name, check.TargetC)
	case pr.Reserved && cReserved(name):
		return diag.E8011.AtCReserved(span, name, pr.Origin)
	case pr.Reserved:
		return diag.E8011.AtCLibrary(span, name, pr.Origin)
	}
	return diag.E8011.AtDerived(span, name, pr.Origin, check.TargetC)
}

// cHoldersOf are the shared names of u's c emit es, each with its package and emit.
func cHoldersOf(u *unit, es *emitSite, names []cShared) []cHolder {
	out := make([]cHolder, len(names))
	for i, n := range names {
		out[i] = cHolder{n, u, es}
	}
	return out
}

// sharedCNames is E8005 for a name two C emits of the project both declare: the program has one scope (CODEGEN.md §3.5 CN-08, G4), so prefixes shared or nested (a and a_B) meet there; once per pair of origins, at the later emit's package when it is selected, else at the earlier's (cSharedFinding gives the variant, DECISIONS 742).
func (s *stage) sharedCNames() {
	if !slices.ContainsFunc(s.order, func(u *unit) bool { return u.selected && len(cJudgedEmits(u)) > 0 }) {
		return // a build with no emit c plans nothing for C, nor reads an unselected package for it (DECISIONS 744 (1))
	}
	first := map[string]cHolder{}
	seen := map[originPair]bool{}
	for _, u := range s.order {
		for _, h := range s.cNamesOf(u) {
			f, held := first[h.name]
			pair := originPair{f.origin, h.origin}
			switch {
			case !held:
				first[h.name] = h
			case f.es.decl != h.es.decl && !seen[pair] && !packageOwn(f, h):
				seen[pair] = true
				reportCShared(f, h)
			}
		}
	}
}

// packageOwn reports two emits of one package meeting where either holds a #define: their defines headers are the same bytes, so two #defines are no collision (CS-01, DECISIONS 733, 743), and a #define meeting the other emit's name is the pair the emit writing both reports in its own plan, once (DECISIONS 203, 458); their guards differ by prefix and are judged.
func packageOwn(first, later cHolder) bool {
	return first.u == later.u && (first.define || later.define)
}

// reportCShared reports two emits' one C name at the later one's emit when its package is selected, else at the earlier one's, when selected.
func reportCShared(first, later cHolder) {
	at := later
	if !at.u.selected {
		at = first
	}
	if at.u.selected {
		at.u.report(cSharedFinding(at.es.span(), first, later))
	}
}

// cSharedFinding is the E8005 variant two emits' one C name takes, each naming a way out that works (DECISIONS 305, 742): derived for two include guards, which follow the package path, so a Canon rename; reached for two emits of one package, another prefix being a distinct package option; define for two defines headers' #defines; prefix otherwise.
func cSharedFinding(span source.Span, first, later cHolder) *diag.Builder {
	switch {
	case first.guard && later.guard:
		return diag.E8005.AtDerived(span, check.TargetC, later.name, first.origin, later.origin)
	case first.u == later.u:
		return diag.E8005.AtReached(span, check.TargetC, later.name, first.origin, later.origin)
	case first.define && later.define:
		return diag.E8005.AtDefine(span, later.name, first.origin, later.origin)
	}
	return diag.E8005.AtPrefix(span, later.name, first.origin, later.origin)
}

// cNamesOf are the shared names of every c emit of u, each with its emit: their plans' when u is selected (checkCNames), else those of the plans of its declarations and written entries, values unevaluated: every C emit of the project is in the program's scope (CN-08); a package with no c emit declares nothing there and is not read.
func (s *stage) cNamesOf(u *unit) []cHolder {
	if u.selected {
		return u.cNames
	}
	emits := cJudgedEmits(u)
	if len(emits) == 0 {
		return nil
	}
	p := s.declaredWithKeys(u)
	var out []cHolder
	for _, es := range emits {
		out = append(out, cHoldersOf(u, es, cEmitNames(p, es.e, s.cDataRun()).shared)...)
	}
	return out
}

// cJudgedEmits are the c emits of u whose names the program's scope holds, selected or not: each through its first copy, but those E8004 copyOptions refuses (judgedEmits) and those whose prefix check refused (E8009 cPrefix; DECISIONS 213, 734).
func cJudgedEmits(u *unit) []*emitSite {
	return slices.DeleteFunc(judgedEmits(u, TargetC), func(es *emitSite) bool { return !check.CPrefixForm(es.e.CPrefix) })
}

// declaredWithKeys is an unselected u's declarations (declaredOnly) with each table's id keys as its declaration and entry files write them, read without evaluation as DECISIONS 681 reads coded tables' defines: the keys a load gives stay unknown, a documented limit (DECISIONS 744 (1)).
func (s *stage) declaredWithKeys(u *unit) *Package {
	p := s.declaredOnly(u)
	files := sourceFiles(u.cp)
	written := map[string][]string{}
	for _, obj := range u.cp.Decls {
		if d, ok := obj.Decl().(*syntax.LetDecl); ok && d.Name != nil {
			written[d.Name.Name], _ = writtenEntries(files, d)
		}
	}
	for _, v := range p.Values {
		if keys := written[v.Name]; len(keys) > 0 {
			v.IDs = keys
		}
	}
	return p
}
