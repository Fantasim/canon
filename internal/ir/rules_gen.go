package ir

import (
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// genRule is one rule of what a generator cannot write, for one emit.
type genRule func(*stage, *unit, *emitSite)

// genRules are E8019 and E8020 per target and mode: only a mode a generator writes has any (decision 37; log-2026-09-24 "Revised").
var genRules [targetCount][len(modeWords)][]genRule

func init() {
	common := []genRule{
		(*stage).checkFieldlessCaseFns, (*stage).checkTableFields, (*stage).checkCaseFields, (*stage).checkRecordConstants, (*stage).checkOptionalConstants,
		(*stage).checkRefConstants, (*stage).checkDependentConstants,
		(*stage).checkNeverDependents, (*stage).checkVariantMembers, (*stage).checkForeignBuilt,
	}
	goCode := append(slices.Clone(common), (*stage).checkNegativeZero)
	genRules[TargetGo][ModeBaked] = append(slices.Clone(goCode), (*stage).checkForeignTableLookups,
		(*stage).checkGoDependentLiterals, (*stage).checkDefineKeys, (*stage).checkForeignOpenEnums, (*stage).checkUnselectedTableReads)
	goDecode := append(slices.Clone(goCode), (*stage).checkGoDecoded, (*stage).checkGoDecodedDependents, (*stage).checkForeignReads)
	genRules[TargetGo][ModeData] = append(slices.Clone(goDecode), (*stage).checkResolvedLookups, (*stage).checkForeignOpenEnums)
	// a go types-mode decoder reads what a data loader reads, with the source wire's constant defaults (CODEGEN.md §5.13); a types emit has no LoadInputs (§2.2).
	genRules[TargetGo][ModeTypes] = append(slices.Clone(goDecode), (*stage).checkGoDefaults, (*stage).checkTypesInputs, (*stage).checkOpenEnumFns)
	cppCode := append(slices.Clone(common), (*stage).checkCppDecoded, (*stage).checkCppDependents,
		(*stage).checkClassCycles, (*stage).checkSelfReads, (*stage).checkLegacyStructs, (*stage).checkForeignReads)
	// ts takes the shared rules gen/ts needs (DECISIONS 278); it writes the other constructs: optional elements and map values, table fields, cases as types, record constants, a fieldless case's fns, other packages' records (DECISIONS 323).
	tsCode := []genRule{(*stage).checkNeverDependents, (*stage).checkVariantMembers, (*stage).checkDependentConstants}
	tsBaked := append(slices.Clone(tsCode), (*stage).checkTSLiterals, (*stage).checkForeignTableLookups, (*stage).checkForeignOpenEnums, (*stage).checkUnselectedTableReads)
	genRules[TargetTS][ModeBaked], genRules[TargetTS][ModeEmbedded] = tsBaked, tsBaked
	tsDecode := append(slices.Clone(tsCode), (*stage).checkTSDecoded, (*stage).checkForeignReads)
	genRules[TargetTS][ModeData], genRules[TargetTS][ModeTypes] = append(slices.Clone(tsDecode), (*stage).checkForeignOpenEnums), append(slices.Clone(tsDecode), (*stage).checkOpenEnumFns)
	genRules[TargetCpp][ModeData] = append(slices.Clone(cppCode), (*stage).checkForeignOpenEnums)
	// a baked cpp emit decodes nothing: it writes every value in detail::<P>Access::Build, as the friend of its own package's classes only (CODEGEN.md §5.9, §7.3).
	bakedHead := append(slices.Clone(common), (*stage).checkClassCycles)
	bakedMid := []genRule{(*stage).checkForeignTableLookups, (*stage).checkGoDependentLiterals, (*stage).checkDefineKeys, (*stage).checkForeignOpenEnums}
	genRules[TargetCpp][ModeBaked] = append(append(append(slices.Clone(bakedHead), (*stage).checkSelfReads, (*stage).checkLegacyStructs), bakedMid...), (*stage).checkUnselectedTableReads)
	// c refuses what baked cpp refuses but a legacy struct, which no c emit writes, and a translated fn's reads, its translated fns being CTranslatedFn alone; in types mode what every mode refuses: it decodes nothing (CODEGEN.md §8a.1, §8a.9; CONFORMANCE.md §1; DECISIONS 721, 730).
	genRules[TargetC][ModeBaked], genRules[TargetC][ModeTypes] = append(slices.Clone(bakedHead), bakedMid...), common
	// a c data emit reads binary files as every data emit does, dependents and other packages' classes included, but judges no JSON key (InlineFoldedKey), which nothing C++ baked writes needs; a define key is refused beside E8013, whose way out, baked mode, refuses it too; an opened enum needs the open option emit c has not (E8003) (CODEGEN.md §2.1, §2.2, §5.9, §5.10, §8a.9).
	genRules[TargetC][ModeData] = append(slices.Clone(bakedHead), (*stage).checkCppDependents, (*stage).checkForeignReads, (*stage).checkDefineKeys)
	genRules[TargetCpp][ModeTypes] = append(slices.Clone(cppCode), (*stage).checkCppDefaults, (*stage).checkTypesInputs, (*stage).checkOpenEnumFns)
}

// checkGenSupport is E8019 and E8020: what the emit's generator refuses, so that check fails where build would (decision 37).
func (s *stage) checkGenSupport(u *unit, es *emitSite) {
	if modeRefused(es.e) {
		return
	}
	for _, rule := range genRules[es.e.Target][es.e.Mode] {
		rule(s, u, es)
	}
}

// reportGenConstruct is one E8019 finding, at the construct's own span, for the Kind an emit's generator cannot produce.
func (u *unit) reportGenConstruct(es *emitSite, span source.Span, kind diag.Kind) {
	u.report(diag.E8019.AtMode(span, targetWords[es.e.Target], modeWords[namedMode(es.e)], kind, wayOf[kind]))
}

// checkFieldlessCaseFns is E8019 `FieldlessCaseExportFn`: a case without fields has no class for its export fns (CODEGEN.md §5.5).
func (s *stage) checkFieldlessCaseFns(u *unit, es *emitSite) {
	for _, t := range u.p.Types {
		v, ok := t.(*Variant)
		if !ok {
			continue
		}
		for _, c := range v.Cases {
			if len(c.Fields) == 0 && len(c.Methods) > 0 {
				u.reportGenConstruct(es, s.itemSpan(c, source.Span{}), diag.KindFieldlessCaseExportFn)
			}
		}
	}
}

// checkRecordConstants is E8019 `RecordConstant`: neither generator writes a constant of a record, variant or case type, nor gen/cpp or c one holding a record (CODEGEN.md §5.1, §8a.9).
func (s *stage) checkRecordConstants(u *unit, es *emitSite) {
	for _, c := range u.consts {
		if recordConstant(es, c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindRecordConstant)
		}
	}
}

