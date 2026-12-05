package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

// checkForeignDefines is E8005 (foreignFinding: foreignDefine, foreignId, foreignDerived or foreignFixed) for each name pl declares that a package u does not read writes as a #define (CODEGEN.md §3.5, §7.9, DECISIONS 403): a header of u cannot guard it, so one that included that defines header first could not compile. It is judged from the project's declarations alone, whatever the selection, at the declaring item (at the emit when there is none), once per (name, origin, way), so a name met in two ways is two findings; the defines of u itself and of the packages it reads are no finding (CppGuardNames).
func (s *stage) checkForeignDefines(u *unit, es *emitSite, pl *CppNamePlan) {
	s.foreignDefinesOf(u, es, s.declaredNames(pl))
}

// foreignDefinesOf is checkForeignDefines over the names a plan, or every mode's plan, declares, for each copy of es's emit. A define of a package whose cpp copy the judged copy would use is in defines mode, which that copy cannot read, is `foreignDefinesOnly`, once per name and declaration whatever the ways it is met (CODEGEN.md §7.9, DECISIONS 569 (D-CPPDEFINESONLY), 612).
func (s *stage) foreignDefinesOf(u *unit, es *emitSite, names []declaredName) {
	defs := s.projectDefines()
	if len(defs) == 0 {
		return
	}
	guard := nameSet(CppGuardNames(u.p)...)
	once := map[declaredPair]bool{}
	for _, c := range u.copiesOf(es) {
		for _, d := range names {
			src, written := defs[d.name]
			if !written || guard[d.name] {
				continue
			}
			if report := s.foreignVariant(d, src, c.e, once); report != nil {
				u.report(report(s.itemSpan(d.item, es.span()), d.name, d.hint(), src.Origin))
			}
		}
	}
}

// foreignVariant is the finding of d against the define src writes, for copy e: `foreignDefinesOnly` when the copy of src's package e would use writes only defines, once per name and declaration (once), nil for a repeat; else foreignFinding's variant.
func (s *stage) foreignVariant(d declaredName, src defineSource, e *Emit, once map[declaredPair]bool) func(source.Span, string, string, string) *diag.Builder {
	if !s.definesOnlyFor(src.Pkg, e) {
		return foreignFinding(d)
	}
	key := declaredPair{d.name, d.hint()}
	if once[key] {
		return nil
	}
	once[key] = true
	return diag.E8005.AtForeignDefinesOnly
}

// foreignFinding is the variant of d's finding (CODEGEN.md §7.9): `foreignId` for a table id, `foreignDerived` for a name built on the Canon name of a value, field, fn or parameter or of a dependent type's arm, which @cpp(name:) does not change, `foreignDefine` for a name the plan marks renamed, which @cpp(name:) on the declaration renames, else `foreignFixed`, whatever the declarations say (DECISIONS 551).
func foreignFinding(d declaredName) func(source.Span, string, string, string) *diag.Builder {
	switch {
	case d.id:
		return diag.E8005.AtForeignId
	case d.note.derived:
		return diag.E8005.AtForeignDerived
	case d.note.renamed:
		return diag.E8005.AtForeignDefine
	}
	return diag.E8005.AtForeignFixed
}
