package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// emitRules are the per-emit rules of each target (CODEGEN.md §12, WIRE.md §8.1).
var emitRules [targetCount][]func(*stage, *unit, *emitSite)

// modeRules are the rules of a code emit's mode (CODEGEN.md §2.2, §2.8).
var modeRules [len(modeWords)][]func(*stage, *unit, *emitSite)

func init() {
	code := []func(*stage, *unit, *emitSite){(*stage).checkImports, (*stage).checkUnbuilt, (*stage).checkMode, (*stage).checkGenSupport}
	emitRules[TargetGo], emitRules[TargetCpp] = code, code
	emitRules[TargetTS] = append(slices.Clone(code), (*stage).checkSafeInts, (*stage).checkNoInputs)
	emitRules[TargetJSON] = []func(*stage, *unit, *emitSite){(*stage).checkWireForms, (*stage).checkFnResultForms}
	emitRules[TargetBin] = []func(*stage, *unit, *emitSite){
		(*stage).checkWireForms, (*stage).checkFnResultForms, (*stage).checkZeroSize, (*stage).checkBinDependents,
	}
	emitRules[TargetText] = []func(*stage, *unit, *emitSite){(*stage).checkTextResults}
	shell := []func(*stage, *unit, *emitSite){(*stage).checkShell}
	emitRules[TargetBash], emitRules[TargetEnv] = shell, shell
	emitRules[TargetC] = append(slices.Clone(code), (*stage).checkCInputs, (*stage).checkCTranslated, (*stage).checkCLongStrings, (*stage).checkCStructuredConstants, (*stage).checkCRefNoIDs) // CODEGEN.md §8a.9, DECISIONS 721, 730, 749
	modeRules[ModeEmbedded] = []func(*stage, *unit, *emitSite){(*stage).checkContainers, (*stage).checkFingerprinted}
	modeRules[ModeData] = []func(*stage, *unit, *emitSite){(*stage).checkContainers, (*stage).checkDataFns, (*stage).checkFingerprinted}
	modeRules[ModeTypes] = []func(*stage, *unit, *emitSite){(*stage).checkTypesMode}
}

// validate reports every emit rule of one package, writing nothing (EVALUATION.md §1 phase 7). A cpp emit in defines mode is judged by §7.9's define rules, the out rules and @cpp(name:)'s validity alone: for every other rule the package has no cpp emit (CODEGEN.md §2.2, DECISIONS 569 (D-CPPDEFINESONLY)).
func (s *stage) validate(u *unit) {
	if slices.ContainsFunc(u.emits, func(es *emitSite) bool { return JudgesFns(es.e) }) { // a defines emit does not count: alone, it judges no fn signature (DECISIONS 529, 569); nor a cpp emit whose mode check refused (DECISIONS 700)
		s.checkFnSignatures(u)
	}
	if hasCodeEmit(u) || hasTarget(u, TargetCpp) {
		s.checkOverrideNames(u)
	}
	s.checkCopyOptions(u) // before any rule judges an emit through its first copy (DECISIONS 680)
	if hasCodeEmit(u) {
		s.checkOrderedCodes(u)
		s.checkRepresentable(u)
		s.checkBranches(u)
		s.translateJudged(u) // before the name plans: each reserves the helpers of the bodies' key reads (DECISIONS 531 (D-KEYREAD))
		s.checkGoNames(u)
		s.checkCppNames(u)
		s.checkTSNames(u)
		s.checkCNames(u)
	}
	s.checkCppDefines(u)
	for _, es := range u.emits {
		s.checkCopies(u, es)
		s.checkAboveProject(u, es)
		s.checkCopyMix(u, es)
		if es.index > 0 || es.e.Mode == ModeDefines || u.copyRefused[es.decl] {
			continue // a further copy: the same options, judged once (CODEGEN.md §2.1); a defines emit has no emit rule but its out's; nor an emit copyOptions refuses
		}
		for _, rule := range emitRules[es.e.Target] {
			rule(s, u, es)
		}
	}
	s.checkDataLink(u)
	s.checkReload(u)
}

