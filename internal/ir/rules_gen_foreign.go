package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// foreignJudge is one limit a generator meets building class c, a class of another package than p that emit e reads or writes, p as e sees its imports (CopyOf; CODEGEN.md §2.8, DECISIONS 320, 323, 612): the E8019 kind it refuses, if any.
type foreignJudge func(p *Package, e *Emit, c any) (diag.Kind, bool)

// foreignReadJudges are the limits of each target's readers on another package's classes, by mode, those its readers have on the package's own (checkGoDecoded, checkCppDecoded, checkTSDecoded and their dependents' rules; c's binary reader has the dependents' alone): Q reads P's classes with its own readers, whatever P's mode (DECISIONS 323).
var foreignReadJudges [targetCount][len(modeWords)][]foreignJudge

func init() {
	foreignReadJudges[TargetGo][ModeData] = []foreignJudge{judgeDependents, judgeCaseReads, judgeInlineFolds, judgeLookupParams}
	foreignReadJudges[TargetCpp][ModeData] = []foreignJudge{judgeDependents, judgeInlineFolds, judgeLookupParams}
	foreignReadJudges[TargetCpp][ModeTypes] = []foreignJudge{judgeDependents, judgeCppDefaults}
	foreignReadJudges[TargetGo][ModeTypes] = []foreignJudge{judgeDependents, judgeCaseReads, judgeGoDefaults}
	foreignReadJudges[TargetC][ModeData] = []foreignJudge{judgeDependents, judgeLookupParams} // no JSON key folds in a binary file; a case used as a type is its owner's, as in cpp (§8a.9)
	ts := []foreignJudge{judgeTSFields, judgeLookupParams}
	foreignReadJudges[TargetTS][ModeData], foreignReadJudges[TargetTS][ModeTypes] = ts, ts
}

// foreignReaches calls visit with each class of another package each root of emit es reaches (foreignRoots, the walk ForeignUses makes), with the root's span, in root order, then in first-reach order: a root is a value, constant, export fn or, in types mode, a field or dependent type of u, so a finding on another package's class sits at the site of this package that builds it. readOnly keeps the roots readers read. A class of a package whose emit of es's target is in defines mode is none: E8004 `definesOnly` stands alone for that import (CODEGEN.md §2.8, DECISIONS 569 (D-CPPDEFINESONLY)).
func (s *stage) foreignReaches(u *unit, es *emitSite, readOnly bool, visit func(at source.Span, use *ForeignUse, c any)) {
	view := s.view(u, es)
	for _, r := range foreignRoots(view, es.e) {
		if readOnly && !r.read {
			continue
		}
		use := &ForeignUse{variantOf: map[*Case]*Variant{}}
		w := newForeignWalk(u.p.Name, use)
		w.root(r)
		at := s.itemSpan(r.item, es.span())
		for _, c := range w.out {
			if !definesOwner(view, use.classPkg(c), es.e.Target) {
				visit(at, use, c)
			}
		}
	}
}

// definesOwner reports a package pkg whose emit of target t, as p imports it, is in defines mode: it writes no type, so E8004 `definesOnly` is the one finding on its import (CODEGEN.md §2.8, DECISIONS 569 (D-CPPDEFINESONLY)).
func definesOwner(p *Package, pkg string, t Target) bool {
	e := ownerEmit(p, pkg, t)
	return e != nil && e.Mode == ModeDefines
}

// checkForeignReads is E8019 at each site of u whose readers read a class of another package that the emit's readers cannot read (foreignReadJudges), in data and types mode.
func (s *stage) checkForeignReads(u *unit, es *emitSite) {
	judges, view := foreignReadJudges[es.e.Target][es.e.Mode], s.view(u, es)
	s.foreignReaches(u, es, true, func(at source.Span, _ *ForeignUse, c any) {
		for _, judge := range judges {
			if kind, bad := judge(view, es.e, c); bad {
				u.reportGenConstruct(es, at, kind)
			}
		}
	})
}

// checkForeignBuilt is E8019 `ForeignResolvedRef` at each site of u whose go or cpp code reads or writes a record or case of another package whose owner writes no make hook for it: a ref its data or types-mode loader resolves inside its own values (CODEGEN.md §2.8 Refs, §5.14; log-2026-10-06 "U1 review" 3). The owner's copy is the one the judged copy uses (DECISIONS 612).
func (s *stage) checkForeignBuilt(u *unit, es *emitSite) {
	view := s.view(u, es)
	s.foreignReaches(u, es, false, func(at source.Span, use *ForeignUse, c any) {
		if !s.hookWritten(view, es.e.Target, use, c) {
			u.reportGenConstruct(es, at, diag.KindForeignResolvedRef)
		}
	})
}

