package ir

import (
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
)

// CopyOf is p as its emit copy e sees it, each import's emits of e's target narrowed to the copy e uses, none when e cannot use an import's only copy (another consumer root's, DECISIONS 347); p itself when none narrows. Every Generator is called on it (CODEGEN.md §2.8, DECISIONS 229).
func CopyOf(proj *project.Project, p *Package, e *Emit) *Package {
	var refs []*PackageRef
	for i, ref := range p.Imports {
		use, n := copyFor(proj, ref.Emits, e), countTarget(ref.Emits, e.Target)
		if n == 0 || use != nil && n < severalCopies || use == nil && n >= severalCopies {
			continue
		}
		if refs == nil {
			refs = slices.Clone(p.Imports)
		}
		kept := slices.DeleteFunc(slices.Clone(ref.Emits), func(o *Emit) bool { return o.Target == e.Target && o != use })
		refs[i] = &PackageRef{Name: ref.Name, Dir: ref.Dir, Emits: kept, CppDefines: ref.CppDefines}
	}
	if refs == nil {
		return p
	}
	view := *p
	view.Imports = refs
	return &view
}

// copyFor is the copy of emits e uses: the only one of its target unless it lies under a consumer root other than e's, or the one under e's owning root; nil when none fits (CODEGEN.md §2.8, DECISIONS 229, 347).
func copyFor(proj *project.Project, emits []*Emit, e *Emit) *Emit {
	if countTarget(emits, e.Target) == 1 {
		if only := onlyCopy(emits, e.Target); otherConsumer(proj, only, e) == "" {
			return only
		}
		return nil
	}
	owner := check.OwningRoot(proj, e.Dir)
	for _, o := range emits {
		if o.Target == e.Target && o.Dir != "" && check.OwningRoot(proj, o.Dir) == owner {
			return o
		}
	}
	return nil
}

// onlyCopy is the first emit of target t in emits: its only copy when it has one.
func onlyCopy(emits []*Emit, t Target) *Emit {
	return emits[slices.IndexFunc(emits, func(o *Emit) bool { return o.Target == t })]
}

// otherConsumer is the consumer root copy o lies under when it is not the one e lies under, "" otherwise: each consumer root is written by its own --only-root build alone, so a copy under another one is code no build of e writes (DECISIONS 343, 347). An unplaced copy is judged by the rules that place it.
func otherConsumer(proj *project.Project, o, e *Emit) string {
	if o.Dir == "" || e.Dir == "" {
		return ""
	}
	if c := check.ConsumerRoot(proj, o.Dir); c != check.ConsumerRoot(proj, e.Dir) {
		return c
	}
	return ""
}

// definesOnly reports an import, by its emits, whose copy that copy e uses is a cpp emit in defines mode, which writes no type another package could use (CODEGEN.md §2.8, DECISIONS 569 (D-CPPDEFINESONLY), 612): the copy copyFor resolves, never any emit of the import. When e resolves none, it is an import none of whose copies of e's target writes code: E8004 `definesOnly` then stands alone for it, as before several emits of one target (no `noCopy` or `consumerCopy`).
func definesOnly(proj *project.Project, emits []*Emit, e *Emit) bool {
	if use := copyFor(proj, emits, e); use != nil {
		return use.Mode == ModeDefines
	}
	return countTarget(emits, e.Target) > 0 && !slices.ContainsFunc(emits, func(o *Emit) bool { return o.Target == e.Target && o.Mode != ModeDefines })
}

// copiesOf are the copies of es's emit, its sites in out order (CODEGEN.md §2.1).
func (u *unit) copiesOf(es *emitSite) []*emitSite {
	var out []*emitSite
	for _, c := range u.emits {
		if c.decl == es.decl {
			out = append(out, c)
		}
	}
	return out
}

// checkCopyModes is E8004 `copyModes`, once per emit, at its target word: two copies of emit es use copies of import imp in different modes, so they would differ in more than their import paths (CODEGEN.md §2.1, §2.8, DECISIONS 680). The first copy, in out order, that uses a copy of imp is compared with each later one; a copy that uses none (E8004 `noCopy`, `consumerCopy`) is not compared.
func (s *stage) checkCopyModes(u *unit, es *emitSite, imp *PackageRef) {
	proj := s.in.Project
	var first *emitSite
	var mode Mode
	for _, c := range u.copiesOf(es) {
		use := copyFor(proj, imp.Emits, c.e)
		switch {
		case use == nil || c.e.Dir == "":
		case first == nil:
			first, mode = c, use.Mode
		case use.Mode != mode:
			u.report(diag.E8004.AtCopyModes(es.span(), u.p.Name, imp.Name, s.rootOf(first), s.rootOf(c)))
			return
		}
	}
}