// isCode reports a code target: go, cpp, ts, and c (CODEGEN.md §2.1, DECISIONS 721).
func isCode(t Target) bool { return t == TargetGo || t == TargetCpp || t == TargetTS || t == TargetC }

// hasDecoders reports a code target whose types mode writes JSON decoders: every one but c, which reads no JSON (CODEGEN.md §2.2 "C: none", §8a.1).
func hasDecoders(t Target) bool { return isCode(t) && t != TargetC }

// isShell reports bash or env: data files of a package's consts and lets, neither code nor wire data (SHELL.md SH-01).
func isShell(t Target) bool { return t == TargetBash || t == TargetEnv }

// writesCode reports a code emit that writes code: every one but a cpp emit in defines mode, which writes only its #define header (CODEGEN.md §2.2, DECISIONS 569 (D-CPPDEFINESONLY)).
func writesCode(e *Emit) bool { return isCode(e.Target) && e.Mode != ModeDefines }

func hasCodeEmit(u *unit) bool {
	return slices.ContainsFunc(u.emits, func(es *emitSite) bool { return writesCode(es.e) })
}

// JudgesFns reports an emit under which translated fns are judged: every one but a cpp emit in defines mode, which translates nothing (DECISIONS 569 (D-CPPDEFINESONLY)), or in a mode check refused, a finding being reported for it only when every valid mode of its target would report it, defines included (DECISIONS 700, extending 429). A go or ts emit translates in every mode, so its refused mode still judges; an unbuilt mode (E8019) judges as baked does. A c emit judges the signatures (E9002's cell limit binds its lookups) and no translation (translateJudged; CONFORMANCE.md §1, DECISIONS 738).
func JudgesFns(e *Emit) bool {
	return e.Target != TargetCpp || e.Mode != ModeDefines && e.Mode != ModeNone
}

// translateJudged translates u's fns, reporting their findings only when an emit that writes code judges them (JudgesFns) and translates them, a c emit translating none (CONFORMANCE.md §1, DECISIONS 730: its translated fns are E8019 `CTranslatedFn` alone); otherwise the translations are still made, unreported, so every later rule (the name plans of a refused mode, DECISIONS 429, 531 (D-KEYREAD)) reads the IR a judging emit would (DECISIONS 700).
func (s *stage) translateJudged(u *unit) {
	if slices.ContainsFunc(u.emits, func(es *emitSite) bool { return writesCode(es.e) && JudgesFns(es.e) && es.e.Target != TargetC }) {
		s.translateFns(u)
		return
	}
	bag := u.bag
	defer func() { u.bag = bag }()
	u.bag = nil // no throwaway diag.NewBag(nil, …): E9001 renders its construct's source, which a bag with no files cannot read
	s.translateFns(u)
}

// selectedValues are the value sites an emit selects, in its order; none in types or defines mode, which write no value (CODEGEN.md §2.2).
func selectedValues(u *unit, e *Emit) []*valueSite {
	if e.Mode == ModeTypes || e.Mode == ModeDefines {
		return nil
	}
	var out []*valueSite
	for _, name := range selectedNames(u, e) {
		for _, v := range u.values {
			if v.v.Name == name {
				out = append(out, v)
			}
		}
	}
	return out
}

// emittedValues are the value sites some code emit writes, in declaration order: selected (CODEGEN.md §2.1), in a mode that writes values (§2.2; selectedValues), whose mode was not refused (decision 213).
func emittedValues(u *unit) []*valueSite {
	written := map[*valueSite]bool{}
	for _, es := range u.emits {
		if !isCode(es.e.Target) || modeRefused(es.e) {
			continue
		}
		for _, v := range selectedValues(u, es.e) {
			written[v] = true
		}
	}
	var out []*valueSite
	for _, v := range u.values {
		if written[v] {
			out = append(out, v)
		}
	}
	return out
}

func (v *valueSite) span() declSite { return declSite{file: v.obj.File(), node: v.decl.Name} }

