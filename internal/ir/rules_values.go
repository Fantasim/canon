package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
)

// checkDataLink is E8153: each value of a data-mode code emit, and each @reload value, is written by the package's emit bin; a value a data-mode emit needs is notWritten, an @reload value no data-mode emit needs reload (WIRE.md §8.6, DECISIONS 611). Every copy of the one emit bin writes the same values, so a value is judged once.
func (s *stage) checkDataLink(u *unit) {
	written := binNames(u)
	need := dataModeNames(u)
	for _, v := range u.values {
		switch {
		case written[v.v.Name]:
		case need[v.v.Name]:
			u.report(diag.E8153.AtNotWritten(v.span().span(), v.v.Name))
		case v.v.Reload:
			u.report(diag.E8153.AtReload(v.span().span(), v.v.Name))
		}
	}
}

// binNames are the value names u's emit bin writes, every copy alike (WIRE.md §8.6).
func binNames(u *unit) map[string]bool {
	written := map[string]bool{}
	for _, es := range emitsFor(u, TargetBin) {
		for _, name := range selectedNames(u, es.e) {
			written[name] = true
		}
	}
	return written
}

// dataModeNames are the value names a data-mode code emit of u selects and emits: a value data mode refuses (E8015, CODEGEN.md §2.2) is not emitted in data mode, so its refusal is reported once; an unbuilt data mode (c, DECISIONS 721) emits none.
func dataModeNames(u *unit) map[string]bool {
	need := map[string]bool{}
	for _, es := range u.emits {
		if !isCode(es.e.Target) || es.e.Mode != ModeData || modeRefused(es.e) {
			continue
		}
		for _, v := range selectedValues(u, es.e) {
			if dataContainer(v.v.Type) {
				need[v.v.Name] = true
			}
		}
	}
	return need
}

// checkReload is E8202: a go, cpp or c emit of an @reload value has a file to reload, data mode (none for c before 0.5.3: every baked and types c emit, DECISIONS 721); a cpp emit in defines mode writes no value (DECISIONS 569 (D-CPPDEFINESONLY)). E8201 (an @reload value held by a legacy struct in fields or both access) has no case before M6: every legacy struct is E8019 `LegacyStruct` first (checkLegacyStructs, DECISIONS 320).
func (s *stage) checkReload(u *unit) {
	for _, v := range u.values {
		if !v.v.Reload {
			continue
		}
		for _, es := range u.emits {
			if es.index > 0 || es.e.Target == TargetTS || !writesCode(es.e) || es.e.Mode == ModeData || modeRefused(es.e) || !selects(u, es.e, v.v.Name) {
				continue
			}
			u.report(diag.E8202.At(v.span().span(), v.v.Name, targetWords[es.e.Target], modeWords[es.e.Mode]))
		}
	}
}

func selects(u *unit, e *Emit, name string) bool {
	return slices.Contains(selectedNames(u, e), name)
}

// hasTarget reports a package with an emit of target t, any of its emits (CODEGEN.md §2.1, DECISIONS 612).
func hasTarget(u *unit, t Target) bool { return len(emitsFor(u, t)) > 0 }
