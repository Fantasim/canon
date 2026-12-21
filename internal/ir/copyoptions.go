package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// copyOptions are the options of an emit that check's E8002 `options` compares, defaulted (CODEGEN.md §2.1): the mode; the values, as a set, every public let when absent; Go's package; C++'s namespace; C's prefix and header; the open names, as a set. A defines emit takes its mode alone.
type copyOptions struct {
	mode            Mode
	pkg, ns, prefix string
	header          CHeader
	values, open    []string
}

// equal reports two emits' options alike.
func (a copyOptions) equal(b copyOptions) bool {
	return a.mode == b.mode && a.pkg == b.pkg && a.ns == b.ns && a.prefix == b.prefix && a.header == b.header &&
		slices.Equal(a.values, b.values) && slices.Equal(a.open, b.open)
}

// checkCopyOptions is E8004 `copyOptions`, once per code emit of u, at its target word: two copies of the emit use copies of one import, the first in import order whose copies differ, with different options (copyOptions), so the copies would differ in more than their import paths (CODEGEN.md §2.1, §2.8, DECISIONS 680). It runs before any rule judges an emit through its first copy, which then stands for none of the others: an emit it refuses is judged by no other per-emit rule (u.copyRefused), so the findings never depend on the order of its out entries.
func (s *stage) checkCopyOptions(u *unit) {
	u.copyRefused = map[*syntax.EmitDecl]bool{}
	for _, es := range u.emits {
		if es.index > 0 || !writesCode(es.e) {
			continue
		}
		if copies := u.copiesOf(es); len(copies) >= severalCopies {
			s.emitCopyOptions(u, es, copies)
		}
	}
}

// emitCopyOptions is checkCopyOptions for emit es and its copies, over the imports checkImports finds usable: used, with an emit of es's target, and no copy of it in defines mode for a copy of es (E8004 `noEmit`, `definesOnly` stand alone).
func (s *stage) emitCopyOptions(u *unit, es *emitSite, copies []*emitSite) {
	for _, imp := range u.p.Imports {
		_, used := u.importUse(imp.Name, es.e.Target)
		if !used || countTarget(imp.Emits, es.e.Target) == 0 || slices.ContainsFunc(copies, func(c *emitSite) bool { return definesOnly(s.in.Project, imp.Emits, c.e) }) {
			continue
		}
		if first, other, differ := s.copiesDiffer(copies, imp); differ {
			u.report(diag.E8004.AtCopyOptions(es.span(), u.p.Name, imp.Name, s.rootOf(first), s.rootOf(other)))
			u.copyRefused[es.decl] = true
			return
		}
	}
}

// copiesDiffer is the first copy, in out order, that uses a copy of imp whose options check read, and the first later one whose copy of imp has other options. A copy that uses none (E8004 `noCopy`, `consumerCopy`), or whose copy has an option check refused (E8009), is not compared.
func (s *stage) copiesDiffer(copies []*emitSite, imp *PackageRef) (*emitSite, *emitSite, bool) {
	var first *emitSite
	var ref copyOptions
	for _, c := range copies {
		use := copyFor(s.in.Project, imp.Emits, c.e)
		if use == nil || c.e.Dir == "" {
			continue
		}
		opts, known := s.optionsOf(imp.Name, use)
		switch {
		case !known:
		case first == nil:
			first, ref = c, opts
		case !opts.equal(ref):
			return first, c, true
		}
	}
	return nil, nil, false
}

// optionsOf is e's options as E8002 `options` compares them, e an emit of package pkg; false for a mode, a Go package, a C prefix or a C header check does not read (E8009, E1132), which check compares with no other emit.
func (s *stage) optionsOf(pkg string, e *Emit) (copyOptions, bool) {
	if e.Mode == ModeNone || e.Mode == ModeDefines {
		return copyOptions{mode: e.Mode}, e.Mode == ModeDefines
	}
	o := copyOptions{mode: e.Mode, values: s.valueSet(pkg, e), open: sortedSet(e.Open)}
	if e.Target == TargetCpp {
		o.ns = e.Namespace
	}
	if e.Target == TargetC {
		o.prefix, o.header = e.CPrefix, e.CHeader
		site := s.siteOf(pkg, e)
		return o, e.CPrefix != "" && (site == nil || !site.badHead)
	}
	if e.Target != TargetGo {
		return o, true
	}
	o.pkg = e.GoPackage
	return o, goPackageName(e.GoPackage)
}

// valueSet is the set of values e selects: its values, or every public let of package pkg when it lists none (CODEGEN.md §2.1).
func (s *stage) valueSet(pkg string, e *Emit) []string {
	if e.Values != nil {
		return sortedSet(e.Values)
	}
	var out []string
	if dep := s.units[pkg]; dep != nil {
		for _, obj := range dep.cp.Decls {
			if d, isLet := obj.Decl().(*syntax.LetDecl); isLet && !local(d.Mods) {
				out = append(out, obj.Name())
			}
		}
	}
	return sortedSet(out)
}

// sortedSet is names sorted, each once.
func sortedSet(names []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// rootOf is the owning root of copy c as findings name it (DECISIONS 269).
func (s *stage) rootOf(c *emitSite) string {
	return check.RootLabel(s.in.Project, check.OwningRoot(s.in.Project, c.e.Dir))
}