// checkImports is E8004: a package whose types this code emit uses has an emit of its target, `noEmit` otherwise, and for cpp, in the copy each copy of this emit uses, one that writes code, `definesOnly` otherwise (CODEGEN.md §2.8, DECISIONS 569 (D-CPPDEFINESONLY), 612), the packages it reaches through other packages' types included (DECISIONS 279(b), 323).
func (s *stage) checkImports(u *unit, es *emitSite) {
	for _, imp := range u.p.Imports {
		first, used := u.importUse(imp.Name, es.e.Target)
		switch {
		case !used:
		case countTarget(imp.Emits, es.e.Target) == 0:
			u.report(diag.E8004.AtNoEmit(es.span(), first, imp.Name, targetWords[es.e.Target]))
		case slices.ContainsFunc(u.copiesOf(es), func(c *emitSite) bool { return definesOnly(s.in.Project, imp.Emits, c.e) }):
			u.report(diag.E8004.AtDefinesOnly(es.span(), first, imp.Name))
		}
	}
	if es.e.Target == TargetGo {
		s.checkImportedGoRoots(u, es)
	}
}

// checkImportedGoRoots is E8007 for an unselected dependency's own go emit whose output resolved under no go_module root: it never checked itself, so the importer reports it, whose build would else reference a missing import path (IMPLEMENTATION-PLAN §4.5). An out that is missing or does not resolve is not E8007: the dependency's own finding, reported when it is checked.
func (s *stage) checkImportedGoRoots(u *unit, es *emitSite) {
	for _, imp := range u.p.Imports {
		dep := s.units[imp.Name]
		if dep == nil || dep.selected || u.textOnly[imp.Name] {
			continue
		}
		for _, d := range dep.emits {
			if d.e.Target == TargetGo && d.unmapped {
				u.report(diag.E8007.At(es.span(), d.e.Out))
			}
		}
	}
}

// checkUnbuilt is E8019 `unbuilt` at the mode of an emit whose generator does not write that mode yet, naming the mode to use instead (DECISIONS 305, 320): nothing else judges it (modeRefused).
func (s *stage) checkUnbuilt(u *unit, es *emitSite) {
	if !unbuiltMode(es.e) {
		return
	}
	alt := unbuiltAlt[es.e.Target][es.e.Mode]
	u.report(diag.E8019.AtUnbuilt(es.modeSpan, targetWords[es.e.Target], modeWords[es.e.Mode], modeWords[alt]))
}

// checkMode runs the rules of the emit's mode, none for a mode check or stage E refused (modeRefused).
func (s *stage) checkMode(u *unit, es *emitSite) {
	if modeRefused(es.e) {
		return
	}
	for _, rule := range modeRules[es.e.Mode] {
		rule(s, u, es)
	}
}

// checkContainers is E8015: a data or embedded emit's values are tables, keyed lists or records (CODEGEN.md §2.2).
func (s *stage) checkContainers(u *unit, es *emitSite) {
	for _, v := range selectedValues(u, es.e) {
		if !dataContainer(v.v.Type) {
			u.report(diag.E8015.At(v.span().span(), v.v.Name, v.t))
		}
	}
}

// dataContainer reports a type data and embedded modes emit: a table, a keyed list or a record (CODEGEN.md §2.2).
func dataContainer(t TypeRef) bool {
	return t.Kind == types.Table || t.Kind == types.Record || t.Kind == types.List && t.KeyedBy != nil
}

// checkDataFns is E8013: data files hold no package fn and no method table keyed by a ref (CODEGEN.md §5.10), and give a translated fn no value to read by key (`tableRead`, once per value it reads, DECISIONS 531 (D-KEYREAD)); the message names, once per package, a mode that builds in every target the package emits (DECISIONS 320): baked or embedded when its only code emits are ts, baked as soon as it has a go, cpp or c one that writes code (their embedded mode is not built yet, DECISIONS 721; a cpp emit in defines mode writes none, DECISIONS 569 (D-CPPDEFINESONLY)). A c emit judges no translation: its translated fn is CTranslatedFn alone, whatever it reads (DECISIONS 738).
func (s *stage) checkDataFns(u *unit, es *emitSite) {
	modes := diag.KindBakedOrEmbeddedMode
	if slices.ContainsFunc(u.emits, func(es *emitSite) bool { return es.e.Target != TargetTS && writesCode(es.e) }) {
		modes = diag.KindBakedMode
	}
	for _, site := range s.ownFns(u) {
		switch {
		case site.fn.Kind == FnTranslated && es.e.Target == TargetC:
		case site.fn.Kind == FnTranslated:
			for _, v := range keyValues(site.fn) {
				u.report(diag.E8013.AtTableRead(site.span(), site.label, modes, v.Name))
			}
		case site.recv == nil:
			u.report(diag.E8013.AtPackage(site.span(), site.label, modes))
		case refKeyedLookup(site.fn):
			u.report(diag.E8013.AtRefParam(site.span(), site.label, modes))
		}
	}
}

