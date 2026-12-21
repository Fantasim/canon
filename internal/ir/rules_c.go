package ir

import "github.com/fantasim/canonlang/internal/diag"

// cppRefusals reports cpp, or c, which refuses what baked cpp refuses (CODEGEN.md §8a.9, DECISIONS 721).
func cppRefusals(t Target) bool { return t == TargetCpp || t == TargetC }

// checkCInputs is E8019 `CInputField` at each input field of u under a c emit: C writes no LoadInputs in any mode, and InputField's way out, baked or data mode, is false for C (CODEGEN.md §2.2, §8a.9, DECISIONS 721). A mode check refused or not built yet is judged by no rule of its mode (modeRefused).
func (s *stage) checkCInputs(u *unit, es *emitSite) {
	if !modeRefused(es.e) {
		s.reportInputs(u, es, diag.KindCInputField)
	}
}

// checkCTranslated is E8019 `CTranslatedFn` at each translated fn of u, a package fn or a method, under a c emit in any mode: C translates no function in 0.5.2, and every code emit carries every export fn of its package, so the refusal keeps a package holding one from emit c (CODEGEN.md §8a.7 CS-27, §8a.9, DECISIONS 730).
func (s *stage) checkCTranslated(u *unit, es *emitSite) {
	if modeRefused(es.e) {
		return
	}
	for _, site := range s.ownFns(u) {
		if site.fn.Kind == FnTranslated {
			u.reportGenConstruct(es, site.span(), diag.KindCTranslatedFn)
		}
	}
}