// rootOf is the owning root of copy c as findings name it (DECISIONS 269).
func (s *stage) rootOf(c *emitSite) string {
	return check.RootLabel(s.in.Project, check.OwningRoot(s.in.Project, c.e.Dir))
}

// countTarget is the number of emits of target t: the copies of every emit of t a package has.
func countTarget(emits []*Emit, t Target) int {
	n := 0
	for _, o := range emits {
		if o.Target == t {
			n++
		}
	}
	return n
}

// checkCopies is E8004 at a placed copy of a code emit that finds no copy it can use in an import it uses: `noCopy` when the import has several and none under its owning root, `consumerCopy` when the import's only copy lies under another consumer root (CODEGEN.md §2.8, DECISIONS 229, 269, 347). A cpp emit in defines mode names no other package, and an import whose cpp copy this copy uses is in defines mode is `definesOnly`'s alone (DECISIONS 569 (D-CPPDEFINESONLY), 612).
func (s *stage) checkCopies(u *unit, es *emitSite) {
	if !writesCode(es.e) || es.e.Dir == "" {
		return
	}
	proj, target := s.in.Project, es.e.Target
	root := check.RootLabel(proj, check.OwningRoot(proj, es.e.Dir))
	for _, imp := range u.p.Imports {
		first, used := u.importUse(imp.Name, target)
		n := countTarget(imp.Emits, target)
		switch {
		case !used || n == 0 || definesOnly(proj, imp.Emits, es.e) || copyFor(proj, imp.Emits, es.e) != nil:
		case n >= severalCopies:
			u.report(diag.E8004.AtNoCopy(es.outSpan, first, imp.Name, targetWords[target], root))
		default:
			other := otherConsumer(proj, onlyCopy(imp.Emits, target), es.e)
			u.report(diag.E8004.AtConsumerCopy(es.outSpan, imp.Name, targetWords[target], root, other))
		}
	}
}

// climbsAbove reports that the relative path from directory from to directory to climbs above the project's parent directories: once their common leading segments go, what remains of from holds a `..`, so the path would come back down through directories above the project, whose names depend on the checkout (CODEGEN.md §2.8, DECISIONS 332). Both are cleaned project-relative directories.
func climbsAbove(from, to string) bool {
	f, t := dirSegments(from), dirSegments(to)
	i := 0
	for i < len(f) && i < len(t) && f[i] == t[i] {
		i++
	}
	return slices.Contains(f[i:], parentDir)
}

// dirSegments are the segments of a cleaned directory, none for the project directory itself.
func dirSegments(dir string) []string {
	dir = path.Clean(dir)
	if dir == curDir {
		return nil
	}
	return strings.Split(dir, pathSep)
}

// checkAboveProject is E8025: a cpp or ts copy that reaches the copy of an imported package it uses by a relative path climbing above the project (CODEGEN.md §2.8, DECISIONS 332), whatever machine builds it. A copy under no usable root is E8004's; a cpp copy in defines mode reaches none, and an import whose cpp copy this copy uses is in defines mode is `definesOnly`'s alone (DECISIONS 569 (D-CPPDEFINESONLY), 612).
func (s *stage) checkAboveProject(u *unit, es *emitSite) {
	if es.e.Target != TargetCpp && es.e.Target != TargetTS || es.e.Dir == "" || es.e.Mode == ModeDefines {
		return
	}
	for _, imp := range u.p.Imports {
		if _, used := u.importUse(imp.Name, es.e.Target); !used || definesOnly(s.in.Project, imp.Emits, es.e) {
			continue
		}
		o := copyFor(s.in.Project, imp.Emits, es.e)
		if o == nil || o.Dir == "" || !climbsAbove(es.e.Dir, o.Dir) {
			continue
		}
		u.report(diag.E8025.At(es.outSpan, es.display, s.displayOf(imp.Name, o), imp.Name))
	}
}

// displayOf is the display path of the out of emit o of package pkg, its out as written when its site is unknown.
func (s *stage) displayOf(pkg string, o *Emit) string {
	if dep := s.units[pkg]; dep != nil {
		for _, es := range dep.emits {
			if es.e == o {
				return es.display
			}
		}
	}
	return o.Out
}