// ownerKey is a package and its copy, whose own name plan tells which hooks it writes: the copy the judged copy uses (copyFor, through CopyOf), so two emits of one target are never taken for each other (DECISIONS 612).
type ownerKey struct {
	pkg string
	e   *Emit
}

// hookWritten reports that the owner of class c writes its make hook in target t, a record's or each case's of a variant or case, as the plan of the owner's copy p uses says (GoHook.Written, CppHook.Written); a dependent type's branches have no resolved ref; an owner without an emit of t is E8004's.
func (s *stage) hookWritten(p *Package, t Target, use *ForeignUse, c any) bool {
	pkg := use.classPkg(c)
	written := s.ownerWrites(ownerKey{pkg, ownerEmit(p, pkg, t)})
	if written == nil {
		return true
	}
	switch x := c.(type) {
	case *Record:
		return written(x, nil)
	case *Variant:
		return !slices.ContainsFunc(x.Cases, func(cs *Case) bool { return !written(x, cs) })
	case *Case:
		return written(use.VariantOf(x), x)
	}
	return true
}

// ownerWrites is the Written of k's copy for a record (cs nil) or a case, from that copy's own plan, built once per stage and copy: from the owner's IR when it is selected, else from its declarations (declaredOnly), its imports as that copy uses them (CopyOf); nil without a copy, with one whose mode is refused (E8009, or E8019 `unbuilt`: its own finding stands, log-2026-10-06 "U5 review FAIL"), or with a cpp copy in defines mode, which has no plan (E8004 `definesOnly` stands alone, DECISIONS 569 (D-CPPDEFINESONLY)).
func (s *stage) ownerWrites(k ownerKey) func(class Type, cs *Case) bool {
	if f, ok := s.owners[k]; ok {
		return f
	}
	u := s.units[k.pkg]
	var f func(Type, *Case) bool
	if u != nil && k.e != nil && !modeRefused(k.e) && k.e.Mode != ModeDefines {
		f = planWrites(CopyOf(s.in.Project, s.ownerIR(u), k.e), k.e)
	}
	s.owners[k] = f
	return f
}

// ownerIR is u's IR: assembled when u is selected and emits, else its declarations, values unevaluated.
func (s *stage) ownerIR(u *unit) *Package {
	if u.selected && len(u.emits) > 0 {
		return u.p
	}
	return s.declaredOnly(u)
}

// planWrites is the Written of p's own hooks in emit e's plan: go and cpp have hooks, other targets none.
func planWrites(p *Package, e *Emit) func(Type, *Case) bool {
	if e.Target == TargetGo {
		pl := PlanGoNames(p, e)
		return func(class Type, cs *Case) bool {
			if v, ok := class.(*Variant); ok {
				return pl.CaseHook(v, cs).Written
			}
			return pl.RecordHook(class.(*Record)).Written
		}
	}
	if e.Target == TargetCpp {
		pl := PlanCppNames(p, e)
		return func(class Type, cs *Case) bool {
			if v, ok := class.(*Variant); ok {
				return pl.CaseHook(v, cs).Written
			}
			return pl.RecordHook(class.(*Record)).Written
		}
	}
	return nil
}

// checkForeignTypesMode is E8014 at each site of a types-mode emit of u that reads a record or case of another package with what types mode cannot emit on its own records: a precomputed or lookup export fn, a computed default (CODEGEN.md §5.13; log-2026-10-06 "U4 (gen/ts) done" (f) and "Scribe follow-up 3").
func (s *stage) checkForeignTypesMode(u *unit, es *emitSite) {
	s.foreignReaches(u, es, true, func(at source.Span, use *ForeignUse, c any) {
		for _, class := range classAndCases(c) {
			reportTypesData(u, at, use.classOrigin(class)+qnameSep, class)
		}
	})
}

// reportTypesData is E8014 at at for each stored fn and computed default of class, named under origin.
func reportTypesData(u *unit, at source.Span, origin string, class any) {
	fields, fns := classBody(class)
	for _, fn := range fns {
		if what, stored := typesFnKinds[fn.Kind]; stored {
			u.report(diag.E8014.At(at, what, origin+fn.Name))
		}
	}
	for _, f := range fields {
		if f.Computed {
			u.report(diag.E8014.At(at, diag.KindComputedDefault, origin+f.Name))
		}
	}
}

