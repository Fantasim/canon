package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// cppRefusals reports cpp, or c, which refuses what baked cpp refuses (CODEGEN.md §8a.9, DECISIONS 721).
func cppRefusals(t Target) bool { return t == TargetCpp || t == TargetC }

// namedMode is the mode an E8019 finding of emit e names: its own, or baked, its target's default, for a mode check refused, which only a rule depending on no mode judges (DECISIONS 700, 738).
func namedMode(e *Emit) Mode {
	if e.Mode == ModeNone {
		return ModeBaked
	}
	return e.Mode
}

// checkCInputs is E8019 `CInputField` at each input field of u under a c emit: C writes no LoadInputs in any mode, and InputField's way out, baked or data mode, is false for C (CODEGEN.md §2.2, §8a.9, DECISIONS 721). It depends on no mode, so a refused or unbuilt one is judged too (DECISIONS 213, 700, 738), as checkNoInputs judges a ts emit.
func (s *stage) checkCInputs(u *unit, es *emitSite) { s.reportInputs(u, es, diag.KindCInputField) }

// checkCTranslated is E8019 `CTranslatedFn` at each translated fn of u, a package fn or a method, under a c emit in any mode, a refused or unbuilt one included (DECISIONS 738): C translates no function in 0.5.2, and every code emit carries every export fn of its package, so the refusal keeps a package holding one from emit c (CODEGEN.md §8a.7 CS-27, §8a.9, DECISIONS 730).
func (s *stage) checkCTranslated(u *unit, es *emitSite) {
	for _, site := range s.ownFns(u) {
		if site.fn.Kind == FnTranslated {
			u.reportGenConstruct(es, site.span(), diag.KindCTranslatedFn)
		}
	}
}

// checkCLongStrings is E8019 `CLongString` at each String constant of u whose UTF-8 bytes pass C99's translation limit: CS-08 writes a constant as a literal, which -pedantic turns into -Woverlength-strings; a let's string lives in the pool and has no limit. It depends on no mode, as the other c refusals (CODEGEN.md §8a.4 CS-08, §8a.9, DECISIONS 749).
func (s *stage) checkCLongStrings(u *unit, es *emitSite) {
	for _, c := range u.consts {
		if str, ok := c.c.V.(*value.Str); ok && c.c.Type.Kind == types.String && len(str.V) > cStringLiteralLimit {
			u.reportGenConstruct(es, c.span(), diag.KindCLongString)
		}
	}
}

// checkCDependentResults is E8019 `CDependentResult` at each lookup of u whose result type holds a dependent type: its cells have no handle in C (DECISIONS 747 (4)) and E8017 keeps dependent types inside fields (CODEGEN.md §8a.9, DECISIONS 749).
func (s *stage) checkCDependentResults(u *unit, es *emitSite) {
	for _, site := range s.ownFns(u) {
		if site.fn.Kind == FnLookup && typeHolds(&site.fn.Result, isDependent) {
			u.reportGenConstruct(es, site.span(), diag.KindCDependentResult)
		}
	}
}