// checkTypesMode is E8014: types mode has no data for stored fns, computed defaults (§5.13) or a translated fn's key reads (`TableRead`, DECISIONS 531 (D-KEYREAD)), on its own records and on another package's it reads (checkForeignTypesMode).
func (s *stage) checkTypesMode(u *unit, es *emitSite) {
	s.checkForeignTypesMode(u, es)
	for _, site := range s.ownFns(u) {
		switch site.fn.Kind {
		case FnPrecomputed:
			u.report(diag.E8014.At(site.span(), diag.KindPrecomputedFunction, site.label))
		case FnLookup:
			u.report(diag.E8014.At(site.span(), diag.KindLookupFunction, site.label))
		case FnTranslated: // a c emit's is CTranslatedFn alone (DECISIONS 730)
			if len(keyValues(site.fn)) > 0 && es.e.Target != TargetC {
				u.report(diag.E8014.At(site.span(), diag.KindTableRead, site.label))
			}
		}
	}
	s.eachOwnField(u, func(owner string, f *Field) {
		if f.Computed {
			u.report(diag.E8014.At(s.fieldSites[f].span(), diag.KindComputedDefault, owner+qnameSep+f.Name))
		}
	})
}

// bakedSelects reports a value one of the package's baked emits of target t writes: gen/go, gen/cpp and C have no define form (decisions 180, 194, judged per emit; DECISIONS 612, 655, 721).
func bakedSelects(u *unit, t Target, v *valueSite) bool {
	return anyEmit(u, t, func(e *Emit) bool { return e.Mode == ModeBaked && slices.Contains(selectedValues(u, e), v) })
}

// typesModeDefineValues are the public values, in declaration order, a types-mode go, cpp or c emit that judges them cannot hold: their type has a define, which a types-mode emit cannot carry (gen/go's id types have no record for it; for cpp, DECISIONS 684; c refuses what cpp refuses, 721), though the mode writes no value; a value another emit already refuses is left to that one; a record another package declares counts too (DECISIONS 655, 684; selectedValues).
func typesModeDefineValues(u *unit) []*valueSite {
	judged := func(e *Emit) bool { return definesJudges(e) && e.Mode == ModeTypes }
	if !anyEmit(u, TargetGo, judged) && !anyEmit(u, TargetCpp, judged) && !anyEmit(u, TargetC, judged) {
		return nil
	}
	already := emittedValues(u)
	var out []*valueSite
	for _, v := range u.values {
		if slices.Contains(already, v) {
			continue
		}
		if wireFind(v.t, map[types.Type]bool{}, isDefineType) != nil {
			out = append(out, v)
		}
	}
	return out
}

// definesRefused reports a value an emit selects that cannot represent a define record: a baked go, cpp or c emit's, or any ts emit's (decision 180, DECISIONS 278, 612, 655, 721).
func definesRefused(u *unit, v *valueSite) bool {
	return bakedSelects(u, TargetGo, v) || bakedSelects(u, TargetCpp, v) || bakedSelects(u, TargetC, v) ||
		anyEmit(u, TargetTS, func(e *Emit) bool { return slices.Contains(selectedValues(u, e), v) })
}

// definesJudges reports an emit that judges a define: it writes code and its mode is not one already refused (DECISIONS 213).
func definesJudges(e *Emit) bool { return writesCode(e) && !modeRefused(e) }

