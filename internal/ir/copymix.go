package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
)

// checkCopyMix is E8004 `copyMix`, at a placed c emit copy es of u: its copy of an imported package R is not the copy of R that its copy of an imported package P uses, P importing R too, so one program would hold two C types for one Canon type; once per pair (R, P) (CODEGEN.md §2.8, §8a.9, DECISIONS 756 (2)). Only the c target: a copy of an import it cannot use is E8004 `noCopy` or `consumerCopy`'s.
func (s *stage) checkCopyMix(u *unit, es *emitSite) {
	if es.e.Target != TargetC || !writesCode(es.e) || es.e.Dir == "" {
		return
	}
	for _, via := range u.p.Imports {
		dep, viaUse := s.units[via.Name], copyFor(s.in.Project, via.Emits, es.e)
		if _, used := u.importUse(via.Name, TargetC); !used || dep == nil || viaUse == nil || viaUse.Dir == "" {
			continue
		}
		for _, pkg := range u.p.Imports {
			s.copyMixPair(u, es, pkg, via, viaUse)
		}
	}
}

// copyMixPair is checkCopyMix for the import pkg of u and the import via, whose copy viaUse es's copy uses: pkg must be used by u and by via.
func (s *stage) copyMixPair(u *unit, es *emitSite, pkg, via *PackageRef, viaUse *Emit) {
	if pkg == via || !s.uses(u, pkg.Name) || !s.uses(s.units[via.Name], pkg.Name) {
		return
	}
	mine, theirs := copyFor(s.in.Project, pkg.Emits, es.e), copyFor(s.in.Project, pkg.Emits, viaUse)
	if mine == nil || theirs == nil || mine == theirs || mine.Dir == "" || theirs.Dir == "" {
		return
	}
	u.report(diag.E8004.AtCopyMix(es.span(), pkg.Name, via.Name, s.rootOfEmit(mine), s.rootOfEmit(theirs)))
}

// uses reports that unit u imports package name and uses it in c code.
func (s *stage) uses(u *unit, name string) bool {
	if _, used := u.importUse(name, TargetC); !used {
		return false
	}
	return slices.ContainsFunc(u.p.Imports, func(r *PackageRef) bool { return r.Name == name })
}

// rootOfEmit is the owning root of emit e as findings name it (DECISIONS 269).
func (s *stage) rootOfEmit(e *Emit) string {
	return check.RootLabel(s.in.Project, check.OwningRoot(s.in.Project, e.Dir))
}
