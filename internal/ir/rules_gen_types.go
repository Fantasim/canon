package ir

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// typeSite is one type an emit writes (a field, an export fn's parameter or result, a value, a constant) and where a finding on it points.
type typeSite struct {
	t                *TypeRef
	span             source.Span
	isConst, isValue bool
	isField          bool
}

// typeSites are every type an emit of u declares: its fields, its export fns' parameters and results, the values es selects, its constants.
func (s *stage) typeSites(u *unit, es *emitSite) []typeSite {
	var out []typeSite
	s.eachOwnField(u, func(_ string, f *Field) {
		out = append(out, typeSite{t: &f.Type, span: s.itemSpan(f, source.Span{}), isField: true})
	})
	for _, site := range s.ownFns(u) {
		for _, p := range site.fn.Params {
			out = append(out, typeSite{t: &p.Type, span: s.itemSpan(p, site.span())})
		}
		out = append(out, typeSite{t: &site.fn.Result, span: site.span()})
	}
	for _, v := range selectedValues(u, es.e) {
		out = append(out, typeSite{t: &v.v.Type, span: v.span().span(), isValue: true})
	}
	for _, c := range u.consts {
		out = append(out, typeSite{t: &c.c.Type, span: c.span(), isConst: true})
	}
	return out
}

// typeHolds reports t, or its element, key or map value, that bad accepts; a named type's body is judged at its declaration.
func typeHolds(t *TypeRef, bad func(*TypeRef) bool) bool {
	if t == nil {
		return false
	}
	return bad(t) || typeHolds(t.Elem, bad) || typeHolds(t.Key, bad)
}

// checkTableFields is E8019 `TableField` where gen/go or gen/cpp writes no `table T` (CODEGEN.md §4.2, §5.3): a field holds a table of any record, its package's own or another package's (whose rows are the holder's row type, §5.9, DECISIONS 323), in every mode, but not of an own record where the mode gives that record an id enum, whose members are the keys of a public table value, which a nested table's keys are not, nor in Go of another package's record that a table value of this package gives an id enum (log-2026-10-06 "U5 review FAIL" 3; gen/cpp keys such rows by String); a table anywhere else than a field or a value's top (a fn's parameter or result, a constant, nested in a value's type) has no type. gen/ts writes every table (§4.2, log-2026-10-06 "ERRORS batch for U5/320 done"), so it has no rule.
func (s *stage) checkTableFields(u *unit, es *emitSite) {
	enumIDs := es.e.Mode != ModeData && es.e.Mode != ModeTypes
	goEmit := es.e.Target == TargetGo
	tables := tableValueRecords(u.p)
	unwritten := func(t *TypeRef) bool {
		rec, ok := tableElem(*t)
		return t.Kind == types.Table && (!ok || (rec.Pkg == u.p.Name || goEmit) && enumIDs && tables[rec])
	}
	anyTable := func(t *TypeRef) bool { return t.Kind == types.Table }
	for _, site := range s.typeSites(u, es) {
		bad := anyTable
		if site.isField {
			bad = unwritten
		}
		held := typeHolds(site.t, bad)
		if site.isValue {
			held = typeHolds(site.t.Elem, bad) || typeHolds(site.t.Key, bad)
		}
		if held {
			u.reportGenConstruct(es, site.span, diag.KindTableField)
		}
	}
}

// checkCaseFields is E8019 `CaseField` where a generator refuses a case used as a type (decision 219): gen/cpp stores none, nor c (CODEGEN.md §8a.9), gen/go has no type for one without fields and its data loader reads none.
func (s *stage) checkCaseFields(u *unit, es *emitSite) {
	cpp := cppRefusals(es.e.Target)
	bad := func(t *TypeRef) bool {
		return t.Kind == types.Case && (cpp || t.Case != nil && len(t.Case.Fields) == 0)
	}
	read := s.readSpans(u, es, func(t *TypeRef) bool { return t.Kind == types.Case })
	for _, site := range s.typeSites(u, es) {
		switch {
		case cpp && site.isConst: // RecordConstant's
		case site.isConst && (typeHolds(site.t.Elem, bad) || typeHolds(site.t.Key, bad)), !site.isConst && (read[site.span] || typeHolds(site.t, bad)):
			u.reportGenConstruct(es, site.span, diag.KindCaseField)
		}
	}
}

// readSpans are the spans of what es's decoders read holding a type bad accepts: every class for gen/cpp, the plan's decoded ones for gen/go; none but where decodesClasses.
func (s *stage) readSpans(u *unit, es *emitSite, bad func(*TypeRef) bool) map[source.Span]bool {
	out := map[source.Span]bool{}
	if !decodesClasses(es.e) {
		return out
	}
	var pl *GoNamePlan
	if es.e.Target == TargetGo {
		pl = PlanGoNames(s.view(u, es), es.e)
	}
	for _, class := range packageClasses(u.p) {
		if pl != nil && !pl.Decoded(class) {
			continue
		}
		fields, fns := classBody(class)
		for _, site := range s.decodedSites(fields, readFns(es.e, fns)) {
			out[site.span] = out[site.span] || typeHolds(site.t, bad)
		}
	}
	return out
}