// definesRefusedTypes reports a package whose types and fields no define can enter: any go, cpp or c emit that judges them, or any ts emit whose mode stands (CODEGEN.md §4.4; DECISIONS 180, 655, 684, 721).
func definesRefusedTypes(u *unit) bool {
	return slices.ContainsFunc(u.emits, func(es *emitSite) bool { return definesJudges(es.e) })
}

// definesRefusedFns is definesRefusedTypes without the types-mode and data-mode emits, which refuse every stored fn already (E8014, E8013).
func definesRefusedFns(u *unit) bool {
	return slices.ContainsFunc(u.emits, func(es *emitSite) bool {
		return definesJudges(es.e) && es.e.Mode != ModeTypes && es.e.Mode != ModeData
	})
}

// checkNoInputs is E8104: a package with input fields has no TypeScript emit (§5.12).
func (s *stage) checkNoInputs(u *unit, _ *emitSite) {
	s.eachOwnField(u, func(_ string, f *Field) {
		if f.Input != nil {
			u.report(diag.E8104.At(s.fieldSites[f].span(), f.Name))
		}
	})
}

// checkWireForms is E8151: a value written to JSON has a wire form and a fingerprint, so no define record (WIRE.md §5.9, §8.1; decisions 126, 194); the `define` variant reports a load.defines table or record specifically, the general one a Range or a function.
func (s *stage) checkWireForms(u *unit, es *emitSite) {
	for _, v := range selectedValues(u, es.e) {
		what := wireFind(v.t, map[types.Type]bool{}, noWire)
		switch {
		case what == nil:
		case isDefineType(what.Base()):
			u.report(diag.E8151.AtDefine(v.span().span(), v.v.Name))
		default:
			u.report(diag.E8151.AtType(v.span().span(), v.v.Name, v.t))
		}
	}
}

// checkFingerprinted is E8012 `define` for a data or embedded code emit: each value it selects carries its fingerprint, which a define record has none of (decisions 126, 194); a value a baked go or cpp emit or a ts emit selects, and so already refuses (checkRepresentable), is not reported twice.
func (s *stage) checkFingerprinted(u *unit, es *emitSite) {
	for _, v := range selectedValues(u, es.e) {
		found := wireFind(v.t, map[types.Type]bool{}, isDefineType) != nil
		if definesRefused(u, v) && found {
			continue
		}
		if found {
			u.report(diag.E8012.AtDefine(v.span().span(), v.v.Name))
		}
	}
}

// crossPackage is E8008, two different Go emits of the build writing into one directory, two copies of one emit there being E8009 `outRoot` (CODEGEN.md §2.3), and E8005 for two packages declaring one name in a C++ namespace they share, or in the C program's one scope (§3.5, CN-08).
func (s *stage) crossPackage() {
	s.sharedCppNames()
	s.sharedCNames()
	type placed struct {
		u  *unit
		es *emitSite
	}
	byDir := map[string]placed{}
	for _, u := range s.order {
		if !u.selected {
			continue
		}
		for _, es := range u.emits {
			if es.e.Target != TargetGo || es.e.Dir == "" {
				continue
			}
			first, taken := byDir[es.e.Dir]
			switch {
			case !taken:
				byDir[es.e.Dir] = placed{u, es}
			case first.es.decl != es.decl:
				u.report(diag.E8008.At(es.outSpan, es.display, first.u.p.Name, u.p.Name))
			}
		}
	}
}

// importUse is the first type of package pkg an emit of target t uses, and whether it uses pkg: a package reached only through other packages' types is used by every code emit, whose readers and literals may build its values (CODEGEN.md §2.8; DECISIONS 279(b), 323).
func (u *unit) importUse(pkg string, t Target) (string, bool) {
	if first, ok := u.firstUse[pkg]; ok {
		return first, true
	}
	first, ok := u.reach[pkg]
	if !ok && t == TargetGo {
		first, ok = u.goReach[pkg] // a let path's table-field key, held as the field package's id type in Go only (CODEGEN.md §4.2, §5.8)
	}
	return first, ok && isCode(t)
}