// recordConstant reports a constant checkRecordConstants refuses in es's emit.
func recordConstant(es *emitSite, c *Const) bool {
	return recordKinds[c.Type.Kind] || cppRefusals(es.e.Target) && HoldsRecordValue(c.V)
}

// onlyConstantKind reports a constant whose one finding is its own kind's (OptionalConstant, RefConstant, CStructuredConstant, CRefNoId): DependentConstant and RecordConstant come first (DECISIONS 453).
func onlyConstantKind(es *emitSite, c *Const) bool {
	return !heldDependent(c) && !recordConstant(es, c)
}

// checkOptionalConstants is E8019 `OptionalConstant`: neither generator writes a constant of an optional type; a list or map holding optionals is written, and a constant holding a dependent type is DependentConstant's and one RecordConstant refuses is RecordConstant's (CODEGEN.md §5.1, DECISIONS 385, 453).
func (s *stage) checkOptionalConstants(u *unit, es *emitSite) {
	for _, c := range u.consts {
		if c.c.Type.Kind == types.Optional && onlyConstantKind(es, c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindOptionalConstant)
		}
	}
}

// checkRefConstants is E8019 `RefConstant`: neither gen/go nor gen/cpp writes a constant of a ref type; gen/ts writes its key, and a constant holding a dependent type is DependentConstant's and one RecordConstant refuses is RecordConstant's (CODEGEN.md §5.1, DECISIONS 453).
func (s *stage) checkRefConstants(u *unit, es *emitSite) {
	for _, c := range u.consts {
		if c.c.Type.Kind == types.Ref && onlyConstantKind(es, c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindRefConstant)
		}
	}
}

// checkDependentConstants is E8019 `DependentConstant`: no generator writes a constant whose type is, or holds in a list, map or optional, a dependent type: a type function's application or its union of branches (CODEGEN.md §5.1, DECISIONS 453).
func (s *stage) checkDependentConstants(u *unit, es *emitSite) {
	for _, c := range u.consts {
		if heldDependent(c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindDependentConstant)
		}
	}
}

// heldDependent reports a constant whose type is, or holds, a dependent type.
func heldDependent(c *Const) bool {
	return typeHolds(&c.Type, isDependent)
}

// isDependent reports whether t is a dependent type: a type function applied or a dependent union.
func isDependent(t *TypeRef) bool { return t.Kind == types.TypeApp || t.Kind == types.DepUnion }

// HoldsRecordValue reports a record or case value in v, itself or among its elements, keys and map values: a value no single gen/cpp literal writes, which its baked filler's statements build (CODEGEN.md §5.1, §5.13; DECISIONS 386).
func HoldsRecordValue(v value.Value) bool {
	switch x := v.(type) {
	case *value.Record:
		return true
	case *value.List:
		return slices.ContainsFunc(x.Elems, HoldsRecordValue)
	case *value.Table:
		return len(x.Entries) > 0
	case *value.Map:
		return slices.ContainsFunc(x.Keys, HoldsRecordValue) || slices.ContainsFunc(x.Vals, HoldsRecordValue)
	default:
		return false
	}
}

// checkNegativeZero is E8020: a Go constant cannot hold -0.0, which gen/go writes as a `const` (CODEGEN.md §5.1).
func (s *stage) checkNegativeZero(u *unit, _ *emitSite) {
	for _, c := range u.consts {
		if f, ok := c.c.V.(*value.Float); ok && c.c.Type.Kind == types.Float && f.V == 0 && math.Signbit(f.V) {
			u.report(diag.E8020.At(c.span(), c.c.Name))
		}
	}
}