// typesFnKinds are the export fn kinds types mode has no data for, with E8014's word (CODEGEN.md §5.13).
var typesFnKinds = map[FnKind]diag.Kind{FnPrecomputed: diag.KindPrecomputedFunction, FnLookup: diag.KindLookupFunction}

// classAndCases is a record or case itself, or each case of a variant: a case without fields stores its results too (log-2026-10-06 "U1 review" 6).
func classAndCases(c any) []any {
	v, ok := c.(*Variant)
	if !ok {
		return []any{c}
	}
	out := make([]any, len(v.Cases))
	for i, cs := range v.Cases {
		out[i] = cs
	}
	return out
}

// checkLegacyStructs is E8019 `LegacyStruct` at each record mapped onto a hand-written C++ struct (@cpp(struct:) or @cpp(access:)): gen/cpp writes none before M6 (CODEGEN.md §7.8, DECISIONS 320).
func (s *stage) checkLegacyStructs(u *unit, es *emitSite) {
	for _, t := range u.p.Types {
		if r, ok := t.(*Record); ok && (r.Cpp.Struct != "" || r.Cpp.Access != AccessNone) {
			u.reportGenConstruct(es, s.itemSpan(r, source.Span{}), diag.KindLegacyStruct)
		}
	}
}

// judgeDependents is fieldDependent at each field of c, then `DependentOutsideField` for a stored fn's dependent result (reportDecodedDependents).
func judgeDependents(_ *Package, e *Emit, c any) (diag.Kind, bool) {
	fields, fns := classBody(c)
	for _, f := range fields {
		if kind, bad := fieldDependent(fields, f); bad {
			return kind, true
		}
	}
	unread := slices.ContainsFunc(readFns(e, fns), func(fn *ExportFn) bool { return fn.Kind != FnTranslated && unreadDependent(&fn.Result) })
	return diag.KindDependentOutsideField, unread
}

// judgeCaseReads is `CaseField` for a case used as a type in what gen/go's data loader reads of c (checkCaseFields).
func judgeCaseReads(_ *Package, e *Emit, c any) (diag.Kind, bool) {
	fields, fns := classBody(c)
	bad := slices.ContainsFunc(readSites(fields, readFns(e, fns), noSpan), func(site typeSite) bool {
		return typeHolds(site.t, func(t *TypeRef) bool { return t.Kind == types.Case })
	})
	return diag.KindCaseField, bad
}

// judgeInlineFolds is `InlineFoldedKey` for an inline key of c folding onto another key of its object (checkInlineFolds), with a case's tag and a row's `$id` and `$retired` among them; gen/cpp lists inline case keys deep.
func judgeInlineFolds(_ *Package, e *Emit, c any) (diag.Kind, bool) {
	shape := objectShape{extras: map[any][]string{c: {fpDollar + GoIDStore, fpDollar + GoRetiredStore}}, deep: e.Target == TargetCpp}
	return diag.KindInlineFoldedKey, len(inlineFolds(c, shape)) > 0
}

// judgeLookupParams is `ForeignTableLookupParam` for a lookup method of c whose ref parameter's table has no id enum in the emit's target: its reader reads the cells by the id enum's wire keys, a ts reader by the owner's id set (log-2026-10-06 "U2 fixes done", "U5 review FAIL" 1).
func judgeLookupParams(p *Package, e *Emit, c any) (diag.Kind, bool) {
	_, fns := classBody(c)
	bad := slices.ContainsFunc(fns, func(fn *ExportFn) bool {
		return fn.Kind == FnLookup && slices.ContainsFunc(fn.Params, func(prm *Param) bool { return noIDEnum(p, e.Target, prm.Type) })
	})
	return diag.KindForeignTableLookupParam, bad
}

// judgeCppDefaults is cppDefault at each field of c: a types-mode decoder writes an absent key's default.
func judgeCppDefaults(_ *Package, e *Emit, c any) (diag.Kind, bool) {
	return firstDefault(e, c, cppDefault)
}

// judgeTSFields is tsField at each field of c, then tsUnreadType at each stored fn's result its reader reads.
func judgeTSFields(_ *Package, e *Emit, c any) (diag.Kind, bool) {
	fields, fns := classBody(c)
	for _, f := range fields {
		if kind, bad := tsField(fields, f); bad {
			return kind, true
		}
	}
	for _, fn := range readFns(e, fns) {
		if kind, bad := tsUnreadType(&fn.Result, true); fn.Kind != FnTranslated && bad {
			return kind, true
		}
	}
	return 0, false
}
