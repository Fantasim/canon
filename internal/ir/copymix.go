package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
)

// copyReach is a copy of package pkg that a c copy's output reaches, through the import via of the copy (none for an import the copy uses itself).
type copyReach struct {
	pkg  string
	copy *Emit
	via  string
}

// checkCopyMix is E8004 `copyMix`, at a placed c emit copy es of u: the copies of one package R its output reaches, through its own types and through each import's copy, transitively, are not one copy, whether or not u imports R; once per such R, naming the first copy reached (its own, else through the first import in import order) and the import through which the second is reached (CODEGEN.md §2.8, §8a.9, DECISIONS 756 (2), 758). A copy of an import it cannot use is E8004 `noCopy` or `consumerCopy`'s.
func (s *stage) checkCopyMix(u *unit, es *emitSite) {
	if es.e.Target != TargetC || !writesCode(es.e) || es.e.Dir == "" {
		return
	}
	first, done := map[string]*Emit{}, map[string]bool{}
	for _, r := range s.reachedCopies(u, es.e) {
		f, seen := first[r.pkg]
		switch {
		case !seen:
			first[r.pkg] = r.copy
		case f != r.copy && !done[r.pkg]:
			done[r.pkg] = true
			u.report(diag.E8004.AtCopyMix(es.outSpan, r.pkg, r.via, s.rootOfEmit(f), s.rootOfEmit(r.copy)))
		}
	}
}

// reachedCopies are the copies of packages e's output reaches in reach order: the copies of u's own imports it uses, then, import by import, those each such copy reaches in turn.
func (s *stage) reachedCopies(u *unit, e *Emit) []copyReach {
	var out []copyReach
	imports := map[*PackageRef]*Emit{}
	for _, imp := range u.p.Imports {
		if use := s.usedCopy(u, imp, e); use != nil {
			imports[imp] = use
			out = append(out, copyReach{pkg: imp.Name, copy: use})
		}
	}
	for _, imp := range u.p.Imports {
		if use := imports[imp]; use != nil {
			out = s.reachThrough(out, imp.Name, s.units[imp.Name], use, map[*Emit]bool{})
		}
	}
	return out
}

// reachThrough adds to out the copies of the imports package unit dep uses through its copy use, each tagged with via, and those they reach in turn; seen holds the copies already walked.
func (s *stage) reachThrough(out []copyReach, via string, dep *unit, use *Emit, seen map[*Emit]bool) []copyReach {
	if dep == nil || seen[use] {
		return out
	}
	seen[use] = true
	for _, imp := range dep.p.Imports {
		if next := s.usedCopy(dep, imp, use); next != nil {
			out = append(out, copyReach{pkg: imp.Name, copy: next, via: via})
			out = s.reachThrough(out, via, s.units[imp.Name], next, seen)
		}
	}
	return out
}

// usedCopy is the copy of import imp that copy e of u uses, nil when u's output does not use imp, e finds no copy of it, or that copy is placed nowhere (E8004 `noCopy`, `consumerCopy`).
func (s *stage) usedCopy(u *unit, imp *PackageRef, e *Emit) *Emit {
	if _, used := u.importUse(imp.Name, TargetC); !used {
		return nil
	}
	if use := copyFor(s.in.Project, imp.Emits, e); use != nil && use.Dir != "" {
		return use
	}
	return nil
}

// rootOfEmit is the owning root of emit e as findings name it (DECISIONS 269).
func (s *stage) rootOfEmit(e *Emit) string {
	return check.RootLabel(s.in.Project, check.OwningRoot(s.in.Project, e.Dir))
}
